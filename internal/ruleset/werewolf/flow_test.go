package werewolf_test

import (
	"reflect"
	"sort"
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/werewolf"
)

func TestAdvance_CycleSkipsLastWordsWhenNobodyDies(t *testing.T) {
	s, rs := standard(t, 3)
	for _, want := range []engine.Phase{
		werewolf.PhaseAnnounce,
		werewolf.PhaseSpeech,
		werewolf.PhaseVote,
		werewolf.PhaseCheckWinner,
	} {
		if got := rs.Advance(s); got != want || s.Phase != want {
			t.Fatalf("Advance = %q (state %q), want %q", got, s.Phase, want)
		}
	}
	if got := rs.Advance(s); got != werewolf.PhaseNight || s.Round != 2 {
		t.Fatalf("Advance from check_winner = %q round=%d, want night/2", got, s.Round)
	}
	for _, p := range s.Players {
		if !p.Alive {
			t.Fatalf("nobody acted, yet %q is dead", p.ID)
		}
	}
}

func TestNight_WolfKillAnnouncesAndFirstNightLastWords(t *testing.T) {
	s, rs := standard(t, 4)
	wolves := byRole(s, werewolf.RoleWolf)
	victim := byRole(s, werewolf.RoleVillager)[0]

	for _, w := range wolves {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: victim.ID})
	}
	rs.Advance(s) // Night -> Announce
	if s.Phase != werewolf.PhaseAnnounce || victim.Alive {
		t.Fatalf("phase=%q victim alive=%v", s.Phase, victim.Alive)
	}
	if got := infoStrings(rs.Project(s, victim.ID), "night_deaths"); !reflect.DeepEqual(got, []string{victim.ID}) {
		t.Fatalf("night_deaths = %v, want [%s]", got, victim.ID)
	}
	if got := rs.Advance(s); got != werewolf.PhaseLastWords {
		t.Fatalf("round 1 death must enter last_words, got %q", got)
	}
	if got := rs.Advance(s); got != werewolf.PhaseSpeech {
		t.Fatalf("after night last words expected speech, got %q", got)
	}
}

func TestNight_SecondNightDeathsSkipLastWords(t *testing.T) {
	s, rs := standard(t, 4)
	wolves := byRole(s, werewolf.RoleWolf)
	villagers := byRole(s, werewolf.RoleVillager)

	for _, w := range wolves {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: villagers[0].ID})
	}
	rs.Advance(s) // Night -> Announce
	toNextNight(t, rs, s)

	for _, w := range wolves {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: villagers[1].ID})
	}
	rs.Advance(s) // Night -> Announce
	if villagers[1].Alive {
		t.Fatalf("second victim should be dead")
	}
	if got := rs.Advance(s); got != werewolf.PhaseSpeech {
		t.Fatalf("night deaths after the first night skip last_words, got %q", got)
	}
}

