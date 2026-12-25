// Package engine defines the game-agnostic room model and the RuleSet
// contract that every playable game in the platform implements.
//
// Nothing in this package performs IO; it is the pure core that the
// single-writer room actor and the rulesets are built on.
package engine

// Faction identifies which side a role belongs to. It is intentionally a
// string so each ruleset can define its own factions.
type Faction string

// Role is a per-player identity assigned by a ruleset (e.g. killer, villager...).
type Role string

// Phase is a state-machine phase name. Its meaning is owned by the ruleset.
type Phase string

// Channel is the visibility scope a viewer receives private traffic on.
type Channel string

const (
	ChannelPublic Channel = "public"
	ChannelMafia  Channel = "mafia"
	ChannelPolice Channel = "police"
)

// Player is the common per-seat runtime data shared by all rulesets.
// Rule-specific per-player data belongs in State.Data.
type Player struct {
	ID    string
	Seat  int
	Role  Role
	Alive bool
}

// State is the authoritative room state. It is only ever mutated by the
// single-writer room goroutine, never shared across goroutines.
type State struct {
	RoomID   string
	RuleSet  string
	Phase    Phase
	Round    int
	Players  []*Player
	Finished bool
	Winner   Faction
	// Deal records how hint-driven parts of the initial deal resolved
	// (pity grants / fallbacks). It never changes after NewGame.
	Deal DealSummary
	// Data holds the ruleset-specific extension state (type asserted by
	// the owning ruleset only).
	Data any
}

// Player returns the player with the given id, if present.
func (s *State) Player(id string) (*Player, bool) {
	for _, p := range s.Players {
		if p.ID == id {
			return p, true
		}
	}
	return nil, false
}

// AlivePlayers returns the players that are still alive, in seat order.
func (s *State) AlivePlayers() []*Player {
	out := make([]*Player, 0, len(s.Players))
	for _, p := range s.Players {
		if p.Alive {
			out = append(out, p)
		}
	}
	return out
}
