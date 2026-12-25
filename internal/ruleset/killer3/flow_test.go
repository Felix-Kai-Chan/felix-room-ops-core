package killer3_test

import (
	"reflect"
	"slices"
	"sort"
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/killer3"
)

// toNextNight advances through the rest of the round until the state reaches
// phase night of the following round.
func toNextNight(t *testing.T, rs *killer3.RuleSet, s *engine.State) {
	t.Helper()
	startRound := s.Round
	for i := 0; i < 30; i++ {
		if s.Phase == killer3.PhaseNight && s.Round == startRound+1 {
			return
		}
		rs.Advance(s)
	}
	t.Fatalf("did not reach night of round %d, stuck at round=%d phase=%q", startRound+1, s.Round, s.Phase)
}

func TestAdvance_CycleSkipsLastWordsWhenNobodyDies(t *testing.T) {
	s, rs := mustStart(t, 6, simpleBoard(1, 1), 3)
	for _, want := range []engine.Phase{
		killer3.PhaseAnnounce,
		killer3.PhaseSpeech,
		killer3.PhaseVote,
		killer3.PhaseCheckWinner,
	} {
		if got := rs.Advance(s); got != want || s.Phase != want {
			t.Fatalf("Advance = %q (state %q), want %q", got, s.Phase, want)
		}
	}
	if s.Round != 1 {
		t.Fatalf("round must not change before check_winner resolves, got %d", s.Round)
	}
	if got := rs.Advance(s); got != killer3.PhaseNight || s.Round != 2 {
		t.Fatalf("Advance from check_winner = %q round=%d, want night/2", got, s.Round)
	}
	for _, p := range s.Players {
		if !p.Alive {
			t.Fatalf("nobody acted, yet player %q is dead", p.ID)
		}
	}
}

func TestNight_KnifeKillsAndFirstNightLastWords(t *testing.T) {
	s, rs := mustStart(t, 6, simpleBoard(1, 1), 4)
	killer := byRole(s, killer3.RoleKiller)[0]
	victim := byRole(s, killer3.RoleCivilian)[0]

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: victim.ID})
	rs.Advance(s) // Night -> Announce
	if s.Phase != killer3.PhaseAnnounce || victim.Alive {
		t.Fatalf("phase=%q victim alive=%v", s.Phase, victim.Alive)
	}
	if got := infoStrings(rs.Project(s, killer.ID), "night_deaths"); !reflect.DeepEqual(got, []string{victim.ID}) {
		t.Fatalf("night_deaths = %v, want [%s]", got, victim.ID)
	}

	if got := rs.Advance(s); got != killer3.PhaseLastWords {
		t.Fatalf("round 1 death must enter last_words, got %q", got)
	}
	if got := rs.Advance(s); got != killer3.PhaseSpeech {
		t.Fatalf("after night last words expected speech, got %q", got)
	}
	if got := rs.Advance(s); got != killer3.PhaseVote {
		t.Fatalf("expected vote, got %q", got)
	}
	if got := rs.Advance(s); got != killer3.PhaseCheckWinner {
		t.Fatalf("expected check_winner, got %q", got)
	}
	if w, done := rs.CheckWinner(s); done {
		t.Fatalf("game must continue: 1 killer vs 4 good, got winner %q", w)
	}
	if got := rs.Advance(s); got != killer3.PhaseNight || s.Round != 2 {
		t.Fatalf("expected night round 2, got %q round=%d", got, s.Round)
	}
	if hasKey(rs.Project(s, killer.ID).Info, "night_deaths") {
		t.Fatalf("night_deaths must reset at round boundary")
	}
}

func TestNight_SecondNightDeathsSkipLastWords(t *testing.T) {
	s, rs := mustStart(t, 6, simpleBoard(1, 1), 4)
	killer := byRole(s, killer3.RoleKiller)[0]
	civs := byRole(s, killer3.RoleCivilian)

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: civs[0].ID})
	rs.Advance(s) // Night -> Announce; round 1 death
	toNextNight(t, rs, s)
	if s.Round != 2 {
		t.Fatalf("round = %d, want 2", s.Round)
	}

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: civs[1].ID})
	rs.Advance(s) // Night -> Announce
	if civs[1].Alive {
		t.Fatalf("second victim should be dead")
	}
	if got := rs.Advance(s); got != killer3.PhaseSpeech {
		t.Fatalf("night deaths after the first night skip last_words, got %q", got)
	}
}

