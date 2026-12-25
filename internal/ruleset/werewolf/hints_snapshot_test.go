package werewolf_test

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/werewolf"
)

func TestNewGame_HintsPityAndPreference(t *testing.T) {
	cfg := engine.GameConfig{
		RoomID:   "room-hints",
		Players:  ids(12),
		Seed:     5,
		Settings: werewolf.Preset12(),
		Hints: map[string]engine.PlayerHint{
			"p0": {PityRole: werewolf.RoleWolf},
			"p1": {Preference: werewolf.FactionGood},
			"p2": {PityRole: werewolf.RoleWolf},
			"p3": {PityRole: werewolf.RoleWolf},
			"p4": {PityRole: werewolf.RoleWolf},
			"p5": {PityRole: werewolf.RoleWolf}, // 5th wolf request, quota 4 -> fallback
			"p6": {PityRole: werewolf.RoleSeer},
		},
	}
	s, err := werewolf.New().NewGame(cfg)
	if err != nil {
		t.Fatalf("NewGame: %v", err)
	}
	roleByID := map[string]engine.Role{}
	for _, p := range s.Players {
		roleByID[p.ID] = p.Role
	}
	for _, id := range []string{"p0", "p2", "p3", "p4"} {
		if roleByID[id] != werewolf.RoleWolf {
			t.Fatalf("%s = %q, want wolf", id, roleByID[id])
		}
	}
	if roleByID["p6"] != werewolf.RoleSeer {
		t.Fatalf("p6 = %q, want seer", roleByID["p6"])
	}
	if roleByID["p5"] == "" || roleByID["p5"] == werewolf.RoleWolf {
		t.Fatalf("p5 fallback must be dealt a non-wolf role, got %q", roleByID["p5"])
	}
	if want := []string{"p0", "p2", "p3", "p4", "p6"}; !reflect.DeepEqual(s.Deal.PityGranted, want) {
		t.Fatalf("PityGranted = %v, want %v", s.Deal.PityGranted, want)
	}
	if want := []string{"p5"}; !reflect.DeepEqual(s.Deal.PityFallback, want) {
		t.Fatalf("PityFallback = %v, want %v", s.Deal.PityFallback, want)
	}
	if got := roleCounts(s); got[werewolf.RoleWolf] != 4 || got[werewolf.RoleSeer] != 1 ||
		got[werewolf.RoleWitch] != 1 || got[werewolf.RoleHunter] != 1 ||
		got[werewolf.RoleIdiot] != 1 || got[werewolf.RoleVillager] != 4 {
		t.Fatalf("role counts = %v", got)
	}
}

func TestNewGame_InvalidHintsRejected(t *testing.T) {
	cases := []map[string]engine.PlayerHint{
		{"ghost": {PityRole: werewolf.RoleWolf}},
		{"p0": {Preference: engine.Faction("martian")}},
		{"p0": {PityRole: engine.Role("wizard")}},
	}
	for i, hints := range cases {
		_, err := werewolf.New().NewGame(engine.GameConfig{
			RoomID: "room-hints", Players: ids(12), Seed: 1, Settings: werewolf.Preset12(), Hints: hints,
		})
		if !errors.Is(err, engine.ErrInvalidConfig) {
			t.Fatalf("case %d: error = %v, want ErrInvalidConfig", i, err)
		}
	}
}

