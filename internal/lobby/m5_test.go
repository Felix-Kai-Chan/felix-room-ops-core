package lobby_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/store"
)

func TestM5_GracefulShutdownReleasesLeaseForImmediateTakeover(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
	suffix := hex.EncodeToString(b[:])

	// Long TTL proves takeover did not wait for expiry.
	a := m3Manager(t, pg, pg, "A-"+suffix, "http://a", 30*time.Second, time.Hour)
	info := createKillerRoom(t, a, "m5-shutdown-key-"+suffix, 2)
	t.Cleanup(func() { _ = pg.DeleteRoom(context.Background(), info.RoomID) })

	if err := a.Shutdown(ctx); err != nil {
		t.Fatalf("A Shutdown: %v", err)
	}
	bmgr := m3Manager(t, pg, pg, "B-"+suffix, "http://b", 30*time.Second, time.Hour)
	defer bmgr.Shutdown(context.Background())

	start := time.Now()
	if _, err := bmgr.GetRoom(ctx, info.RoomID); err != nil {
		var remote *lobby.RemoteRoomError
		if errors.As(err, &remote) {
			t.Fatalf("B still sees old owner after graceful shutdown: %v", err)
		}
		t.Fatalf("B GetRoom after A shutdown: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("immediate takeover took %v, want < 2s (lease release path)", elapsed)
	}
	lease, err := pg.GetLease(ctx, info.RoomID)
	if err != nil || lease.InstanceID != "B-"+suffix {
		t.Fatalf("lease after graceful takeover = %+v err=%v", lease, err)
	}
}
