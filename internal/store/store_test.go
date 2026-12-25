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
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/room"
	"felix-room-ops-core/internal/store"
)

func sampleStored(roomID, key string) lobby.StoredRoom {
	return lobby.StoredRoom{
		RoomID:    roomID,
		RuleSet:   "killer3",
		Config:    engine.GameConfig{RoomID: roomID, Players: []string{"p0", "p1", "p2", "p3"}, Seed: 7, Settings: map[string]int{"killers": 1}},
		CreateKey: key,
		CreatedAt: time.Now().UTC().Truncate(time.Microsecond),
		UpdatedAt: time.Now().UTC().Truncate(time.Microsecond),
	}
}

func exerciseStore(t *testing.T, st lobby.Store, roomID, key string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := st.InsertRoom(ctx, sampleStored(roomID, key)); err != nil {
		t.Fatalf("InsertRoom: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteRoom(context.Background(), roomID) })

	if _, err := st.GetRoom(ctx, roomID); err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	byKey, err := st.GetRoomByCreateKey(ctx, key)
	if err != nil || byKey.RoomID != roomID {
		t.Fatalf("GetRoomByCreateKey = %+v, %v", byKey, err)
	}
	list, err := st.ListRooms(ctx)
	if err != nil {
		t.Fatalf("ListRooms: %v", err)
	}
	found := false
	for _, rec := range list {
		if rec.RoomID == roomID {
			found = true
		}
	}
	if !found {
		t.Fatalf("ListRooms missing %q", roomID)
	}

	// Commit with events + checkpoint and verify LoadRoom round-trips.
	ev1 := room.Event{Seq: 1, Type: room.EventGameStarted, Round: 1, Phase: "night"}
	ev2 := room.Event{Seq: 2, Type: room.EventActionApplied, Round: 1, Phase: "night", Action: &engine.Action{ActorID: "p0", Type: "night_kill", TargetID: "p1"}}
	deadline := time.Now().UTC().Add(time.Minute).Truncate(time.Microsecond)
	rec := room.RoomRecord{RoomID: roomID, RuleSet: "killer3", Phase: "night", Round: 1, Deadline: deadline, LatestSeq: 2}
	if err := st.Commit(ctx, roomID, room.Commit{
		Events:        []room.Event{ev1, ev2},
		CheckpointSeq: 2,
		Checkpoint:    []byte("snapshot-2"),
		Record:        rec,
	}); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	h, gotRec, err := st.LoadRoom(ctx, roomID)
	if err != nil {
		t.Fatalf("LoadRoom: %v", err)
	}
	if len(h.Events) != 2 || h.LatestSeq != 2 || string(h.Checkpoints[2]) != "snapshot-2" {
		t.Fatalf("loaded history = events=%d latest=%d cps=%v", len(h.Events), h.LatestSeq, h.Checkpoints)
	}
	if h.Events[1].Action == nil || h.Events[1].Action.TargetID != "p1" {
		t.Fatalf("event action not round-tripped: %+v", h.Events[1].Action)
	}
	if gotRec.LatestSeq != 2 || gotRec.Phase != "night" || !gotRec.Deadline.Equal(deadline) {
		t.Fatalf("loaded record = %+v (want deadline %v)", gotRec, deadline)
	}

	// Non-contiguous commits are rejected.
	if err := st.Commit(ctx, roomID, room.Commit{
		Events: []room.Event{{Seq: 4, Type: room.EventPhaseAdvanced}},
		Record: rec,
	}); err == nil {
		t.Fatalf("expected non-contiguous commit to fail")
	}

	if err := st.CloseRoom(ctx, roomID); err != nil {
		t.Fatalf("CloseRoom: %v", err)
	}
	list, err = st.ListRooms(ctx)
	if err != nil {
		t.Fatalf("ListRooms after close: %v", err)
	}
	for _, r := range list {
		if r.RoomID == roomID {
			t.Fatalf("closed room %q should be excluded from ListRooms", roomID)
		}
	}
	closed, err := st.GetRoom(ctx, roomID)
	if err != nil || !closed.Closed {
		t.Fatalf("GetRoom after close = %+v, %v", closed, err)
	}
	if err := st.DeleteRoom(ctx, roomID); err != nil {
		t.Fatalf("DeleteRoom: %v", err)
	}
	if _, err := st.GetRoom(ctx, roomID); !errors.Is(err, lobby.ErrRoomNotFound) {
		t.Fatalf("GetRoom after delete error = %v, want ErrRoomNotFound", err)
	}
}

func TestMemoryStoreContract(t *testing.T) {
	st := store.NewMemory()
	exerciseStore(t, st, "mem-room-1", "mem-key-1")
}

func TestPGStoreContract(t *testing.T) {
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
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("Migrate (idempotent): %v", err)
	}
	var b [6]byte
	_, _ = rand.Read(b[:])
	suffix := hex.EncodeToString(b[:])
	exerciseStore(t, pg, "pg-room-"+suffix, "pg-key-"+suffix)
}
