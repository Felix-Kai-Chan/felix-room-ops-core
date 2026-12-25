// Package agentstore persists agent runs, audit entries and delegation
// policies in PostgreSQL. It is a separate package so the agent core and its
// tests do not depend on the store implementation (avoiding import cycles).
package agentstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"felix-room-ops-core/internal/agent"
)

type Store struct {
	db *sql.DB
}

var _ agent.RunStore = (*Store)(nil)

func New(db *sql.DB) *Store { return &Store{db: db} }

func (s *Store) CreateRun(ctx context.Context, run agent.Run) error {
	if run.CreatedAt.IsZero() {
		run.CreatedAt = time.Now().UTC()
	}
	if run.UpdatedAt.IsZero() {
		run.UpdatedAt = run.CreatedAt
	}
	payload, err := json.Marshal(run)
	if err != nil {
		return fmt.Errorf("agentstore: encode run: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO agent_runs (run_id, room_id, player_id, viewer_id, scenario, status, payload, created_at, updated_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9, $10)`,
		run.ID, run.RoomID, run.PlayerID, run.ViewerID, run.Scenario, string(run.Status),
		string(payload), run.CreatedAt, run.UpdatedAt, nullableTime(run.ExpiresAt))
	return err
}

func (s *Store) GetRun(ctx context.Context, id string) (agent.Run, error) {
	var payload []byte
	err := s.db.QueryRowContext(ctx, `SELECT payload FROM agent_runs WHERE run_id = $1`, id).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return agent.Run{}, agent.ErrRunNotFound
	}
	if err != nil {
		return agent.Run{}, err
	}
	var run agent.Run
	if err := json.Unmarshal(payload, &run); err != nil {
		return agent.Run{}, fmt.Errorf("agentstore: decode run: %w", err)
	}
	return run, nil
}

func (s *Store) UpdateRun(ctx context.Context, id string, fn func(*agent.Run) error) (agent.Run, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return agent.Run{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var payload []byte
	err = tx.QueryRowContext(ctx, `SELECT payload FROM agent_runs WHERE run_id = $1 FOR UPDATE`, id).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return agent.Run{}, agent.ErrRunNotFound
	}
	if err != nil {
		return agent.Run{}, err
	}
	var run agent.Run
	if err := json.Unmarshal(payload, &run); err != nil {
		return agent.Run{}, fmt.Errorf("agentstore: decode run: %w", err)
	}
	if err := fn(&run); err != nil {
		return agent.Run{}, err
	}
	run.UpdatedAt = time.Now().UTC()
	data, err := json.Marshal(run)
	if err != nil {
		return agent.Run{}, fmt.Errorf("agentstore: encode run: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE agent_runs
		SET status = $1, payload = $2::jsonb, updated_at = $3, expires_at = $4
		WHERE run_id = $5`,
		string(run.Status), string(data), run.UpdatedAt, nullableTime(run.ExpiresAt), id)
	if err != nil {
		return agent.Run{}, err
	}
	if err := tx.Commit(); err != nil {
		return agent.Run{}, err
	}
	return run, nil
}

func (s *Store) ListRuns(ctx context.Context, roomID string, filter agent.ListFilter) ([]agent.Run, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var b strings.Builder
	b.WriteString(`SELECT payload FROM agent_runs WHERE 1=1`)
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if roomID != "" {
		b.WriteString(" AND room_id = " + arg(roomID))
	}
	if filter.Scenario != "" {
		b.WriteString(" AND scenario = " + arg(filter.Scenario))
	}
	if filter.Status != "" {
		b.WriteString(" AND status = " + arg(filter.Status))
	}
	b.WriteString(" ORDER BY created_at DESC LIMIT " + arg(limit))
	rows, err := s.db.QueryContext(ctx, b.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]agent.Run, 0)
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var run agent.Run
		if err := json.Unmarshal(payload, &run); err != nil {
			return nil, fmt.Errorf("agentstore: decode run: %w", err)
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

func (s *Store) AppendAudit(ctx context.Context, entry agent.AuditEntry) error {
	if entry.At.IsZero() {
		entry.At = time.Now().UTC()
	}
	payload, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("agentstore: encode audit: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO agent_audit (audit_id, room_id, run_id, actor_id, viewer_id, scenario, action, payload, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9)`,
		entry.ID, entry.RoomID, entry.RunID, entry.ActorID, entry.ViewerID, entry.Scenario, entry.Action,
		string(payload), entry.At)
	return err
}

func (s *Store) ListAudit(ctx context.Context, roomID string, limit int) ([]agent.AuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT payload FROM agent_audit
		WHERE ($1 = '' OR room_id = $1)
		ORDER BY created_at DESC
		LIMIT $2`, roomID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]agent.AuditEntry, 0)
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var entry agent.AuditEntry
		if err := json.Unmarshal(payload, &entry); err != nil {
			return nil, fmt.Errorf("agentstore: decode audit: %w", err)
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

func (s *Store) UpsertPolicy(ctx context.Context, policy agent.DelegationPolicy) error {
	if policy.UpdatedAt.IsZero() {
		policy.UpdatedAt = time.Now().UTC()
	}
	payload, err := json.Marshal(policy)
	if err != nil {
		return fmt.Errorf("agentstore: encode policy: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO agent_policies (room_id, player_id, payload, updated_at)
		VALUES ($1, $2, $3::jsonb, $4)
		ON CONFLICT (room_id, player_id)
		DO UPDATE SET payload = EXCLUDED.payload, updated_at = EXCLUDED.updated_at`,
		policy.RoomID, policy.PlayerID, string(payload), policy.UpdatedAt)
	return err
}

func (s *Store) GetPolicy(ctx context.Context, roomID, playerID string) (agent.DelegationPolicy, error) {
	var payload []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT payload FROM agent_policies WHERE room_id = $1 AND player_id = $2`,
		roomID, playerID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return agent.DelegationPolicy{}, agent.ErrRunNotFound
	}
	if err != nil {
		return agent.DelegationPolicy{}, err
	}
	var policy agent.DelegationPolicy
	if err := json.Unmarshal(payload, &policy); err != nil {
		return agent.DelegationPolicy{}, fmt.Errorf("agentstore: decode policy: %w", err)
	}
	return policy, nil
}

func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
