package werewolf_test

import (
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/werewolf"
)

func TestApply_UnknownActionRejected(t *testing.T) {
	s, rs := standard(t, 1)
	applyErr(t, rs, s, engine.Action{ActorID: s.Players[0].ID, Type: "teleport", TargetID: s.Players[1].ID}, engine.ErrUnknownAction)
}

func TestApply_UnknownActorRejected(t *testing.T) {
	s, rs := standard(t, 1)
	applyErr(t, rs, s, engine.Action{ActorID: "ghost", Type: werewolf.ActionWolfKill, TargetID: s.Players[0].ID}, engine.ErrActorNotInGame)
}

func TestApply_WrongPhaseRejected(t *testing.T) {
	s, rs := standard(t, 1)
	wolf := byRole(s, werewolf.RoleWolf)[0]
	victim := byRole(s, werewolf.RoleVillager)[0]

	applyErr(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionVote, TargetID: victim.ID}, engine.ErrWrongPhase)
	applyErr(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionHunterShoot, TargetID: victim.ID}, engine.ErrWrongPhase)

	rs.Advance(s) // Announce
	applyErr(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionWolfKill, TargetID: victim.ID}, engine.ErrWrongPhase)
	applyErr(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionVote, TargetID: victim.ID}, engine.ErrWrongPhase)

	advanceTo(t, rs, s, werewolf.PhaseVote)
	applyErr(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionWolfKill, TargetID: victim.ID}, engine.ErrWrongPhase)
}

func TestApply_ForbiddenRolesRejected(t *testing.T) {
	s, rs := standard(t, 11)
	wolf := byRole(s, werewolf.RoleWolf)[0]
	seer := byRole(s, werewolf.RoleSeer)[0]
	witch := byRole(s, werewolf.RoleWitch)[0]
	hunter := byRole(s, werewolf.RoleHunter)[0]
	idiot := byRole(s, werewolf.RoleIdiot)[0]
	target := byRole(s, werewolf.RoleVillager)[1]

	tests := []struct {
		name string
		act  engine.Action
	}{
		{"villager wolf_kill", engine.Action{ActorID: target.ID, Type: werewolf.ActionWolfKill, TargetID: wolf.ID}},
		{"villager seer_check", engine.Action{ActorID: target.ID, Type: werewolf.ActionSeerCheck, TargetID: wolf.ID}},
		{"villager witch_save", engine.Action{ActorID: target.ID, Type: werewolf.ActionWitchSave, TargetID: wolf.ID}},
		{"villager witch_poison", engine.Action{ActorID: target.ID, Type: werewolf.ActionWitchPoison, TargetID: wolf.ID}},
		{"wolf seer_check", engine.Action{ActorID: wolf.ID, Type: werewolf.ActionSeerCheck, TargetID: target.ID}},
		{"wolf witch_save", engine.Action{ActorID: wolf.ID, Type: werewolf.ActionWitchSave, TargetID: target.ID}},
		{"seer wolf_kill", engine.Action{ActorID: seer.ID, Type: werewolf.ActionWolfKill, TargetID: target.ID}},
		{"seer witch_poison", engine.Action{ActorID: seer.ID, Type: werewolf.ActionWitchPoison, TargetID: target.ID}},
		{"witch wolf_kill", engine.Action{ActorID: witch.ID, Type: werewolf.ActionWolfKill, TargetID: target.ID}},
		{"witch seer_check", engine.Action{ActorID: witch.ID, Type: werewolf.ActionSeerCheck, TargetID: target.ID}},
		{"hunter wolf_kill", engine.Action{ActorID: hunter.ID, Type: werewolf.ActionWolfKill, TargetID: target.ID}},
		{"idiot seer_check", engine.Action{ActorID: idiot.ID, Type: werewolf.ActionSeerCheck, TargetID: target.ID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			applyErr(t, rs, s, tt.act, engine.ErrForbidden)
		})
	}
}

