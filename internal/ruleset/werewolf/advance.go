package werewolf

import "felix-room-ops-core/internal/engine"

// Advance resolves the current phase and enters the next one.
func (r *RuleSet) Advance(s *engine.State) engine.Phase {
	d, ok := s.Data.(*stateData)
	if !ok || s.Finished {
		return s.Phase
	}

	next := s.Phase
	switch s.Phase {
	case PhaseNight:
		r.resolveNight(s, d)
		next = PhaseAnnounce
	case PhaseAnnounce:
		switch {
		case d.PendingHunterID != "":
			d.hunterCtx = PhaseAnnounce
			next = PhaseHunterShoot
		case s.Round == 1 && len(d.NightDeaths) > 0:
			d.LastWordsAfterVote = false
			next = PhaseLastWords
		default:
			next = PhaseSpeech
		}
	case PhaseHunterShoot:
		r.resolveHunterShot(s, d)
		ctx := d.hunterCtx
		d.hunterCtx = ""
		if _, done := r.CheckWinner(s); done {
			next = PhaseCheckWinner
			break
		}
		switch {
		case ctx == PhaseAnnounce && s.Round == 1 && len(d.NightDeaths) > 0:
			d.LastWordsAfterVote = false
			next = PhaseLastWords
		case ctx == PhaseAnnounce:
			next = PhaseSpeech
		case d.VoteVictim != "" || d.HunterShotVictim != "":
			d.LastWordsAfterVote = true
			next = PhaseLastWords
		default:
			next = PhaseCheckWinner
		}
	case PhaseLastWords:
		afterVote := d.LastWordsAfterVote
		d.LastWordsAfterVote = false
		if afterVote {
			next = PhaseCheckWinner
		} else {
			next = PhaseSpeech
		}
	case PhaseSpeech:
		next = PhaseVote
	case PhaseVote:
		if r.resolveVote(s, d) {
			next = PhaseVotePK
		} else {
			next = afterDayElimination(d)
		}
	case PhaseVotePK:
		r.resolvePK(s, d)
		next = afterDayElimination(d)
	case PhaseCheckWinner:
		if w, done := r.CheckWinner(s); done {
			s.Finished = true
			s.Winner = w
			next = PhaseFinished
		} else {
			s.Round++
			resetRound(d)
			next = PhaseNight
		}
	}
	s.Phase = next
	return next
}

// afterDayElimination routes the day vote result into the hunter shoot phase
// (if a hunter was exiled), last words (any other exile) or straight to the
// winner check (idiot reveal or no elimination).
func afterDayElimination(d *stateData) engine.Phase {
	switch {
	case d.PendingHunterID != "":
		d.hunterCtx = PhaseVote
		return PhaseHunterShoot
	case d.VoteVictim != "":
		d.LastWordsAfterVote = true
		return PhaseLastWords
	default:
		return PhaseCheckWinner
	}
}

func aliveTarget(s *engine.State) func(string) bool {
	return func(id string) bool {
		p, ok := s.Player(id)
		return ok && p.Alive
	}
}

// wolfTargetNow returns the current wolf victim: the unique top target among
// living wolves' submitted choices, or "" on a tie / empty knife. It is used
// both for live projection (the witch sees the current knife target during
// the night) and for night resolution.
func wolfTargetNow(s *engine.State, d *stateData) string {
	choices := make(map[string]string, len(d.WolfKills))
	for wolfID, target := range d.WolfKills {
		wp, ok := s.Player(wolfID)
		if !ok || !wp.Alive {
			continue
		}
		choices[wolfID] = target
	}
	return engine.TallyChoices(choices, aliveTarget(s)).UniqueTarget()
}

