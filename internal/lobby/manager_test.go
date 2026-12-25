package lobby_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/ruleset/killer3"
	"felix-room-ops-core/internal/ruleset/werewolf"
	"felix-room-ops-core/internal/store"
)

func testOpts() lobby.Options {
	return lobby.Options{CheckpointEvery: 2, PhaseDuration: 0}
}

func killerSettings() map[string]int {
	return map[string]int{
		killer3.SettingKillers: 1,
		killer3.SettingPolices: 0,
		killer3.SettingDoctors: 0,
		killer3.SettingSnipers: 0,
	}
}

func newTestManager(t *testing.T, st lobby.Store, opts lobby.Options) *lobby.Manager {
	t.Helper()
	m, err := lobby.NewManager([]engine.RuleSet{killer3.New(), werewolf.New()}, st, opts)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if err := m.Recover(context.Background()); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	return m
}

func createKillerRoom(t *testing.T, m *lobby.Manager, key string, seed int64) lobby.RoomInfo {
	t.Helper()
	ctx := context.Background()
	info, err := m.CreateRoom(ctx, lobby.CreateRoomRequest{
		CreatorID:      "p0",
		RuleSet:        killer3.Name,
		Players:        []string{"p0", "p1", "p2", "p3"},
		Seed:           &seed,
		Settings:       killerSettings(),
		IdempotencyKey: key,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	return info
}

func rolesFor(t *testing.T, info lobby.RoomInfo, seed int64) *engine.State {
	t.Helper()
	cfg := engine.GameConfig{
		RoomID:   info.RoomID,
		Players:  []string{"p0", "p1", "p2", "p3"},
		Seed:     seed,
		Settings: killerSettings(),
	}
	s, err := killer3.New().NewGame(cfg)
	if err != nil {
		t.Fatalf("reference NewGame: %v", err)
	}
	return s
}

func roleIDs(s *engine.State, want engine.Role) []string {
	var out []string
	for _, p := range s.Players {
		if p.Role == want {
			out = append(out, p.ID)
		}
	}
	return out
}

func TestManager_CreateJoinIdempotencyAndClose(t *testing.T) {
	st := store.NewMemory()
	m := newTestManager(t, st, testOpts())
	ctx := context.Background()

	info := createKillerRoom(t, m, "create-key-1", 2)
	if info.RoomID == "" || info.RuleSet != killer3.Name || info.Phase != killer3.PhaseNight || info.Round != 1 ||
		info.LatestSeq != 1 || len(info.Players) != 4 || info.Finished {
		t.Fatalf("created room info = %+v", info)
	}

	// Same idempotency key + same payload returns the original room.
	again := createKillerRoom(t, m, "create-key-1", 2)
	if again.RoomID != info.RoomID {
		t.Fatalf("idempotent replay created a new room: %q vs %q", again.RoomID, info.RoomID)
	}
	// Same key with a different payload conflicts.
	if _, err := m.CreateRoom(ctx, lobby.CreateRoomRequest{
		CreatorID:      "p0",
		RuleSet:        killer3.Name,
		Players:        []string{"p9", "p1", "p2", "p3"},
		Seed:           int64Ptr(2),
		Settings:       killerSettings(),
		IdempotencyKey: "create-key-1",
	}); !errors.Is(err, lobby.ErrIdempotencyConflict) {
		t.Fatalf("conflicting idempotency key error = %v, want ErrIdempotencyConflict", err)
	}

	if joined, err := m.JoinRoom(ctx, lobby.JoinRequest{RoomID: info.RoomID, PlayerID: "p1"}); err != nil || joined.RoomID != info.RoomID {
		t.Fatalf("JoinRoom member = %+v, err=%v", joined, err)
	}
	if _, err := m.JoinRoom(ctx, lobby.JoinRequest{RoomID: info.RoomID, PlayerID: "stranger"}); !errors.Is(err, lobby.ErrNotMember) {
		t.Fatalf("JoinRoom non-member error = %v, want ErrNotMember", err)
	}
	rooms, err := m.ListRooms(ctx)
	if err != nil || len(rooms) != 1 || rooms[0].RoomID != info.RoomID {
		t.Fatalf("ListRooms = %+v, err=%v", rooms, err)
	}
	if _, ok := m.Lookup(info.RoomID); !ok {
		t.Fatalf("router lookup failed for created room")
	}

	if err := m.CloseRoom(ctx, info.RoomID, "stranger"); !errors.Is(err, lobby.ErrNotMember) {
		t.Fatalf("CloseRoom non-member error = %v, want ErrNotMember", err)
	}
	if err := m.CloseRoom(ctx, info.RoomID, "p0"); err != nil {
		t.Fatalf("CloseRoom member: %v", err)
	}
	if _, ok := m.Lookup(info.RoomID); ok {
		t.Fatalf("closed room still routable")
	}
	if _, err := m.GetRoom(ctx, info.RoomID); !errors.Is(err, lobby.ErrRoomNotFound) {
		t.Fatalf("GetRoom after close error = %v, want ErrRoomNotFound", err)
	}
	if rooms, err := m.ListRooms(ctx); err != nil || len(rooms) != 0 {
		t.Fatalf("ListRooms after close = %+v, err=%v", rooms, err)
	}

	// Invalid config is rejected before any room is stored.
	if _, err := m.CreateRoom(ctx, lobby.CreateRoomRequest{
		CreatorID: "p0",
		RuleSet:   killer3.Name,
		Players:   []string{"p0", "p1", "p2", "p3"},
		Settings:  map[string]int{"bogus": 1},
	}); !errors.Is(err, engine.ErrInvalidConfig) {
		t.Fatalf("invalid config error = %v, want ErrInvalidConfig", err)
	}
	if _, err := m.CreateRoom(ctx, lobby.CreateRoomRequest{
		CreatorID: "p0",
		RuleSet:   "no-such-ruleset",
		Players:   []string{"p0", "p1"},
	}); !errors.Is(err, engine.ErrInvalidConfig) {
		t.Fatalf("unknown ruleset error = %v, want ErrInvalidConfig", err)
	}
	if rooms, err := m.ListRooms(ctx); err != nil || len(rooms) != 0 {
		t.Fatalf("rejected rooms leaked into store: %+v, err=%v", rooms, err)
	}
}

func TestManager_RestartRecoveryContinuesFromEventLog(t *testing.T) {
	st := store.NewMemory()
	opts := testOpts()
	m1 := newTestManager(t, st, opts)
	ctx := context.Background()
	info := createKillerRoom(t, m1, "restart-key", 2)

	state := rolesFor(t, info, 2)
	killer := roleIDs(state, killer3.RoleKiller)[0]
	civs := roleIDs(state, killer3.RoleCivilian)
	handle, ok := m1.Lookup(info.RoomID)
	if !ok {
		t.Fatalf("room not routable before shutdown")
	}
	if _, err := handle.Submit(ctx, engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]}); err != nil {
		t.Fatalf("night action: %v", err)
	}
	if _, err := handle.Advance(ctx); err != nil {
		t.Fatalf("advance to announce: %v", err)
	}
	before, err := handle.Status(ctx)
	if err != nil {
		t.Fatalf("status before shutdown: %v", err)
	}
	if before.Phase != killer3.PhaseAnnounce || before.LatestSeq != 3 {
		t.Fatalf("status before shutdown = %+v", before)
	}

	// Simulated process restart: graceful shutdown, then a new manager over
	// the same durable store.
	if err := m1.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if _, ok := m1.Lookup(info.RoomID); ok {
		t.Fatalf("room still routable after shutdown")
	}

	m2 := newTestManager(t, st, opts)
	handle2, ok := m2.Lookup(info.RoomID)
	if !ok {
		t.Fatalf("room was not recovered on restart")
	}
	after, err := handle2.Status(ctx)
	if err != nil {
		t.Fatalf("status after recovery: %v", err)
	}
	if after.Phase != killer3.PhaseAnnounce || after.LatestSeq != 3 || after.RoomID != info.RoomID {
		t.Fatalf("recovered status = %+v", after)
	}
	view, err := handle2.View(ctx, civs[1])
	if err != nil {
		t.Fatalf("view after recovery: %v", err)
	}
	foundDead := false
	for _, p := range view.Players {
		if p.ID == civs[0] {
			foundDead = !p.Alive
		}
	}
	if !foundDead {
		t.Fatalf("recovered view lost the night victim death")
	}
	events, err := handle2.EventsSince(ctx, 1)
	if err != nil || len(events) != 2 || events[0].Seq != 2 || events[1].Seq != 3 {
		t.Fatalf("recovered EventsSince(1) = %+v, err=%v", events, err)
	}
	// Sequence numbers continue from the recovered log.
	evs, err := handle2.Advance(ctx)
	if err != nil || len(evs) != 1 || evs[0].Seq != 4 || evs[0].Phase != killer3.PhaseLastWords {
		t.Fatalf("advance after recovery = %+v, err=%v", evs, err)
	}
	if err := m2.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown m2: %v", err)
	}
}