func compareWolfStates(t *testing.T, rs *werewolf.RuleSet, a, b *engine.State, viewers []string) {
	t.Helper()
	if a.RoomID != b.RoomID || a.RuleSet != b.RuleSet || a.Phase != b.Phase ||
		a.Round != b.Round || a.Finished != b.Finished || a.Winner != b.Winner ||
		!reflect.DeepEqual(a.Deal, b.Deal) {
		t.Fatalf("state metadata differs: %+v vs %+v", a, b)
	}
	if len(a.Players) != len(b.Players) {
		t.Fatalf("player count differs")
	}
	for i := range a.Players {
		if *a.Players[i] != *b.Players[i] {
			t.Fatalf("player[%d] differs: %+v vs %+v", i, *a.Players[i], *b.Players[i])
		}
	}
	for _, id := range append(append([]string{}, viewers...), "ghost") {
		va, vb := rs.Project(a, id), rs.Project(b, id)
		if !reflect.DeepEqual(va, vb) {
			t.Fatalf("projection for %q differs:\na=%+v\nb=%+v", id, va, vb)
		}
	}
	wa, da := rs.CheckWinner(a)
	wb, db := rs.CheckWinner(b)
	if wa != wb || da != db {
		t.Fatalf("CheckWinner differs: (%q,%v) vs (%q,%v)", wa, da, wb, db)
	}
}

func TestSnapshot_RoundTripAndContinue(t *testing.T) {
	cfg := engine.GameConfig{RoomID: "room-snap", Players: ids(12), Seed: 9, Settings: werewolf.Preset12()}
	rs := werewolf.New()
	s, err := rs.NewGame(cfg)
	if err != nil {
		t.Fatalf("NewGame: %v", err)
	}

	wolves := byRole(s, werewolf.RoleWolf)
	seer := byRole(s, werewolf.RoleSeer)[0]
	witch := byRole(s, werewolf.RoleWitch)[0]
	villagers := byRole(s, werewolf.RoleVillager)

	for _, w := range wolves {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: villagers[0].ID})
	}
	applyOK(t, rs, s, engine.Action{ActorID: seer.ID, Type: werewolf.ActionSeerCheck, TargetID: wolves[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchSave, TargetID: villagers[0].ID})
	rs.Advance(s) // Night -> Announce (peaceful night: saved)

	data, err := rs.Snapshot(s)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	restored, err := rs.Restore(data)
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	data2, err := rs.Snapshot(restored)
	if err != nil {
		t.Fatalf("Snapshot(restored): %v", err)
	}
	if !bytes.Equal(data, data2) {
		t.Fatalf("snapshot->restore->snapshot is not stable")
	}
	compareWolfStates(t, rs, s, restored, cfg.Players)

	stepAdvance := func(desc string) {
		t.Helper()
		gotA := rs.Advance(s)
		gotB := rs.Advance(restored)
		if gotA != gotB {
			t.Fatalf("%s: Advance diverged: %q vs %q", desc, gotA, gotB)
		}
		compareWolfStates(t, rs, s, restored, cfg.Players)
	}
	stepAdvance("Announce->Speech")
	stepAdvance("Speech->Vote")

	// All good players plus the three other wolves vote out wolves[0].
	for _, p := range s.AlivePlayers() {
		act := engine.Action{ActorID: p.ID, Type: werewolf.ActionVote, TargetID: wolves[0].ID}
		if p.ID == wolves[0].ID {
			act.TargetID = villagers[1].ID
		}
		applyOK(t, rs, s, act)
		applyOK(t, rs, restored, act)
	}
	compareWolfStates(t, rs, s, restored, cfg.Players)
	stepAdvance("Vote->LastWords")
	stepAdvance("LastWords->CheckWinner")
	stepAdvance("CheckWinner->Night")
	if s.Round != 2 || restored.Round != 2 {
		t.Fatalf("round = %d/%d, want 2", s.Round, restored.Round)
	}
}

func TestSnapshot_RejectsCorruptInput(t *testing.T) {
	rs := werewolf.New()
	if _, err := rs.Restore([]byte("not-json")); err == nil {
		t.Fatalf("Restore must reject invalid JSON")
	}
	if _, err := rs.Restore([]byte(`{"rule_set":"killer3"}`)); err == nil {
		t.Fatalf("Restore must reject a foreign ruleset snapshot")
	}
	if _, err := rs.Snapshot(&engine.State{RoomID: "x", RuleSet: werewolf.Name}); err == nil {
		t.Fatalf("Snapshot must reject a state without werewolf data")
	}
}
