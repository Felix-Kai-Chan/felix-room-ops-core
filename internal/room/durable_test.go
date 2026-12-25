package room

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/killer3"
)

// memDurability is a tiny room.Durability fake that records commits by seq.
type memDurability struct {
	mu      sync.Mutex
	events  []Event
	cps     map[uint64][]byte
	record  RoomRecord
	commits int
}

func newMemDurability() *memDurability {
	return &memDurability{cps: map[uint64][]byte{}}
}

func (d *memDurability) Commit(_ context.Context, roomID string, c Commit) error {
	if c.Record.RoomID != roomID {
		return errors.New("commit record room id mismatch")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	next := uint64(len(d.events)) + 1
	for _, ev := range c.Events {
		if ev.Seq != next {
			return errors.New("non-contiguous seq")
		}
		d.events = append(d.events, cloneEvent(ev))
		next++
	}
	if c.CheckpointSeq != 0 {
		d.cps[c.CheckpointSeq] = bytes.Clone(c.Checkpoint)
	}
	d.record = c.Record
	d.commits++
	return nil
}

func (d *memDurability) history(roomID, ruleSet string) History {
	d.mu.Lock()
	defer d.mu.Unlock()
	events := make([]Event, len(d.events))
	copy(events, d.events)
	cps := map[uint64][]byte{}
	for seq, data := range d.cps {
		cps[seq] = bytes.Clone(data)
	}
	return History{
		RoomID:      roomID,
		RuleSet:     ruleSet,
		LatestSeq:   uint64(len(events)),
		Events:      events,
		Checkpoints: cps,
	}
}

func (d *memDurability) rec() RoomRecord {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.record
}

func TestRoom_DurableCommitAndResume(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-d1", Players: testIDs(4), Seed: 2, Settings: killerBoard(1, 0)}
	killer := roleIDs(t, cfg, killer3.RoleKiller)[0]
	civs := roleIDs(t, cfg, killer3.RoleCivilian)
	store := newMemDurability()
	opts := Options{Durability: store, CheckpointEvery: 2}
	r, err := New(killer3.New(), cfg, opts)
	if err != nil {
		t.Fatalf("New durable: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if store.commits != 1 || len(store.events) != 1 || store.cps[1] == nil {
		t.Fatalf("initial commit: commits=%d events=%d cps=%v", store.commits, len(store.events), len(store.cps))
	}
	if _, err := r.Submit(ctx, engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]}); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if len(store.events) != 2 || store.cps[2] == nil {
		t.Fatalf("after action: events=%d checkpoint2=%v", len(store.events), store.cps[2] != nil)
	}
	if _, err := r.Advance(ctx); err != nil {
		t.Fatalf("Advance: %v", err)
	}
	if store.rec().Phase != killer3.PhaseAnnounce || store.rec().LatestSeq != 3 {
		t.Fatalf("record after advance = %+v", store.rec())
	}
	beforeView, err := r.View(ctx, civs[1])
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	r.Close()

	h := store.history(cfg.RoomID, killer3.Name)
	rr := store.rec()
	resumed, err := Resume(killer3.New(), h, rr, opts)
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	defer resumed.Close()
	st, err := resumed.Status(ctx)
	if err != nil {
		t.Fatalf("resumed Status: %v", err)
	}
	if st.Phase != killer3.PhaseAnnounce || st.LatestSeq != 3 || st.Round != 1 || st.Finished {
		t.Fatalf("resumed status = %+v", st)
	}
	afterView, err := resumed.View(ctx, civs[1])
	if err != nil {
		t.Fatalf("resumed View: %v", err)
	}
	if got := viewByID(afterView, civs[0]).Alive; got {
		t.Fatalf("resumed view lost the night victim death")
	}
	if !reflect.DeepEqual(beforeView, afterView) {
		t.Fatalf("resumed view diverged from original:\nbefore=%+v\nafter=%+v", beforeView, afterView)
	}
	// Continue from the resumed actor: seq continues at 4 and commits durably.
	if _, err := resumed.Advance(ctx); err != nil {
		t.Fatalf("resumed Advance: %v", err)
	}
	if len(store.events) != 4 || store.events[3].Seq != 4 || store.rec().Phase != killer3.PhaseLastWords {
		t.Fatalf("continued durable state: events=%d rec=%+v", len(store.events), store.rec())
	}
}

type failingDurability struct {
	*memDurability
	mu       sync.Mutex
	failNext bool
}