func TestNight_WolfPollTieCancelsMajorityKills(t *testing.T) {
	s, rs := standard(t, 4)
	wolves := byRole(s, werewolf.RoleWolf)
	villagers := byRole(s, werewolf.RoleVillager)

	applyOK(t, rs, s, engine.Action{ActorID: wolves[0].ID, Type: werewolf.ActionWolfKill, TargetID: villagers[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: wolves[1].ID, Type: werewolf.ActionWolfKill, TargetID: villagers[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: wolves[2].ID, Type: werewolf.ActionWolfKill, TargetID: villagers[1].ID})
	applyOK(t, rs, s, engine.Action{ActorID: wolves[3].ID, Type: werewolf.ActionWolfKill, TargetID: villagers[1].ID})
	rs.Advance(s)
	if !villagers[0].Alive || !villagers[1].Alive {
		t.Fatalf("a 2-2 wolf split must cancel the kill")
	}
	if hasKey(rs.Project(s, wolves[0].ID).Info, "night_deaths") {
		t.Fatalf("unexpected night_deaths on a cancelled kill")
	}

	s2, rs2 := standard(t, 4)
	wolves2 := byRole(s2, werewolf.RoleWolf)
	villagers2 := byRole(s2, werewolf.RoleVillager)
	applyOK(t, rs2, s2, engine.Action{ActorID: wolves2[0].ID, Type: werewolf.ActionWolfKill, TargetID: villagers2[0].ID})
	applyOK(t, rs2, s2, engine.Action{ActorID: wolves2[1].ID, Type: werewolf.ActionWolfKill, TargetID: villagers2[0].ID})
	applyOK(t, rs2, s2, engine.Action{ActorID: wolves2[2].ID, Type: werewolf.ActionWolfKill, TargetID: villagers2[0].ID})
	applyOK(t, rs2, s2, engine.Action{ActorID: wolves2[3].ID, Type: werewolf.ActionWolfKill, TargetID: villagers2[1].ID})
	rs2.Advance(s2)
	if villagers2[0].Alive || !villagers2[1].Alive {
		t.Fatalf("majority target should die: v0 alive=%v v1 alive=%v", villagers2[0].Alive, villagers2[1].Alive)
	}
}

func TestNight_SeerChecksPersistAcrossRounds(t *testing.T) {
	s, rs := standard(t, 5)
	seer := byRole(s, werewolf.RoleSeer)[0]
	wolf := byRole(s, werewolf.RoleWolf)[0]
	villager := byRole(s, werewolf.RoleVillager)[0]

	applyOK(t, rs, s, engine.Action{ActorID: seer.ID, Type: werewolf.ActionSeerCheck, TargetID: wolf.ID})
	rs.Advance(s) // Announce
	v := rs.Project(s, seer.ID)
	if checks := checksOf(v); len(checks) != 1 || !checks[wolf.ID] {
		t.Fatalf("seer checks = %v, want {%s: true}", checks, wolf.ID)
	}
	if hasKey(rs.Project(s, wolf.ID).Private, "checks") {
		t.Fatalf("non-seer viewers must never see checks")
	}
	toNextNight(t, rs, s)

	applyOK(t, rs, s, engine.Action{ActorID: seer.ID, Type: werewolf.ActionSeerCheck, TargetID: villager.ID})
	rs.Advance(s)
	checks := checksOf(rs.Project(s, seer.ID))
	if !checks[wolf.ID] {
		t.Fatalf("round 1 result lost: %v", checks)
	}
	if isWolf, ok := checks[villager.ID]; !ok || isWolf {
		t.Fatalf("villager check = (%v,%v), want (false,true)", isWolf, ok)
	}
}

func TestNight_SeerKilledSameNightStillGetsCheck(t *testing.T) {
	s, rs := standard(t, 6)
	seer := byRole(s, werewolf.RoleSeer)[0]
	wolf := byRole(s, werewolf.RoleWolf)[0]

	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: seer.ID})
	}
	applyOK(t, rs, s, engine.Action{ActorID: seer.ID, Type: werewolf.ActionSeerCheck, TargetID: wolf.ID})
	rs.Advance(s) // Announce

	if seer.Alive {
		t.Fatalf("seer should be dead")
	}
	v := rs.Project(s, seer.ID)
	if v.Viewer.Alive {
		t.Fatalf("dead seer viewer should be marked dead")
	}
	if checks := checksOf(v); !checks[wolf.ID] {
		t.Fatalf("simultaneous night must still record the check, got %v", checks)
	}
}

func TestNight_WitchSeesWolfTargetAndSaves(t *testing.T) {
	s, rs := standard(t, 8)
	witch := byRole(s, werewolf.RoleWitch)[0]
	victim := byRole(s, werewolf.RoleVillager)[0]

	if _, ok := wolfTargetOf(rs.Project(s, witch.ID)); ok {
		t.Fatalf("no wolf votes yet, witch must not see a wolf_target")
	}
	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: victim.ID})
	}
	wv := rs.Project(s, witch.ID)
	if got, ok := wolfTargetOf(wv); !ok || got != victim.ID {
		t.Fatalf("witch wolf_target = (%q,%v), want %q", got, ok, victim.ID)
	}
	if hasKey(rs.Project(s, victim.ID).Private, "wolf_target") {
		t.Fatalf("only the witch may see wolf_target")
	}

	applyOK(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchSave, TargetID: victim.ID})
	rs.Advance(s) // Night -> Announce
	if !victim.Alive {
		t.Fatalf("saved victim should survive")
	}
	if hasKey(rs.Project(s, witch.ID).Info, "night_deaths") {
		t.Fatalf("saved night must have no night_deaths")
	}
	wv = rs.Project(s, witch.ID)
	if antidoteLeft(t, wv) || !poisonLeft(t, wv) {
		t.Fatalf("antidote_left=%v poison_left=%v, want false/true", antidoteLeft(t, wv), poisonLeft(t, wv))
	}
	if _, ok := wolfTargetOf(wv); ok {
		t.Fatalf("wolf_target should only be exposed during the night phase")
	}
	if got := rs.Advance(s); got != werewolf.PhaseSpeech {
		t.Fatalf("peaceful night skips last_words, got %q", got)
	}
}

