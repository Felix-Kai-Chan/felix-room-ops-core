package store_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/room"
	"felix-room-ops-core/internal/store"
)

func TestPGFencingRejectsStaleCommit(t *testing.T) {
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
	suffix := hex.EncodeToString(b[:])
	roomID := "fence-" + suffix
	stored := sampleStored(roomID, "fence-key-"+suffix)
	stored.Closed = true // avoid other package tests recovering this fixture
	if err := pg.InsertRoom(ctx, stored); err != nil {
		t.Fatalf("InsertRoom: %v", err)
	}
	t.Cleanup(func() { _ = pg.DeleteRoom(context.Background(), roomID) })

	leaseA, ok, err := pg.TryAcquireLease(ctx, roomID, "A-"+suffix, "http://a", time.Minute)
	if err != nil || !ok {
		t.Fatalf("TryAcquireLease A = %+v ok=%v err=%v", leaseA, ok, err)
	}
	fenceA := room.Fence{InstanceID: "A-" + suffix, Token: leaseA.FencingToken}
	rec1 := room.RoomRecord{RoomID: roomID, RuleSet: "killer3", Phase: "night", Round: 1, LatestSeq: 1}
	if err := pg.Commit(ctx, roomID, room.Commit{
		Events: []room.Event{{Seq: 1, Type: room.EventGameStarted, Round: 1, Phase: "night"}},
		Record: rec1,
		Fence:  fenceA,
	}); err != nil {
		t.Fatalf("A Commit: %v", err)
	}

	if err := pg.ReleaseLease(ctx, roomID, "A-"+suffix, leaseA.FencingToken); err != nil {
		t.Fatalf("ReleaseLease A: %v", err)
	}
	leaseB, ok, err := pg.TryAcquireLease(ctx, roomID, "B-"+suffix, "http://b", time.Minute)
	if err != nil || !ok {
		t.Fatalf("TryAcquireLease B = %+v ok=%v err=%v", leaseB, ok, err)
	}
	if leaseB.FencingToken <= leaseA.FencingToken {
		t.Fatalf("fencing token B=%d A=%d, want B greater", leaseB.FencingToken, leaseA.FencingToken)
	}

	// The old owner must be rejected by the DB layer even if it still has a
	// stale in-memory handle and tries to append the next event/checkpoint.
	stale := room.Commit{
		Events:        []room.Event{{Seq: 2, Type: room.EventActionApplied, Round: 1, Phase: "night", Action: &engine.Action{ActorID: "p0", Type: "night_kill", TargetID: "p1"}}},
		CheckpointSeq: 2,
		Checkpoint:    []byte("stale-checkpoint"),
		Record:        room.RoomRecord{RoomID: roomID, RuleSet: "killer3", Phase: "night", Round: 1, LatestSeq: 2},
		Fence:         fenceA,
	}
	if err := pg.Commit(ctx, roomID, stale); !errors.Is(err, room.ErrLeaseLost) {
		t.Fatalf("stale Commit error = %v, want room.ErrLeaseLost", err)
	}
	hist, rec, err := pg.LoadRoom(ctx, roomID)
	if err != nil {
		t.Fatalf("LoadRoom: %v", err)
	}
	if len(hist.Events) != 1 || rec.LatestSeq != 1 || len(hist.Checkpoints) != 0 {
		t.Fatalf("stale commit mutated history: events=%d latest=%d checkpoints=%v", len(hist.Events), rec.LatestSeq, hist.Checkpoints)
	}
}

func TestPGCleanupActionKeysAndRateBuckets(t *testing.T) {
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
	suffix := hex.EncodeToString(b[:])
	roomID := "cleanup-" + suffix
	rec := sampleStored(roomID, "cleanup-key-"+suffix)
	rec.Closed = true // keep other package tests' Recover from resuming this fixture
	if err := pg.InsertRoom(ctx, rec); err != nil {
		t.Fatalf("InsertRoom: %v", err)
	}
	t.Cleanup(func() { _ = pg.DeleteRoom(context.Background(), roomID) })

	actionKey := "old-action-" + suffix
	playerID := "old-rate-" + suffix
	_, err = pg.DB().ExecContext(ctx, `
		INSERT INTO action_keys (room_id, player_id, client_msg_id, seq, created_at)
		VALUES ($1, 'p0', $2, 1, now() - interval '2 hours')`, roomID, actionKey)
	if err != nil {
		t.Fatalf("insert old action key: %v", err)
	}
	_, err = pg.DB().ExecContext(ctx, `
		INSERT INTO rate_limit_buckets (player_id, tokens, updated_at)
		VALUES ($1, 0, now() - interval '2 hours')`, playerID)
	if err != nil {
		t.Fatalf("insert old rate bucket: %v", err)
	}
	for seq := 1; seq <= 3; seq++ {
		if _, err := pg.DB().ExecContext(ctx, `
			INSERT INTO room_checkpoints (room_id, seq, snapshot)
			VALUES ($1, $2, $3::bytea)`, roomID, seq, []byte("snapshot")); err != nil {
			t.Fatalf("insert checkpoint %d: %v", seq, err)
		}
	}

	res, err := pg.Cleanup(ctx, time.Hour, time.Hour)
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if res.ActionKeys < 1 || res.RateBuckets < 1 || res.Checkpoints < 2 {
		t.Fatalf("cleanup result = %+v, want all counters >= expected", res)
	}
	var actionCount, rateCount, cpCount int
	if err := pg.DB().QueryRowContext(ctx, `SELECT count(*) FROM action_keys WHERE room_id=$1 AND client_msg_id=$2`, roomID, actionKey).Scan(&actionCount); err != nil {
		t.Fatalf("count action_keys: %v", err)
	}
	if err := pg.DB().QueryRowContext(ctx, `SELECT count(*) FROM rate_limit_buckets WHERE player_id=$1`, playerID).Scan(&rateCount); err != nil {
		t.Fatalf("count rate buckets: %v", err)
	}
	if err := pg.DB().QueryRowContext(ctx, `SELECT count(*) FROM room_checkpoints WHERE room_id=$1`, roomID).Scan(&cpCount); err != nil {
		t.Fatalf("count checkpoints: %v", err)
	}
	if actionCount != 0 || rateCount != 0 || cpCount != 1 {
		t.Fatalf("cleanup left rows: actions=%d rates=%d checkpoints=%d", actionCount, rateCount, cpCount)
	}
}
