package room

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strconv"
	"testing"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/killer3"
)

func testIDs(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "p" + strconv.Itoa(i)
	}
	return out
}

func killerBoard(killers, polices int) map[string]int {
	return map[string]int{
		killer3.SettingKillers: killers,
		killer3.SettingPolices: polices,
		killer3.SettingDoctors: 0,
		killer3.SettingSnipers: 0,
	}
}

// roleIDs deals the same deterministic game directly to discover which ids
// received a role (the room hides roles just like production).
func roleIDs(t *testing.T, cfg engine.GameConfig, want engine.Role) []string {
	t.Helper()
	s, err := killer3.New().NewGame(cfg)
	if err != nil {
		t.Fatalf("reference NewGame: %v", err)
	}
	var out []string
	for _, p := range s.Players {
		if p.Role == want {
			out = append(out, p.ID)
		}
	}
	return out
}

func viewByID(v engine.View, id string) engine.PlayerView {
	for _, p := range v.Players {
		if p.ID == id {
			return p
		}
	}
	return engine.PlayerView{}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("condition not met before deadline")
}

func TestRoom_FullGameFlowThroughActor(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-1", Players: testIDs(4), Seed: 2, Settings: killerBoard(1, 0)}
	killer := roleIDs(t, cfg, killer3.RoleKiller)[0]
	civs := roleIDs(t, cfg, killer3.RoleCivilian)

	r, err := New(killer3.New(), cfg, Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	st, err := r.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.RoomID != "room-1" || st.RuleSet != killer3.Name || st.Phase != killer3.PhaseNight ||
		st.Round != 1 || st.Finished || st.Winner != "" || st.LatestSeq != 1 {
		t.Fatalf("initial status = %+v", st)
	}

	kill := engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]}
	ev, err := r.Submit(ctx, kill)
	if err != nil {
		t.Fatalf("Submit kill: %v", err)
	}
	if ev.Seq != 2 || ev.Type != EventActionApplied || !reflect.DeepEqual(ev.Action, &kill) {
		t.Fatalf("action event = %+v", ev)
	}

	if _, err := r.Submit(ctx, engine.Action{ActorID: civs[1], Type: killer3.ActionNightKill, TargetID: killer}); !errors.Is(err, engine.ErrForbidden) {
		t.Fatalf("forbidden action error = %v", err)
	}
	if _, err := r.Submit(ctx, engine.Action{ActorID: killer, Type: killer3.ActionVote, TargetID: civs[1]}); !errors.Is(err, engine.ErrWrongPhase) {
		t.Fatalf("wrong-phase action error = %v", err)
	}

	prev := killer3.PhaseNight
	for _, want := range []engine.Phase{killer3.PhaseAnnounce, killer3.PhaseLastWords, killer3.PhaseSpeech, killer3.PhaseVote} {
		evs, err := r.Advance(ctx)
		if err != nil || len(evs) != 1 {
			t.Fatalf("Advance -> %q: events=%v err=%v", want, evs, err)
		}
		got := evs[0]
		if got.Type != EventPhaseAdvanced || got.Phase != want || got.From != prev || got.Finished {
			t.Fatalf("phase event = %+v, want %q -> %q", got, prev, want)
		}
		prev = want
	}

	if _, err := r.Submit(ctx, engine.Action{ActorID: civs[1], Type: killer3.ActionVote, TargetID: civs[1]}); !errors.Is(err, engine.ErrInvalidTarget) {
		t.Fatalf("self-vote error = %v", err)
	}
	votes := []engine.Action{
		{ActorID: civs[1], Type: killer3.ActionVote, TargetID: killer},
		{ActorID: civs[2], Type: killer3.ActionVote, TargetID: killer},
		{ActorID: killer, Type: killer3.ActionVote, TargetID: civs[1]},
	}
	for i, act := range votes {
		ev, err := r.Submit(ctx, act)
		if err != nil {
			t.Fatalf("vote %d: %v", i, err)
		}
		if ev.Seq != uint64(7+i) || ev.Type != EventActionApplied {
			t.Fatalf("vote %d event = %+v", i, ev)
		}
	}

	evs, err := r.Advance(ctx) // Vote -> LastWords (voted-out killer)
	if err != nil || len(evs) != 1 || evs[0].Phase != killer3.PhaseLastWords || evs[0].From != killer3.PhaseVote {
		t.Fatalf("vote resolution event = %v, err = %v", evs, err)
	}
	v, err := r.View(ctx, civs[1])
	if err != nil {
		t.Fatalf("View: %v", err)
	}
	if pv := viewByID(v, killer); pv.Alive || pv.Role != "" {
		t.Fatalf("voted-out killer should be dead and still hidden before finish: %+v", pv)
	}

	evs, err = r.Advance(ctx) // -> CheckWinner
	if err != nil || len(evs) != 1 || evs[0].Phase != killer3.PhaseCheckWinner {
		t.Fatalf("CheckWinner event = %v, err = %v", evs, err)
	}
	evs, err = r.Advance(ctx) // -> Finished
	if err != nil || len(evs) != 1 {
		t.Fatalf("finish event = %v, err = %v", evs, err)
	}
	if e := evs[0]; e.Phase != killer3.PhaseFinished || !e.Finished || e.Winner != killer3.FactionVillage {
		t.Fatalf("finish event = %+v", e)
	}

	st, err = r.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Finished || st.Winner != killer3.FactionVillage || st.Phase != killer3.PhaseFinished || st.Round != 1 || st.LatestSeq != 12 {
		t.Fatalf("final status = %+v", st)
	}

	// Terminal Advance is a no-op and logs nothing.
	evs, err = r.Advance(ctx)
	if err != nil || len(evs) != 0 {
		t.Fatalf("terminal Advance = %v, err = %v", evs, err)
	}
	if st2, _ := r.Status(ctx); st2.LatestSeq != 12 {
		t.Fatalf("terminal Advance logged events: seq=%d", st2.LatestSeq)
	}
	if _, err := r.Submit(ctx, engine.Action{ActorID: civs[1], Type: killer3.ActionVote, TargetID: killer}); !errors.Is(err, engine.ErrGameFinished) {
		t.Fatalf("post-finish Submit error = %v", err)
	}

	h, err := r.History(ctx)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if h.RoomID != "room-1" || h.RuleSet != killer3.Name || h.LatestSeq != 12 || len(h.Events) != 12 {
		t.Fatalf("history header = %+v", h)
	}
	for i, ev := range h.Events {
		if ev.Seq != uint64(i+1) {
			t.Fatalf("event[%d].Seq = %d, want %d", i, ev.Seq, i+1)
		}
	}
	if h.Events[0].Type != EventGameStarted || h.Events[0].Phase != killer3.PhaseNight {
		t.Fatalf("first event = %+v", h.Events[0])
	}
	if last := h.Events[len(h.Events)-1]; last.Type != EventPhaseAdvanced || last.Phase != killer3.PhaseFinished || !last.Finished || last.Winner != killer3.FactionVillage {
		t.Fatalf("last event = %+v", last)
	}
}

