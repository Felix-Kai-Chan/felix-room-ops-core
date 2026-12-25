// Package agent implements the M4 AI agent bypass layer.
//
// Agents never touch engine.State directly. They inspect a room through a
// whitelisted, schema-validated tool registry, produce a dry-run draft, and a
// human has to approve write drafts before the service submits them through the
// same durable lobby.SubmitAction path as human players.
package agent

import (
	"context"
	"errors"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/room"
)

// Scenarios supported by the first M4 vertical slice.
const (
	ScenarioDelegate   = "delegate"
	ScenarioOps        = "ops_agent"
	ScenarioCoach      = "review_coach"
	ScenarioCommentary = "commentary"
)

// Fallback policies for delegated players.
const (
	FallbackAbstain = "abstain"
	FallbackFollow  = "follow"
)

// Run status values.
type RunStatus string

const (
	RunPending          RunStatus = "pending"
	RunAwaitingApproval RunStatus = "awaiting_approval"
	RunApproved         RunStatus = "approved"
	RunRejected         RunStatus = "rejected"
	RunExecuted         RunStatus = "executed"
	RunFailed           RunStatus = "failed"
	RunExpired          RunStatus = "expired"
	RunStale            RunStatus = "stale"
)

var (
	ErrRunNotFound     = errors.New("agent: run not found")
	ErrRunNotPending   = errors.New("agent: run is not awaiting approval")
	ErrRunExpired      = errors.New("agent: run approval expired")
	ErrRunStale        = errors.New("agent: room changed since the draft was produced")
	ErrNotRunOwner     = errors.New("agent: only the run owner can decide")
	ErrToolNotAllowed  = errors.New("agent: tool is not whitelisted")
	ErrInvalidToolArgs = errors.New("agent: invalid tool arguments")
	ErrRateLimited     = errors.New("agent: run rate limit exceeded")
	ErrInvalidRequest  = errors.New("agent: invalid request")
)

// Backend is the narrow lobby surface the agent service needs. *lobby.Manager
// implements it; tests can provide a small fake.
type Backend interface {
	JoinRoom(context.Context, lobby.JoinRequest) (lobby.RoomInfo, error)
	Route(context.Context, string) (lobby.RoomHandle, error)
	SubmitAction(context.Context, lobby.ActionSubmitRequest) (room.Event, bool, error)
}

// ToolSpec is the whitelist entry exposed to planners and the UI.
type ToolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"input_schema"`
	ReadOnly    bool           `json:"read_only"`
	Category    string         `json:"category,omitempty"`
}

// ToolCall is one observable step in a run trace.
type ToolCall struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Args       map[string]any `json:"args,omitempty"`
	Result     any            `json:"result,omitempty"`
	Error      string         `json:"error,omitempty"`
	DurationMS int64          `json:"duration_ms"`
	At         time.Time      `json:"at"`
}

// ConfigChange is a dry-run suggestion. M4 never mutates live process config.
type ConfigChange struct {
	Key  string `json:"key"`
	From string `json:"from,omitempty"`
	To   string `json:"to"`
	Why  string `json:"why,omitempty"`
}

// DiffLine renders a human-friendly dry-run preview.
type DiffLine struct {
	Kind string `json:"kind"` // ctx, del, add
	Text string `json:"text"`
}

// Draft is the only mutation-shaped output. Player actions execute after
// approval; config changes are always dry-run in M4.
type Draft struct {
	ID               string         `json:"id"`
	Kind             string         `json:"kind"` // player_action, config_change, abstain
	Summary          string         `json:"summary"`
	Reason           string         `json:"reason,omitempty"`
	Action           *engine.Action `json:"action,omitempty"`
	ConfigChanges    []ConfigChange `json:"config_changes,omitempty"`
	Diff             []DiffLine     `json:"diff,omitempty"`
	Confidence       float64        `json:"confidence,omitempty"`
	RequiresApproval bool           `json:"requires_approval"`
	Fallback         string         `json:"fallback,omitempty"`
}

// NeedsApproval reports whether a draft must pass human review.
func (d Draft) NeedsApproval() bool {
	return d.RequiresApproval || d.Action != nil || d.Kind == "config_change"
}

// Decision records who approved or rejected a draft, and under which viewer.
type Decision struct {
	Kind     string    `json:"kind"` // approve, reject
	ActorID  string    `json:"actor_id"`
	ViewerID string    `json:"viewer_id"`
	Note     string    `json:"note,omitempty"`
	At       time.Time `json:"at"`
}

// Usage is the LLM accounting attached to a run. Rule-planner runs report zero
// token usage but still carry the prompt version and model.
type Usage struct {
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	TotalTokens      int     `json:"total_tokens"`
	CostUSD          float64 `json:"cost_usd"`
	Attempts         int     `json:"attempts"`
}

// RoomVersion freezes the room state a draft was produced against. Approval is
// only valid while the room still matches this version.
type RoomVersion struct {
	Phase     string `json:"phase"`
	Round     int    `json:"round"`
	Finished  bool   `json:"finished"`
	LatestSeq uint64 `json:"latest_seq"`
}

// Run is an auditable agent invocation.
type Run struct {
	ID            string      `json:"id"`
	RoomID        string      `json:"room_id"`
	PlayerID      string      `json:"player_id"`
	ViewerID      string      `json:"viewer_id"`
	Scenario      string      `json:"scenario"`
	Mode          string      `json:"mode,omitempty"`
	Fallback      string      `json:"fallback,omitempty"`
	Status        RunStatus   `json:"status"`
	RoomVersion   RoomVersion `json:"room_version"`
	Draft         *Draft      `json:"draft,omitempty"`
	Decision      *Decision   `json:"decision,omitempty"`
	Event         *room.Event `json:"event,omitempty"`
	ToolCalls     []ToolCall  `json:"tool_calls,omitempty"`
	Usage         Usage       `json:"usage"`
	PromptVersion int         `json:"prompt_version"`
	Model         string      `json:"model"`
	Degraded      bool        `json:"degraded,omitempty"`
	Error         string      `json:"error,omitempty"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
	ExpiresAt     time.Time   `json:"expires_at,omitempty"`
}

