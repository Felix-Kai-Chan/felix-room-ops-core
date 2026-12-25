package engine

// GameConfig is the input needed to start a new game. It is the only
// IO-free way to construct a State.
type GameConfig struct {
	RoomID  string   `json:"room_id"`
	Players []string `json:"players"` // player ids in seat order (seat = index)
	Seed    int64    `json:"seed"`    // makes role assignment deterministic and replayable
	// Settings carries rule-specific numeric knobs, e.g. {"killers": 2}.
	// Unknown keys must be rejected so config typos fail loudly.
	Settings map[string]int `json:"settings,omitempty"`
	// Options carries rule-specific enum/flag knobs, e.g. {"win_mode": "pk"}.
	// Like Settings, unknown keys or values must be rejected.
	Options map[string]string `json:"options,omitempty"`
	// Hints carries optional per-player deal metadata (paid faction
	// preference, pity "choose identity" redemption). Unknown player ids are
	// rejected with ErrInvalidConfig.
	Hints map[string]PlayerHint `json:"hints,omitempty"`
}

// RuleSet is the pluggable game logic contract (Killer3, Werewolf, ...).
//
// Implementations must be pure and deterministic: no goroutines, no IO,
// no wall-clock reads. All randomness must derive from GameConfig.Seed so
// that replaying the recorded event stream reproduces the same states.
//
// Every method except Name must tolerate the exact State returned by its
// own NewGame (and states advanced by its own Advance/Apply).
type RuleSet interface {
	Name() string

	// NewGame validates cfg and deals a fresh state in its starting phase.
	NewGame(cfg GameConfig) (*State, error)

	// Advance resolves the current phase (night kills, vote tally, ...),
	// mutates the state and enters the next phase. It returns the new
	// phase. On a finished game it is a no-op returning the terminal phase.
	Advance(s *State) Phase

	// Apply validates and records a player action against the current
	// phase. Rejected actions leave the state untouched.
	Apply(s *State, act Action) error

	// CheckWinner evaluates win conditions on the current state. It must
	// not mutate the state.
	CheckWinner(s *State) (Faction, bool)

	// Project returns the state as visible to viewerID. This is the only
	// place role visibility is decided; transport layers (Gateway) must
	// never filter or reshape the result.
	Project(s *State, viewerID string) View
}
