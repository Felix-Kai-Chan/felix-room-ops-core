package identitystore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"felix-room-ops-core/internal/identity"
)

type Store struct{ db *sql.DB }

var _ identity.Store = (*Store)(nil)

func New(db *sql.DB) *Store { return &Store{db: db} }

func (s *Store) UpsertUser(ctx context.Context, user identity.User) (identity.User, error) {
	if user.ID == "" {
		user.ID = identity.UserID(user.Provider, user.Subject)
	}
	now := time.Now().UTC()
	if user.CreatedAt.IsZero() {
		user.CreatedAt = now
	}
	user.LastLoginAt = now
	user.Role = identity.NormalizeRole(user.Role)
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO users (user_id, provider, subject, email, name, role, created_at, last_login_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (provider, subject) DO UPDATE
		SET email = EXCLUDED.email,
		    name = EXCLUDED.name,
		    role = EXCLUDED.role,
		    last_login_at = EXCLUDED.last_login_at
		RETURNING user_id, created_at`,
		user.ID, user.Provider, user.Subject, user.Email, user.Name, user.Role, user.CreatedAt, user.LastLoginAt,
	).Scan(&user.ID, &user.CreatedAt)
	if err != nil {
		return identity.User{}, fmt.Errorf("identitystore: upsert user: %w", err)
	}
	return user, nil
}

func (s *Store) GetUser(ctx context.Context, id string) (identity.User, error) {
	var u identity.User
	err := s.db.QueryRowContext(ctx, `
		SELECT user_id, provider, subject, email, name, role, created_at, last_login_at
		FROM users WHERE user_id = $1`, id).
		Scan(&u.ID, &u.Provider, &u.Subject, &u.Email, &u.Name, &u.Role, &u.CreatedAt, &u.LastLoginAt)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.User{}, err
	}
	return u, nil
}

func (s *Store) ListUsers(ctx context.Context, limit int) ([]identity.User, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT user_id, provider, subject, email, name, role, created_at, last_login_at
		FROM users ORDER BY last_login_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]identity.User, 0)
	for rows.Next() {
		var u identity.User
		if err := rows.Scan(&u.ID, &u.Provider, &u.Subject, &u.Email, &u.Name, &u.Role, &u.CreatedAt, &u.LastLoginAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}