func TestApply_WitchSaveMustMatchCurrentWolfVictim(t *testing.T) {
	s, rs := standard(t, 8)
	witch := byRole(s, werewolf.RoleWitch)[0]
	villagers := byRole(s, werewolf.RoleVillager)

	// No knife yet -> nothing to save.
	applyErr(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchSave, TargetID: villagers[0].ID}, engine.ErrInvalidTarget)

	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: villagers[0].ID})
	}
	// Wrong target -> rejected.
	applyErr(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchSave, TargetID: villagers[1].ID}, engine.ErrInvalidTarget)
	// Matching target -> accepted.
	applyOK(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchSave, TargetID: villagers[0].ID})
}

func TestNight_WitchSelfSaveOnlyOnFirstNight(t *testing.T) {
	s, rs := standard(t, 9)
	witch := byRole(s, werewolf.RoleWitch)[0]
	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: witch.ID})
	}
	if got, ok := wolfTargetOf(rs.Project(s, witch.ID)); !ok || got != witch.ID {
		t.Fatalf("wolf_target = (%q,%v), want witch %q", got, ok, witch.ID)
	}
	applyOK(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchSave, TargetID: witch.ID})
	rs.Advance(s)
	if !witch.Alive {
		t.Fatalf("witch should survive a first-night self-save")
	}
	if antidoteLeft(t, rs.Project(s, witch.ID)) {
		t.Fatalf("antidote should be consumed")
	}

	s2, rs2 := standard(t, 9)
	witch2 := byRole(s2, werewolf.RoleWitch)[0]
	toNextNight(t, rs2, s2) // empty first day
	for _, w := range byRole(s2, werewolf.RoleWolf) {
		applyOK(t, rs2, s2, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: witch2.ID})
	}
	applyErr(t, rs2, s2, engine.Action{ActorID: witch2.ID, Type: werewolf.ActionWitchSave, TargetID: witch2.ID}, engine.ErrForbidden)
}

func TestApply_WitchPotionsExclusivePerNight(t *testing.T) {
	s, rs := standard(t, 10)
	witch := byRole(s, werewolf.RoleWitch)[0]
	victim := byRole(s, werewolf.RoleVillager)[0]
	wolf := byRole(s, werewolf.RoleWolf)[0]

	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: victim.ID})
	}
	applyOK(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchSave, TargetID: victim.ID})
	applyErr(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchPoison, TargetID: wolf.ID}, engine.ErrForbidden)

	s2, rs2 := standard(t, 10)
	witch2 := byRole(s2, werewolf.RoleWitch)[0]
	victim2 := byRole(s2, werewolf.RoleVillager)[0]
	wolf2 := byRole(s2, werewolf.RoleWolf)[0]
	for _, w := range byRole(s2, werewolf.RoleWolf) {
		applyOK(t, rs2, s2, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: victim2.ID})
	}
	applyOK(t, rs2, s2, engine.Action{ActorID: witch2.ID, Type: werewolf.ActionWitchPoison, TargetID: wolf2.ID})
	applyErr(t, rs2, s2, engine.Action{ActorID: witch2.ID, Type: werewolf.ActionWitchSave, TargetID: victim2.ID}, engine.ErrForbidden)
}

