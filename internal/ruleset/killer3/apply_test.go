package killer3_test

import (
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/killer3"
)

func TestApply_UnknownActionRejected(t *testing.T) {
	s, rs := mustStart(t, 6, simpleBoard(1, 1), 1)
	applyErr(t, rs, s, engine.Action{ActorID: s.Players[0].ID, Type: "teleport", TargetID: s.Players[1].ID}, engine.ErrUnknownAction)
}

func TestApply_UnknownActorRejected(t *testing.T) {
	s, rs := mustStart(t, 6, simpleBoard(1, 1), 1)
	applyErr(t, rs, s, engine.Action{ActorID: "ghost", Type: killer3.ActionNightKill, TargetID: s.Players[0].ID}, engine.ErrActorNotInGame)
}

func TestApply_WrongPhaseRejected(t *testing.T) {
	s, rs := mustStart(t, 6, simpleBoard(1, 1), 1)
	killer := byRole(s, killer3.RoleKiller)[0]
	victim := byRole(s, killer3.RoleCivilian)[0]

	// Night: vote is not allowed.
	applyErr(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionVote, TargetID: victim.ID}, engine.ErrWrongPhase)

	rs.Advance(s) // Announce
	applyErr(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: victim.ID}, engine.ErrWrongPhase)
	applyErr(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionVote, TargetID: victim.ID}, engine.ErrWrongPhase)

	rs.Advance(s) // Speech
	applyErr(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: victim.ID}, engine.ErrWrongPhase)

	rs.Advance(s) // Vote
	applyErr(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: victim.ID}, engine.ErrWrongPhase)

	rs.Advance(s) // CheckWinner
	applyErr(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionVote, TargetID: victim.ID}, engine.ErrWrongPhase)
}

func TestApply_ForbiddenRolesRejected(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 1, "doctors": 1, "snipers": 1}, 11)
	killer := byRole(s, killer3.RoleKiller)[0]
	police := byRole(s, killer3.RolePolice)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]
	sniper := byRole(s, killer3.RoleSniper)[0]
	civ := byRole(s, killer3.RoleCivilian)[0]

	tests := []struct {
		name string
		act  engine.Action
	}{
		{"civilian night_kill", engine.Action{ActorID: civ.ID, Type: killer3.ActionNightKill, TargetID: killer.ID}},
		{"civilian police_check", engine.Action{ActorID: civ.ID, Type: killer3.ActionPoliceCheck, TargetID: killer.ID}},
		{"civilian doctor_heal", engine.Action{ActorID: civ.ID, Type: killer3.ActionDoctorHeal, TargetID: killer.ID}},
		{"civilian sniper_shoot", engine.Action{ActorID: civ.ID, Type: killer3.ActionSniperShoot, TargetID: killer.ID}},
		{"killer police_check", engine.Action{ActorID: killer.ID, Type: killer3.ActionPoliceCheck, TargetID: civ.ID}},
		{"killer doctor_heal", engine.Action{ActorID: killer.ID, Type: killer3.ActionDoctorHeal, TargetID: civ.ID}},
		{"killer sniper_shoot", engine.Action{ActorID: killer.ID, Type: killer3.ActionSniperShoot, TargetID: civ.ID}},
		{"police night_kill", engine.Action{ActorID: police.ID, Type: killer3.ActionNightKill, TargetID: civ.ID}},
		{"police doctor_heal", engine.Action{ActorID: police.ID, Type: killer3.ActionDoctorHeal, TargetID: civ.ID}},
		{"police sniper_shoot", engine.Action{ActorID: police.ID, Type: killer3.ActionSniperShoot, TargetID: civ.ID}},
		{"doctor night_kill", engine.Action{ActorID: doctor.ID, Type: killer3.ActionNightKill, TargetID: civ.ID}},
		{"doctor sniper_shoot", engine.Action{ActorID: doctor.ID, Type: killer3.ActionSniperShoot, TargetID: civ.ID}},
		{"sniper night_kill", engine.Action{ActorID: sniper.ID, Type: killer3.ActionNightKill, TargetID: civ.ID}},
		{"sniper doctor_heal", engine.Action{ActorID: sniper.ID, Type: killer3.ActionDoctorHeal, TargetID: civ.ID}},
		{"sniper police_check", engine.Action{ActorID: sniper.ID, Type: killer3.ActionPoliceCheck, TargetID: civ.ID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			applyErr(t, rs, s, tt.act, engine.ErrForbidden)
		})
	}
}