func TestRoom_BackfillCheckpointsAndRestore(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-2", Players: testIDs(6), Seed: 5, Settings: killerBoard(1, 1)}
	killer := roleIDs(t, cfg, killer3.RoleKiller)[0]
	police := roleIDs(t, cfg, killer3.RolePolice)[0]
	civs := roleIDs(t, cfg, killer3.RoleCivilian)

	r, err := New(killer3.New(), cfg, Options{CheckpointEvery: 3})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mustSubmit := func(act engine.Action) {
		t.Helper()
		if _, err := r.Submit(ctx, act); err != nil {
			t.Fatalf("Submit(%+v): %v", act, err)
		}
	}
	mustAdvance := func(want engine.Phase) {
		t.Helper()
		evs, err := r.Advance(ctx)
		if err != nil || len(evs) != 1 || evs[0].Phase != want {
			t.Fatalf("Advance = %v, err = %v, want phase %q", evs, err, want)
		}
	}

	mustSubmit(engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]})  // seq 2
	mustSubmit(engine.Action{ActorID: police, Type: killer3.ActionPoliceCheck, TargetID: killer}) // seq 3 (checkpoint)
	mustAdvance(killer3.PhaseAnnounce)                                                            // seq 4
	mustAdvance(killer3.PhaseLastWords)                                                           // seq 5
	mustAdvance(killer3.PhaseSpeech)                                                              // seq 6 (checkpoint)
	mustAdvance(killer3.PhaseVote)                                                                // seq 7

	h, err := r.History(ctx)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if h.LatestSeq != 7 || len(h.Events) != 7 {
		t.Fatalf("history seq=%d events=%d, want 7/7", h.LatestSeq, len(h.Events))
	}
	for _, seq := range []uint64{1, 3, 6} {
		if _, ok := h.Checkpoints[seq]; !ok {
			t.Fatalf("missing checkpoint at seq %d (have %v)", seq, checkpointSeqs(h))
		}
	}
	if _, ok := h.Checkpoints[7]; ok {
		t.Fatalf("unexpected checkpoint at seq 7")
	}

	// Private views are computed by the actor.
	pv, err := r.View(ctx, police)
	if err != nil {
		t.Fatalf("police View: %v", err)
	}
	if checks, _ := pv.Private["checks"].(map[string]bool); !checks[killer] {
		t.Fatalf("police checks = %v, want killer %q flagged", pv.Private["checks"], killer)
	}
	cv, err := r.View(ctx, civs[1])
	if err != nil {
		t.Fatalf("civilian View: %v", err)
	}
	if _, leaked := cv.Private["checks"]; leaked {
		t.Fatalf("civilian view leaked police checks")
	}
	for _, p := range cv.Players {
		if p.ID != civs[1] && p.Role != "" {
			t.Fatalf("civilian view leaked role of %q: %q", p.ID, p.Role)
		}
	}

	// Three votes -> seq 8, 9 (checkpoint), 10; resolution -> seq 11 suffix.
	mustSubmit(engine.Action{ActorID: civs[1], Type: killer3.ActionVote, TargetID: killer})
	mustSubmit(engine.Action{ActorID: civs[2], Type: killer3.ActionVote, TargetID: killer})
	mustSubmit(engine.Action{ActorID: civs[3], Type: killer3.ActionVote, TargetID: killer})
	mustAdvance(killer3.PhaseLastWords) // seq 11, after latest checkpoint 9

	h, err = r.History(ctx)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if h.LatestSeq != 11 {
		t.Fatalf("LatestSeq = %d, want 11", h.LatestSeq)
	}
	if _, ok := h.Checkpoints[9]; !ok {
		t.Fatalf("missing checkpoint at seq 9 (have %v)", checkpointSeqs(h))
	}
	if _, ok := h.Checkpoints[11]; ok {
		t.Fatalf("seq 11 should be covered by replay, not a checkpoint")
	}

	// Incremental backfill returns only newer events.
	got, err := r.EventsSince(ctx, 6)
	if err != nil {
		t.Fatalf("EventsSince: %v", err)
	}
	if len(got) != 5 || got[0].Seq != 7 || got[len(got)-1].Seq != 11 {
		t.Fatalf("EventsSince(6) = %v", seqs(got))
	}
	for _, after := range []uint64{11, 99} {
		if older, err := r.EventsSince(ctx, after); err != nil || len(older) != 0 {
			t.Fatalf("EventsSince(%d) = %v, err = %v", after, seqs(older), err)
		}
	}
	all, err := r.EventsSince(ctx, 0)
	if err != nil || !reflect.DeepEqual(all, h.Events) {
		t.Fatalf("EventsSince(0) mismatch: err=%v", err)
	}

	// Restore from newest checkpoint (9) + suffix events (10, 11).
	rs := killer3.New()
	restored, err := RestoreFromHistory(rs, h)
	if err != nil {
		t.Fatalf("RestoreFromHistory: %v", err)
	}
	if restored.Phase != killer3.PhaseLastWords || restored.Round != 1 || restored.Finished || restored.Winner != "" {
		t.Fatalf("restored state = phase %q round %d finished %v winner %q", restored.Phase, restored.Round, restored.Finished, restored.Winner)
	}
	viewers := append(testIDs(6), "ghost")
	for _, id := range viewers {
		live, err := r.View(ctx, id)
		if err != nil {
			t.Fatalf("View(%q): %v", id, err)
		}
		if got := rs.Project(restored, id); !reflect.DeepEqual(live, got) {
			t.Fatalf("restored projection for %q differs", id)
		}
	}

	// Restore from the initial checkpoint only (full replay from seq 1).
	initialOnly := h
	initialOnly.Checkpoints = map[uint64][]byte{1: h.Checkpoints[1]}
	replayed, err := RestoreFromHistory(rs, initialOnly)
	if err != nil {
		t.Fatalf("RestoreFromHistory(initial): %v", err)
	}
	for _, id := range viewers {
		live, err := r.View(ctx, id)
		if err != nil {
			t.Fatalf("View(%q): %v", id, err)
		}
		if got := rs.Project(replayed, id); !reflect.DeepEqual(live, got) {
			t.Fatalf("full replay projection for %q differs", id)
		}
	}

	// History and backfill results are defensive copies.
	origPhase := h.Events[0].Phase
	origByte := h.Checkpoints[1][0]
	h.Events[0].Phase = "hacked"
	h.Checkpoints[1][0] ^= 0xff
	all[0].Phase = "hacked"
	h2, err := r.History(ctx)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if h2.Events[0].Phase != origPhase || h2.Checkpoints[1][0] != origByte {
		t.Fatalf("mutating returned history leaked into the room")
	}
}