func TestNight_DoctorSavesKnifeVictim(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 0, "doctors": 1, "snipers": 0}, 8)
	killer := byRole(s, killer3.RoleKiller)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]
	victim := byRole(s, killer3.RoleCivilian)[0]

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: victim.ID})
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})

	rs.Advance(s) // Night -> Announce
	if !victim.Alive {
		t.Fatalf("healed victim should survive")
	}
	if hasKey(rs.Project(s, killer.ID).Info, "night_deaths") {
		t.Fatalf("saved night must have no night_deaths")
	}
	if shots := emptyShotsOf(rs.Project(s, doctor.ID)); len(shots) != 0 {
		t.Fatalf("saving a knife victim must not add an empty shot, got %v", shots)
	}
	if got := rs.Advance(s); got != killer3.PhaseSpeech {
		t.Fatalf("peaceful night skips last_words, got %q", got)
	}
}

func TestNight_DoctorSelfHealAllowed(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 0, "doctors": 1, "snipers": 0}, 8)
	killer := byRole(s, killer3.RoleKiller)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: doctor.ID})
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: doctor.ID})
	rs.Advance(s)
	if !doctor.Alive {
		t.Fatalf("doctor should survive a self-heal")
	}
}

func TestNight_KillerSelfKnifeAllowed(t *testing.T) {
	s, rs := mustStart(t, 4, simpleBoard(1, 0), 2)
	killer := byRole(s, killer3.RoleKiller)[0]

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: killer.ID})
	rs.Advance(s)
	if killer.Alive {
		t.Fatalf("self-knifed killer should be dead")
	}
	if w, done := rs.CheckWinner(s); !done || w != killer3.FactionVillage {
		t.Fatalf("CheckWinner = (%q,%v), want village/true", w, done)
	}
}

func TestNight_SniperPiercesDoctorHeal(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 0, "doctors": 1, "snipers": 1}, 12)
	doctor := byRole(s, killer3.RoleDoctor)[0]
	sniper := byRole(s, killer3.RoleSniper)[0]
	victim := byRole(s, killer3.RoleCivilian)[0]

	applyOK(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: victim.ID})
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})
	rs.Advance(s)
	if victim.Alive {
		t.Fatalf("sniper shot must pierce doctor protection")
	}
	if shots := emptyShotsOf(rs.Project(s, doctor.ID)); len(shots) != 0 {
		t.Fatalf("sniped target should not receive an empty shot marker, got %v", shots)
	}
}

func TestNight_SniperOverridesKnifeAndHeal(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 0, "doctors": 1, "snipers": 1}, 13)
	killer := byRole(s, killer3.RoleKiller)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]
	sniper := byRole(s, killer3.RoleSniper)[0]
	victim := byRole(s, killer3.RoleCivilian)[0]

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: victim.ID})
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})
	applyOK(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: victim.ID})
	rs.Advance(s)
	if victim.Alive {
		t.Fatalf("knife + heal + sniper must still kill via sniper")
	}
}

func TestNight_EmptyShotAccumulatesToDeath(t *testing.T) {
	board := map[string]int{"killers": 1, "polices": 0, "doctors": 1, "snipers": 0} // 5 players: 3 civilians
	s, rs := mustStart(t, 5, board, 17)
	doctor := byRole(s, killer3.RoleDoctor)[0]
	victim := byRole(s, killer3.RoleCivilian)[0]

	// Round 1: heal without a knife -> 1 empty shot, still alive.
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})
	rs.Advance(s) // Night -> Announce
	if !victim.Alive {
		t.Fatalf("one empty shot must not kill")
	}
	if shots := emptyShotsOf(rs.Project(s, doctor.ID)); shots[victim.ID] != 1 {
		t.Fatalf("empty_shots[%s] = %d, want 1", victim.ID, shots[victim.ID])
	}
	toNextNight(t, rs, s)

	// Round 2: second heal without a knife -> 2 empty shots, dies.
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})
	rs.Advance(s) // Night -> Announce
	if victim.Alive {
		t.Fatalf("two empty shots must kill the target")
	}
	if got := infoStrings(rs.Project(s, doctor.ID), "night_deaths"); !reflect.DeepEqual(got, []string{victim.ID}) {
		t.Fatalf("night_deaths = %v, want [%s]", got, victim.ID)
	}
	if got := rs.Advance(s); got != killer3.PhaseSpeech {
		t.Fatalf("round 2 night death skips last_words, got %q", got)
	}
}

