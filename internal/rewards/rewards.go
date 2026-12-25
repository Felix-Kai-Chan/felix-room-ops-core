// Package rewards is the deliberately small mocked rewarded-ad ledger used by
// the player client demo. Production must replace ClaimMockSSV with a signed
// server-to-server callback and a durable wallet.
package rewards

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	ErrMockDisabled = errors.New("rewards: mock SSV is disabled")
	ErrInvalid      = errors.New("rewards: invalid request")
)

type Config struct {
	DurationSeconds int      `json:"duration_seconds"`
	Points          int64    `json:"points"`
	MockEnabled     bool     `json:"mock_enabled"`
	Sequence        []string `json:"sequence"`
}

type Wallet struct {
	PlayerID  string    `json:"player_id"`
	Points    int64     `json:"points"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Service struct {
	cfg    Config
	now    func() time.Time
	mu     sync.Mutex
	wallet map[string]int64
	claims map[string]struct{}
}

func NewFromEnv(now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return New(Config{
		DurationSeconds: envInt("REWARDED_AD_DURATION_SECONDS", 15),
		Points:          int64(envInt("REWARDED_AD_POINTS", 20)),
		MockEnabled:     envBool("REWARDED_AD_MOCK", true),
		Sequence:        envList("REWARDED_AD_SEQUENCE", []string{"播放广告", "Mock SSV 回调", "积分到账"}),
	}, now)
}

func New(cfg Config, now func() time.Time) *Service {
	if cfg.DurationSeconds < 3 {
		cfg.DurationSeconds = 3
	}
	if cfg.Points <= 0 {
		cfg.Points = 20
	}
	if len(cfg.Sequence) == 0 {
		cfg.Sequence = []string{"播放广告", "Mock SSV 回调", "积分到账"}
	}
	if now == nil {
		now = time.Now
	}
	return &Service{cfg: cfg, now: now, wallet: map[string]int64{}, claims: map[string]struct{}{}}
}

func (s *Service) Config() Config { return s.cfg }

func (s *Service) Balance(playerID string) Wallet {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Wallet{PlayerID: playerID, Points: s.wallet[playerID], UpdatedAt: s.now().UTC()}
}

func (s *Service) ClaimMockSSV(playerID, adID, nonce string) (Wallet, error) {
	if !s.cfg.MockEnabled {
		return Wallet{}, ErrMockDisabled
	}
	playerID = strings.TrimSpace(playerID)
	adID = strings.TrimSpace(adID)
	nonce = strings.TrimSpace(nonce)
	if playerID == "" || adID == "" || nonce == "" {
		return Wallet{}, ErrInvalid
	}
	key := playerID + "|" + adID + "|" + nonce
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.claims[key]; ok {
		return Wallet{PlayerID: playerID, Points: s.wallet[playerID], UpdatedAt: s.now().UTC()}, nil
	}
	s.claims[key] = struct{}{}
	s.wallet[playerID] += s.cfg.Points
	return Wallet{PlayerID: playerID, Points: s.wallet[playerID], UpdatedAt: s.now().UTC()}, nil
}

func envInt(key string, fallback int) int {
	if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			return n
		}
	}
	return fallback
}

func envList(key string, fallback []string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}

func envBool(key string, fallback bool) bool {
	if raw := strings.TrimSpace(os.Getenv(key)); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			return b
		}
	}
	return fallback
}
