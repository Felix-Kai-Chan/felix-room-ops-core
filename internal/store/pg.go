package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/room"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// PG is the PostgreSQL-backed lobby.Store.
type PG struct {
	db *sql.DB
}

var _ lobby.Store = (*PG)(nil)

// OpenPG opens a database handle and pings it.
func OpenPG(ctx context.Context, dsn string) (*PG, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open postgres: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: ping postgres: %w", err)
	}
	return &PG{db: db}, nil
}

func (p *PG) Close() error { return p.db.Close() }

// DB exposes the handle for tests/admin tooling.
func (p *PG) DB() *sql.DB { return p.db }

// Migrate applies the embedded schema migrations.
func (p *PG) Migrate(ctx context.Context) error { return Migrate(ctx, p.db) }

func Migrate(ctx context.Context, db *sql.DB) error {
	files, err := fs.Glob(migrationsFS, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, name := range files {
		data, err := migrationsFS.ReadFile(name)
		if err != nil {
			return err
		}
		for _, stmt := range splitStatements(string(data)) {
			if _, err := db.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("store: migrate %s: %w", name, err)
			}
		}
	}
	return nil
}

func splitStatements(sqlText string) []string {
	var b strings.Builder
	for _, line := range strings.Split(sqlText, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	var out []string
	for _, stmt := range strings.Split(b.String(), ";") {
		if s := strings.TrimSpace(stmt); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (p *PG) InsertRoom(ctx context.Context, rec lobby.StoredRoom) error {
	cfg, err := json.Marshal(rec.Config)
	if err != nil {
		return fmt.Errorf("store: encode room config: %w", err)
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = rec.CreatedAt
	}
	var createKey any
	if rec.CreateKey != "" {
		createKey = rec.CreateKey
	}
	_, err = p.db.ExecContext(ctx, `
		INSERT INTO rooms (room_id, rule_set, config, create_key, closed, created_at, updated_at)
		VALUES ($1, $2, $3::jsonb, $4, $5, $6, $7)`,
		rec.RoomID, rec.RuleSet, string(cfg), createKey, rec.Closed, rec.CreatedAt, rec.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return fmt.Errorf("%w: %v", lobby.ErrRoomExists, err)
		}
		return err
	}
	return nil
}

func (p *PG) DeleteRoom(ctx context.Context, roomID string) error {
	_, err := p.db.ExecContext(ctx, `DELETE FROM rooms WHERE room_id = $1`, roomID)
	return err
}

func (p *PG) GetRoom(ctx context.Context, roomID string) (lobby.StoredRoom, error) {
	row := p.db.QueryRowContext(ctx, `
		SELECT room_id, rule_set, config::text, COALESCE(create_key, ''), closed, created_at, updated_at
		FROM rooms WHERE room_id = $1`, roomID)
	return scanStoredRoom(row)
}

func (p *PG) GetRoomByCreateKey(ctx context.Context, key string) (lobby.StoredRoom, error) {
	if key == "" {
		return lobby.StoredRoom{}, lobby.ErrRoomNotFound
	}
	row := p.db.QueryRowContext(ctx, `
		SELECT room_id, rule_set, config::text, COALESCE(create_key, ''), closed, created_at, updated_at
		FROM rooms WHERE create_key = $1`, key)
	return scanStoredRoom(row)
}

func (p *PG) ListRooms(ctx context.Context) ([]lobby.StoredRoom, error) {
	rows, err := p.db.QueryContext(ctx, `
		SELECT room_id, rule_set, config::text, COALESCE(create_key, ''), closed, created_at, updated_at
		FROM rooms WHERE closed = false ORDER BY room_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []lobby.StoredRoom
	for rows.Next() {
		rec, err := scanStoredRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (p *PG) CloseRoom(ctx context.Context, roomID string) error {
	res, err := p.db.ExecContext(ctx, `UPDATE rooms SET closed = true, updated_at = now() WHERE room_id = $1`, roomID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return lobby.ErrRoomNotFound
	}
	return nil
}

func (p *PG) Commit(ctx context.Context, roomID string, c room.Commit) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if c.Fence.Token != 0 {
		var token int64
		err := tx.QueryRowContext(ctx, `
			SELECT fencing_token FROM room_owners
			WHERE room_id = $1 AND instance_id = $2 AND fencing_token = $3
			  AND lease_expires_at > now()
			FOR UPDATE`, roomID, c.Fence.InstanceID, c.Fence.Token).Scan(&token)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: room %q fence %d", room.ErrLeaseLost, roomID, c.Fence.Token)
		}
		if err != nil {
			return err
		}
	}

	var prevSeq int64
	if err := tx.QueryRowContext(ctx, `SELECT latest_seq FROM rooms WHERE room_id = $1 FOR UPDATE`, roomID).Scan(&prevSeq); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: commit room %q", lobby.ErrRoomNotFound, roomID)
		}
		return err
	}
	expected := prevSeq + 1
	for _, ev := range c.Events {
		if int64(ev.Seq) != expected {
			return fmt.Errorf("store: non-contiguous event seq %d, want %d", ev.Seq, expected)
		}
		expected++
	}

	if c.ActionKey != "" && len(c.Events) > 0 {
		actor := c.ActionActor
		if actor == "" && c.Events[0].Action != nil {
			actor = c.Events[0].Action.ActorID
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO action_keys (room_id, player_id, client_msg_id, seq)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (room_id, player_id, client_msg_id) DO NOTHING`,
			roomID, actor, c.ActionKey, int64(c.Events[len(c.Events)-1].Seq))
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return fmt.Errorf("%w: room %q key %q", room.ErrDuplicateAction, roomID, c.ActionKey)
		}
	}

	var deadline any
	if !c.Record.Deadline.IsZero() {
		deadline = c.Record.Deadline.UTC()
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE rooms
		SET phase = $2, round = $3, finished = $4, winner = $5, deadline = $6,
		    latest_seq = GREATEST(latest_seq, $7), updated_at = now()
		WHERE room_id = $1`,
		roomID, string(c.Record.Phase), c.Record.Round, c.Record.Finished,
		string(c.Record.Winner), deadline, c.Record.LatestSeq)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return fmt.Errorf("%w: commit room %q", lobby.ErrRoomNotFound, roomID)
	}

	for _, ev := range c.Events {
		payload, err := json.Marshal(ev)
		if err != nil {
			return fmt.Errorf("store: encode event seq %d: %w", ev.Seq, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO room_events (room_id, seq, type, payload)
			VALUES ($1, $2, $3, $4::jsonb)`,
			roomID, int64(ev.Seq), string(ev.Type), string(payload)); err != nil {
			return err
		}
	}
	if c.CheckpointSeq != 0 && len(c.Checkpoint) > 0 {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO room_checkpoints (room_id, seq, snapshot)
			VALUES ($1, $2, $3)
			ON CONFLICT (room_id, seq) DO UPDATE SET snapshot = EXCLUDED.snapshot`,
			roomID, int64(c.CheckpointSeq), c.Checkpoint); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (p *PG) LoadRoom(ctx context.Context, roomID string) (room.History, room.RoomRecord, error) {
	var ruleSet, phase, winner string
	var round int
	var finished bool
	var deadline sql.NullTime
	var latest int64
	err := p.db.QueryRowContext(ctx, `
		SELECT rule_set, phase, round, finished, winner, deadline, latest_seq
		FROM rooms WHERE room_id = $1`, roomID).
		Scan(&ruleSet, &phase, &round, &finished, &winner, &deadline, &latest)
	if errors.Is(err, sql.ErrNoRows) {
		return room.History{}, room.RoomRecord{}, lobby.ErrRoomNotFound
	}
	if err != nil {
		return room.History{}, room.RoomRecord{}, err
	}

	rows, err := p.db.QueryContext(ctx, `
		SELECT payload::text FROM room_events WHERE room_id = $1 ORDER BY seq`, roomID)
	if err != nil {
		return room.History{}, room.RoomRecord{}, err
	}
	defer rows.Close()
	var events []room.Event
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return room.History{}, room.RoomRecord{}, err
		}
		var ev room.Event
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			return room.History{}, room.RoomRecord{}, fmt.Errorf("store: decode event in room %q: %w", roomID, err)
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return room.History{}, room.RoomRecord{}, err
	}

	cpRows, err := p.db.QueryContext(ctx, `
		SELECT seq, snapshot FROM room_checkpoints WHERE room_id = $1 ORDER BY seq`, roomID)
	if err != nil {
		return room.History{}, room.RoomRecord{}, err
	}
	defer cpRows.Close()
	checkpoints := map[uint64][]byte{}
	var latestEventSeq uint64
	for cpRows.Next() {
		var seq int64
		var snapshot []byte
		if err := cpRows.Scan(&seq, &snapshot); err != nil {
			return room.History{}, room.RoomRecord{}, err
		}
		checkpoints[uint64(seq)] = snapshot
	}
	if err := cpRows.Err(); err != nil {
		return room.History{}, room.RoomRecord{}, err
	}
	if len(events) > 0 {
		latestEventSeq = events[len(events)-1].Seq
	}
	var dl time.Time
	if deadline.Valid {
		dl = deadline.Time
	}
	h := room.History{
		RoomID:      roomID,
		RuleSet:     ruleSet,
		LatestSeq:   latestEventSeq,
		Events:      events,
		Checkpoints: checkpoints,
	}
	rec := room.RoomRecord{
		RoomID:    roomID,
		RuleSet:   ruleSet,
		Phase:     engine.Phase(phase),
		Round:     round,
		Finished:  finished,
		Winner:    engine.Faction(winner),
		Deadline:  dl,
		LatestSeq: uint64(latest),
	}
	return h, rec, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanStoredRoom(row rowScanner) (lobby.StoredRoom, error) {
	var rec lobby.StoredRoom
	var cfg string
	err := row.Scan(&rec.RoomID, &rec.RuleSet, &cfg, &rec.CreateKey, &rec.Closed, &rec.CreatedAt, &rec.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return lobby.StoredRoom{}, lobby.ErrRoomNotFound
	}
	if err != nil {
		return lobby.StoredRoom{}, err
	}
	if err := json.Unmarshal([]byte(cfg), &rec.Config); err != nil {
		return lobby.StoredRoom{}, fmt.Errorf("store: decode config for room %q: %w", rec.RoomID, err)
	}
	return rec, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