func TestNight_KnifePlusHealKeepsOldEmptyShotByDefault(t *testing.T) {
	board := map[string]int{"killers": 1, "polices": 0, "doctors": 1, "snipers": 0} // 5 players
	s, rs := mustStart(t, 5, board, 19)
	killer := byRole(s, killer3.RoleKiller)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]
	victim := byRole(s, killer3.RoleCivilian)[0]

	// Round 1: 1 empty shot.
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})
	rs.Advance(s)
	toNextNight(t, rs, s)

	// Round 2: knife + heal saves and keeps the old empty shot (default).
	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: victim.ID})
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})
	rs.Advance(s)
	if !victim.Alive {
		t.Fatalf("knife + heal should save the victim")
	}
	if shots := emptyShotsOf(rs.Project(s, doctor.ID)); shots[victim.ID] != 1 {
		t.Fatalf("empty_shots[%s] = %d, want it kept at 1", victim.ID, shots[victim.ID])
	}
	toNextNight(t, rs, s)

	// Round 3: heal only -> second empty shot kills.
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})
	rs.Advance(s)
	if victim.Alive {
		t.Fatalf("kept empty shot + another heal-only night must kill")
	}
}

func TestNight_ClearShotOnSaveOption(t *testing.T) {
	board := map[string]int{"killers": 1, "polices": 0, "doctors": 1, "snipers": 0} // 5 players
	s, rs := start(t, 5, board, map[string]string{killer3.OptionClearShotOnSave: "true"}, 23)
	killer := byRole(s, killer3.RoleKiller)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]
	victim := byRole(s, killer3.RoleCivilian)[0]

	// Round 1: 1 empty shot.
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})
	rs.Advance(s)
	toNextNight(t, rs, s)

	// Round 2: knife + heal saves and clears the old empty shot.
	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: victim.ID})
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})
	rs.Advance(s)
	if !victim.Alive {
		t.Fatalf("knife + heal should save the victim")
	}
	if shots := emptyShotsOf(rs.Project(s, doctor.ID)); shots[victim.ID] != 0 {
		t.Fatalf("clear_shot_on_save=true should clear the old empty shot, got %v", shots)
	}
	toNextNight(t, rs, s)

	// Round 3: heal only -> back to 1 empty shot, alive.
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: victim.ID})
	rs.Advance(s)
	if !victim.Alive {
		t.Fatalf("cleared shot should require two fresh empty shots to kill")
	}
	if shots := emptyShotsOf(rs.Project(s, doctor.ID)); shots[victim.ID] != 1 {
		t.Fatalf("empty_shots[%s] = %d, want 1", victim.ID, shots[victim.ID])
	}
}

func TestNight_SniperBulletsLimited(t *testing.T) {
	board := map[string]int{"killers": 1, "polices": 0, "doctors": 0, "snipers": 1} // 6 players: 4 civilians
	s, rs := mustStart(t, 6, board, 29)
	sniper := byRole(s, killer3.RoleSniper)[0]
	civs := byRole(s, killer3.RoleCivilian)

	if got := bulletsOf(t, rs.Project(s, sniper.ID)); got != killer3.DefaultSniperBullets {
		t.Fatalf("initial bullets = %d, want %d", got, killer3.DefaultSniperBullets)
	}

	applyOK(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: civs[0].ID})
	rs.Advance(s) // Night -> Announce
	if civs[0].Alive {
		t.Fatalf("sniper victim should be dead")
	}
	if got := bulletsOf(t, rs.Project(s, sniper.ID)); got != 1 {
		t.Fatalf("bullets after 1 shot = %d, want 1", got)
	}
	toNextNight(t, rs, s)

	applyOK(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: civs[1].ID})
	rs.Advance(s)
	if civs[1].Alive {
		t.Fatalf("second sniper victim should be dead")
	}
	if got := bulletsOf(t, rs.Project(s, sniper.ID)); got != 0 {
		t.Fatalf("bullets after 2 shots = %d, want 0", got)
	}
	toNextNight(t, rs, s)

	applyErr(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: civs[2].ID}, engine.ErrForbidden)
}

