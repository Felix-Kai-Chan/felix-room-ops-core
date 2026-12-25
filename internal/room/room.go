package room

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"felix-room-ops-core/internal/engine"
)

type cmdKind uint8

const (
	cmdAction cmdKind = iota + 1
	cmdAdvance
	cmdView
	cmdHistory
	cmdEventsSince
	cmdStatus
)

type request struct {
	kind     cmdKind
	action   engine.Action
	viewerID string
	afterSeq uint64
	key      string
	reply    chan reply
}

type reply struct {
	event   Event
	events  []Event
	view    engine.View
	history History
	status  Status
	err     error
}

// Room is a handle to the single-writer room goroutine.
type Room struct {
	rs          engine.RuleSet
	opts        Options
	snapshotter engine.Snapshotter

	dataCh chan request // bounded data plane: player actions
	ctrlCh chan request // prioritized control plane: advance + queries

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}

	closeOnce sync.Once

	// Actor-owned; written during New/Resume before the goroutine starts,
	// read and mutated exclusively by run afterwards.
	state    *engine.State
	log      *eventLog
	deadline time.Time
	fence    Fence
}

func normalizeOptions(opts Options) Options {
	if opts.InboxSize <= 0 {
		opts.InboxSize = DefaultInboxSize
	}
	if opts.CheckpointEvery == 0 {
		opts.CheckpointEvery = DefaultCheckpointEvery
	}
	if opts.PhaseDuration < 0 {
		opts.PhaseDuration = 0
	}
	if opts.PersistTimeout <= 0 {
		opts.PersistTimeout = DefaultPersistTimeout
	}
	return opts
}

func snapshotterFor(rs engine.RuleSet) engine.Snapshotter {
	if snapper, ok := rs.(engine.Snapshotter); ok {
		return snapper
	}
	return nil
}

// New validates the config by dealing the initial state, durably records the
// game_started event (when Options.Durability is set) and starts the room
// goroutine.
func New(rs engine.RuleSet, cfg engine.GameConfig, opts Options) (*Room, error) {
	if rs == nil {
		return nil, errors.New("room: nil ruleset")
	}
	opts = normalizeOptions(opts)
	state, err := rs.NewGame(cfg)
	if err != nil {
		return nil, err
	}
	snapshotter := snapshotterFor(rs)
	if opts.Durability != nil && snapshotter == nil {
		return nil, fmt.Errorf("room: durability requires a Snapshotter ruleset (%s)", rs.Name())
	}

	log := newEventLog(state.RoomID, rs.Name(), opts.CheckpointEvery, snapshotter)
	started := log.assign(Event{Type: EventGameStarted, Round: state.Round, Phase: state.Phase})

	var cpSeq uint64
	var cpData []byte
	if snapshotter != nil {
		if data, serr := snapshotter.Snapshot(state); serr == nil {
			cpSeq, cpData = started.Seq, data
		}
	}

	var deadline time.Time
	if opts.PhaseDuration > 0 && !state.Finished {
		deadline = time.Now().Add(opts.PhaseDuration)
	}
	if opts.Durability != nil {
		commit := Commit{
			Events:        []Event{started},
			CheckpointSeq: cpSeq,
			Checkpoint:    cpData,
			Record:        recordFor(state, deadline, started.Seq),
			Fence:         opts.Fence,
		}
		if cerr := commitDurable(opts, state.RoomID, commit); cerr != nil {
			return nil, fmt.Errorf("%w: create room: %v", ErrPersistence, cerr)
		}
	}

	log.appendAssigned(started)
	if cpSeq != 0 {
		log.storeCheckpoint(cpSeq, cpData)
	}

	ctx, cancel := context.WithCancel(context.Background())
	r := &Room{
		rs:          rs,
		opts:        opts,
		snapshotter: snapshotter,
		dataCh:      make(chan request, opts.InboxSize),
		ctrlCh:      make(chan request, ctrlQueueSize),
		ctx:         ctx,
		cancel:      cancel,
		done:        make(chan struct{}),
		state:       state,
		log:         log,
		deadline:    deadline,
		fence:       opts.Fence,
	}
	go r.run()
	return r, nil
}

