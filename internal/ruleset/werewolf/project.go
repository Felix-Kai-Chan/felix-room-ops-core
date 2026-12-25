package werewolf

import "felix-room-ops-core/internal/engine"

// Project builds the view visible to viewerID. This is the single place
// where role visibility and private intel are decided.
func (r *RuleSet) Project(s *engine.State, viewerID string) engine.View {
	d, _ := s.Data.(*stateData)

	v := engine.View{
		RoomID:   s.RoomID,
		RuleSet:  Name,
		Phase:    s.Phase,
		Round:    s.Round,
		Finished: s.Finished,
		Winner:   s.Winner,
		ViewerID: viewerID,
		Channel:  engine.ChannelPublic,
		Info:     map[string]any{},
		Private:  map[string]any{},
	}
	if w, done := r.CheckWinner(s); done {
		v.Winner = w
	}

	viewer, viewerExists := s.Player(viewerID)
	revealAll := s.Finished

	v.Players = make([]engine.PlayerView, 0, len(s.Players))
	for _, p := range s.Players {
		pv := engine.PlayerView{ID: p.ID, Seat: p.Seat, Alive: p.Alive}
		switch {
		case revealAll || p.ID == viewerID:
			pv.Role = p.Role
		case viewerExists && viewer.Role == RoleWolf && p.Role == RoleWolf:
			pv.Role = p.Role
		case d != nil && d.IdiotRevealed[p.ID]:
			// A flipped idiot is public information.
			pv.Role = RoleIdiot
		}
		v.Players = append(v.Players, pv)
	}

	if viewerExists {
		v.Viewer = engine.PlayerView{ID: viewer.ID, Seat: viewer.Seat, Alive: viewer.Alive, Role: viewer.Role}
		switch viewer.Role {
		case RoleWolf:
			v.Channel = engine.ChannelMafia
			teammates := make([]string, 0, 1)
			for _, p := range s.Players {
				if p.Role == RoleWolf && p.ID != viewerID {
					teammates = append(teammates, p.ID)
				}
			}
			v.Private["teammates"] = teammates
		case RoleSeer:
			if d != nil {
				checks := make(map[string]bool, len(d.Checks[viewerID]))
				for target, isWolf := range d.Checks[viewerID] {
					checks[target] = isWolf
				}
				v.Private["checks"] = checks
			}
		case RoleWitch:
			if d != nil {
				v.Private["antidote_left"] = !d.AntidoteUsed
				v.Private["poison_left"] = !d.PoisonUsed
				if s.Phase == PhaseNight {
					if wt := wolfTargetNow(s, d); wt != "" {
						v.Private["wolf_target"] = wt
					}
				}
			}
		case RoleHunter:
			canShoot := false
			if d != nil {
				canShoot = s.Phase == PhaseHunterShoot && d.PendingHunterID == viewerID
			}
			v.Private["can_shoot"] = canShoot
		}
	}

	if d != nil {
		if len(d.NightDeaths) > 0 {
			v.Info["night_deaths"] = append([]string(nil), d.NightDeaths...)
		}
		if d.VoteVictim != "" {
			v.Info["vote_victim"] = d.VoteVictim
		}
		if len(d.PKCandidates) > 0 {
			v.Info["pk_candidates"] = append([]string(nil), d.PKCandidates...)
		}
		if d.HunterShotVictim != "" {
			v.Info["hunter_shot"] = d.HunterShotVictim
		}
		if d.LastRevealedIdiot != "" {
			v.Info["idiot_revealed"] = d.LastRevealedIdiot
		}
	}
	return v
}