func TestNight_WitchPotionSingleUse(t *testing.T) {
	// Antidote is single-use.
	s, rs := standard(t, 11)
	witch := byRole(s, werewolf.RoleWitch)[0]
	villagers := byRole(s, werewolf.RoleVillager)
	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: villagers[0].ID})
	}
	applyOK(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchSave, TargetID: villagers[0].ID})
	rs.Advance(s)
	toNextNight(t, rs, s)
	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: villagers[1].ID})
	}
	applyErr(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchSave, TargetID: villagers[1].ID}, engine.ErrForbidden)

	// Poison is single-use.
	s2, rs2 := mustStart(t, 6, board(1, 0, 1, 0, 0, 4), 11)
	witch2 := byRole(s2, werewolf.RoleWitch)[0]
	villagers2 := byRole(s2, werewolf.RoleVillager)
	applyOK(t, rs2, s2, engine.Action{ActorID: witch2.ID, Type: werewolf.ActionWitchPoison, TargetID: villagers2[0].ID})
	rs2.Advance(s2)
	if villagers2[0].Alive {
		t.Fatalf("poisoned villager should be dead")
	}
	toNextNight(t, rs2, s2)
	applyErr(t, rs2, s2, engine.Action{ActorID: witch2.ID, Type: werewolf.ActionWitchPoison, TargetID: villagers2[1].ID}, engine.ErrForbidden)
}

func TestNight_WitchPoisonKillsLastWolfGoodWins(t *testing.T) {
	s, rs := mustStart(t, 6, board(1, 0, 1, 0, 0, 4), 12)
	witch := byRole(s, werewolf.RoleWitch)[0]
	wolf := byRole(s, werewolf.RoleWolf)[0]

	applyOK(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchPoison, TargetID: wolf.ID})
	rs.Advance(s) // Announce
	if wolf.Alive {
		t.Fatalf("poisoned wolf should be dead")
	}
	advanceTo(t, rs, s, werewolf.PhaseCheckWinner)
	if w, done := rs.CheckWinner(s); !done || w != werewolf.FactionGood {
		t.Fatalf("CheckWinner = (%q,%v), want good/true", w, done)
	}
	if got := rs.Advance(s); got != werewolf.PhaseFinished || s.Winner != werewolf.FactionGood {
		t.Fatalf("Advance = %q winner=%q", got, s.Winner)
	}
}

func TestHunter_KilledByWolfShootsLastWolfAndWins(t *testing.T) {
	s, rs := mustStart(t, 6, board(1, 0, 0, 1, 0, 4), 13)
	hunter := byRole(s, werewolf.RoleHunter)[0]
	wolf := byRole(s, werewolf.RoleWolf)[0]
	civ := byRole(s, werewolf.RoleVillager)[0]

	applyOK(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionWolfKill, TargetID: hunter.ID})
	rs.Advance(s) // Announce
	if hunter.Alive {
		t.Fatalf("hunter should be dead")
	}
	if got := rs.Advance(s); got != werewolf.PhaseHunterShoot {
		t.Fatalf("Advance = %q, want hunter_shoot", got)
	}
	// Winner must stay undecided while the shot is pending.
	if _, done := rs.CheckWinner(s); done {
		t.Fatalf("winner must not be declared before the pending hunter shot resolves")
	}
	if !canShootOf(t, rs.Project(s, hunter.ID)) {
		t.Fatalf("pending hunter should see can_shoot=true")
	}
	if hasKey(rs.Project(s, civ.ID).Private, "can_shoot") {
		t.Fatalf("non-hunters must not see can_shoot")
	}

	applyOK(t, rs, s, engine.Action{ActorID: hunter.ID, Type: werewolf.ActionHunterShoot, TargetID: wolf.ID})
	if got := rs.Advance(s); got != werewolf.PhaseCheckWinner {
		t.Fatalf("Advance = %q, want check_winner once the last wolf is shot", got)
	}
	if wolf.Alive {
		t.Fatalf("shot wolf should be dead")
	}
	if got := rs.Project(s, civ.ID).Info["hunter_shot"]; got != wolf.ID {
		t.Fatalf("hunter_shot = %v, want %q", got, wolf.ID)
	}
	if w, done := rs.CheckWinner(s); !done || w != werewolf.FactionGood {
		t.Fatalf("CheckWinner = (%q,%v), want good/true", w, done)
	}
	if got := rs.Advance(s); got != werewolf.PhaseFinished || s.Winner != werewolf.FactionGood {
		t.Fatalf("Advance = %q winner=%q", got, s.Winner)
	}
}