// Resume rebuilds a room actor from persisted history and its room record
// without re-dealing. The state is newest checkpoint + event suffix; the
// absolute Deadline in rec is preserved (a zero deadline means no armed
// phase timer; a past deadline fires immediately).
func Resume(rs engine.RuleSet, h History, rec RoomRecord, opts Options) (*Room, error) {
	if rs == nil {
		return nil, errors.New("room: nil ruleset")
	}
	opts = normalizeOptions(opts)
	snapshotter := snapshotterFor(rs)
	if snapshotter == nil {
		return nil, fmt.Errorf("room: ruleset %q does not support snapshots", rs.Name())
	}
	if opts.Durability != nil && snapshotter == nil {
		return nil, fmt.Errorf("room: durability requires a Snapshotter ruleset (%s)", rs.Name())
	}
	if rec.RoomID == "" {
		return nil, errors.New("room: resume requires a record with room id")
	}
	if len(h.Events) == 0 {
		return nil, errors.New("room: resume requires non-empty history")
	}
	if h.RoomID != "" && h.RoomID != rec.RoomID {
		return nil, fmt.Errorf("room: resume history room %q does not match record %q", h.RoomID, rec.RoomID)
	}
	state, err := RestoreFromHistory(rs, h)
	if err != nil {
		return nil, err
	}
	if state.RoomID != rec.RoomID || state.RuleSet != rs.Name() {
		return nil, fmt.Errorf("room: resumed state (%q/%q) does not match record (%q/%q)", state.RoomID, state.RuleSet, rec.RoomID, rs.Name())
	}
	if rec.Phase != "" && (state.Phase != rec.Phase || state.Round != rec.Round || state.Finished != rec.Finished || state.Winner != rec.Winner) {
		return nil, fmt.Errorf("room: resume record diverges from history at phase=%q round=%d", state.Phase, state.Round)
	}

	log, err := newSeededEventLog(rec.RoomID, rs.Name(), opts.CheckpointEvery, snapshotter, h)
	if err != nil {
		return nil, err
	}
	if rec.LatestSeq != 0 && rec.LatestSeq != log.latestSeq() {
		return nil, fmt.Errorf("room: resume record seq %d diverges from history seq %d", rec.LatestSeq, log.latestSeq())
	}

	deadline := rec.Deadline
	if state.Finished {
		deadline = time.Time{}
	}

	ctx, cancel := context.WithCancel(context.Background())
	r := &Room{
		rs:          rs,
		opts:        opts,
		snapshotter: snapshotter,
		dataCh:      make(chan request, opts.InboxSize),
		ctrlCh:      make(chan request, ctrlQueueSize),
		ctx:         ctx,
		cancel:      cancel,
		done:        make(chan struct{}),
		state:       state,
		log:         log,
		deadline:    deadline,
		fence:       opts.Fence,
	}
	go r.run()
	return r, nil
}

func recordFor(s *engine.State, deadline time.Time, latestSeq uint64) RoomRecord {
	return RoomRecord{
		RoomID:    s.RoomID,
		RuleSet:   s.RuleSet,
		Phase:     s.Phase,
		Round:     s.Round,
		Finished:  s.Finished,
		Winner:    s.Winner,
		Deadline:  deadline,
		LatestSeq: latestSeq,
	}
}

func commitDurable(opts Options, roomID string, c Commit) error {
	ctx, cancel := context.WithTimeout(context.Background(), opts.PersistTimeout)
	defer cancel()
	return opts.Durability.Commit(ctx, roomID, c)
}

