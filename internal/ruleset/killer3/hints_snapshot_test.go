package killer3_test

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/killer3"
)

func TestNewGame_HintsPityAndPreference(t *testing.T) {
	cfg := engine.GameConfig{
		RoomID:   "room-hints",
		Players:  ids(12),
		Seed:     5,
		Settings: killer3.Preset12(),
		Hints: map[string]engine.PlayerHint{
			"p0": {PityRole: killer3.RoleKiller},
			"p1": {Preference: killer3.FactionVillage},
			"p2": {PityRole: killer3.RoleCivilian},
			"p3": {PityRole: killer3.RoleKiller},
			"p4": {PityRole: killer3.RoleKiller},
			"p5": {PityRole: killer3.RoleKiller}, // 4th killer request, quota 3 -> fallback
		},
	}
	s, err := killer3.New().NewGame(cfg)
	if err != nil {
		t.Fatalf("NewGame: %v", err)
	}
	roleByID := map[string]engine.Role{}
	for _, p := range s.Players {
		roleByID[p.ID] = p.Role
	}
	if roleByID["p0"] != killer3.RoleKiller || roleByID["p3"] != killer3.RoleKiller || roleByID["p4"] != killer3.RoleKiller {
		t.Fatalf("pity killers not granted: p0=%q p3=%q p4=%q", roleByID["p0"], roleByID["p3"], roleByID["p4"])
	}
	if roleByID["p2"] != killer3.RoleCivilian {
		t.Fatalf("pity civilian not granted: p2=%q", roleByID["p2"])
	}
	if roleByID["p5"] == "" || roleByID["p5"] == killer3.RoleKiller {
		t.Fatalf("p5 fallback must still be dealt a non-killer role, got %q", roleByID["p5"])
	}
	if want := []string{"p0", "p2", "p3", "p4"}; !reflect.DeepEqual(s.Deal.PityGranted, want) {
		t.Fatalf("PityGranted = %v, want %v", s.Deal.PityGranted, want)
	}
	if want := []string{"p5"}; !reflect.DeepEqual(s.Deal.PityFallback, want) {
		t.Fatalf("PityFallback = %v, want %v", s.Deal.PityFallback, want)
	}
	if got := roleCounts(s); got[killer3.RoleKiller] != 3 || got[killer3.RolePolice] != 3 ||
		got[killer3.RoleDoctor] != 1 || got[killer3.RoleSniper] != 1 || got[killer3.RoleCivilian] != 4 {
		t.Fatalf("role counts = %v", got)
	}
}

func TestNewGame_InvalidHintsRejected(t *testing.T) {
	cases := []map[string]engine.PlayerHint{
		{"ghost": {PityRole: killer3.RoleKiller}},
		{"p0": {Preference: engine.Faction("martian")}},
		{"p0": {PityRole: engine.Role("wizard")}},
	}
	for i, hints := range cases {
		_, err := killer3.New().NewGame(engine.GameConfig{
			RoomID: "room-hints", Players: ids(12), Seed: 1, Settings: killer3.Preset12(), Hints: hints,
		})
		if !errors.Is(err, engine.ErrInvalidConfig) {
			t.Fatalf("case %d: error = %v, want ErrInvalidConfig", i, err)
		}
	}
}

func compareKillerStates(t *testing.T, rs *killer3.RuleSet, a, b *engine.State, viewers []string) {
	t.Helper()
	if a.RoomID != b.RoomID || a.RuleSet != b.RuleSet || a.Phase != b.Phase ||
		a.Round != b.Round || a.Finished != b.Finished || a.Winner != b.Winner ||
		!reflect.DeepEqual(a.Deal, b.Deal) {
		t.Fatalf("state metadata differs: a=%+v b=%+v", summary(a), summary(b))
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

func summary(s *engine.State) string {
	return s.RoomID + "/" + s.RuleSet + "/" + string(s.Phase) + "/" + string(s.Winner)
}

func TestSnapshot_RoundTripAndContinue(t *testing.T) {
	cfg := engine.GameConfig{
		RoomID: "room-snap", Players: ids(12), Seed: 8,
		Settings: map[string]int{
			killer3.SettingKillers: 1,
			killer3.SettingPolices: 1,
			killer3.SettingDoctors: 1,
			killer3.SettingSnipers: 1,
		},
	}
	rs := killer3.New()
	s, err := rs.NewGame(cfg)
	if err != nil {
		t.Fatalf("NewGame: %v", err)
	}

	killer := byRole(s, killer3.RoleKiller)[0]
	police := byRole(s, killer3.RolePolice)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]
	sniper := byRole(s, killer3.RoleSniper)[0]
	civs := byRole(s, killer3.RoleCivilian)

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: police.ID, Type: killer3.ActionPoliceCheck, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: civs[1].ID})
	rs.Advance(s) // Night -> Announce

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
	compareKillerStates(t, rs, s, restored, cfg.Players)

	// Continue both copies through the rest of the round and compare.
	stepAdvance := func(desc string) {
		t.Helper()
		gotA := rs.Advance(s)
		gotB := rs.Advance(restored)
		if gotA != gotB {
			t.Fatalf("%s: Advance diverged: %q vs %q", desc, gotA, gotB)
		}
		compareKillerStates(t, rs, s, restored, cfg.Players)
	}
	stepAdvance("Announce->LastWords")
	stepAdvance("LastWords->Speech")
	stepAdvance("Speech->Vote")

	for _, p := range s.AlivePlayers() {
		act := engine.Action{ActorID: p.ID, Type: killer3.ActionVote, TargetID: killer.ID}
		if p.ID == killer.ID {
			act.TargetID = civs[2].ID
		}
		applyOK(t, rs, s, act)
		applyOK(t, rs, restored, act)
	}
	compareKillerStates(t, rs, s, restored, cfg.Players)
	stepAdvance("Vote->LastWords") // voted-out killer
	stepAdvance("LastWords->CheckWinner")
	if w, done := rs.CheckWinner(restored); !done || w != killer3.FactionVillage {
		t.Fatalf("restored winner = (%q,%v), want village/true", w, done)
	}
	stepAdvance("CheckWinner->Finished")
	if !restored.Finished || restored.Winner != killer3.FactionVillage {
		t.Fatalf("restored final state finished=%v winner=%q", restored.Finished, restored.Winner)
	}
}

func TestSnapshot_RejectsCorruptInput(t *testing.T) {
	rs := killer3.New()
	if _, err := rs.Restore([]byte("not-json")); err == nil {
		t.Fatalf("Restore must reject invalid JSON")
	}
	if _, err := rs.Restore([]byte(`{"rule_set":"werewolf"}`)); err == nil {
		t.Fatalf("Restore must reject a foreign ruleset snapshot")
	}
	if _, err := rs.Snapshot(&engine.State{RoomID: "x", RuleSet: killer3.Name}); err == nil {
		t.Fatalf("Snapshot must reject a state without killer3 data")
	}
}