func TestApply_InvalidTargetsRejected(t *testing.T) {
	s, rs := standard(t, 11)
	seer := byRole(s, werewolf.RoleSeer)[0]
	witch := byRole(s, werewolf.RoleWitch)[0]
	wolf := byRole(s, werewolf.RoleWolf)[0]

	applyErr(t, rs, s, engine.Action{ActorID: seer.ID, Type: werewolf.ActionSeerCheck, TargetID: seer.ID}, engine.ErrInvalidTarget)
	applyErr(t, rs, s, engine.Action{ActorID: witch.ID, Type: werewolf.ActionWitchPoison, TargetID: witch.ID}, engine.ErrInvalidTarget)
	applyErr(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionWolfKill, TargetID: "nobody"}, engine.ErrInvalidTarget)
	applyErr(t, rs, s, engine.Action{ActorID: seer.ID, Type: werewolf.ActionSeerCheck, TargetID: "nobody"}, engine.ErrInvalidTarget)

	// Vote phase: self-vote, dead target, dead actor.
	s2, rs2 := mustStart(t, 6, villagersOnly(1, 5), 2)
	wolf2 := byRole(s2, werewolf.RoleWolf)[0]
	villagers := byRole(s2, werewolf.RoleVillager)

	applyOK(t, rs2, s2, engine.Action{ActorID: wolf2.ID, Type: werewolf.ActionWolfKill, TargetID: villagers[0].ID})
	rs2.Advance(s2) // Announce
	advanceTo(t, rs2, s2, werewolf.PhaseVote)

	applyErr(t, rs2, s2, engine.Action{ActorID: villagers[1].ID, Type: werewolf.ActionVote, TargetID: villagers[1].ID}, engine.ErrInvalidTarget)
	applyErr(t, rs2, s2, engine.Action{ActorID: villagers[1].ID, Type: werewolf.ActionVote, TargetID: "nobody"}, engine.ErrInvalidTarget)
	applyErr(t, rs2, s2, engine.Action{ActorID: villagers[1].ID, Type: werewolf.ActionVote, TargetID: villagers[0].ID}, engine.ErrInvalidTarget)
	applyErr(t, rs2, s2, engine.Action{ActorID: villagers[0].ID, Type: werewolf.ActionVote, TargetID: wolf2.ID}, engine.ErrActorDead)
}

func TestApply_HunterShootValidations(t *testing.T) {
	s, rs := mustStart(t, 8, board(1, 1, 0, 1, 0, 5), 15)
	hunter := byRole(s, werewolf.RoleHunter)[0]
	wolf := byRole(s, werewolf.RoleWolf)[0]
	villager := byRole(s, werewolf.RoleVillager)[0]

	applyOK(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionWolfKill, TargetID: hunter.ID})
	rs.Advance(s) // Announce
	rs.Advance(s) // -> hunter_shoot

	// Only the pending hunter may shoot.
	applyErr(t, rs, s, engine.Action{ActorID: villager.ID, Type: werewolf.ActionHunterShoot, TargetID: wolf.ID}, engine.ErrForbidden)
	// The hunter is dead, but shooting is allowed if the target is a living player.
	applyErr(t, rs, s, engine.Action{ActorID: hunter.ID, Type: werewolf.ActionHunterShoot, TargetID: "nobody"}, engine.ErrInvalidTarget)
	applyOK(t, rs, s, engine.Action{ActorID: hunter.ID, Type: werewolf.ActionHunterShoot, TargetID: villager.ID})
}

func TestApply_RejectedActionIsNotRecorded(t *testing.T) {
	s, rs := mustStart(t, 6, villagersOnly(1, 5), 2)
	wolf := byRole(s, werewolf.RoleWolf)[0]
	villager := byRole(s, werewolf.RoleVillager)[0]

	applyErr(t, rs, s, engine.Action{ActorID: villager.ID, Type: werewolf.ActionWolfKill, TargetID: wolf.ID}, engine.ErrForbidden)
	rs.Advance(s) // Announce
	if !wolf.Alive || hasKey(rs.Project(s, wolf.ID).Info, "night_deaths") {
		t.Fatalf("a rejected action must not be recorded")
	}
}

func TestApply_EmptyKnifeAllowed(t *testing.T) {
	s, rs := mustStart(t, 6, villagersOnly(1, 5), 2)
	rs.Advance(s) // no wolf vote -> empty knife
	for _, p := range s.Players {
		if !p.Alive {
			t.Fatalf("empty knife must not kill anyone, %q is dead", p.ID)
		}
	}
}