func TestHunter_PoisonedCannotShoot(t *testing.T) {
	s, rs := mustStart(t, 6, board(1, 0, 1, 1, 0, 3), 14)
	hunter := byRole(s, werewolf.RoleHunter)[0]
	witch := byRole(s, werewolf.RoleWitch)[0]

	applyOK(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchPoison, TargetID: hunter.ID})
	rs.Advance(s) // Announce
	if hunter.Alive {
		t.Fatalf("poisoned hunter should be dead")
	}
	if got := rs.Advance(s); got != werewolf.PhaseLastWords {
		t.Fatalf("poisoned hunter must not enter hunter_shoot, got %q", got)
	}
	if canShootOf(t, rs.Project(s, hunter.ID)) {
		t.Fatalf("poisoned hunter must not be allowed to shoot")
	}
}

func TestHunter_PassingTheShotContinuesTheGame(t *testing.T) {
	s, rs := mustStart(t, 8, board(1, 1, 0, 1, 0, 5), 15)
	hunter := byRole(s, werewolf.RoleHunter)[0]
	wolf := byRole(s, werewolf.RoleWolf)[0]

	applyOK(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionWolfKill, TargetID: hunter.ID})
	rs.Advance(s) // Announce
	if got := rs.Advance(s); got != werewolf.PhaseHunterShoot {
		t.Fatalf("Advance = %q, want hunter_shoot", got)
	}
	if !canShootOf(t, rs.Project(s, hunter.ID)) {
		t.Fatalf("pending hunter should see can_shoot=true")
	}
	// No hunter_shoot action: the hunter passes.
	if got := rs.Advance(s); got != werewolf.PhaseLastWords {
		t.Fatalf("passed shot should continue to first-night last_words, got %q", got)
	}
	if _, done := rs.CheckWinner(s); done {
		t.Fatalf("game must continue: seer still alive and villagers remain")
	}
	if got := rs.Advance(s); got != werewolf.PhaseSpeech {
		t.Fatalf("Advance = %q, want speech", got)
	}
}

func TestHunter_VotedOutShootsThenGetsLastWords(t *testing.T) {
	s, rs := mustStart(t, 8, board(1, 1, 0, 1, 0, 5), 16)
	hunter := byRole(s, werewolf.RoleHunter)[0]
	villagers := byRole(s, werewolf.RoleVillager)
	advanceTo(t, rs, s, werewolf.PhaseVote)

	for _, p := range s.AlivePlayers() {
		if p.ID == hunter.ID {
			continue
		}
		applyOK(t, rs, s, engine.Action{ActorID: p.ID, Type: werewolf.ActionVote, TargetID: hunter.ID})
	}
	applyOK(t, rs, s, engine.Action{ActorID: hunter.ID, Type: werewolf.ActionVote, TargetID: villagers[0].ID})

	if got := rs.Advance(s); got != werewolf.PhaseHunterShoot {
		t.Fatalf("voted-out hunter must enter hunter_shoot, got %q", got)
	}
	if hunter.Alive {
		t.Fatalf("voted-out hunter should be dead")
	}
	if !canShootOf(t, rs.Project(s, hunter.ID)) {
		t.Fatalf("voted-out hunter should see can_shoot=true")
	}
	applyOK(t, rs, s, engine.Action{ActorID: hunter.ID, Type: werewolf.ActionHunterShoot, TargetID: villagers[1].ID})

	if got := rs.Advance(s); got != werewolf.PhaseLastWords {
		t.Fatalf("after the shot the voted-out player gets last_words, got %q", got)
	}
	v := rs.Project(s, villagers[0].ID)
	if v.Info["vote_victim"] != hunter.ID || v.Info["hunter_shot"] != villagers[1].ID {
		t.Fatalf("vote_victim=%v hunter_shot=%v", v.Info["vote_victim"], v.Info["hunter_shot"])
	}
	if villagers[1].Alive {
		t.Fatalf("hunter shot victim should be dead")
	}
	if got := rs.Advance(s); got != werewolf.PhaseCheckWinner {
		t.Fatalf("Advance = %q, want check_winner", got)
	}
	if _, done := rs.CheckWinner(s); done {
		t.Fatalf("game must continue: seer and villagers remain")
	}
}