func TestNight_SniperUnlimitedBullets(t *testing.T) {
	board := map[string]int{"killers": 1, "polices": 0, "doctors": 0, "snipers": 1, "sniper_bullets": killer3.UnlimitedBullets} // 6 players
	s, rs := mustStart(t, 6, board, 31)
	sniper := byRole(s, killer3.RoleSniper)[0]
	civs := byRole(s, killer3.RoleCivilian)

	for night := 0; night < 3; night++ {
		applyOK(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: civs[night].ID})
		rs.Advance(s)
		if civs[night].Alive {
			t.Fatalf("night %d: sniper victim %q should be dead", night+1, civs[night].ID)
		}
		if got := bulletsOf(t, rs.Project(s, sniper.ID)); got != killer3.UnlimitedBullets {
			t.Fatalf("unlimited bullets should stay -1, got %d", got)
		}
		if night < 2 {
			toNextNight(t, rs, s)
		}
	}
}

func TestPolice_SharedMajorityCheck(t *testing.T) {
	board := map[string]int{"killers": 1, "polices": 2, "doctors": 1, "snipers": 0} // 6 players: 2 civilians
	s, rs := mustStart(t, 6, board, 37)
	polices := byRole(s, killer3.RolePolice)
	killer := byRole(s, killer3.RoleKiller)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]

	// Round 1: both polices check the killer.
	for _, p := range polices {
		applyOK(t, rs, s, engine.Action{ActorID: p.ID, Type: killer3.ActionPoliceCheck, TargetID: killer.ID})
	}
	rs.Advance(s) // Announce
	for _, p := range polices {
		v := rs.Project(s, p.ID)
		checks := checksOf(v)
		if len(checks) != 1 || !checks[killer.ID] {
			t.Fatalf("police %s checks = %v, want {%s: true}", p.ID, checks, killer.ID)
		}
	}
	if hasKey(rs.Project(s, killer.ID).Private, "checks") {
		t.Fatalf("non-police viewers must never see checks")
	}
	toNextNight(t, rs, s)

	// Round 2: both polices check the doctor (a good special -> non-killer).
	for _, p := range polices {
		applyOK(t, rs, s, engine.Action{ActorID: p.ID, Type: killer3.ActionPoliceCheck, TargetID: doctor.ID})
	}
	rs.Advance(s)
	for _, p := range polices {
		checks := checksOf(rs.Project(s, p.ID))
		if isKiller, ok := checks[doctor.ID]; !ok || isKiller {
			t.Fatalf("check of doctor = (%v,%v), want (false,true)", isKiller, ok)
		}
		if !checks[killer.ID] {
			t.Fatalf("round 1 intel lost: %v", checks)
		}
	}
}

func TestPolice_TiedCheckDoesNothing(t *testing.T) {
	board := map[string]int{"killers": 1, "polices": 3, "doctors": 0, "snipers": 0} // 6 players: 2 civilians
	s, rs := mustStart(t, 6, board, 41)
	polices := byRole(s, killer3.RolePolice)
	civs := byRole(s, killer3.RoleCivilian)

	applyOK(t, rs, s, engine.Action{ActorID: polices[0].ID, Type: killer3.ActionPoliceCheck, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: polices[1].ID, Type: killer3.ActionPoliceCheck, TargetID: civs[1].ID})
	rs.Advance(s)
	if checks := checksOf(rs.Project(s, polices[2].ID)); len(checks) != 0 {
		t.Fatalf("tied police check must yield no intel, got %v", checks)
	}
}

func TestNight_KillerSplitVotesCancelKill(t *testing.T) {
	s, rs := mustStart(t, 6, simpleBoard(2, 1), 5)
	killers := byRole(s, killer3.RoleKiller)
	civs := byRole(s, killer3.RoleCivilian)

	applyOK(t, rs, s, engine.Action{ActorID: killers[0].ID, Type: killer3.ActionNightKill, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: killers[1].ID, Type: killer3.ActionNightKill, TargetID: civs[1].ID})
	rs.Advance(s)
	if !civs[0].Alive || !civs[1].Alive {
		t.Fatalf("split killer votes must not kill anyone")
	}
	if hasKey(rs.Project(s, killers[0].ID).Info, "night_deaths") {
		t.Fatalf("unexpected night_deaths on a cancelled kill")
	}
}