func TestManager_RestartRecoveryPreservesTimer(t *testing.T) {
	st := store.NewMemory()
	opts := lobby.Options{CheckpointEvery: 2, PhaseDuration: 180 * time.Millisecond}
	m1 := newTestManager(t, st, opts)
	ctx := context.Background()
	info := createKillerRoom(t, m1, "timer-key", 2)
	if info.Deadline.IsZero() {
		t.Fatalf("room info has no deadline with timer enabled")
	}
	if err := m1.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	m2 := newTestManager(t, st, opts)
	defer m2.Shutdown(context.Background())
	handle, ok := m2.Lookup(info.RoomID)
	if !ok {
		t.Fatalf("room not recovered")
	}
	st0, err := handle.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st0.Deadline.Equal(info.Deadline) {
		t.Fatalf("recovered deadline = %v, want preserved %v", st0.Deadline, info.Deadline)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st, err := handle.Status(ctx)
		if err == nil && st.Round >= 2 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("recovered room timer did not auto-advance after restart")
}

func TestManager_LockedAfterShutdown(t *testing.T) {
	m := newTestManager(t, store.NewMemory(), testOpts())
	ctx := context.Background()
	if err := m.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if err := m.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown should be idempotent: %v", err)
	}
	if _, err := m.CreateRoom(ctx, lobby.CreateRoomRequest{RuleSet: killer3.Name, Players: []string{"p0", "p1"}}); !errors.Is(err, lobby.ErrClosed) {
		t.Fatalf("CreateRoom after shutdown error = %v, want ErrClosed", err)
	}
	if _, err := m.ListRooms(ctx); !errors.Is(err, lobby.ErrClosed) {
		t.Fatalf("ListRooms after shutdown error = %v, want ErrClosed", err)
	}
}

func int64Ptr(v int64) *int64 { return &v }
