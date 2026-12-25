package gateway

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrUnauthorized = errors.New("gateway: unauthorized")
	ErrRateLimited  = errors.New("gateway: rate limited")
)

// tokenService issues and verifies stateless HMAC-signed guest tokens.
type tokenService struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

type tokenClaims struct {
	PlayerID string `json:"pid"`
	Expires  int64  `json:"exp"`
}

// Guest is returned by POST /api/v1/auth/guest.
type Guest struct {
	PlayerID  string    `json:"player_id"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func newTokenService(secret string, ttl time.Duration, now func() time.Time) (*tokenService, error) {
	if len(secret) < 8 {
		return nil, errors.New("gateway: token secret must be at least 8 bytes")
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if now == nil {
		now = time.Now
	}
	return &tokenService{secret: []byte(secret), ttl: ttl, now: now}, nil
}

func (s *tokenService) IssueGuest() (Guest, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Guest{}, err
	}
	playerID := "p_" + hex.EncodeToString(raw[:])
	exp := s.now().Add(s.ttl)
	claims := tokenClaims{PlayerID: playerID, Expires: exp.Unix()}
	payload, err := json.Marshal(claims)
	if err != nil {
		return Guest{}, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	sig := s.sign(encoded)
	return Guest{
		PlayerID:  playerID,
		Token:     "v1." + encoded + "." + base64.RawURLEncoding.EncodeToString(sig),
		ExpiresAt: time.Unix(claims.Expires, 0).UTC(),
	}, nil
}

func (s *tokenService) Verify(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return "", ErrUnauthorized
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", ErrUnauthorized
	}
	if !hmac.Equal(sig, s.sign(parts[1])) {
		return "", ErrUnauthorized
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", ErrUnauthorized
	}
	var claims tokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", ErrUnauthorized
	}
	if claims.PlayerID == "" || s.now().Unix() >= claims.Expires {
		return "", fmt.Errorf("%w: expired", ErrUnauthorized)
	}
	return claims.PlayerID, nil
}

func (s *tokenService) sign(encodedPayload string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("v1."))
	mac.Write([]byte(encodedPayload))
	return mac.Sum(nil)
}

// rateLimiter is a per-key token bucket (here: per authenticated player).
type rateLimiter struct {
	rps   float64
	burst int
	now   func() time.Time

	// guarded by Gateway handler concurrency; kept simple with a mutex.
	mu      chan struct{}
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newRateLimiter(rps float64, burst int, now func() time.Time) *rateLimiter {
	if now == nil {
		now = time.Now
	}
	mu := make(chan struct{}, 1)
	mu <- struct{}{}
	return &rateLimiter{rps: rps, burst: burst, now: now, mu: mu, buckets: map[string]*bucket{}}
}

func (l *rateLimiter) Allow(key string) bool {
	if l == nil || l.rps <= 0 {
		return true
	}
	<-l.mu
	defer func() { l.mu <- struct{}{} }()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: float64(l.burst), last: now}
		l.buckets[key] = b
	}
	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * l.rps
		if b.tokens > float64(l.burst) {
			b.tokens = float64(l.burst)
		}
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
