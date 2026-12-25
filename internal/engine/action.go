package engine

// ActionType names an inbound player action. Each ruleset defines the
// concrete action types it understands.
type ActionType string

// Action is a request from a player. It is only a request: the ruleset
// validates it against the authoritative state before applying anything
// (this is also the boundary every AI/LLM-produced action must pass).
type Action struct {
	ActorID  string     `json:"actor_id"`
	Type     ActionType `json:"type"`
	TargetID string     `json:"target_id,omitempty"`
}
