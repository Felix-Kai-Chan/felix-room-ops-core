package werewolf

import (
	"fmt"

	"felix-room-ops-core/internal/engine"
)

// Apply validates act against the current phase. Rejected actions never
// mutate the state.
func (r *RuleSet) Apply(s *engine.State, act engine.Action) error {
	d, ok := s.Data.(*stateData)
	if !ok {
		return fmt.Errorf("werewolf: state carries no werewolf data")
	}
	if s.Finished || s.Phase == PhaseFinished {
		return engine.ErrGameFinished
	}

	switch act.Type {
	case ActionWolfKill, ActionSeerCheck, ActionWitchSave, ActionWitchPoison:
		if s.Phase != PhaseNight {
			return fmt.Errorf("%w: %q is only allowed in %s, current %s", engine.ErrWrongPhase, act.Type, PhaseNight, s.Phase)
		}
	case ActionHunterShoot:
		if s.Phase != PhaseHunterShoot {
			return fmt.Errorf("%w: %q is only allowed in %s, current %s", engine.ErrWrongPhase, act.Type, PhaseHunterShoot, s.Phase)
		}
	case ActionVote:
		if s.Phase != PhaseVote && s.Phase != PhaseVotePK {
			return fmt.Errorf("%w: %q is only allowed in %s/%s, current %s", engine.ErrWrongPhase, act.Type, PhaseVote, PhaseVotePK, s.Phase)
		}
	default:
		return fmt.Errorf("%w: %q", engine.ErrUnknownAction, act.Type)
	}

	actor, ok := s.Player(act.ActorID)
	if !ok {
		return fmt.Errorf("%w: %q", engine.ErrActorNotInGame, act.ActorID)
	}
	// The hunter shoots while dead, so only hunter_shoot skips the alive check.
	if act.Type != ActionHunterShoot && !actor.Alive {
		return fmt.Errorf("%w: %q", engine.ErrActorDead, act.ActorID)
	}
	target, ok := s.Player(act.TargetID)
	if !ok || !target.Alive {
		return fmt.Errorf("%w: %q", engine.ErrInvalidTarget, act.TargetID)
	}

	switch act.Type {
	case ActionWolfKill:
		if actor.Role != RoleWolf {
			return fmt.Errorf("%w: only wolves may %s", engine.ErrForbidden, act.Type)
		}
		// Self-knife and knifing an ally are allowed (自刀).
		d.WolfKills[act.ActorID] = act.TargetID
	case ActionSeerCheck:
		if actor.Role != RoleSeer {
			return fmt.Errorf("%w: only seers may %s", engine.ErrForbidden, act.Type)
		}
		if act.TargetID == act.ActorID {
			return fmt.Errorf("%w: seer cannot check self", engine.ErrInvalidTarget)
		}
		d.SeerChecks[act.ActorID] = act.TargetID
	case ActionWitchSave:
		if actor.Role != RoleWitch {
			return fmt.Errorf("%w: only the witch may %s", engine.ErrForbidden, act.Type)
		}
		if d.AntidoteUsed {
			return fmt.Errorf("%w: antidote already used", engine.ErrForbidden)
		}
		if d.WitchPoisonTarget != "" {
			return fmt.Errorf("%w: witch may use at most one potion per night", engine.ErrForbidden)
		}
		if act.TargetID == act.ActorID && s.Round > 1 {
			return fmt.Errorf("%w: witch may only self-save on the first night", engine.ErrForbidden)
		}
		current := wolfTargetNow(s, d)
		if current == "" || act.TargetID != current {
			return fmt.Errorf("%w: witch_save must target the current wolf victim", engine.ErrInvalidTarget)
		}
		d.WitchSaveTarget = act.TargetID
	case ActionWitchPoison:
		if actor.Role != RoleWitch {
			return fmt.Errorf("%w: only the witch may %s", engine.ErrForbidden, act.Type)
		}
		if d.PoisonUsed {
			return fmt.Errorf("%w: poison already used", engine.ErrForbidden)
		}
		if d.WitchSaveTarget != "" {
			return fmt.Errorf("%w: witch may use at most one potion per night", engine.ErrForbidden)
		}
		if act.TargetID == act.ActorID {
			return fmt.Errorf("%w: witch cannot poison self", engine.ErrInvalidTarget)
		}
		d.WitchPoisonTarget = act.TargetID
	case ActionHunterShoot:
		if d.PendingHunterID == "" || act.ActorID != d.PendingHunterID || actor.Role != RoleHunter {
			return fmt.Errorf("%w: only the pending hunter may %s", engine.ErrForbidden, act.Type)
		}
		if d.HunterShotUsed[actor.ID] {
			return fmt.Errorf("%w: hunter already used the shot", engine.ErrForbidden)
		}
		if act.TargetID == act.ActorID {
			return fmt.Errorf("%w: hunter cannot shoot self", engine.ErrInvalidTarget)
		}
		d.HunterShotTarget = act.TargetID
	case ActionVote:
		if d.IdiotRevealed[act.ActorID] {
			return fmt.Errorf("%w: revealed idiot lost the right to vote", engine.ErrForbidden)
		}
		if s.Phase == PhaseVotePK {
			if contains(d.PKCandidates, act.ActorID) {
				return fmt.Errorf("%w: pk candidates cannot vote in the runoff", engine.ErrForbidden)
			}
			if !contains(d.PKCandidates, act.TargetID) {
				return fmt.Errorf("%w: %q is not a pk candidate", engine.ErrInvalidTarget, act.TargetID)
			}
		} else if act.TargetID == act.ActorID {
			return fmt.Errorf("%w: cannot vote for self", engine.ErrInvalidTarget)
		}
		d.Votes[act.ActorID] = act.TargetID
	}
	return nil
}
