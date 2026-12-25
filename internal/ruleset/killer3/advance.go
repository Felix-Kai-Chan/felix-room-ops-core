package killer3

import "felix-room-ops-core/internal/engine"

// Advance resolves the current phase and enters the next one.
func (r *RuleSet) Advance(s *engine.State) engine.Phase {
	d, ok := s.Data.(*stateData)
	if !ok || s.Finished {
		return s.Phase
	}
	switch s.Phase {
	case PhaseNight:
		r.resolveNight(s, d)
		s.Phase = PhaseAnnounce
	case PhaseAnnounce:
		if s.Round == 1 && len(d.NightDeaths) > 0 {
			d.LastWordsAfterVote = false
			s.Phase = PhaseLastWords
		} else {
			s.Phase = PhaseSpeech
		}
	case PhaseLastWords:
		afterVote := d.LastWordsAfterVote
		d.LastWordsAfterVote = false
		if afterVote {
			s.Phase = PhaseCheckWinner
		} else {
			s.Phase = PhaseSpeech
		}
	case PhaseSpeech:
		s.Phase = PhaseVote
	case PhaseVote:
		if r.resolveVote(s, d) {
			s.Phase = PhaseVotePK
		} else if d.VoteVictim != "" {
			d.LastWordsAfterVote = true
			s.Phase = PhaseLastWords
		} else {
			s.Phase = PhaseCheckWinner
		}
	case PhaseVotePK:
		r.resolvePK(s, d)
		if d.VoteVictim != "" {
			d.LastWordsAfterVote = true
			s.Phase = PhaseLastWords
		} else {
			s.Phase = PhaseCheckWinner
		}
	case PhaseCheckWinner:
		if w, done := r.CheckWinner(s); done {
			s.Finished = true
			s.Winner = w
			s.Phase = PhaseFinished
		} else {
			s.Round++
			resetRound(d)
			s.Phase = PhaseNight
		}
	}
	return s.Phase
}

func aliveTarget(s *engine.State) func(string) bool {
	return func(id string) bool {
		p, ok := s.Player(id)
		return ok && p.Alive
	}
}

func filterAliveVoters(s *engine.State, m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for actor, target := range m {
		if p, ok := s.Player(actor); ok && p.Alive {
			out[actor] = target
		}
	}
	return out
}

// resolveNight applies the Killer 3.0 priority table:
//
//	sniper hit          -> dies, ignores any doctor protection
//	knife + heal        -> saved, no empty shot added (optionally clears
//	                       previously accumulated empty shots)
//	knife only          -> dies
//	heal only           -> +1 empty shot; reaching 2 empty shots dies
//
// All night choices are considered simultaneous: an actor killed this same
// night still gets their submitted action resolved.
func (r *RuleSet) resolveNight(s *engine.State, d *stateData) {
	valid := aliveTarget(s)

	knifeTarget := engine.TallyChoices(filterAliveVoters(s, d.NightKills), valid).UniqueTarget()
	checkTarget := engine.TallyChoices(filterAliveVoters(s, d.NightChecks), valid).UniqueTarget()

	healTarget := ""
	for doctorID, target := range d.DoctorHeals {
		if actorUnavailable(s, doctorID) || !valid(target) {
			continue
		}
		healTarget = target // doctors <= 1, at most one heal per night
	}

	sniperTarget := ""
	for sniperID, target := range d.SniperShots {
		if actorUnavailable(s, sniperID) || !valid(target) {
			continue
		}
		sniperTarget = target
		if d.SniperBulletsLeft != UnlimitedBullets && d.SniperBulletsLeft > 0 {
			d.SniperBulletsLeft--
		}
	}

	if checkTarget != "" {
		if tp, ok := s.Player(checkTarget); ok {
			d.Checks[checkTarget] = tp.Role == RoleKiller
		}
	}

	dead := map[string]bool{}
	if sniperTarget != "" {
		dead[sniperTarget] = true
	}
	if knifeTarget != "" {
		switch {
		case knifeTarget == sniperTarget:
			// Sniper already kills the target; doctor protection is pierced.
		case knifeTarget == healTarget:
			if d.ClearShotOnSave {
				d.EmptyShots[knifeTarget] = 0
			}
		default:
			dead[knifeTarget] = true
		}
	}
	if healTarget != "" && healTarget != knifeTarget && healTarget != sniperTarget {
		d.EmptyShots[healTarget]++
		if d.EmptyShots[healTarget] >= 2 {
			dead[healTarget] = true
		}
	}

	d.NightDeaths = nil
	for _, p := range s.Players {
		if dead[p.ID] {
			p.Alive = false
			d.NightDeaths = append(d.NightDeaths, p.ID)
		}
	}
}

func actorUnavailable(s *engine.State, id string) bool {
	p, ok := s.Player(id)
	return !ok || !p.Alive
}

// resolveVote returns true when the vote tied under tie_mode=pk and a runoff
// phase is required. Otherwise it eliminates the unique top target (when any)
// and records it in d.VoteVictim.
func (r *RuleSet) resolveVote(s *engine.State, d *stateData) bool {
	d.VoteVictim = ""
	d.PKCandidates = nil

	choices := make(map[string]string, len(d.Votes))
	for actor, target := range d.Votes {
		ap, ok := s.Player(actor)
		if !ok || !ap.Alive {
			continue
		}
		tp, ok := s.Player(target)
		if !ok || !tp.Alive || target == actor {
			continue
		}
		choices[actor] = target
	}

	tally := engine.TallyChoices(choices, aliveTarget(s))
	switch {
	case tally.Tied():
		if d.TieMode == TieModePK {
			d.PKCandidates = append([]string(nil), tally.Top...)
			clear(d.Votes)
			return true
		}
		return false
	case tally.UniqueTarget() != "":
		victim := tally.UniqueTarget()
		if p, ok := s.Player(victim); ok && p.Alive {
			p.Alive = false
			d.VoteVictim = victim
		}
	}
	return false
}

// resolvePK settles the runoff vote. Candidates cannot vote; voters must pick
// a living candidate. A second tie eliminates nobody.
func (r *RuleSet) resolvePK(s *engine.State, d *stateData) {
	candidate := make(map[string]bool, len(d.PKCandidates))
	for _, id := range d.PKCandidates {
		candidate[id] = true
	}

	choices := make(map[string]string, len(d.Votes))
	for actor, target := range d.Votes {
		if candidate[actor] {
			continue
		}
		ap, ok := s.Player(actor)
		if !ok || !ap.Alive {
			continue
		}
		tp, ok := s.Player(target)
		if !ok || !tp.Alive || !candidate[target] {
			continue
		}
		choices[actor] = target
	}

	d.PKCandidates = nil
	d.VoteVictim = ""
	tally := engine.TallyChoices(choices, aliveTarget(s))
	if victim := tally.UniqueTarget(); victim != "" {
		if p, ok := s.Player(victim); ok && p.Alive {
			p.Alive = false
			d.VoteVictim = victim
		}
	}
}

func resetRound(d *stateData) {
	d.NightKills = map[string]string{}
	d.NightChecks = map[string]string{}
	d.DoctorHeals = map[string]string{}
	d.SniperShots = map[string]string{}
	d.Votes = map[string]string{}
	d.NightDeaths = nil
	d.VoteVictim = ""
	d.PKCandidates = nil
	d.LastWordsAfterVote = false
}