func (r *Room) run() {
	defer close(r.done)

	var timer *time.Timer
	var timerC <-chan time.Time
	stopTimer := func() {
		if timer != nil {
			timer.Stop()
			timer = nil
			timerC = nil
		}
	}
	armTimer := func() {
		stopTimer()
		if r.deadline.IsZero() || r.state.Finished {
			return
		}
		delay := time.Until(r.deadline)
		if delay < 0 {
			delay = 0
		}
		timer = time.NewTimer(delay)
		timerC = timer.C
	}
	defer stopTimer()
	armTimer()

	for {
		// Control plane has priority: cancellation, timer and control/query
		// requests are always drained before player actions.
		select {
		case <-r.ctx.Done():
			r.drainOnCancel()
			return
		case req := <-r.ctrlCh:
			if r.handleCtrl(req) {
				armTimer()
			}
			continue
		case <-timerC:
			if _, err := r.advance(); err != nil {
				// Keep the actor alive and retry shortly instead of spinning
				// on an already-expired deadline.
				stopTimer()
				timer = time.NewTimer(persistRetryDelay)
				timerC = timer.C
				continue
			}
			armTimer()
			continue
		default:
		}

		select {
		case <-r.ctx.Done():
			r.drainOnCancel()
			return
		case req := <-r.ctrlCh:
			if r.handleCtrl(req) {
				armTimer()
			}
		case <-timerC:
			if _, err := r.advance(); err != nil {
				stopTimer()
				timer = time.NewTimer(persistRetryDelay)
				timerC = timer.C
				continue
			}
			armTimer()
		case req := <-r.dataCh:
			r.handleData(req)
		}
	}
}

const persistRetryDelay = 50 * time.Millisecond

// drainOnCancel wakes every queued caller with ErrClosed so nobody blocks.
func (r *Room) drainOnCancel() {
	for {
		select {
		case req := <-r.dataCh:
			req.reply <- reply{err: ErrClosed}
		case req := <-r.ctrlCh:
			req.reply <- reply{err: ErrClosed}
		default:
			return
		}
	}
}

// handleCtrl serves control/query requests. It reports whether the phase
// timer should be re-armed (a phase transition happened).
func (r *Room) handleCtrl(req request) bool {
	switch req.kind {
	case cmdAdvance:
		evs, err := r.advance()
		req.reply <- reply{events: evs, err: err}
		return err == nil && len(evs) > 0
	case cmdView:
		req.reply <- r.safe(func() reply {
			return reply{view: r.rs.Project(r.state, req.viewerID)}
		})
	case cmdHistory:
		req.reply <- r.safe(func() reply { return reply{history: r.log.history()} })
	case cmdEventsSince:
		req.reply <- r.safe(func() reply { return reply{events: r.log.since(req.afterSeq)} })
	case cmdStatus:
		req.reply <- r.safe(func() reply { return reply{status: r.status()} })
	default:
		req.reply <- reply{err: fmt.Errorf("room: unknown control command %d", req.kind)}
	}
	return false
}

