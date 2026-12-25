package werewolf_test

import (
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/werewolf"
)

func TestProject_StandardBoardVisibility(t *testing.T) {
	s, rs := standard(t, 51)
	wolves := byRole(s, werewolf.RoleWolf)
	seer := byRole(s, werewolf.RoleSeer)[0]
	witch := byRole(s, werewolf.RoleWitch)[0]
	hunter := byRole(s, werewolf.RoleHunter)[0]
	villager := byRole(s, werewolf.RoleVillager)[0]

	// Villager: sees only their own role and no private keys.
	v := rs.Project(s, villager.ID)
	if v.Channel != engine.ChannelPublic || v.Viewer.Role != werewolf.RoleVillager {
		t.Fatalf("villager channel=%q viewer=%+v", v.Channel, v.Viewer)
	}
	for _, pv := range v.Players {
		if pv.ID == villager.ID {
			if pv.Role != werewolf.RoleVillager {
				t.Fatalf("own role = %q, want villager", pv.Role)
			}
		} else if pv.Role != "" {
			t.Fatalf("villager must not see role of %q, got %q", pv.ID, pv.Role)
		}
	}
	for _, key := range []string{"teammates", "checks", "antidote_left", "poison_left", "wolf_target", "can_shoot"} {
		if hasKey(v.Private, key) {
			t.Fatalf("villager view leaked private key %q", key)
		}
	}

	// Wolf: mafia channel, sees all four wolves, nobody else.
	wv := rs.Project(s, wolves[0].ID)
	if wv.Channel != engine.ChannelMafia {
		t.Fatalf("wolf channel = %q, want mafia", wv.Channel)
	}
	mates := teammatesOf(wv)
	if len(mates) != len(wolves)-1 {
		t.Fatalf("teammates = %v, want %d other wolves", mates, len(wolves)-1)
	}
	for _, pv := range wv.Players {
		if pv.Role == werewolf.RoleWolf {
			if pv.ID != wolves[0].ID && !containsString(mates, pv.ID) {
				t.Fatalf("teammate %q not listed in teammates %v", pv.ID, mates)
			}
			continue
		}
		if pv.Role != "" {
			t.Fatalf("non-wolf %q role leaked as %q", pv.ID, pv.Role)
		}
	}

	// Seer: starts with an empty checks map.
	sv := rs.Project(s, seer.ID)
	if checks := checksOf(sv); len(checks) != 0 {
		t.Fatalf("initial seer checks = %v, want empty", checks)
	}

	// Witch: potion flags visible.
	wcv := rs.Project(s, witch.ID)
	if !antidoteLeft(t, wcv) || !poisonLeft(t, wcv) {
		t.Fatalf("witch potions should start available")
	}

	// Hunter: cannot shoot outside hunter_shoot.
	if canShootOf(t, rs.Project(s, hunter.ID)) {
		t.Fatalf("hunter should not be able to shoot at game start")
	}
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func TestProject_WitchSeesWolfTargetOnlyDuringNight(t *testing.T) {
	s, rs := standard(t, 53)
	witch := byRole(s, werewolf.RoleWitch)[0]
	victim := byRole(s, werewolf.RoleVillager)[0]

	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: victim.ID})
	}
	if got, ok := wolfTargetOf(rs.Project(s, witch.ID)); !ok || got != victim.ID {
		t.Fatalf("witch wolf_target = (%q,%v), want %q", got, ok, victim.ID)
	}
	if hasKey(rs.Project(s, victim.ID).Private, "wolf_target") {
		t.Fatalf("non-witch viewers must not see wolf_target")
	}
	rs.Advance(s) // Announce
	if _, ok := wolfTargetOf(rs.Project(s, witch.ID)); ok {
		t.Fatalf("wolf_target must only be exposed during the night phase")
	}
}

func TestProject_DeadViewerStillGetsView(t *testing.T) {
	s, rs := standard(t, 55)
	victim := byRole(s, werewolf.RoleVillager)[0]

	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: victim.ID})
	}
	rs.Advance(s)

	v := rs.Project(s, victim.ID)
	if v.Viewer.Alive || v.Viewer.Role != werewolf.RoleVillager {
		t.Fatalf("dead viewer = %+v", v.Viewer)
	}
	if pv := viewOfPlayer(t, v, victim.ID); pv.Alive {
		t.Fatalf("dead player should be listed as dead")
	}
}

