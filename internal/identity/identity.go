package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
	"time"
)

var ErrNotFound = errors.New("identity: user not found")

// User is a durable account linked to an external OIDC identity.
type User struct {
	ID          string    `json:"id"`
	Provider    string    `json:"provider"`
	Subject     string    `json:"subject"`
	Email       string    `json:"email,omitempty"`
	Name        string    `json:"name,omitempty"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
	LastLoginAt time.Time `json:"last_login_at"`
}

const (
	RolePlayer  = "player"
	RoleAdmin   = "admin"
	RoleSupport = "support"
)

func NormalizeRole(role string) string {
	switch role {
	case RoleAdmin, RoleSupport, RolePlayer:
		return role
	default:
		return RolePlayer
	}
}

type Store interface {
	UpsertUser(ctx context.Context, user User) (User, error)
	GetUser(ctx context.Context, id string) (User, error)
	ListUsers(ctx context.Context, limit int) ([]User, error)
}

// UserID derives a stable local id from the external provider and subject.
func UserID(provider, subject string) string {
	sum := sha256.Sum256([]byte(provider + "\x00" + subject))
	return "u_" + hex.EncodeToString(sum[:8])
}

type MemoryStore struct {
	mu    sync.RWMutex
	users map[string]User
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{users: map[string]User{}} }

func (m *MemoryStore) UpsertUser(_ context.Context, user User) (User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if user.ID == "" {
		user.ID = UserID(user.Provider, user.Subject)
	}
	user.Role = NormalizeRole(user.Role)
	if existing, ok := m.users[user.ID]; ok {
		user.CreatedAt = existing.CreatedAt
	}
	if user.CreatedAt.IsZero() {
		user.CreatedAt = time.Now().UTC()
	}
	user.LastLoginAt = time.Now().UTC()
	m.users[user.ID] = user
	return user, nil
}

func (m *MemoryStore) GetUser(_ context.Context, id string) (User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

// ListUsers is used by the read-only admin API and tests.
func (m *MemoryStore) ListUsers(_ context.Context, limit int) ([]User, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]User, 0, len(m.users))
	for _, u := range m.users {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastLoginAt.After(out[j].LastLoginAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