// resolveNight settles wolf kill, seer checks and the witch potions.
// Night actions are simultaneous: an actor killed this same night still gets
// the submitted action resolved.
func (r *RuleSet) resolveNight(s *engine.State, d *stateData) {
	valid := aliveTarget(s)
	d.WolfTarget = wolfTargetNow(s, d)

	// Seer intel is recorded even if the seer or target dies this night.
	for seerID, target := range d.SeerChecks {
		sp, ok := s.Player(seerID)
		if !ok || sp.Role != RoleSeer {
			continue
		}
		tp, ok := s.Player(target)
		if !ok {
			continue
		}
		if d.Checks[seerID] == nil {
			d.Checks[seerID] = map[string]bool{}
		}
		d.Checks[seerID][target] = tp.Role == RoleWolf
	}

	// Antidote cancels the wolf kill only when the saved target matches the
	// final knife target; otherwise the potion is not consumed.
	saved := false
	if d.WitchSaveTarget != "" && !d.AntidoteUsed && d.WolfTarget != "" && d.WitchSaveTarget == d.WolfTarget {
		saved = true
		d.AntidoteUsed = true
	}

	poisonVictim := ""
	if d.WitchPoisonTarget != "" && !d.PoisonUsed && valid(d.WitchPoisonTarget) {
		poisonVictim = d.WitchPoisonTarget
		d.PoisonUsed = true
		d.Poisoned[poisonVictim] = true
	}

	dead := map[string]bool{}
	if d.WolfTarget != "" && !saved {
		dead[d.WolfTarget] = true
	}
	if poisonVictim != "" {
		dead[poisonVictim] = true
	}

	d.NightDeaths = nil
	d.PendingHunterID = ""
	for _, p := range s.Players {
		if dead[p.ID] {
			p.Alive = false
			d.NightDeaths = append(d.NightDeaths, p.ID)
		}
	}
	// A hunter killed at night (and not poisoned) may shoot during the day.
	for _, id := range d.NightDeaths {
		p, ok := s.Player(id)
		if ok && p.Role == RoleHunter && !d.Poisoned[id] && !d.HunterShotUsed[id] {
			d.PendingHunterID = id
			break
		}
	}
}

// resolveVote returns true when the vote tied under tie_mode=pk and a runoff
// is required.
func (r *RuleSet) resolveVote(s *engine.State, d *stateData) bool {
	d.VoteVictim = ""
	d.PKCandidates = nil
	d.LastRevealedIdiot = ""

	choices := make(map[string]string, len(d.Votes))
	for actor, target := range d.Votes {
		ap, ok := s.Player(actor)
		if !ok || !ap.Alive || d.IdiotRevealed[actor] {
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
		r.exile(s, d, tally.UniqueTarget())
	}
	return false
}

// resolvePK settles the runoff. Candidates cannot vote; voters must pick a
// living candidate. A second tie eliminates nobody.
func (r *RuleSet) resolvePK(s *engine.State, d *stateData) {
	candidate := make(map[string]bool, len(d.PKCandidates))
	for _, id := range d.PKCandidates {
		candidate[id] = true
	}

	choices := make(map[string]string, len(d.Votes))
	for actor, target := range d.Votes {
		if candidate[actor] || d.IdiotRevealed[actor] {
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
	if victim := engine.TallyChoices(choices, aliveTarget(s)).UniqueTarget(); victim != "" {
		r.exile(s, d, victim)
	}
}

// exile applies the daytime elimination rules: an unrevealed idiot flips its
// card, survives and permanently loses voting rights; anyone else (including
// an already revealed idiot) dies; a dying hunter may shoot unless poisoned.
func (r *RuleSet) exile(s *engine.State, d *stateData, victimID string) {
	p, ok := s.Player(victimID)
	if !ok || !p.Alive {
		return
	}
	if p.Role == RoleIdiot && !d.IdiotRevealed[p.ID] {
		d.IdiotRevealed[p.ID] = true
		d.LastRevealedIdiot = p.ID
		return
	}
	p.Alive = false
	d.VoteVictim = p.ID
	if p.Role == RoleHunter && !d.Poisoned[p.ID] && !d.HunterShotUsed[p.ID] {
		d.PendingHunterID = p.ID
	}
}

func (r *RuleSet) resolveHunterShot(s *engine.State, d *stateData) {
	hunterID := d.PendingHunterID
	target := d.HunterShotTarget
	d.PendingHunterID = ""
	d.HunterShotTarget = ""
	if hunterID == "" {
		return
	}
	d.HunterShotUsed[hunterID] = true
	if target == "" {
		return
	}
	if tp, ok := s.Player(target); ok && tp.Alive {
		tp.Alive = false
		d.HunterShotVictim = target
	}
}

func resetRound(d *stateData) {
	d.WolfKills = map[string]string{}
	d.SeerChecks = map[string]string{}
	d.WitchSaveTarget = ""
	d.WitchPoisonTarget = ""
	d.WolfTarget = ""
	d.NightDeaths = nil
	d.Votes = map[string]string{}
	d.PKCandidates = nil
	d.VoteVictim = ""
	d.LastRevealedIdiot = ""
	d.HunterShotVictim = ""
	d.PendingHunterID = ""
	d.HunterShotTarget = ""
	d.hunterCtx = ""
	d.LastWordsAfterVote = false
}
