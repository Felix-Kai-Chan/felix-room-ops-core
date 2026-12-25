package engine

// View is a projection of State for a single viewer. Everything in it is
// safe to serialize and send to that viewer; anything secret must be absent,
// not just hidden behind a flag.
type View struct {
	RoomID   string  `json:"room_id"`
	RuleSet  string  `json:"rule_set"`
	Phase    Phase   `json:"phase"`
	Round    int     `json:"round"`
	Finished bool    `json:"finished"`
	Winner   Faction `json:"winner,omitempty"`
	ViewerID string  `json:"viewer_id"`
	// Viewer is the viewer's own public data (role is always visible to self).
	Viewer PlayerView `json:"viewer"`
	// Players is the full seat-ordered roster with only visible roles filled.
	Players []PlayerView `json:"players"`
	// Channel is the private channel this viewer should be routed to.
	Channel Channel `json:"channel"`
	// Info holds public, rule-specific announcements (e.g. night victim).
	Info map[string]any `json:"info"`
	// Private holds rule-specific data only this viewer may see (e.g.
	// killer teammates, police check results). It is always non-nil.
	Private map[string]any `json:"private"`
}

// PlayerView is one player as seen by a specific viewer. Role is empty
// when the viewer is not allowed to see it.
type PlayerView struct {
	ID    string `json:"id"`
	Seat  int    `json:"seat"`
	Alive bool   `json:"alive"`
	Role  Role   `json:"role,omitempty"`
}
