package engine

// Snapshotter is an optional RuleSet capability that enables durable state
// checkpoints for the event log. Snapshot bytes must capture the full
// authoritative state (players, roles, phase, round, winner, Deal summary and
// ruleset Data) so that Restore plus replaying later events rebuilds an
// identical state.
//
// Implementations must be pure and deterministic; the encoding format is
// private to the ruleset.
type Snapshotter interface {
	Snapshot(s *State) ([]byte, error)
	Restore(data []byte) (*State, error)
}