func TestIdiot_RevealedSurvivesLosesVoteAndDiesOnSecondExile(t *testing.T) {
	s, rs := mustStart(t, 6, board(1, 0, 0, 0, 1, 4), 17)
	idiot := byRole(s, werewolf.RoleIdiot)[0]
	villagerViewer := byRole(s, werewolf.RoleVillager)[0]
	advanceTo(t, rs, s, werewolf.PhaseVote)

	for _, p := range s.AlivePlayers() {
		if p.ID == idiot.ID {
			continue
		}
		applyOK(t, rs, s, engine.Action{ActorID: p.ID, Type: werewolf.ActionVote, TargetID: idiot.ID})
	}
	rs.Advance(s) // Vote -> idiot flips -> check_winner
	if s.Phase != werewolf.PhaseCheckWinner {
		t.Fatalf("phase = %q, want check_winner after the idiot reveal", s.Phase)
	}
	if !idiot.Alive {
		t.Fatalf("unrevealed idiot must survive the first exile")
	}
	v := rs.Project(s, villagerViewer.ID)
	if v.Info["idiot_revealed"] != idiot.ID {
		t.Fatalf("idiot_revealed = %v, want %q", v.Info["idiot_revealed"], idiot.ID)
	}
	if pv := viewOfPlayer(t, v, idiot.ID); pv.Role != werewolf.RoleIdiot {
		t.Fatalf("revealed idiot role must be public, got %q", pv.Role)
	}
	if pv := viewOfPlayer(t, v, byRole(s, werewolf.RoleWolf)[0].ID); pv.Role != "" {
		t.Fatalf("wolf role must stay hidden, got %q", pv.Role)
	}
	if hasKey(v.Info, "vote_victim") {
		t.Fatalf("revealed idiot was not exiled, vote_victim must be empty")
	}
	if _, done := rs.CheckWinner(s); done {
		t.Fatalf("game must continue after the reveal")
	}
	rs.Advance(s) // -> night round 2

	// The reveal is forgotten as an event, but the idiot stays publicly known
	// and permanently lost the vote right.
	vNight := rs.Project(s, villagerViewer.ID)
	if hasKey(vNight.Info, "idiot_revealed") {
		t.Fatalf("idiot_revealed event should reset at round boundary")
	}
	if pv := viewOfPlayer(t, vNight, idiot.ID); pv.Role != werewolf.RoleIdiot {
		t.Fatalf("idiot identity must stay public after the reveal round, got %q", pv.Role)
	}

	advanceTo(t, rs, s, werewolf.PhaseVote)
	applyErr(t, rs, s, engine.Action{ActorID: idiot.ID, Type: werewolf.ActionVote, TargetID: byRole(s, werewolf.RoleWolf)[0].ID}, engine.ErrForbidden)
	for _, p := range s.AlivePlayers() {
		if p.ID == idiot.ID {
			continue
		}
		applyOK(t, rs, s, engine.Action{ActorID: p.ID, Type: werewolf.ActionVote, TargetID: idiot.ID})
	}
	rs.Advance(s) // Vote -> idiot dies -> last words
	if s.Phase != werewolf.PhaseLastWords {
		t.Fatalf("phase = %q, want last_words after second exile", s.Phase)
	}
	if idiot.Alive {
		t.Fatalf("already revealed idiot must die on the second exile")
	}
	rs.Advance(s) // -> check_winner
	if w, done := rs.CheckWinner(s); !done || w != werewolf.FactionWolf {
		t.Fatalf("CheckWinner = (%q,%v), want wolf/true (the only god is dead)", w, done)
	}
}

func TestIdiot_KilledAtNightDiesWithoutReveal(t *testing.T) {
	s, rs := mustStart(t, 6, board(1, 0, 0, 0, 1, 4), 18)
	idiot := byRole(s, werewolf.RoleIdiot)[0]
	wolf := byRole(s, werewolf.RoleWolf)[0]
	viewer := byRole(s, werewolf.RoleVillager)[0]

	applyOK(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionWolfKill, TargetID: idiot.ID})
	rs.Advance(s) // Announce
	if idiot.Alive {
		t.Fatalf("night-killed idiot dies directly")
	}
	v := rs.Project(s, viewer.ID)
	if hasKey(v.Info, "idiot_revealed") {
		t.Fatalf("idiot killed at night must not reveal")
	}
	if pv := viewOfPlayer(t, v, idiot.ID); pv.Role != "" {
		t.Fatalf("dead idiot role must stay hidden before finish, got %q", pv.Role)
	}
	advanceTo(t, rs, s, werewolf.PhaseCheckWinner)
	if w, done := rs.CheckWinner(s); !done || w != werewolf.FactionWolf {
		t.Fatalf("CheckWinner = (%q,%v), want wolf/true (only god dead)", w, done)
	}
}

