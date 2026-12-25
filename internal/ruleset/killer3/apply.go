package killer3

import (
	"fmt"
	"slices"

	"felix-room-ops-core/internal/engine"
)

// Apply validates act against the current phase. Rejected actions never
// mutate the state.
func (r *RuleSet) Apply(s *engine.State, act engine.Action) error {
	d, ok := s.Data.(*stateData)
	if !ok {
		return fmt.Errorf("killer3: state carries no killer3 data")
	}
	if s.Finished || s.Phase == PhaseFinished {
		return engine.ErrGameFinished
	}

	switch act.Type {
	case ActionNightKill, ActionPoliceCheck, ActionDoctorHeal, ActionSniperShoot:
		if s.Phase != PhaseNight {
			return fmt.Errorf("%w: %q is only allowed in %s, current %s", engine.ErrWrongPhase, act.Type, PhaseNight, s.Phase)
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
	if !actor.Alive {
		return fmt.Errorf("%w: %q", engine.ErrActorDead, act.ActorID)
	}
	target, ok := s.Player(act.TargetID)
	if !ok || !target.Alive {
		return fmt.Errorf("%w: %q", engine.ErrInvalidTarget, act.TargetID)
	}

	switch act.Type {
	case ActionNightKill:
		if actor.Role != RoleKiller {
			return fmt.Errorf("%w: only killers may %s", engine.ErrForbidden, act.Type)
		}
		// Self-knife and knifing an ally are allowed in Killer 3.0.
		d.NightKills[act.ActorID] = act.TargetID
	case ActionPoliceCheck:
		if actor.Role != RolePolice {
			return fmt.Errorf("%w: only polices may %s", engine.ErrForbidden, act.Type)
		}
		if act.TargetID == act.ActorID {
			return fmt.Errorf("%w: police cannot check self", engine.ErrInvalidTarget)
		}
		d.NightChecks[act.ActorID] = act.TargetID
	case ActionDoctorHeal:
		if actor.Role != RoleDoctor {
			return fmt.Errorf("%w: only the doctor may %s", engine.ErrForbidden, act.Type)
		}
		// Self-heal is allowed.
		d.DoctorHeals[act.ActorID] = act.TargetID
	case ActionSniperShoot:
		if actor.Role != RoleSniper {
			return fmt.Errorf("%w: only the sniper may %s", engine.ErrForbidden, act.Type)
		}
		if act.TargetID == act.ActorID {
			return fmt.Errorf("%w: sniper cannot shoot self", engine.ErrInvalidTarget)
		}
		if d.SniperBulletsLeft == 0 {
			return fmt.Errorf("%w: sniper has no bullets left", engine.ErrForbidden)
		}
		d.SniperShots[act.ActorID] = act.TargetID
	case ActionVote:
		if s.Phase == PhaseVotePK {
			if slices.Contains(d.PKCandidates, act.ActorID) {
				return fmt.Errorf("%w: pk candidates cannot vote in the runoff", engine.ErrForbidden)
			}
			if !slices.Contains(d.PKCandidates, act.TargetID) {
				return fmt.Errorf("%w: %q is not a pk candidate", engine.ErrInvalidTarget, act.TargetID)
			}
		} else if act.TargetID == act.ActorID {
			return fmt.Errorf("%w: cannot vote for self", engine.ErrInvalidTarget)
		}
		d.Votes[act.ActorID] = act.TargetID
	}
	return nil
}