// AuditEntry answers "who, in which viewer context, decided what".
type AuditEntry struct {
	ID        string         `json:"id"`
	RoomID    string         `json:"room_id"`
	RunID     string         `json:"run_id"`
	ActorID   string         `json:"actor_id"`
	ViewerID  string         `json:"viewer_id"`
	Scenario  string         `json:"scenario"`
	Action    string         `json:"action"` // run_created, approved, rejected, executed, fallback, failed
	DraftKind string         `json:"draft_kind,omitempty"`
	Summary   string         `json:"summary,omitempty"`
	Note      string         `json:"note,omitempty"`
	Detail    map[string]any `json:"detail,omitempty"`
	At        time.Time      `json:"at"`
}

// DelegationPolicy describes the safe fallback when an agent cannot make a
// decision before the human/approval deadline.
type DelegationPolicy struct {
	RoomID    string    `json:"room_id"`
	PlayerID  string    `json:"player_id"`
	Enabled   bool      `json:"enabled"`
	Fallback  string    `json:"fallback"` // abstain, follow
	UpdatedAt time.Time `json:"updated_at"`
}

// CreateRunRequest is the public API input for starting an agent run.
type CreateRunRequest struct {
	Scenario      string `json:"scenario"`
	SubjectID     string `json:"subject_id,omitempty"`
	Mode          string `json:"mode,omitempty"`
	Fallback      string `json:"fallback,omitempty"`
	ActionType    string `json:"action_type,omitempty"`
	TargetID      string `json:"target_id,omitempty"`
	Instruction   string `json:"instruction,omitempty"`
	PromptVersion int    `json:"prompt_version,omitempty"`
}

// DecisionRequest is the human-in-the-loop approval input.
type DecisionRequest struct {
	Kind string `json:"kind"` // approve, reject
	Note string `json:"note,omitempty"`
}

// ListFilter narrows ListRuns.
type ListFilter struct {
	Scenario string
	Status   string
	Limit    int
}

// RunStore persists runs and the append-only audit trail. MemoryRunStore is
// the default; a PostgreSQL implementation can replace it without changing the
// service or gateway.
type RunStore interface {
	CreateRun(context.Context, Run) error
	GetRun(context.Context, string) (Run, error)
	UpdateRun(context.Context, string, func(*Run) error) (Run, error)
	ListRuns(context.Context, string, ListFilter) ([]Run, error)
	AppendAudit(context.Context, AuditEntry) error
	ListAudit(context.Context, string, int) ([]AuditEntry, error)
	UpsertPolicy(context.Context, DelegationPolicy) error
	GetPolicy(context.Context, string, string) (DelegationPolicy, error)
}