func TestVote_TiePKRunoffEliminatesWolf(t *testing.T) {
	s, rs := mustStart(t, 6, villagersOnly(1, 5), 19)
	wolf := byRole(s, werewolf.RoleWolf)[0]
	villagers := byRole(s, werewolf.RoleVillager)
	advanceTo(t, rs, s, werewolf.PhaseVote)

	// Tie 2-2 between wolf and villagers[0].
	applyOK(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionVote, TargetID: villagers[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: villagers[1].ID, Type: werewolf.ActionVote, TargetID: wolf.ID})
	applyOK(t, rs, s, engine.Action{ActorID: villagers[2].ID, Type: werewolf.ActionVote, TargetID: wolf.ID})
	applyOK(t, rs, s, engine.Action{ActorID: villagers[3].ID, Type: werewolf.ActionVote, TargetID: villagers[0].ID})

	if got := rs.Advance(s); got != werewolf.PhaseVotePK {
		t.Fatalf("tied vote must enter vote_pk, got %q", got)
	}
	wantCandidates := []string{villagers[0].ID, wolf.ID}
	sort.Strings(wantCandidates)
	if got := infoStrings(rs.Project(s, villagers[0].ID), "pk_candidates"); !reflect.DeepEqual(got, wantCandidates) {
		t.Fatalf("pk_candidates = %v, want %v", got, wantCandidates)
	}

	applyErr(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionVote, TargetID: villagers[0].ID}, engine.ErrForbidden)
	applyErr(t, rs, s, engine.Action{ActorID: villagers[1].ID, Type: werewolf.ActionVote, TargetID: villagers[2].ID}, engine.ErrInvalidTarget)

	// Non-candidates vote: wolf gets 3, villagers[0] gets 1 -> wolf exiled.
	applyOK(t, rs, s, engine.Action{ActorID: villagers[1].ID, Type: werewolf.ActionVote, TargetID: wolf.ID})
	applyOK(t, rs, s, engine.Action{ActorID: villagers[2].ID, Type: werewolf.ActionVote, TargetID: wolf.ID})
	applyOK(t, rs, s, engine.Action{ActorID: villagers[3].ID, Type: werewolf.ActionVote, TargetID: wolf.ID})
	applyOK(t, rs, s, engine.Action{ActorID: villagers[4].ID, Type: werewolf.ActionVote, TargetID: villagers[0].ID})

	if got := rs.Advance(s); got != werewolf.PhaseLastWords {
		t.Fatalf("runoff elimination should enter last_words, got %q", got)
	}
	if wolf.Alive {
		t.Fatalf("wolf should be exiled")
	}
	if got := rs.Advance(s); got != werewolf.PhaseCheckWinner {
		t.Fatalf("Advance = %q, want check_winner", got)
	}
	if w, done := rs.CheckWinner(s); !done || w != werewolf.FactionGood {
		t.Fatalf("CheckWinner = (%q,%v), want good/true", w, done)
	}
}

func TestVote_TiePKSecondTieEliminatesNobody(t *testing.T) {
	s, rs := mustStart(t, 6, villagersOnly(1, 5), 19)
	wolf := byRole(s, werewolf.RoleWolf)[0]
	villagers := byRole(s, werewolf.RoleVillager)
	advanceTo(t, rs, s, werewolf.PhaseVote)

	applyOK(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionVote, TargetID: villagers[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: villagers[1].ID, Type: werewolf.ActionVote, TargetID: wolf.ID})
	applyOK(t, rs, s, engine.Action{ActorID: villagers[2].ID, Type: werewolf.ActionVote, TargetID: wolf.ID})
	applyOK(t, rs, s, engine.Action{ActorID: villagers[3].ID, Type: werewolf.ActionVote, TargetID: villagers[0].ID})
	rs.Advance(s) // -> vote_pk

	// 1-1 in the runoff -> nobody eliminated.
	applyOK(t, rs, s, engine.Action{ActorID: villagers[1].ID, Type: werewolf.ActionVote, TargetID: wolf.ID})
	applyOK(t, rs, s, engine.Action{ActorID: villagers[2].ID, Type: werewolf.ActionVote, TargetID: villagers[0].ID})

	if got := rs.Advance(s); got != werewolf.PhaseCheckWinner {
		t.Fatalf("second tie must go to check_winner, got %q", got)
	}
	if !wolf.Alive || !villagers[0].Alive {
		t.Fatalf("second tie must eliminate nobody")
	}
	v := rs.Project(s, wolf.ID)
	if hasKey(v.Info, "vote_victim") || hasKey(v.Info, "pk_candidates") {
		t.Fatalf("unexpected vote_victim/pk_candidates: %v", v.Info)
	}
	if _, done := rs.CheckWinner(s); done {
		t.Fatalf("game must continue after a second tie")
	}
	rs.Advance(s)
	if s.Phase != werewolf.PhaseNight || s.Round != 2 {
		t.Fatalf("expected night round 2, got round=%d phase=%q", s.Round, s.Phase)
	}
}

