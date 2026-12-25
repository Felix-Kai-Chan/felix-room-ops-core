package killer3_test

import (
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/killer3"
)

func TestProject_CivilianSeesOnlyOwnRole(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 1, "doctors": 1, "snipers": 1}, 51)
	civ := byRole(s, killer3.RoleCivilian)[0]

	v := rs.Project(s, civ.ID)
	if v.ViewerID != civ.ID || v.Viewer.Role != killer3.RoleCivilian || v.Channel != engine.ChannelPublic {
		t.Fatalf("viewer=%+v channel=%q", v.Viewer, v.Channel)
	}
	for _, pv := range v.Players {
		if pv.ID == civ.ID {
			if pv.Role != killer3.RoleCivilian {
				t.Fatalf("own role = %q, want civilian", pv.Role)
			}
		} else if pv.Role != "" {
			t.Fatalf("civilian must not see role of %q, got %q", pv.ID, pv.Role)
		}
	}
	for _, key := range []string{"teammates", "checks", "empty_shots", "bullets_left"} {
		if hasKey(v.Private, key) {
			t.Fatalf("civilian view leaked private key %q", key)
		}
	}
}

func TestProject_KillerSeesTeammates(t *testing.T) {
	s, rs := mustStart(t, 6, simpleBoard(2, 1), 53)
	killers := byRole(s, killer3.RoleKiller)
	viewer := killers[0]

	v := rs.Project(s, viewer.ID)
	if v.Channel != engine.ChannelMafia {
		t.Fatalf("channel = %q, want mafia", v.Channel)
	}
	mates := teammatesOf(v)
	if len(mates) != 1 || mates[0] != killers[1].ID {
		t.Fatalf("teammates = %v, want [%s]", mates, killers[1].ID)
	}
	for _, pv := range v.Players {
		if pv.ID == killers[0].ID || pv.ID == killers[1].ID {
			if pv.Role != killer3.RoleKiller {
				t.Fatalf("killer %q role should be visible as killer, got %q", pv.ID, pv.Role)
			}
		} else if pv.Role != "" {
			t.Fatalf("non-killer %q role leaked as %q", pv.ID, pv.Role)
		}
	}
}

func TestProject_PoliceSeesSharedChecks(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 2, "doctors": 0, "snipers": 0}, 59)
	polices := byRole(s, killer3.RolePolice)
	killer := byRole(s, killer3.RoleKiller)[0]
	civ := byRole(s, killer3.RoleCivilian)[0]

	for _, p := range polices {
		applyOK(t, rs, s, engine.Action{ActorID: p.ID, Type: killer3.ActionPoliceCheck, TargetID: killer.ID})
	}
	rs.Advance(s) // Announce

	for _, p := range polices {
		checks := checksOf(rs.Project(s, p.ID))
		if len(checks) != 1 || !checks[killer.ID] {
			t.Fatalf("police %s checks = %v, want {%s: true}", p.ID, checks, killer.ID)
		}
	}
	for _, outsider := range []string{killer.ID, civ.ID} {
		if hasKey(rs.Project(s, outsider).Private, "checks") {
			t.Fatalf("viewer %q must not see police checks", outsider)
		}
	}
}

func TestProject_DoctorSeesEmptyShots(t *testing.T) {
	s, rs := mustStart(t, 5, map[string]int{"killers": 1, "polices": 0, "doctors": 1, "snipers": 0}, 61)
	doctor := byRole(s, killer3.RoleDoctor)[0]
	civ := byRole(s, killer3.RoleCivilian)[0]

	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: civ.ID})
	rs.Advance(s)
	if shots := emptyShotsOf(rs.Project(s, doctor.ID)); shots[civ.ID] != 1 {
		t.Fatalf("doctor empty_shots = %v, want {%s: 1}", shots, civ.ID)
	}
	if hasKey(rs.Project(s, civ.ID).Private, "empty_shots") {
		t.Fatalf("civilian must not see empty_shots")
	}
}

func TestProject_SniperSeesBullets(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 0, "doctors": 0, "snipers": 1}, 67)
	sniper := byRole(s, killer3.RoleSniper)[0]
	civ := byRole(s, killer3.RoleCivilian)[0]

	if got := bulletsOf(t, rs.Project(s, sniper.ID)); got != 2 {
		t.Fatalf("initial bullets = %d, want 2", got)
	}
	applyOK(t, rs, s, engine.Action{ActorID: sniper.ID, Type: killer3.ActionSniperShoot, TargetID: civ.ID})
	rs.Advance(s)
	if got := bulletsOf(t, rs.Project(s, sniper.ID)); got != 1 {
		t.Fatalf("bullets after shot = %d, want 1", got)
	}
	if hasKey(rs.Project(s, civ.ID).Private, "bullets_left") {
		t.Fatalf("civilian must not see sniper bullets")
	}
}

func TestProject_DeadViewerStillGetsView(t *testing.T) {
	s, rs := mustStart(t, 4, simpleBoard(1, 0), 71)
	killer := byRole(s, killer3.RoleKiller)[0]
	victim := byRole(s, killer3.RoleCivilian)[0]

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: victim.ID})
	rs.Advance(s)
	v := rs.Project(s, victim.ID)
	if v.Viewer.Alive || v.Viewer.Role != killer3.RoleCivilian {
		t.Fatalf("dead viewer = %+v", v.Viewer)
	}
	if pv := viewOfPlayer(t, v, victim.ID); pv.Alive {
		t.Fatalf("dead player should be listed as dead")
	}
}

