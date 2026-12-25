package killer3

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
		case viewerExists && viewer.Role == RoleKiller && p.Role == RoleKiller:
			pv.Role = p.Role
		}
		v.Players = append(v.Players, pv)
	}

	if viewerExists {
		v.Viewer = engine.PlayerView{ID: viewer.ID, Seat: viewer.Seat, Alive: viewer.Alive, Role: viewer.Role}
		switch viewer.Role {
		case RoleKiller:
			v.Channel = engine.ChannelMafia
			teammates := make([]string, 0, 1)
			for _, p := range s.Players {
				if p.Role == RoleKiller && p.ID != viewerID {
					teammates = append(teammates, p.ID)
				}
			}
			v.Private["teammates"] = teammates
		case RolePolice:
			v.Channel = engine.ChannelPolice
			if d != nil {
				checks := make(map[string]bool, len(d.Checks))
				for target, isKiller := range d.Checks {
					checks[target] = isKiller
				}
				v.Private["checks"] = checks
			}
		case RoleDoctor:
			if d != nil {
				shots := make(map[string]int, len(d.EmptyShots))
				for id, count := range d.EmptyShots {
					if count > 0 {
						shots[id] = count
					}
				}
				v.Private["empty_shots"] = shots
			}
		case RoleSniper:
			if d != nil {
				v.Private["bullets_left"] = d.SniperBulletsLeft
			}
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
	}
	return v
}
