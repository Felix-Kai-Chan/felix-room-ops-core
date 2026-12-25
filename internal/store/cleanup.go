package store

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// CleanupResult reports rows removed by one cleanup pass.
type CleanupResult struct {
	ActionKeys  int64
	RateBuckets int64
	Checkpoints int64
}

// Cleanup removes expired action idempotency keys and stale shared rate-limit
// buckets, and compacts older room checkpoints down to the latest snapshot per
// room. The latest checkpoint is sufficient for recovery; older snapshots only
// consume storage.
//
// actionTTL / rateTTL <= 0 disables that table's cleanup.
func (p *PG) Cleanup(ctx context.Context, actionTTL, rateTTL time.Duration) (CleanupResult, error) {
	var out CleanupResult
	if actionTTL > 0 {
		res, err := p.db.ExecContext(ctx, `
			DELETE FROM action_keys
			WHERE created_at < now() - make_interval(secs => $1)`,
			actionTTL.Seconds())
		if err != nil {
			return out, fmt.Errorf("store: cleanup action_keys: %w", err)
		}
		out.ActionKeys, _ = res.RowsAffected()
	}
	if rateTTL > 0 {
		res, err := p.db.ExecContext(ctx, `
			DELETE FROM rate_limit_buckets
			WHERE updated_at < now() - make_interval(secs => $1)`,
			rateTTL.Seconds())
		if err != nil {
			return out, fmt.Errorf("store: cleanup rate_limit_buckets: %w", err)
		}
		out.RateBuckets, _ = res.RowsAffected()
	}
	res, err := p.db.ExecContext(ctx, `
		DELETE FROM room_checkpoints old
		USING room_checkpoints latest
		WHERE old.room_id = latest.room_id
		  AND latest.seq = (
		      SELECT max(seq) FROM room_checkpoints x WHERE x.room_id = old.room_id
		  )
		  AND old.seq < latest.seq`)
	if err != nil {
		return out, fmt.Errorf("store: compact room_checkpoints: %w", err)
	}
	out.Checkpoints, _ = res.RowsAffected()
	return out, nil
}

// CleanupLoop runs Cleanup until ctx is canceled. It is intentionally
// best-effort: a failed pass logs and waits for the next tick.
func (p *PG) CleanupLoop(ctx context.Context, interval, actionTTL, rateTTL time.Duration) {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			res, err := p.Cleanup(runCtx, actionTTL, rateTTL)
			cancel()
			if err != nil {
				slog.Warn("store_cleanup_failed", "error", err.Error())
				continue
			}
			if res.ActionKeys > 0 || res.RateBuckets > 0 || res.Checkpoints > 0 {
				slog.Info("store_cleanup_done", "action_keys", res.ActionKeys, "rate_buckets", res.RateBuckets, "checkpoints", res.Checkpoints)
			}
		}
	}
}
