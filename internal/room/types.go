// Package room implements the single-writer room actor.
//
// Each room is one goroutine that exclusively owns its engine.State:
//   - player actions enter through a bounded data-plane inbox (overload fails
//     fast with ErrInboxFull);
//   - control-plane requests (Advance, queries, history, backfill) travel on a
//     separate prioritized control channel;
//   - an optional phase timer auto-advances phases;
//   - panics raised by ruleset code are recovered per command (ErrPanic) and
//     never kill the room goroutine;
//   - every authoritative mutation is appended to an append-only event log
//     with contiguous sequence numbers, periodic snapshot checkpoints (when
//     the ruleset implements engine.Snapshotter) and backfill/restore helpers.
//
// Outside code never touches engine.State directly; it observes copies through
// View / EventsSince / History / Status.
package room

import (
	"context"
	"errors"
	"time"

	"felix-room-ops-core/internal/engine"
)

var (
	ErrClosed          = errors.New("room: closed")
	ErrInboxFull       = errors.New("room: data inbox is full")
	ErrPanic           = errors.New("room: ruleset panicked")
	ErrPersistence     = errors.New("room: persistence failed")
	ErrLeaseLost       = errors.New("room: ownership lease lost")
	ErrDuplicateAction = errors.New("room: action idempotency key already committed")
)

// EventType labels an authoritative mutation in the room event log.
type EventType string

const (
	EventGameStarted   EventType = "game_started"
	EventActionApplied EventType = "action_applied"
	EventPhaseAdvanced EventType = "phase_advanced"
)

// Event is one immutable entry of the append-only log. Seq is contiguous
// starting at 1; an event describes what changed, never a client-specific
// projection (transport layers project before fanout).
type Event struct {
	Seq      uint64         `json:"seq"`
	Type     EventType      `json:"type"`
	Round    int            `json:"round"`
	Phase    engine.Phase   `json:"phase"`
	From     engine.Phase   `json:"from,omitempty"`
	Action   *engine.Action `json:"action,omitempty"`
	Finished bool           `json:"finished,omitempty"`
	Winner   engine.Faction `json:"winner,omitempty"`
}

func cloneEvent(ev Event) Event {
	out := ev
	if ev.Action != nil {
		a := *ev.Action
		out.Action = &a
	}
	return out
}

// History is a consistent copy of the event log and snapshot checkpoints.
// It supports backfill (Events), room migration and deterministic restore.
type History struct {
	RoomID      string
	RuleSet     string
	LatestSeq   uint64
	Events      []Event
	Checkpoints map[uint64][]byte
}

// Status is a lightweight summary for polling and tests.
type Status struct {
	RoomID    string         `json:"room_id"`
	RuleSet   string         `json:"rule_set"`
	Round     int            `json:"round"`
	Phase     engine.Phase   `json:"phase"`
	Finished  bool           `json:"finished"`
	Winner    engine.Faction `json:"winner,omitempty"`
	LatestSeq uint64         `json:"latest_seq"`
	// Deadline is the absolute phase-timer deadline, zero when no timer is
	// armed (timer disabled or game finished).
	Deadline time.Time `json:"deadline,omitempty"`
}

// RoomRecord is durable room metadata needed to list rooms and resume them
// after a process restart.
type RoomRecord struct {
	RoomID    string         `json:"room_id"`
	RuleSet   string         `json:"rule_set"`
	Phase     engine.Phase   `json:"phase"`
	Round     int            `json:"round"`
	Finished  bool           `json:"finished"`
	Winner    engine.Faction `json:"winner,omitempty"`
	Deadline  time.Time      `json:"deadline,omitempty"`
	LatestSeq uint64         `json:"latest_seq"`
}

// Commit is one atomic durable batch produced by the actor: newly assigned
// events (seq contiguous), an optional checkpoint snapshot and the updated
// room record.
//
// Fence is the current ownership lease for this room; stores that implement
// lease fencing reject commits whose fence no longer matches the directory.
// ActionKey/ActionActor persist one client idempotency key in the same
// transaction as its action event when non-empty.
type Commit struct {
	Events        []Event
	CheckpointSeq uint64
	Checkpoint    []byte
	Record        RoomRecord

	Fence       Fence
	ActionKey   string
	ActionActor string
}

// Fence is an ownership claim for a room commit.
type Fence struct {
	InstanceID string
	Token      uint64
}

// Durability persists actor commits. Commit must be atomic per room and
// ordered; a failed Commit must leave durable state unchanged.
type Durability interface {
	Commit(ctx context.Context, roomID string, c Commit) error
}

// Options tunes the room actor.
type Options struct {
	// InboxSize bounds the player-action data inbox. <= 0 uses
	// DefaultInboxSize.
	InboxSize int
	// CheckpointEvery takes a state snapshot every N appended events. 0 uses
	// DefaultCheckpointEvery; a negative value disables periodic checkpoints
	// (the initial checkpoint at seq 1 is still taken when supported).
	CheckpointEvery int
	// PhaseDuration arms an auto-advance timer per phase. 0 disables timers
	// and leaves advancement to explicit Advance calls.
	PhaseDuration time.Duration
	// Durability, when set, atomically persists every authoritative commit
	// before it is acknowledged. The ruleset must implement
	// engine.Snapshotter.
	Durability Durability
	// PersistTimeout bounds each durability Commit. <= 0 uses
	// DefaultPersistTimeout.
	PersistTimeout time.Duration
	// Fence is the room's ownership lease. A zero token disables fencing.
	Fence Fence
}

const (
	DefaultInboxSize       = 64
	DefaultCheckpointEvery = 16
	DefaultPersistTimeout  = 5 * time.Second
	ctrlQueueSize          = 16
)
