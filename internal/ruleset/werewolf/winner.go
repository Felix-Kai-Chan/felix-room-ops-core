package werewolf

import "felix-room-ops-core/internal/engine"

// CheckWinner evaluates the slaughter-side victory without mutating state:
//
//	good wins          -> every wolf is dead
//	wolves win         -> every god is dead OR every villager is dead
//
// A side that does not exist on the board (e.g. a board with no villagers)
// cannot be wiped and never triggers a win by itself.
func (r *RuleSet) CheckWinner(s *engine.State) (engine.Faction, bool) {
	d, ok := s.Data.(*stateData)
	if !ok {
		return "", false
	}
	// A pending hunter shot is resolved before the board is judged: the
	// hunter may still shoot the last wolf (or a villager) after dying.
	if s.Phase == PhaseHunterShoot && d.PendingHunterID != "" {
		return "", false
	}
	wolvesAlive, godsAlive, villagersAlive := 0, 0, 0
	godsTotal, villagersTotal := 0, 0
	for _, p := range s.Players {
		switch {
		case p.Role == RoleWolf:
			if p.Alive {
				wolvesAlive++
			}
		case p.Role == RoleVillager:
			villagersTotal++
			if p.Alive {
				villagersAlive++
			}
		case isGod(p.Role):
			godsTotal++
			if p.Alive {
				godsAlive++
			}
		}
	}
	if wolvesAlive == 0 {
		return FactionGood, true
	}
	if godsTotal > 0 && godsAlive == 0 {
		return FactionWolf, true
	}
	if villagersTotal > 0 && villagersAlive == 0 {
		return FactionWolf, true
	}
	return "", false
}