func (r *Room) handleData(req request) {
	var rep reply
	func() {
		var pre []byte
		if r.opts.Durability != nil {
			data, err := r.snapshotter.Snapshot(r.state)
			if err != nil {
				rep = reply{err: fmt.Errorf("%w: pre-snapshot: %v", ErrPersistence, err)}
				return
			}
			pre = data
		}
		defer func() {
			if p := recover(); p != nil {
				if pre != nil {
					r.rollback(pre)
				}
				rep = reply{err: fmt.Errorf("%w: apply: %v", ErrPanic, p)}
			}
		}()
		if err := r.rs.Apply(r.state, req.action); err != nil {
			rep = reply{err: err}
			return
		}
		act := req.action
		ev := r.log.assign(Event{
			Type:   EventActionApplied,
			Round:  r.state.Round,
			Phase:  r.state.Phase,
			Action: &act,
		})
		cpSeq, cpData := r.dueCheckpoint(ev.Seq)
		if r.opts.Durability != nil {
			commit := Commit{
				Events:        []Event{ev},
				CheckpointSeq: cpSeq,
				Checkpoint:    cpData,
				Record:        recordFor(r.state, r.deadline, ev.Seq),
				Fence:         r.fence,
				ActionKey:     req.key,
				ActionActor:   req.action.ActorID,
			}
			if cerr := commitDurable(r.opts, r.state.RoomID, commit); cerr != nil {
				r.rollback(pre)
				if errors.Is(cerr, ErrLeaseLost) {
					r.cancel()
				}
				rep = reply{err: fmt.Errorf("%w: apply: %w", ErrPersistence, cerr)}
				return
			}
		}
		r.log.appendAssigned(ev)
		if cpSeq != 0 {
			r.log.storeCheckpoint(cpSeq, cpData)
		}
		rep = reply{event: ev}
	}()
	req.reply <- rep
}

// advance resolves the current phase. It returns the appended phase event,
// or nil when the state is terminal and nothing changed.
func (r *Room) advance() (events []Event, err error) {
	var pre []byte
	if r.opts.Durability != nil {
		data, serr := r.snapshotter.Snapshot(r.state)
		if serr != nil {
			return nil, fmt.Errorf("%w: pre-snapshot: %v", ErrPersistence, serr)
		}
		pre = data
	}
	defer func() {
		if p := recover(); p != nil {
			if pre != nil {
				r.rollback(pre)
			}
			events = nil
			err = fmt.Errorf("%w: advance: %v", ErrPanic, p)
		}
	}()
	before := r.state.Phase
	beforeRound := r.state.Round
	beforeFinished := r.state.Finished
	after := r.rs.Advance(r.state)
	if after == before && r.state.Round == beforeRound && r.state.Finished == beforeFinished {
		return nil, nil
	}
	ev := r.log.assign(Event{
		Type:     EventPhaseAdvanced,
		Round:    r.state.Round,
		Phase:    after,
		From:     before,
		Finished: r.state.Finished,
		Winner:   r.state.Winner,
	})
	cpSeq, cpData := r.dueCheckpoint(ev.Seq)
	var newDeadline time.Time
	if r.opts.PhaseDuration > 0 && !r.state.Finished {
		newDeadline = time.Now().Add(r.opts.PhaseDuration)
	}
	if r.opts.Durability != nil {
		commit := Commit{
			Events:        []Event{ev},
			CheckpointSeq: cpSeq,
			Checkpoint:    cpData,
			Record:        recordFor(r.state, newDeadline, ev.Seq),
			Fence:         r.fence,
		}
		if cerr := commitDurable(r.opts, r.state.RoomID, commit); cerr != nil {
			r.rollback(pre)
			if errors.Is(cerr, ErrLeaseLost) {
				r.cancel()
			}
			return nil, fmt.Errorf("%w: advance: %w", ErrPersistence, cerr)
		}
	}
	r.log.appendAssigned(ev)
	if cpSeq != 0 {
		r.log.storeCheckpoint(cpSeq, cpData)
	}
	r.deadline = newDeadline
	return []Event{ev}, nil
}

// dueCheckpoint snapshots the new state when the candidate seq hits the
// checkpoint cadence. Errors are best-effort: the event log still replays.
func (r *Room) dueCheckpoint(seq uint64) (uint64, []byte) {
	if r.snapshotter == nil || r.opts.CheckpointEvery <= 0 || seq == 0 {
		return 0, nil
	}
	if seq%uint64(r.opts.CheckpointEvery) != 0 {
		return 0, nil
	}
	data, err := r.snapshotter.Snapshot(r.state)
	if err != nil {
		return 0, nil
	}
	return seq, data
}

func (r *Room) rollback(pre []byte) {
	if st, err := r.snapshotter.Restore(pre); err == nil {
		r.state = st
	}
}