func TestProject_UnknownViewerGetsPublicOnly(t *testing.T) {
	s, rs := standard(t, 57)
	victim := byRole(s, werewolf.RoleVillager)[0]

	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: victim.ID})
	}
	rs.Advance(s)

	v := rs.Project(s, "ghost")
	if v.ViewerID != "ghost" || v.Viewer.ID != "" || v.Channel != engine.ChannelPublic {
		t.Fatalf("unknown viewer = %+v id=%q channel=%q", v.Viewer, v.ViewerID, v.Channel)
	}
	for _, pv := range v.Players {
		if pv.Role != "" {
			t.Fatalf("unknown viewer must not see roles, got %q for %q", pv.Role, pv.ID)
		}
	}
	if len(v.Private) != 0 {
		t.Fatalf("unknown viewer must not see private info: %v", v.Private)
	}
	if got := infoStrings(v, "night_deaths"); len(got) != 1 || got[0] != victim.ID {
		t.Fatalf("public night_deaths = %v, want [%s]", got, victim.ID)
	}
}

func TestProject_RevealsAllRolesOnlyWhenFinished(t *testing.T) {
	s, rs := mustStart(t, 6, villagersOnly(1, 5), 59)
	wolf := byRole(s, werewolf.RoleWolf)[0]
	viewer := byRole(s, werewolf.RoleVillager)[0]
	advanceTo(t, rs, s, werewolf.PhaseVote)

	for _, p := range s.AlivePlayers() {
		if p.ID == wolf.ID {
			continue
		}
		applyOK(t, rs, s, engine.Action{ActorID: p.ID, Type: werewolf.ActionVote, TargetID: wolf.ID})
	}
	applyOK(t, rs, s, engine.Action{ActorID: wolf.ID, Type: werewolf.ActionVote, TargetID: viewer.ID})
	rs.Advance(s) // Vote -> LastWords
	rs.Advance(s) // LastWords -> CheckWinner

	v := rs.Project(s, viewer.ID)
	if v.Finished || v.Winner != werewolf.FactionGood {
		t.Fatalf("check_winner view finished=%v winner=%q", v.Finished, v.Winner)
	}
	if pv := viewOfPlayer(t, v, wolf.ID); pv.Role != "" {
		t.Fatalf("roles must stay hidden before finished, wolf leaked as %q", pv.Role)
	}

	rs.Advance(s) // CheckWinner -> Finished
	v = rs.Project(s, viewer.ID)
	if !v.Finished || v.Winner != werewolf.FactionGood {
		t.Fatalf("finished view finished=%v winner=%q", v.Finished, v.Winner)
	}
	for _, pv := range v.Players {
		if pv.Role == "" {
			t.Fatalf("all roles must be revealed after finished, %q is empty", pv.ID)
		}
	}
}

func TestProject_PrivateCollectionsAreCopies(t *testing.T) {
	s, rs := standard(t, 61)
	seer := byRole(s, werewolf.RoleSeer)[0]
	wolf := byRole(s, werewolf.RoleWolf)[0]
	victim := byRole(s, werewolf.RoleVillager)[0]
	other := byRole(s, werewolf.RoleWolf)[1]

	applyOK(t, rs, s, engine.Action{ActorID: seer.ID, Type: werewolf.ActionSeerCheck, TargetID: other.ID})
	for _, w := range byRole(s, werewolf.RoleWolf) {
		applyOK(t, rs, s, engine.Action{ActorID: w.ID, Type: werewolf.ActionWolfKill, TargetID: victim.ID})
	}
	rs.Advance(s) // Announce

	checks := checksOf(rs.Project(s, seer.ID))
	checks["injected"] = true
	checks[other.ID] = false
	if again := checksOf(rs.Project(s, seer.ID)); again["injected"] || !again[other.ID] {
		t.Fatalf("mutating projected seer checks leaked into state: %v", again)
	}

	mates := teammatesOf(rs.Project(s, wolf.ID))
	original := mates[0]
	mates[0] = "hacked"
	if again := teammatesOf(rs.Project(s, wolf.ID)); again[0] != original {
		t.Fatalf("mutating projected teammates leaked into state: %v", again)
	}

	deaths := infoStrings(rs.Project(s, wolf.ID), "night_deaths")
	deaths[0] = "hacked"
	if again := infoStrings(rs.Project(s, wolf.ID), "night_deaths"); again[0] != victim.ID {
		t.Fatalf("mutating projected info slice leaked into state: %v", again)
	}
}

func TestProject_RoleVisibilityInvariant(t *testing.T) {
	s, rs := standard(t, 63)
	wolfCount := len(byRole(s, werewolf.RoleWolf))

	for _, viewer := range s.Players {
		v := rs.Project(s, viewer.ID)
		visible := 0
		for _, pv := range v.Players {
			if pv.Role != "" {
				visible++
				if pv.Role != viewer.Role && viewer.Role != werewolf.RoleWolf {
					t.Fatalf("viewer %q (%s) sees unexpected role %q of %q", viewer.ID, viewer.Role, pv.Role, pv.ID)
				}
			}
		}
		want := 1
		if viewer.Role == werewolf.RoleWolf {
			want = wolfCount
		}
		if visible != want {
			t.Fatalf("viewer %q (%s) sees %d roles, want %d", viewer.ID, viewer.Role, visible, want)
		}
	}
}
