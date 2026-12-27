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
	ErrMockDisabled       = errors.New("rewards: mock SSV is disabled")
	ErrInvalid            = errors.New("rewards: invalid request")
	ErrInsufficientPoints = errors.New("rewards: not enough points")
)

type Config struct {
	DurationSeconds int      `json:"duration_seconds"`
	Points          int64    `json:"points"`
	IdentityCost    int64    `json:"identity_cost"`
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
	// pendingIdentity holds a redeemed-but-not-yet-consumed role per
	// player+rule set, applied to the next room that player creates/enters.
	pendingIdentity map[string]string
}

func NewFromEnv(now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return New(Config{
		DurationSeconds: envInt("REWARDED_AD_DURATION_SECONDS", 15),
		Points:          int64(envInt("REWARDED_AD_POINTS", 20)),
		IdentityCost:    int64(envInt("IDENTITY_REDEEM_COST", 20)),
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
	if cfg.IdentityCost <= 0 {
		cfg.IdentityCost = 20
	}
	if len(cfg.Sequence) == 0 {
		cfg.Sequence = []string{"播放广告", "Mock SSV 回调", "积分到账"}
	}
	if now == nil {
		now = time.Now
	}
	return &Service{
		cfg:             cfg,
		now:             now,
		wallet:          map[string]int64{},
		claims:          map[string]struct{}{},
		pendingIdentity: map[string]string{},
	}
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

// RedeemIdentity spends points to unlock one chosen role that will be
// honoured during the player's next deal in ruleSet (pity grant semantics).
func (s *Service) RedeemIdentity(playerID, ruleSet, role string) (Wallet, error) {
	playerID = strings.TrimSpace(playerID)
	ruleSet = strings.TrimSpace(ruleSet)
	role = strings.TrimSpace(role)
	if playerID == "" || ruleSet == "" || role == "" {
		return Wallet{}, ErrInvalid
	}
	key := identityKey(playerID, ruleSet)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wallet[playerID] < s.cfg.IdentityCost {
		return Wallet{PlayerID: playerID, Points: s.wallet[playerID], UpdatedAt: s.now().UTC()}, ErrInsufficientPoints
	}
	s.wallet[playerID] -= s.cfg.IdentityCost
	s.pendingIdentity[key] = role
	return Wallet{PlayerID: playerID, Points: s.wallet[playerID], UpdatedAt: s.now().UTC()}, nil
}

// PendingIdentity returns the redeemed role waiting for the player's next
// room in ruleSet, without consuming it.
func (s *Service) PendingIdentity(playerID, ruleSet string) (string, bool) {
	playerID = strings.TrimSpace(playerID)
	ruleSet = strings.TrimSpace(ruleSet)
	if playerID == "" || ruleSet == "" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	role, ok := s.pendingIdentity[identityKey(playerID, ruleSet)]
	return role, ok
}

// ClearIdentity consumes the pending redemption after it has been applied.
func (s *Service) ClearIdentity(playerID, ruleSet string) {
	playerID = strings.TrimSpace(playerID)
	ruleSet = strings.TrimSpace(ruleSet)
	if playerID == "" || ruleSet == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pendingIdentity, identityKey(playerID, ruleSet))
}

func identityKey(playerID, ruleSet string) string {
	return playerID + "|" + ruleSet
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