func (r *Room) safe(fn func() reply) reply {
	var rep reply
	func() {
		defer func() {
			if p := recover(); p != nil {
				rep = reply{err: fmt.Errorf("%w: %v", ErrPanic, p)}
			}
		}()
		rep = fn()
	}()
	return rep
}

func (r *Room) status() Status {
	return Status{
		RoomID:    r.state.RoomID,
		RuleSet:   r.state.RuleSet,
		Round:     r.state.Round,
		Phase:     r.state.Phase,
		Finished:  r.state.Finished,
		Winner:    r.state.Winner,
		LatestSeq: r.log.latestSeq(),
		Deadline:  r.deadline,
	}
}

// Submit enqueues a player action on the bounded data plane and waits for the
// actor's verdict. If the inbox is full it fails fast with ErrInboxFull
// without blocking. Cancellation of ctx after the action was enqueued does
// not undo it: the acting goroutine still processes and logs it.
func (r *Room) Submit(ctx context.Context, act engine.Action) (Event, error) {
	return r.SubmitWithKey(ctx, act, "")
}

// SubmitWithKey is Submit with a client idempotency key. Durable stores that
// support action keys persist the key in the same transaction as the action
// event; a duplicate key surfaces as ErrDuplicateAction (wrapped in
// ErrPersistence) and does not mutate state.
func (r *Room) SubmitWithKey(ctx context.Context, act engine.Action, clientMsgID string) (Event, error) {
	req := request{kind: cmdAction, action: act, key: clientMsgID, reply: make(chan reply, 1)}
	select {
	case r.dataCh <- req:
	default:
		return Event{}, ErrInboxFull
	}
	rep := r.wait(ctx, req)
	return rep.event, rep.err
}

// Advance resolves the current phase on the control plane.
func (r *Room) Advance(ctx context.Context) ([]Event, error) {
	rep := r.call(ctx, request{kind: cmdAdvance})
	return rep.events, rep.err
}

// View returns the projection for viewerID computed by the actor.
func (r *Room) View(ctx context.Context, viewerID string) (engine.View, error) {
	rep := r.call(ctx, request{kind: cmdView, viewerID: viewerID})
	return rep.view, rep.err
}

// EventsSince returns events with Seq > afterSeq (incremental backfill).
func (r *Room) EventsSince(ctx context.Context, afterSeq uint64) ([]Event, error) {
	rep := r.call(ctx, request{kind: cmdEventsSince, afterSeq: afterSeq})
	return rep.events, rep.err
}

// History returns a consistent copy of the event log and checkpoints.
func (r *Room) History(ctx context.Context) (History, error) {
	rep := r.call(ctx, request{kind: cmdHistory})
	return rep.history, rep.err
}

// Status returns a summary of the current authoritative state.
func (r *Room) Status(ctx context.Context) (Status, error) {
	rep := r.call(ctx, request{kind: cmdStatus})
	return rep.status, rep.err
}

// Close stops the room goroutine and waits for it to exit. It is idempotent.
func (r *Room) Close() {
	r.closeOnce.Do(func() {
		r.cancel()
		<-r.done
	})
}

func (r *Room) call(ctx context.Context, req request) reply {
	req.reply = make(chan reply, 1)
	select {
	case r.ctrlCh <- req:
	case <-r.done:
		return reply{err: ErrClosed}
	case <-ctx.Done():
		return reply{err: ctx.Err()}
	}
	return r.wait(ctx, req)
}

func (r *Room) wait(ctx context.Context, req request) reply {
	select {
	case rep := <-req.reply:
		return rep
	case <-r.done:
		select {
		case rep := <-req.reply:
			return rep
		default:
			return reply{err: ErrClosed}
		}
	case <-ctx.Done():
		select {
		case rep := <-req.reply:
			return rep
		default:
			return reply{err: ctx.Err()}
		}
	}
}