func TestNight_KillerMajorityVoteKills(t *testing.T) {
	s, rs := mustStart(t, 7, simpleBoard(3, 0), 9) // 3 killers, 4 civilians
	killers := byRole(s, killer3.RoleKiller)
	civs := byRole(s, killer3.RoleCivilian)

	applyOK(t, rs, s, engine.Action{ActorID: killers[0].ID, Type: killer3.ActionNightKill, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: killers[1].ID, Type: killer3.ActionNightKill, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: killers[2].ID, Type: killer3.ActionNightKill, TargetID: civs[1].ID})
	rs.Advance(s)
	if civs[0].Alive {
		t.Fatalf("majority target should be eliminated")
	}
	if !civs[1].Alive {
		t.Fatalf("minority target should survive")
	}
}

func TestVote_MajorityEliminatesAndVillageWins(t *testing.T) {
	s, rs := mustStart(t, 4, simpleBoard(1, 0), 2) // 1 killer, 3 civilians
	killer := byRole(s, killer3.RoleKiller)[0]
	civs := byRole(s, killer3.RoleCivilian)
	advanceTo(t, rs, s, killer3.PhaseVote)

	for _, p := range s.AlivePlayers() {
		if p.ID == killer.ID {
			continue
		}
		applyOK(t, rs, s, engine.Action{ActorID: p.ID, Type: killer3.ActionVote, TargetID: killer.ID})
	}
	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionVote, TargetID: civs[0].ID})

	rs.Advance(s) // Vote resolves: killer eliminated, voted-out last words next
	if s.Phase != killer3.PhaseLastWords {
		t.Fatalf("phase = %q, want last_words after a vote elimination", s.Phase)
	}
	if killer.Alive {
		t.Fatalf("voted-out killer is still alive")
	}
	v := rs.Project(s, civs[1].ID)
	if v.Info["vote_victim"] != killer.ID {
		t.Fatalf("vote_victim = %v, want %q", v.Info["vote_victim"], killer.ID)
	}
	if v.Winner != killer3.FactionVillage || v.Finished {
		t.Fatalf("view winner=%q finished=%v, want village/false", v.Winner, v.Finished)
	}
	if pv := viewOfPlayer(t, v, killer.ID); pv.Role != "" {
		t.Fatalf("roles must stay hidden before finished, got %q", pv.Role)
	}

	if got := rs.Advance(s); got != killer3.PhaseCheckWinner {
		t.Fatalf("Advance = %q, want check_winner", got)
	}
	if w, done := rs.CheckWinner(s); !done || w != killer3.FactionVillage {
		t.Fatalf("CheckWinner = (%q,%v), want village/true", w, done)
	}
	if got := rs.Advance(s); got != killer3.PhaseFinished {
		t.Fatalf("Advance = %q, want finished", got)
	}
	if !s.Finished || s.Winner != killer3.FactionVillage {
		t.Fatalf("final state finished=%v winner=%q", s.Finished, s.Winner)
	}
	if got := rs.Advance(s); got != killer3.PhaseFinished {
		t.Fatalf("finished phase must be terminal, got %q", got)
	}
}

func TestVote_TieNoEliminationByDefault(t *testing.T) {
	s, rs := mustStart(t, 4, simpleBoard(1, 0), 4)
	killer := byRole(s, killer3.RoleKiller)[0]
	civs := byRole(s, killer3.RoleCivilian)
	advanceTo(t, rs, s, killer3.PhaseVote)

	applyOK(t, rs, s, engine.Action{ActorID: civs[0].ID, Type: killer3.ActionVote, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionVote, TargetID: civs[0].ID})

	rs.Advance(s) // Vote -> CheckWinner, 1-1 tie is a peaceful day
	if s.Phase != killer3.PhaseCheckWinner {
		t.Fatalf("tie with no_elimination must go to check_winner, got %q", s.Phase)
	}
	if !killer.Alive || !civs[0].Alive {
		t.Fatalf("tied vote must not eliminate anyone")
	}
	if hasKey(rs.Project(s, civs[0].ID).Info, "vote_victim") {
		t.Fatalf("unexpected vote_victim on a tied vote")
	}
	if _, done := rs.CheckWinner(s); done {
		t.Fatalf("game must continue after a tied vote")
	}
	rs.Advance(s) // -> night round 2
	if s.Phase != killer3.PhaseNight || s.Round != 2 {
		t.Fatalf("expected night round 2, got round=%d phase=%q", s.Round, s.Phase)
	}
}