func checkpointSeqs(h History) []uint64 {
	out := make([]uint64, 0, len(h.Checkpoints))
	for seq := range h.Checkpoints {
		out = append(out, seq)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func seqs(events []Event) []uint64 {
	out := make([]uint64, len(events))
	for i, ev := range events {
		out[i] = ev.Seq
	}
	return out
}

type blockingRS struct {
	engine.RuleSet
	entered chan struct{}
	release chan struct{}
}

func (b *blockingRS) Apply(s *engine.State, act engine.Action) error {
	b.entered <- struct{}{}
	<-b.release
	return b.RuleSet.Apply(s, act)
}

func TestRoom_DataInboxIsBoundedAndFailsFast(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-3", Players: testIDs(4), Seed: 2, Settings: killerBoard(1, 0)}
	killer := roleIDs(t, cfg, killer3.RoleKiller)[0]
	civs := roleIDs(t, cfg, killer3.RoleCivilian)

	block := &blockingRS{RuleSet: killer3.New(), entered: make(chan struct{}, 8), release: make(chan struct{})}
	r, err := New(block, cfg, Options{InboxSize: 2})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	act := func(target string) engine.Action {
		return engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: target}
	}
	errCh := make(chan error, 3)
	go func() { _, err := r.Submit(ctx, act(civs[0])); errCh <- err }()
	<-block.entered // the actor is now blocked inside the first Apply

	go func() { _, err := r.Submit(ctx, act(civs[1])); errCh <- err }()
	waitFor(t, func() bool { return len(r.dataCh) == 1 })
	go func() { _, err := r.Submit(ctx, act(civs[2])); errCh <- err }()
	waitFor(t, func() bool { return len(r.dataCh) == 2 })

	if _, err := r.Submit(ctx, act(civs[0])); !errors.Is(err, ErrInboxFull) {
		t.Fatalf("Submit on full inbox error = %v, want ErrInboxFull", err)
	}

	close(block.release)
	for i := 0; i < 3; i++ {
		if err := <-errCh; err != nil {
			t.Fatalf("blocked Submit %d: %v", i, err)
		}
	}
}

type panicRS struct {
	engine.RuleSet
	panicOn engine.ActionType
}

func (p *panicRS) Apply(s *engine.State, act engine.Action) error {
	if act.Type == p.panicOn {
		panic("boom")
	}
	return p.RuleSet.Apply(s, act)
}

func TestRoom_PanicIsolatedPerCommand(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-4", Players: testIDs(4), Seed: 2, Settings: killerBoard(1, 0)}
	killer := roleIDs(t, cfg, killer3.RoleKiller)[0]
	civs := roleIDs(t, cfg, killer3.RoleCivilian)

	r, err := New(&panicRS{RuleSet: killer3.New(), panicOn: killer3.ActionVote}, cfg, Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := r.Submit(ctx, engine.Action{ActorID: killer, Type: killer3.ActionVote, TargetID: civs[0]}); !errors.Is(err, ErrPanic) {
		t.Fatalf("panicking Submit error = %v, want ErrPanic", err)
	}
	st, err := r.Status(ctx)
	if err != nil {
		t.Fatalf("Status after panic: %v", err)
	}
	if st.Phase != killer3.PhaseNight || st.LatestSeq != 1 {
		t.Fatalf("panicking command must not mutate/log: %+v", st)
	}

	// The room goroutine survived and keeps serving.
	if _, err := r.Submit(ctx, engine.Action{ActorID: killer, Type: killer3.ActionNightKill, TargetID: civs[0]}); err != nil {
		t.Fatalf("Submit after panic: %v", err)
	}
	evs, err := r.Advance(ctx)
	if err != nil || len(evs) != 1 || evs[0].Phase != killer3.PhaseAnnounce {
		t.Fatalf("Advance after panic = %v, err = %v", evs, err)
	}
	v, err := r.View(ctx, civs[1])
	if err != nil {
		t.Fatalf("View after panic: %v", err)
	}
	if viewByID(v, civs[0]).Alive {
		t.Fatalf("night victim should be dead after the recovered command")
	}
}

func TestRoom_AutoAdvanceTimerAndClose(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-5", Players: testIDs(6), Seed: 5, Settings: killerBoard(1, 1)}
	r, err := New(killer3.New(), cfg, Options{PhaseDuration: 2 * time.Millisecond, CheckpointEvery: -1})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer r.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	waitFor(t, func() bool {
		st, err := r.Status(ctx)
		return err == nil && st.Round >= 2
	})
	h, err := r.History(ctx)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if h.LatestSeq <= 1 {
		t.Fatalf("timer did not log phase events")
	}
	if len(h.Checkpoints) != 1 {
		t.Fatalf("CheckpointEvery=-1 should keep only the initial checkpoint, got %v", checkpointSeqs(h))
	}
	sawFrom := false
	for _, ev := range h.Events {
		if ev.Type == EventPhaseAdvanced && ev.From != "" {
			sawFrom = true
			break
		}
	}
	if !sawFrom {
		t.Fatalf("expected timer-driven phase_advanced events")
	}

	r.Close()
	if _, err := r.View(ctx, testIDs(6)[0]); !errors.Is(err, ErrClosed) {
		t.Fatalf("View after Close error = %v, want ErrClosed", err)
	}
	if _, err := r.Submit(ctx, engine.Action{ActorID: testIDs(6)[0], Type: killer3.ActionVote, TargetID: testIDs(6)[1]}); !errors.Is(err, ErrClosed) {
		t.Fatalf("Submit after Close error = %v, want ErrClosed", err)
	}
	if _, err := r.Advance(ctx); !errors.Is(err, ErrClosed) {
		t.Fatalf("Advance after Close error = %v, want ErrClosed", err)
	}
	r.Close() // idempotent
}

// plainRS hides the Snapshotter methods of the wrapped ruleset.
type plainRS struct{ engine.RuleSet }

func TestRoom_WithoutSnapshotterHasNoCheckpoints(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-6", Players: testIDs(4), Seed: 2, Settings: killerBoard(1, 0)}
	r, err := New(plainRS{killer3.New()}, cfg, Options{CheckpointEvery: 1})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	h, err := r.History(ctx)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(h.Checkpoints) != 0 {
		t.Fatalf("expected no checkpoints without a Snapshotter, got %v", checkpointSeqs(h))
	}
	if _, err := RestoreFromHistory(plainRS{killer3.New()}, h); err == nil {
		t.Fatalf("RestoreFromHistory must fail without snapshot support")
	}
}