func TestApply_InvalidTargetsRejected(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 1, "doctors": 1, "snipers": 1}, 11)
	killer := byRole(s, killer3.RoleKiller)[0]
	police := byRole(s, killer3.RolePolice)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]
	sniper := byRole(s, killer3.RoleSniper)[0]

	applyErr(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: "nobody"}, engine.ErrInvalidTarget)
	applyErr(t, rs, s, engine.Action{ActorID: police.ID, Type: killer3.ActionPoliceCheck, TargetID: police.ID}, engine.ErrInvalidTarget)
	applyErr(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: sniper.ID}, engine.ErrInvalidTarget)
	applyErr(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: "nobody"}, engine.ErrInvalidTarget)

	// Vote phase: self-vote, unknown target, dead target and dead actor.
	s2, rs2 := mustStart(t, 4, simpleBoard(1, 0), 2)
	killer2 := byRole(s2, killer3.RoleKiller)[0]
	civs := byRole(s2, killer3.RoleCivilian)
	victim := civs[0]

	applyOK(t, rs2, s2, engine.Action{ActorID: killer2.ID, Type: killer3.ActionNightKill, TargetID: victim.ID})
	rs2.Advance(s2) // Announce
	advanceTo(t, rs2, s2, killer3.PhaseVote)

	applyErr(t, rs2, s2, engine.Action{ActorID: civs[1].ID, Type: killer3.ActionVote, TargetID: civs[1].ID}, engine.ErrInvalidTarget)
	applyErr(t, rs2, s2, engine.Action{ActorID: civs[1].ID, Type: killer3.ActionVote, TargetID: "nobody"}, engine.ErrInvalidTarget)
	applyErr(t, rs2, s2, engine.Action{ActorID: civs[1].ID, Type: killer3.ActionVote, TargetID: victim.ID}, engine.ErrInvalidTarget)
	applyErr(t, rs2, s2, engine.Action{ActorID: victim.ID, Type: killer3.ActionVote, TargetID: killer2.ID}, engine.ErrActorDead)
}

func TestApply_RejectedActionIsNotRecorded(t *testing.T) {
	s, rs := mustStart(t, 4, simpleBoard(1, 0), 2)
	killer := byRole(s, killer3.RoleKiller)[0]
	civ := byRole(s, killer3.RoleCivilian)[0]

	applyErr(t, rs, s, engine.Action{ActorID: civ.ID, Type: killer3.ActionNightKill, TargetID: killer.ID}, engine.ErrForbidden)
	rs.Advance(s) // Announce
	if !killer.Alive || hasKey(rs.Project(s, killer.ID).Info, "night_deaths") {
		t.Fatalf("a rejected action must not be recorded")
	}
}

func TestApply_KillerChoiceOverwritable(t *testing.T) {
	s, rs := mustStart(t, 4, simpleBoard(1, 0), 2)
	killer := byRole(s, killer3.RoleKiller)[0]
	civs := byRole(s, killer3.RoleCivilian)

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: civs[1].ID})
	rs.Advance(s)
	if !civs[0].Alive || civs[1].Alive {
		t.Fatalf("the last submitted choice must win: civ0 alive=%v civ1 alive=%v", civs[0].Alive, civs[1].Alive)
	}
}

func TestApply_VoteChoiceOverwritable(t *testing.T) {
	s, rs := mustStart(t, 4, simpleBoard(1, 0), 2)
	killer := byRole(s, killer3.RoleKiller)[0]
	civs := byRole(s, killer3.RoleCivilian)
	advanceTo(t, rs, s, killer3.PhaseVote)

	// civs[0] switches from killer to civs[1]; final counts: civs[1]=2, killer=1, civs[0]=1.
	applyOK(t, rs, s, engine.Action{ActorID: civs[0].ID, Type: killer3.ActionVote, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[0].ID, Type: killer3.ActionVote, TargetID: civs[1].ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[1].ID, Type: killer3.ActionVote, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: civs[2].ID, Type: killer3.ActionVote, TargetID: civs[1].ID})
	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionVote, TargetID: civs[0].ID})

	rs.Advance(s) // Vote -> LastWords (civs[1] eliminated)
	if s.Phase != killer3.PhaseLastWords {
		t.Fatalf("phase = %q, want last_words", s.Phase)
	}
	if !killer.Alive || civs[1].Alive {
		t.Fatalf("expected civs[1] eliminated and killer alive, got killer alive=%v civs[1] alive=%v", killer.Alive, civs[1].Alive)
	}
}

func TestApply_DoctorAndSniperChoicesOverwritable(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 0, "doctors": 1, "snipers": 1}, 12)
	killer := byRole(s, killer3.RoleKiller)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]
	sniper := byRole(s, killer3.RoleSniper)[0]
	civs := byRole(s, killer3.RoleCivilian)

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: civs[0].ID})
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: civs[1].ID})
	applyOK(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: civs[1].ID})
	applyOK(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: civs[2].ID})

	rs.Advance(s)
	if civs[0].Alive || civs[2].Alive {
		t.Fatalf("knife victim and final sniper target must die: civ0=%v civ2=%v", civs[0].Alive, civs[2].Alive)
	}
	if !civs[1].Alive {
		t.Fatalf("doctor's final heal target should survive")
	}
	if got := bulletsOf(t, rs.Project(s, sniper.ID)); got != 1 {
		t.Fatalf("one shot fired, bullets = %d, want 1", got)
	}
}