func TestVote_TiePKRunoffEliminates(t *testing.T) {
	s, rs := start(t, 5, simpleBoard(1, 0), map[string]string{killer3.OptionTieMode: killer3.TieModePK}, 6)
	killer := byRole(s, killer3.RoleKiller)[0]
	civs := byRole(s, killer3.RoleCivilian) // 4 civilians
	advanceTo(t, rs, s, killer3.PhaseVote)

	// killer=2 votes (civs[1], civs[2]); civs[0]=2 votes (killer, civs[3]).
	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionVote, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[1].ID, Type: killer3.ActionVote, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[2].ID, Type: killer3.ActionVote, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[3].ID, Type: killer3.ActionVote, TargetID: civs[0].ID})

	rs.Advance(s) // Vote -> VotePK
	if s.Phase != killer3.PhaseVotePK {
		t.Fatalf("phase = %q, want vote_pk", s.Phase)
	}
	wantCandidates := []string{civs[0].ID, killer.ID}
	sort.Strings(wantCandidates)
	if got := infoStrings(rs.Project(s, civs[0].ID), "pk_candidates"); !reflect.DeepEqual(got, wantCandidates) {
		t.Fatalf("pk_candidates = %v, want %v", got, wantCandidates)
	}

	// PK rules: candidates cannot vote; targets must be candidates.
	applyErr(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionVote, TargetID: civs[0].ID}, engine.ErrForbidden)
	applyErr(t, rs, s, engine.Action{ActorID: civs[1].ID, Type: killer3.ActionVote, TargetID: civs[2].ID}, engine.ErrInvalidTarget)

	// Non-candidates vote: killer gets 2, civs[0] gets 1 -> killer eliminated.
	applyOK(t, rs, s, engine.Action{ActorID: civs[1].ID, Type: killer3.ActionVote, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[2].ID, Type: killer3.ActionVote, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[3].ID, Type: killer3.ActionVote, TargetID: civs[0].ID})

	rs.Advance(s) // VotePK resolves -> voted-out last words
	if s.Phase != killer3.PhaseLastWords || killer.Alive {
		t.Fatalf("phase=%q killer alive=%v, want last_words/dead", s.Phase, killer.Alive)
	}
	if got := rs.Project(s, civs[0].ID).Info["vote_victim"]; got != killer.ID {
		t.Fatalf("vote_victim = %v, want %q", got, killer.ID)
	}
	if got := rs.Advance(s); got != killer3.PhaseCheckWinner {
		t.Fatalf("Advance = %q, want check_winner", got)
	}
	if w, done := rs.CheckWinner(s); !done || w != killer3.FactionVillage {
		t.Fatalf("CheckWinner = (%q,%v), want village/true", w, done)
	}
}

func TestVote_TiePKSecondTieEliminatesNobody(t *testing.T) {
	s, rs := start(t, 5, simpleBoard(1, 0), map[string]string{killer3.OptionTieMode: killer3.TieModePK}, 6)
	killer := byRole(s, killer3.RoleKiller)[0]
	civs := byRole(s, killer3.RoleCivilian)
	advanceTo(t, rs, s, killer3.PhaseVote)

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionVote, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[1].ID, Type: killer3.ActionVote, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[2].ID, Type: killer3.ActionVote, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[3].ID, Type: killer3.ActionVote, TargetID: civs[0].ID})
	rs.Advance(s) // -> vote_pk

	// 1-1 in the runoff -> nobody eliminated.
	applyOK(t, rs, s, engine.Action{ActorID: civs[1].ID, Type: killer3.ActionVote, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[2].ID, Type: killer3.ActionVote, TargetID: civs[0].ID})

	rs.Advance(s)
	if s.Phase != killer3.PhaseCheckWinner {
		t.Fatalf("phase = %q, want check_winner after a second tie", s.Phase)
	}
	if !killer.Alive || !civs[0].Alive {
		t.Fatalf("second tie must eliminate nobody")
	}
	if hasKey(rs.Project(s, killer.ID).Info, "vote_victim") {
		t.Fatalf("unexpected vote_victim after a second tie")
	}
	if slices.Contains(infoStrings(rs.Project(s, killer.ID), "pk_candidates"), killer.ID) {
		t.Fatalf("pk_candidates should be cleared after the runoff")
	}
	rs.Advance(s)
	if s.Phase != killer3.PhaseNight || s.Round != 2 {
		t.Fatalf("expected night round 2, got round=%d phase=%q", s.Round, s.Phase)
	}
}

