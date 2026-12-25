package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"felix-room-ops-core/internal/lobby"
)

var (
	_ lobby.LeaseStore     = (*PG)(nil)
	_ lobby.ActionKeyStore = (*PG)(nil)
)

// M0002 tables are applied by pg.go's embedded migration loader; this file only
// holds the lease/action-key/rate-limit data-plane on top of PG.

func (p *PG) TryAcquireLease(ctx context.Context, roomID, instanceID, endpoint string, ttl time.Duration) (lobby.Lease, bool, error) {
	if roomID == "" || instanceID == "" {
		return lobby.Lease{}, false, fmt.Errorf("%w: invalid lease request", lobby.ErrInvalidRequest)
	}
	row := p.db.QueryRowContext(ctx, `
		INSERT INTO room_owners (room_id, instance_id, endpoint, fencing_token, lease_expires_at, updated_at)
		VALUES ($1, $2, $3, 1, now() + make_interval(secs => $4), now())
		ON CONFLICT (room_id) DO UPDATE
		SET instance_id = EXCLUDED.instance_id,
		    endpoint = EXCLUDED.endpoint,
		    fencing_token = room_owners.fencing_token + 1,
		    lease_expires_at = now() + make_interval(secs => $4),
		    updated_at = now()
		WHERE room_owners.lease_expires_at <= now()
		   OR room_owners.instance_id = EXCLUDED.instance_id
		RETURNING fencing_token, lease_expires_at, instance_id, endpoint`,
		roomID, instanceID, endpoint, ttl.Seconds())
	var lease lobby.Lease
	lease.RoomID = roomID
	if err := row.Scan(&lease.FencingToken, &lease.ExpiresAt, &lease.InstanceID, &lease.Endpoint); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return lease, false, nil
		}
		return lease, false, fmt.Errorf("store: acquire lease: %w", err)
	}
	return lease, true, nil
}

func (p *PG) RenewLease(ctx context.Context, roomID, instanceID string, token uint64, ttl time.Duration) (lobby.Lease, bool, error) {
	row := p.db.QueryRowContext(ctx, `
		UPDATE room_owners
		SET lease_expires_at = now() + make_interval(secs => $3),
		    updated_at = now()
		WHERE room_id = $1 AND instance_id = $2 AND fencing_token = $4
		RETURNING fencing_token, lease_expires_at`,
		roomID, instanceID, ttl.Seconds(), token)
	var lease lobby.Lease
	lease.RoomID = roomID
	lease.InstanceID = instanceID
	if err := row.Scan(&lease.FencingToken, &lease.ExpiresAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return lease, false, nil
		}
		return lease, false, fmt.Errorf("store: renew lease: %w", err)
	}
	return lease, true, nil
}

func (p *PG) ReleaseLease(ctx context.Context, roomID, instanceID string, token uint64) error {
	// Keep the row and only expire it. Deleting would reset fencing_token to 1
	// on the next acquisition, letting a stale owner's old token match a new
	// owner's token. Expiring preserves the monotonic fence.
	res, err := p.db.ExecContext(ctx, `
		UPDATE room_owners
		SET lease_expires_at = now() - interval '1 second',
		    updated_at = now()
		WHERE room_id = $1 AND instance_id = $2 AND fencing_token = $3`,
		roomID, instanceID, token)
	if err != nil {
		return fmt.Errorf("store: release lease: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return lobby.ErrNoOwner
	}
	return nil
}

func (p *PG) GetLease(ctx context.Context, roomID string) (lobby.Lease, error) {
	row := p.db.QueryRowContext(ctx, `
		SELECT instance_id, endpoint, fencing_token, lease_expires_at
		FROM room_owners WHERE room_id = $1 AND lease_expires_at > now()`, roomID)
	var lease lobby.Lease
	lease.RoomID = roomID
	if err := row.Scan(&lease.InstanceID, &lease.Endpoint, &lease.FencingToken, &lease.ExpiresAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return lease, lobby.ErrNoOwner
		}
		return lease, fmt.Errorf("store: get lease: %w", err)
	}
	return lease, nil
}

func (p *PG) FindActionKey(ctx context.Context, roomID, playerID, clientMsgID string) (uint64, bool, error) {
	if clientMsgID == "" {
		return 0, false, nil
	}
	var seq int64
	err := p.db.QueryRowContext(ctx, `
		SELECT seq FROM action_keys
		WHERE room_id = $1 AND player_id = $2 AND client_msg_id = $3`,
		roomID, playerID, clientMsgID).Scan(&seq)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("store: find action key: %w", err)
	}
	return uint64(seq), true, nil
}

// AllowRate is a best-effort shared token bucket stored in PG. It is used by
// multi-replica deployments so per-player rate limits hold across instances.
// Returns false only when the bucket is exhausted.
func (p *PG) AllowRate(ctx context.Context, key string, rps float64, burst int) (bool, error) {
	if key == "" || rps <= 0 || burst <= 0 {
		return true, nil
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO rate_limit_buckets (player_id, tokens, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (player_id) DO NOTHING`,
		key, float64(burst)); err != nil {
		return false, err
	}

	var tokens float64
	var elapsed float64
	if err := tx.QueryRowContext(ctx, `
		SELECT tokens, EXTRACT(EPOCH FROM (now() - updated_at))
		FROM rate_limit_buckets WHERE player_id = $1 FOR UPDATE`, key).Scan(&tokens, &elapsed); err != nil {
		return false, err
	}
	tokens += elapsed * rps
	if tokens > float64(burst) {
		tokens = float64(burst)
	}
	if tokens < 1 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE rate_limit_buckets SET tokens = $1, updated_at = now()
			WHERE player_id = $2`, tokens, key); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE rate_limit_buckets SET tokens = $1, updated_at = now()
		WHERE player_id = $2`, tokens-1, key); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