func TestWinner_SlaughterSide(t *testing.T) {
	t.Run("all gods dead -> wolves win", func(t *testing.T) {
		s, rs := mustStart(t, 6, board(2, 1, 0, 0, 0, 3), 21)
		wolves := byRole(s, werewolf.RoleWolf)
		seer := byRole(s, werewolf.RoleSeer)[0]
		for _, w := range wolves {
			applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: seer.ID})
		}
		rs.Advance(s)
		advanceTo(t, rs, s, werewolf.PhaseCheckWinner)
		if w, done := rs.CheckWinner(s); !done || w != werewolf.FactionWolf {
			t.Fatalf("CheckWinner = (%q,%v), want wolf/true", w, done)
		}
		if got := rs.Advance(s); got != werewolf.PhaseFinished || s.Winner != werewolf.FactionWolf {
			t.Fatalf("Advance = %q winner=%q", got, s.Winner)
		}
	})

	t.Run("all villagers dead -> wolves win", func(t *testing.T) {
		s, rs := mustStart(t, 6, board(2, 1, 1, 1, 0, 1), 22)
		wolves := byRole(s, werewolf.RoleWolf)
		villager := byRole(s, werewolf.RoleVillager)[0]
		for _, w := range wolves {
			applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: villager.ID})
		}
		rs.Advance(s)
		advanceTo(t, rs, s, werewolf.PhaseCheckWinner)
		if w, done := rs.CheckWinner(s); !done || w != werewolf.FactionWolf {
			t.Fatalf("CheckWinner = (%q,%v), want wolf/true even though gods live", w, done)
		}
	})

	t.Run("all wolves dead -> good wins", func(t *testing.T) {
		s, rs := mustStart(t, 6, villagersOnly(1, 5), 23)
		wolf := byRole(s, werewolf.RoleWolf)[0]
		advanceTo(t, rs, s, werewolf.PhaseVote)
		for _, p := range s.AlivePlayers() {
			if p.ID == wolf.ID {
				continue
			}
			applyOK(t, rs, s, engine.Action{ActorID: p.ID, Type: werewolf.ActionVote, TargetID: wolf.ID})
		}
		applyOK(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionVote, TargetID: byRole(s, werewolf.RoleVillager)[0].ID})
		if got := rs.Advance(s); got != werewolf.PhaseLastWords {
			t.Fatalf("Advance = %q, want last_words", got)
		}
		if got := rs.Advance(s); got != werewolf.PhaseCheckWinner {
			t.Fatalf("Advance = %q, want check_winner", got)
		}
		if w, done := rs.CheckWinner(s); !done || w != werewolf.FactionGood {
			t.Fatalf("CheckWinner = (%q,%v), want good/true", w, done)
		}
		if got := rs.Advance(s); got != werewolf.PhaseFinished || s.Winner != werewolf.FactionGood {
			t.Fatalf("Advance = %q winner=%q", got, s.Winner)
		}
	})
}

func TestWolf_SelfKnifeAllowed(t *testing.T) {
	s, rs := mustStart(t, 6, villagersOnly(1, 5), 24)
	wolf := byRole(s, werewolf.RoleWolf)[0]

	applyOK(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionWolfKill, TargetID: wolf.ID})
	rs.Advance(s)
	if wolf.Alive {
		t.Fatalf("self-knifed wolf should be dead")
	}
	if w, done := rs.CheckWinner(s); !done || w != werewolf.FactionGood {
		t.Fatalf("CheckWinner = (%q,%v), want good/true", w, done)
	}
}