func TestWinner_ParityKillersWin(t *testing.T) {
	s, rs := mustStart(t, 4, simpleBoard(1, 0), 6) // 1 killer, 3 civilians
	killer := byRole(s, killer3.RoleKiller)[0]
	civs := byRole(s, killer3.RoleCivilian)

	// Round 1: 1 killer vs 2 good -> continue.
	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: civs[0].ID})
	rs.Advance(s)
	advanceTo(t, rs, s, killer3.PhaseCheckWinner)
	if w, done := rs.CheckWinner(s); done {
		t.Fatalf("game must continue after first kill, got winner %q", w)
	}
	rs.Advance(s)
	if s.Round != 2 || s.Phase != killer3.PhaseNight {
		t.Fatalf("expected round 2 night, got round=%d phase=%q", s.Round, s.Phase)
	}

	// Round 2: 1 killer vs 1 good -> killers win by parity.
	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: civs[1].ID})
	rs.Advance(s)
	advanceTo(t, rs, s, killer3.PhaseCheckWinner)
	if w, done := rs.CheckWinner(s); !done || w != killer3.FactionKiller {
		t.Fatalf("CheckWinner = (%q,%v), want killer/true", w, done)
	}
	if got := rs.Advance(s); got != killer3.PhaseFinished {
		t.Fatalf("Advance = %q, want finished", got)
	}
	if !s.Finished || s.Winner != killer3.FactionKiller {
		t.Fatalf("final state finished=%v winner=%q", s.Finished, s.Winner)
	}
}

func TestWinner_KillAllPoliceMode(t *testing.T) {
	board := map[string]int{"killers": 1, "polices": 1, "doctors": 0, "snipers": 0} // 6 players: 4 civilians
	s, rs := start(t, 6, board, map[string]string{killer3.OptionWinMode: killer3.WinModeKillAllPolice}, 14)
	killer := byRole(s, killer3.RoleKiller)[0]
	police := byRole(s, killer3.RolePolice)[0]

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: police.ID})
	rs.Advance(s)
	advanceTo(t, rs, s, killer3.PhaseCheckWinner)

	// 1 killer vs 4 good: parity is far from holding, but all polices are dead.
	if w, done := rs.CheckWinner(s); !done || w != killer3.FactionKiller {
		t.Fatalf("CheckWinner = (%q,%v), want killer/true under kill_all_police", w, done)
	}
	if got := rs.Advance(s); got != killer3.PhaseFinished || s.Winner != killer3.FactionKiller {
		t.Fatalf("Advance = %q winner=%q", got, s.Winner)
	}
}

func TestWinner_ExterminateMode(t *testing.T) {
	s, rs := start(t, 4, simpleBoard(1, 0), map[string]string{killer3.OptionWinMode: killer3.WinModeExterminate}, 6)
	killer := byRole(s, killer3.RoleKiller)[0]
	civs := byRole(s, killer3.RoleCivilian)

	// Kill 2 civilians: 1 killer vs 1 good, parity would end it but exterminate must not.
	for i := 0; i < 2; i++ {
		applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: civs[i].ID})
		rs.Advance(s)
		advanceTo(t, rs, s, killer3.PhaseCheckWinner)
		if w, done := rs.CheckWinner(s); done {
			t.Fatalf("night %d: exterminate must wait for all good deaths, got winner %q", i+1, w)
		}
		rs.Advance(s)
		if wantRound := i + 2; s.Round != wantRound || s.Phase != killer3.PhaseNight {
			t.Fatalf("expected round %d night, got round=%d phase=%q", wantRound, s.Round, s.Phase)
		}
	}

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: civs[2].ID})
	rs.Advance(s)
	advanceTo(t, rs, s, killer3.PhaseCheckWinner)
	if w, done := rs.CheckWinner(s); !done || w != killer3.FactionKiller {
		t.Fatalf("CheckWinner = (%q,%v), want killer/true after all good players die", w, done)
	}
}
