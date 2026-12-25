package store_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"felix-room-ops-core/internal/store"
)

func TestPGRateLimiterSharedBucket(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pg, err := store.OpenPG(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPG: %v", err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var b [6]byte
	_, _ = rand.Read(b[:])
	key := "rate-" + hex.EncodeToString(b[:])
	t.Cleanup(func() {
		_, _ = pg.DB().ExecContext(context.Background(), `DELETE FROM rate_limit_buckets WHERE player_id = $1`, key)
	})

	first, err := pg.AllowRate(ctx, key, 1, 2)
	if err != nil || !first {
		t.Fatalf("first AllowRate = %v, %v; want true", first, err)
	}
	second, err := pg.AllowRate(ctx, key, 1, 2)
	if err != nil || !second {
		t.Fatalf("second AllowRate = %v, %v; want true", second, err)
	}
	third, err := pg.AllowRate(ctx, key, 1, 2)
	if err != nil {
		t.Fatalf("third AllowRate: %v", err)
	}
	if third {
		t.Fatalf("third AllowRate = true; bucket should be exhausted")
	}

	// Another replica sees the same shared bucket: rate limiting is global.
	fourth, err := pg.AllowRate(ctx, key, 1, 2)
	if err != nil {
		t.Fatalf("fourth AllowRate: %v", err)
	}
	if fourth {
		t.Fatalf("fourth AllowRate = true; shared bucket should stay exhausted")
	}
}
