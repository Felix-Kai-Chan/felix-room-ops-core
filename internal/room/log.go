package room

import (
	"bytes"
	"errors"
	"fmt"

	"felix-room-ops-core/internal/engine"
)

// eventLog is the actor-owned append-only log plus snapshot checkpoints.
type eventLog struct {
	roomID      string
	ruleSet     string
	events      []Event
	checkpoints map[uint64][]byte
	every       int
	snapshotter engine.Snapshotter // nil when the ruleset does not support snapshots
}

func newEventLog(roomID, ruleSet string, every int, snapshotter engine.Snapshotter) *eventLog {
	return &eventLog{
		roomID:      roomID,
		ruleSet:     ruleSet,
		events:      make([]Event, 0, 64),
		checkpoints: map[uint64][]byte{},
		every:       every,
		snapshotter: snapshotter,
	}
}

// newSeededEventLog rebuilds the in-memory log from persisted history.
func newSeededEventLog(roomID, ruleSet string, every int, snapshotter engine.Snapshotter, h History) (*eventLog, error) {
	l := newEventLog(roomID, ruleSet, every, snapshotter)
	l.events = make([]Event, len(h.Events))
	for i, ev := range h.Events {
		if ev.Seq != uint64(i+1) {
			return nil, fmt.Errorf("room: history seq gap at index %d: got %d, want %d", i, ev.Seq, i+1)
		}
		l.events[i] = cloneEvent(ev)
	}
	for seq, data := range h.Checkpoints {
		l.checkpoints[seq] = bytes.Clone(data)
	}
	return l, nil
}

func (l *eventLog) latestSeq() uint64 { return uint64(len(l.events)) }

// assign stamps the next sequence number on a candidate event without
// appending it (used when a durable commit must succeed first).
func (l *eventLog) assign(ev Event) Event {
	ev = cloneEvent(ev)
	ev.Seq = l.latestSeq() + 1
	return ev
}

// appendAssigned appends an event that already carries its assigned Seq.
func (l *eventLog) appendAssigned(ev Event) Event {
	l.events = append(l.events, cloneEvent(ev))
	return cloneEvent(ev)
}

func (l *eventLog) append(ev Event) Event {
	return l.appendAssigned(l.assign(ev))
}

func (l *eventLog) storeCheckpoint(seq uint64, data []byte) {
	if seq == 0 || data == nil {
		return
	}
	l.checkpoints[seq] = bytes.Clone(data)
}

// since returns copies of all events with Seq > after.
func (l *eventLog) since(after uint64) []Event {
	if after >= l.latestSeq() {
		return nil
	}
	out := make([]Event, 0, l.latestSeq()-after)
	for _, ev := range l.events[after:] {
		out = append(out, cloneEvent(ev))
	}
	return out
}

// checkpointIfDue snapshots the state when the current seq hits the cadence.
func (l *eventLog) checkpointIfDue(s *engine.State) {
	if l.snapshotter == nil || l.every <= 0 {
		return
	}
	seq := l.latestSeq()
	if seq == 0 || seq%uint64(l.every) != 0 {
		return
	}
	l.checkpointAt(seq, s)
}

func (l *eventLog) checkpointAt(seq uint64, s *engine.State) {
	if l.snapshotter == nil {
		return
	}
	data, err := l.snapshotter.Snapshot(s)
	if err != nil {
		return // checkpoints are best-effort; the event log still replays
	}
	l.checkpoints[seq] = data
}

func (l *eventLog) history() History {
	evs := make([]Event, len(l.events))
	for i, ev := range l.events {
		evs[i] = cloneEvent(ev)
	}
	cps := make(map[uint64][]byte, len(l.checkpoints))
	for seq, data := range l.checkpoints {
		cps[seq] = bytes.Clone(data)
	}
	return History{
		RoomID:      l.roomID,
		RuleSet:     l.ruleSet,
		LatestSeq:   l.latestSeq(),
		Events:      evs,
		Checkpoints: cps,
	}
}

// RestoreFromHistory rebuilds the authoritative state at h.LatestSeq from the
// newest checkpoint in h plus the event suffix after that checkpoint.
//
// It is pure: the same ruleset + history always yields an identical state.
func RestoreFromHistory(rs engine.RuleSet, h History) (*engine.State, error) {
	if rs == nil {
		return nil, errors.New("room: nil ruleset")
	}
	snapper, ok := rs.(engine.Snapshotter)
	if !ok {
		return nil, fmt.Errorf("room: ruleset %q does not support snapshots", rs.Name())
	}
	var baseSeq uint64
	for seq := range h.Checkpoints {
		if seq > baseSeq {
			baseSeq = seq
		}
	}
	if baseSeq == 0 {
		return nil, errors.New("room: history has no checkpoint")
	}
	state, err := snapper.Restore(h.Checkpoints[baseSeq])
	if err != nil {
		return nil, fmt.Errorf("room: restore checkpoint seq %d: %w", baseSeq, err)
	}
	for _, ev := range h.Events {
		if ev.Seq <= baseSeq {
			continue
		}
		if err := replayEvent(rs, state, ev); err != nil {
			return nil, err
		}
	}
	return state, nil
}

func replayEvent(rs engine.RuleSet, state *engine.State, ev Event) error {
	switch ev.Type {
	case EventGameStarted:
		return nil
	case EventActionApplied:
		if ev.Action == nil {
			return fmt.Errorf("room: replay seq %d: action event without action", ev.Seq)
		}
		if err := rs.Apply(state, *ev.Action); err != nil {
			return fmt.Errorf("room: replay seq %d: action rejected: %w", ev.Seq, err)
		}
	case EventPhaseAdvanced:
		got := rs.Advance(state)
		if got != ev.Phase || state.Round != ev.Round || state.Finished != ev.Finished || state.Winner != ev.Winner {
			return fmt.Errorf(
				"room: replay seq %d diverged: got phase=%q round=%d finished=%v winner=%q, want phase=%q round=%d finished=%v winner=%q",
				ev.Seq, got, state.Round, state.Finished, state.Winner,
				ev.Phase, ev.Round, ev.Finished, ev.Winner,
			)
		}
	default:
		return fmt.Errorf("room: replay seq %d: unknown event type %q", ev.Seq, ev.Type)
	}
	return nil
}
