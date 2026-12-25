package lobby_test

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
	"felix-room-ops-core/internal/ruleset/killer3"
	"felix-room-ops-core/internal/store"
)

func m3Manager(t *testing.T, st lobby.Store, leases lobby.LeaseStore, instanceID, endpoint string, ttl, renew time.Duration) *lobby.Manager {
	t.Helper()
	m, err := lobby.NewManager([]engine.RuleSet{killer3.New()}, st, lobby.Options{
		CheckpointEvery: 2,
		Leases:          leases,
		InstanceID:      instanceID,
		Endpoint:        endpoint,
		LeaseTTL:        ttl,
		LeaseRenew:      renew,
	})
	if err != nil {
		t.Fatalf("NewManager(%s): %v", instanceID, err)
	}
	if err := m.Recover(context.Background()); err != nil {
		t.Fatalf("Recover(%s): %v", instanceID, err)
	}
	return m
}

func TestM3_LeaseTakeoverFencingAndDurableIdempotency(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pg, err := store.OpenPG(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPG: %v", err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var raw [6]byte
	_, _ = rand.Read(raw[:])
	suffix := hex.EncodeToString(raw[:])

	// A owns the room but deliberately never renews, simulating a paused node.
	a := m3Manager(t, pg, pg, "A-"+suffix, "http://127.0.0.1:18081", 250*time.Millisecond, time.Hour)
	defer a.Shutdown(context.Background())
	info := createKillerRoom(t, a, "m3-create-key-"+suffix, 2)
	t.Cleanup(func() { _ = pg.DeleteRoom(context.Background(), info.RoomID) })

	// B starts while A is alive: it must not steal the room, only route to A.
	b := m3Manager(t, pg, pg, "B-"+suffix, "http://127.0.0.1:18082", 250*time.Millisecond, time.Hour)
	defer b.Shutdown(context.Background())
	if _, err := b.GetRoom(ctx, info.RoomID); err == nil {
		t.Fatalf("B GetRoom unexpectedly served a room owned by A")
	} else {
		var remote *lobby.RemoteRoomError
		if !errors.As(err, &remote) || remote.Owner.InstanceID != "A-"+suffix {
			t.Fatalf("B GetRoom error = %v, want RemoteRoomError owner A", err)
		}
	}

	// Let A's lease expire, then B must take over and bump fencing token.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := b.GetRoom(ctx, info.RoomID); err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if _, err := b.GetRoom(ctx, info.RoomID); err != nil {
		t.Fatalf("B failed to take over expired room: %v", err)
	}
	if lease, err := pg.GetLease(ctx, info.RoomID); err != nil || lease.InstanceID != "B-"+suffix || lease.FencingToken < 2 {
		t.Fatalf("lease after takeover = %+v, err=%v", lease, err)
	}

	// A's stale actor must be fenced out instead of overwriting B's history.
	state := rolesFor(t, info, 2)
	killer := roleIDs(state, killer3.RoleKiller)[0]
	civs := roleIDs(state, killer3.RoleCivilian)
	oldHandle, ok := a.Lookup(info.RoomID)
	if !ok {
		t.Fatalf("A lost its local handle before simulated crash")
	}
	if _, err := oldHandle.Submit(ctx, engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]}); !errors.Is(err, room.ErrLeaseLost) {
		t.Fatalf("stale A submit error = %v, want ErrLeaseLost", err)
	}

	// B applies the action once and replays it for the same client key.
	key := "m3-action-key-" + suffix
	first, deduped, err := b.SubmitAction(ctx, lobby.ActionSubmitRequest{
		RoomID:      info.RoomID,
		PlayerID:    killer,
		ClientMsgID: key,
		Action:      engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]},
	})
	if err != nil || deduped {
		t.Fatalf("B SubmitAction first = %+v deduped=%v err=%v", first, deduped, err)
	}
	replay, deduped, err := b.SubmitAction(ctx, lobby.ActionSubmitRequest{
		RoomID:      info.RoomID,
		PlayerID:    killer,
		ClientMsgID: key,
		Action:      engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]},
	})
	if err != nil || !deduped || replay.Seq != first.Seq {
		t.Fatalf("B duplicate SubmitAction = %+v deduped=%v err=%v, want seq %d", replay, deduped, err, first.Seq)
	}

	// A fresh replica after B shuts down must replay the persisted key too.
	if err := b.Shutdown(ctx); err != nil {
		t.Fatalf("B Shutdown: %v", err)
	}
	c := m3Manager(t, pg, pg, "C-"+suffix, "http://127.0.0.1:18083", 2*time.Second, 20*time.Second)
	defer c.Shutdown(context.Background())
	after, deduped, err := c.SubmitAction(ctx, lobby.ActionSubmitRequest{
		RoomID:      info.RoomID,
		PlayerID:    killer,
		ClientMsgID: key,
		Action:      engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]},
	})
	if err != nil || !deduped || after.Seq != first.Seq {
		t.Fatalf("C durable replay = %+v deduped=%v err=%v, want seq %d", after, deduped, err, first.Seq)
	}
}
