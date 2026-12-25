package killer3

import "felix-room-ops-core/internal/engine"

// CheckWinner evaluates the configured win mode without mutating state.
func (r *RuleSet) CheckWinner(s *engine.State) (engine.Faction, bool) {
	d, ok := s.Data.(*stateData)
	if !ok {
		return "", false
	}
	return winnerOf(s.Players, d.WinMode)
}

func winnerOf(players []*engine.Player, winMode string) (engine.Faction, bool) {
	killers, good, polices := 0, 0, 0
	for _, p := range players {
		if !p.Alive {
			continue
		}
		if p.Role == RoleKiller {
			killers++
		} else {
			good++
			if p.Role == RolePolice {
				polices++
			}
		}
	}
	if killers == 0 {
		return FactionVillage, true
	}
	switch winMode {
	case WinModeKillAllPolice:
		if polices == 0 {
			return FactionKiller, true
		}
	case WinModeExterminate:
		if good == 0 {
			return FactionKiller, true
		}
	default: // WinModeParity
		if killers >= good {
			return FactionKiller, true
		}
	}
	return "", false
}