func (f *failingDurability) Commit(ctx context.Context, roomID string, c Commit) error {
	f.mu.Lock()
	fail := f.failNext
	if fail {
		f.failNext = false
	}
	f.mu.Unlock()
	if fail {
		return errors.New("simulated db outage")
	}
	return f.memDurability.Commit(ctx, roomID, c)
}

func (f *failingDurability) setFailNext(v bool) {
	f.mu.Lock()
	f.failNext = v
	f.mu.Unlock()
}

func TestRoom_DurableFailureRollsBackActorState(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-d2", Players: testIDs(4), Seed: 2, Settings: killerBoard(1, 0)}
	killer := roleIDs(t, cfg, killer3.RoleKiller)[0]
	civs := roleIDs(t, cfg, killer3.RoleCivilian)
	store := &failingDurability{memDurability: newMemDurability()}
	r, err := New(killer3.New(), cfg, Options{Durability: store, CheckpointEvery: 4})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	store.setFailNext(true)
	if _, err := r.Submit(ctx, engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]}); !errors.Is(err, ErrPersistence) {
		t.Fatalf("Submit with DB failure error = %v, want ErrPersistence", err)
	}
	st, _ := r.Status(ctx)
	if st.LatestSeq != 1 || len(store.events) != 1 {
		t.Fatalf("failed commit must not advance seq: status=%+v stored=%d", st, len(store.events))
	}
	v, _ := r.View(ctx, civs[1])
	if !viewByID(v, civs[0]).Alive {
		t.Fatalf("failed commit must roll back the in-memory state")
	}

	// Retrying after the DB recovers succeeds with the same next seq.
	ev, err := r.Submit(ctx, engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]})
	if err != nil || ev.Seq != 2 {
		t.Fatalf("retry Submit event=%+v err=%v", ev, err)
	}

	store.setFailNext(true)
	if _, err := r.Advance(ctx); !errors.Is(err, ErrPersistence) {
		t.Fatalf("Advance with DB failure error = %v, want ErrPersistence", err)
	}
	st, _ = r.Status(ctx)
	if st.Phase != killer3.PhaseNight || st.LatestSeq != 2 {
		t.Fatalf("failed advance mutated state: %+v", st)
	}
	evs, err := r.Advance(ctx)
	if err != nil || len(evs) != 1 || evs[0].Phase != killer3.PhaseAnnounce || evs[0].Seq != 3 {
		t.Fatalf("retry Advance events=%v err=%v", evs, err)
	}
}

func TestRoom_ResumePreservesPersistedDeadline(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-d3", Players: testIDs(4), Seed: 2, Settings: killerBoard(1, 0)}
	store := newMemDurability()
	opts := Options{Durability: store, PhaseDuration: 150 * time.Millisecond, CheckpointEvery: -1}
	r, err := New(killer3.New(), cfg, opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	rec := store.rec()
	if rec.Deadline.IsZero() {
		t.Fatalf("initial record has no deadline")
	}
	r.Close()

	// A fresh room would extend the deadline; Resume must keep the absolute one.
	time.Sleep(30 * time.Millisecond)
	resumed, err := Resume(killer3.New(), store.history(cfg.RoomID, killer3.Name), rec, opts)
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	defer resumed.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := resumed.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Deadline.Equal(rec.Deadline) {
		t.Fatalf("resumed deadline = %v, want preserved %v", st.Deadline, rec.Deadline)
	}
	waitFor(t, func() bool {
		got, err := resumed.Status(ctx)
		return err == nil && got.Round >= 2
	})
}

func TestRoom_ResumePastDeadlineFiresImmediately(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-d4", Players: testIDs(4), Seed: 2, Settings: killerBoard(1, 0)}
	store := newMemDurability()
	r, err := New(killer3.New(), cfg, Options{Durability: store, PhaseDuration: 150 * time.Millisecond, CheckpointEvery: -1})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	rec := store.rec()
	rec.Deadline = time.Now().Add(-10 * time.Millisecond)
	h := store.history(cfg.RoomID, killer3.Name)
	r.Close()

	pastRoom, err := Resume(killer3.New(), h, rec, Options{
		Durability:      store,
		PhaseDuration:   time.Hour,
		CheckpointEvery: -1,
	})
	if err != nil {
		t.Fatalf("Resume past deadline: %v", err)
	}
	defer pastRoom.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	waitFor(t, func() bool {
		got, err := pastRoom.Status(ctx)
		return err == nil && got.Phase != killer3.PhaseNight
	})
}