func TestProject_UnknownViewerGetsPublicOnly(t *testing.T) {
	s, rs := mustStart(t, 4, simpleBoard(1, 0), 73)
	killer := byRole(s, killer3.RoleKiller)[0]
	victim := byRole(s, killer3.RoleCivilian)[0]

	applyOK(t, rs, s, engine.Action{ActorID: killer.ID, Type: killer3.ActionNightKill, TargetID: victim.ID})
	rs.Advance(s)

	v := rs.Project(s, "ghost")
	if v.ViewerID != "ghost" || v.Viewer.ID != "" || v.Channel != engine.ChannelPublic {
		t.Fatalf("viewer=%+v id=%q channel=%q", v.Viewer, v.ViewerID, v.Channel)
	}
	for _, pv := range v.Players {
		if pv.Role != "" {
			t.Fatalf("unknown viewer must not see any role, got %q for %q", pv.Role, pv.ID)
		}
	}
	if len(v.Private) != 0 {
		t.Fatalf("unknown viewer must not get private info: %v", v.Private)
	}
	if got := infoStrings(v, "night_deaths"); len(got) != 1 || got[0] != victim.ID {
		t.Fatalf("public night_deaths = %v, want [%s]", got, victim.ID)
	}
}

func TestProject_RevealsAllRolesOnlyWhenFinished(t *testing.T) {
	s, rs := mustStart(t, 4, simpleBoard(1, 0), 79)
	killer := byRole(s, killer3.RoleKiller)[0]
	civs := byRole(s, killer3.RoleCivilian)
	viewer := civs[0].ID
	advanceTo(t, rs, s, killer3.PhaseVote)

	for _, p := range s.AlivePlayers() {
		if p.ID == killer.ID {
			continue
		}
		applyOK(t, rs, s, engine.Action{ActorID: p.ID, Type: killer3.ActionVote, TargetID: killer.ID})
	}
	rs.Advance(s) // Vote -> LastWords
	if hasKey(rs.Project(s, viewer).Info, "vote_victim") == false {
		t.Fatalf("vote_victim should be public after the vote")
	}
	rs.Advance(s) // LastWords -> CheckWinner
	v := rs.Project(s, viewer)
	if v.Finished || v.Winner != killer3.FactionVillage {
		t.Fatalf("check_winner view finished=%v winner=%q", v.Finished, v.Winner)
	}
	for _, pv := range v.Players {
		if pv.ID == viewer {
			continue
		}
		if pv.Role != "" {
			t.Fatalf("roles must stay hidden before finished, %q leaked as %q", pv.ID, pv.Role)
		}
	}

	rs.Advance(s) // CheckWinner -> Finished
	v = rs.Project(s, viewer)
	if !v.Finished || v.Winner != killer3.FactionVillage {
		t.Fatalf("finished view finished=%v winner=%q", v.Finished, v.Winner)
	}
	for _, pv := range v.Players {
		if pv.Role == "" {
			t.Fatalf("all roles must be revealed after finished, %q is empty", pv.ID)
		}
	}
}

func TestProject_PrivateCollectionsAreCopies(t *testing.T) {
	s, rs := mustStart(t, 6, map[string]int{"killers": 1, "polices": 2, "doctors": 1, "snipers": 0}, 83)
	killer := byRole(s, killer3.RoleKiller)[0]
	police := byRole(s, killer3.RolePolice)[0]
	doctor := byRole(s, killer3.RoleDoctor)[0]
	civ := byRole(s, killer3.RoleCivilian)[0]

	applyOK(t, rs, s, engine.Action{ActorID: police.ID, Type: killer3.ActionPoliceCheck, TargetID: killer.ID})
	applyOK(t, rs, s, engine.Action{ActorID: doctor.ID, Type: killer3.ActionDoctorHeal, TargetID: civ.ID})
	rs.Advance(s)

	checks := checksOf(rs.Project(s, police.ID))
	checks[killer.ID] = false
	checks["injected"] = true
	if recheck := checksOf(rs.Project(s, police.ID)); !recheck[killer.ID] || recheck["injected"] {
		t.Fatalf("mutating a projected checks map leaked into state: %v", recheck)
	}

	shots := emptyShotsOf(rs.Project(s, doctor.ID))
	shots[civ.ID] = 99
	if reshots := emptyShotsOf(rs.Project(s, doctor.ID)); reshots[civ.ID] != 1 {
		t.Fatalf("mutating a projected empty_shots map leaked into state: %v", reshots)
	}
}

func TestProject_TeammatesSliceIsCopy(t *testing.T) {
	s, rs := mustStart(t, 6, simpleBoard(2, 1), 83)
	killer := byRole(s, killer3.RoleKiller)[0]

	mates := teammatesOf(rs.Project(s, killer.ID))
	if len(mates) != 1 {
		t.Fatalf("teammates = %v, want exactly one", mates)
	}
	original := mates[0]
	mates[0] = "hacked"
	if again := teammatesOf(rs.Project(s, killer.ID)); again[0] != original {
		t.Fatalf("mutating a projected teammates slice leaked into state: %v", again)
	}
}

func TestProject_RoleVisibilityInvariant(t *testing.T) {
	s, rs := mustStart(t, 16, killer3.Preset16(), 89)
	killerCount := len(byRole(s, killer3.RoleKiller))

	for _, viewer := range s.Players {
		v := rs.Project(s, viewer.ID)
		visible := 0
		for _, pv := range v.Players {
			if pv.Role != "" {
				visible++
				if pv.Role != viewer.Role && viewer.Role != killer3.RoleKiller {
					t.Fatalf("viewer %q (%s) sees unexpected role %q of %q", viewer.ID, viewer.Role, pv.Role, pv.ID)
				}
			}
		}
		want := 1
		if viewer.Role == killer3.RoleKiller {
			want = killerCount
		}
		if visible != want {
			t.Fatalf("viewer %q (%s) sees %d roles, want %d", viewer.ID, viewer.Role, visible, want)
		}
	}
}
