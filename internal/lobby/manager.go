package lobby

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/room"
)

// Options tunes the room actors created/resumed by the manager.
type Options struct {
	PhaseDuration   time.Duration
	CheckpointEvery int
	InboxSize       int
	PersistTimeout  time.Duration

	// Leases enables multi-replica ownership. When nil the manager stays
	// single-instance (the M2 behavior).
	Leases     LeaseStore
	InstanceID string
	Endpoint   string
	LeaseTTL   time.Duration
	LeaseRenew time.Duration
	Logger     *slog.Logger
}

// Manager is the Lobby/Router implementation backed by a Store. With Leases
// set it also becomes a cluster member: it acquires a PG lease before
// resuming a room, renews it in the background and drops local handles when
// ownership is lost. Durable commits carry the fencing token so a paused old
// owner can never overwrite a new owner's history.
type Manager struct {
	mu        sync.Mutex
	rules     map[string]engine.RuleSet
	store     Store
	opts      Options
	handles   map[string]RoomHandle
	fences    map[string]room.Fence
	recovered bool
	closed    bool

	leases     LeaseStore
	instanceID string
	endpoint   string
	leaseTTL   time.Duration
	leaseRenew time.Duration
	logger     *slog.Logger

	routeMu       sync.Mutex
	heartbeatStop context.CancelFunc
	heartbeatDone chan struct{}
}

var (
	_ Backend         = (*Manager)(nil)
	_ ActionSubmitter = (*Manager)(nil)
)

// NewManager validates the ruleset registry and binds the store.
func NewManager(rules []engine.RuleSet, store Store, opts Options) (*Manager, error) {
	if store == nil {
		return nil, errors.New("lobby: nil store")
	}
	if len(rules) == 0 {
		return nil, errors.New("lobby: no rulesets registered")
	}
	reg := make(map[string]engine.RuleSet, len(rules))
	for _, rs := range rules {
		if rs == nil {
			return nil, errors.New("lobby: nil ruleset")
		}
		name := rs.Name()
		if name == "" {
			return nil, errors.New("lobby: ruleset with empty name")
		}
		if _, dup := reg[name]; dup {
			return nil, fmt.Errorf("lobby: duplicate ruleset %q", name)
		}
		reg[name] = rs
	}
	if opts.Leases != nil {
		if opts.InstanceID == "" {
			opts.InstanceID = "local"
		}
		if opts.LeaseTTL <= 0 {
			opts.LeaseTTL = 10 * time.Second
		}
		if opts.LeaseRenew <= 0 {
			opts.LeaseRenew = opts.LeaseTTL / 3
		}
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	m := &Manager{
		rules:      reg,
		store:      store,
		opts:       opts,
		handles:    map[string]RoomHandle{},
		fences:     map[string]room.Fence{},
		leases:     opts.Leases,
		instanceID: opts.InstanceID,
		endpoint:   opts.Endpoint,
		leaseTTL:   opts.LeaseTTL,
		leaseRenew: opts.LeaseRenew,
		logger:     opts.Logger,
	}
	if m.leases != nil {
		ctx, cancel := context.WithCancel(context.Background())
		m.heartbeatStop = cancel
		m.heartbeatDone = make(chan struct{})
		go m.heartbeatLoop(ctx)
	}
	return m, nil
}

func (m *Manager) roomOptions(fence room.Fence) room.Options {
	return room.Options{
		InboxSize:       m.opts.InboxSize,
		CheckpointEvery: m.opts.CheckpointEvery,
		PhaseDuration:   m.opts.PhaseDuration,
		Durability:      m.store,
		PersistTimeout:  m.opts.PersistTimeout,
		Fence:           fence,
	}
}

// Recover resumes every non-closed room this instance can own. With leases it
// first races for ownership; rooms owned by other live instances are skipped
// and will be routed/forwarded on demand.
func (m *Manager) Recover(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrClosed
	}
	if m.recovered {
		return nil
	}
	stored, err := m.store.ListRooms(ctx)
	if err != nil {
		return fmt.Errorf("lobby: list rooms: %w", err)
	}
	created := make([]RoomHandle, 0, len(stored))
	acquired := make([]Lease, 0, len(stored))
	fail := func(err error) error {
		for _, h := range created {
			h.Close()
		}
		for _, lease := range acquired {
			m.releaseLease(lease.RoomID, room.Fence{InstanceID: lease.InstanceID, Token: lease.FencingToken})
		}
		m.handles = map[string]RoomHandle{}
		m.fences = map[string]room.Fence{}
		return err
	}
	for _, rec := range stored {
		if rec.Closed {
			continue
		}
		fence := room.Fence{}
		if m.leases != nil {
			lease, ok, err := m.leases.TryAcquireLease(ctx, rec.RoomID, m.instanceID, m.endpoint, m.leaseTTL)
			if err != nil {
				return fail(fmt.Errorf("lobby: acquire lease for room %q: %w", rec.RoomID, err))
			}
			if !ok {
				continue
			}
			acquired = append(acquired, lease)
			fence = room.Fence{InstanceID: m.instanceID, Token: lease.FencingToken}
		}
		rs, ok := m.rules[rec.RuleSet]
		if !ok {
			return fail(fmt.Errorf("lobby: recover room %q: unknown ruleset %q", rec.RoomID, rec.RuleSet))
		}
		h, rr, err := m.store.LoadRoom(ctx, rec.RoomID)
		if err != nil {
			return fail(fmt.Errorf("lobby: load room %q: %w", rec.RoomID, err))
		}
		handle, err := room.Resume(rs, h, rr, m.roomOptions(fence))
		if err != nil {
			return fail(fmt.Errorf("lobby: resume room %q: %w", rec.RoomID, err))
		}
		created = append(created, handle)
		m.handles[rec.RoomID] = handle
		if fence.Token != 0 {
			m.fences[rec.RoomID] = fence
		}
	}
	m.recovered = true
	return nil
}

// Shutdown closes every live room actor, releases this instance's leases and
// leaves rooms recoverable by another instance.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	handles := make([]RoomHandle, 0, len(m.handles))
	for _, h := range m.handles {
		handles = append(handles, h)
	}
	fences := maps.Clone(m.fences)
	m.handles = map[string]RoomHandle{}
	m.fences = map[string]room.Fence{}
	stop := m.heartbeatStop
	done := m.heartbeatDone
	m.mu.Unlock()

	if stop != nil {
		stop()
		if done != nil {
			<-done
		}
	}

	var firstErr error
	for _, h := range handles {
		if err := ctx.Err(); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			break
		}
		h.Close()
	}
	for roomID, fence := range fences {
		if m.leases == nil {
			continue
		}
		if err := m.releaseLeaseErr(roomID, fence); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (m *Manager) releaseLease(roomID string, fence room.Fence) {
	_ = m.releaseLeaseErr(roomID, fence)
}

func (m *Manager) releaseLeaseErr(roomID string, fence room.Fence) error {
	if m.leases == nil || fence.Token == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := m.leases.ReleaseLease(ctx, roomID, fence.InstanceID, fence.Token)
	if err != nil && !errors.Is(err, ErrNoOwner) {
		m.logger.Warn("lease_release_failed", "room_id", roomID, "error", err.Error())
		return err
	}
	return nil
}

func (m *Manager) heartbeatLoop(ctx context.Context) {
	defer close(m.heartbeatDone)
	interval := m.leaseRenew
	if interval <= 0 {
		interval = m.leaseTTL / 3
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.renewLeases()
		}
	}
}

func (m *Manager) renewLeases() {
	type owned struct {
		roomID string
		fence  room.Fence
	}
	m.mu.Lock()
	items := make([]owned, 0, len(m.fences))
	for roomID, fence := range m.fences {
		items = append(items, owned{roomID: roomID, fence: fence})
	}
	leases, ttl := m.leases, m.leaseTTL
	m.mu.Unlock()
	if leases == nil {
		return
	}
	for _, it := range items {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, ok, err := leases.RenewLease(ctx, it.roomID, it.fence.InstanceID, it.fence.Token, ttl)
		cancel()
		if err != nil {
			m.logger.Warn("lease_renew_failed", "room_id", it.roomID, "error", err.Error())
			continue
		}
		if !ok {
			m.logger.Warn("lease_lost", "room_id", it.roomID, "instance_id", it.fence.InstanceID, "token", it.fence.Token)
			m.dropIfFence(it.roomID, it.fence)
		}
	}
}

func (m *Manager) dropIfFence(roomID string, fence room.Fence) {
	m.mu.Lock()
	if m.fences[roomID] != fence {
		m.mu.Unlock()
		return
	}
	delete(m.fences, roomID)
	h := m.handles[roomID]
	delete(m.handles, roomID)
	m.mu.Unlock()
	if h != nil {
		h.Close()
	}
}

func (m *Manager) dropIfCurrent(roomID string, h RoomHandle) {
	m.mu.Lock()
	if m.handles[roomID] != h {
		m.mu.Unlock()
		return
	}
	delete(m.handles, roomID)
	delete(m.fences, roomID)
	m.mu.Unlock()
	h.Close()
}

// Lookup implements Router and only reports rooms owned by this process.
func (m *Manager) Lookup(roomID string) (RoomHandle, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, false
	}
	h, ok := m.handles[roomID]
	return h, ok
}

// Route resolves a room to a local handle, acquiring ownership if the lease is
// free or expired. Rooms owned elsewhere return *RemoteRoomError.
func (m *Manager) Route(ctx context.Context, roomID string) (RoomHandle, error) {
	if h, ok := m.Lookup(roomID); ok {
		return h, nil
	}
	return m.ensureLocal(ctx, roomID)
}

func (m *Manager) ensureLocal(ctx context.Context, roomID string) (RoomHandle, error) {
	if roomID == "" {
		return nil, fmt.Errorf("%w: room id is required", ErrInvalidRequest)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, ErrClosed
	}
	if h, ok := m.handles[roomID]; ok {
		m.mu.Unlock()
		return h, nil
	}
	leases := m.leases
	m.mu.Unlock()
	if leases == nil {
		return nil, ErrRoomNotFound
	}

	m.routeMu.Lock()
	defer m.routeMu.Unlock()

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, ErrClosed
	}
	if h, ok := m.handles[roomID]; ok {
		m.mu.Unlock()
		return h, nil
	}
	instanceID, endpoint, ttl := m.instanceID, m.endpoint, m.leaseTTL
	m.mu.Unlock()

	stored, err := m.store.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if stored.Closed {
		return nil, ErrRoomNotFound
	}
	lease, ok, err := leases.TryAcquireLease(ctx, roomID, instanceID, endpoint, ttl)
	if err != nil {
		return nil, fmt.Errorf("lobby: acquire lease for room %q: %w", roomID, err)
	}
	if !ok {
		owner, err := leases.GetLease(ctx, roomID)
		if err != nil {
			if errors.Is(err, ErrNoOwner) {
				return nil, ErrRoomNotFound
			}
			return nil, fmt.Errorf("lobby: resolve owner for room %q: %w", roomID, err)
		}
		return nil, &RemoteRoomError{Owner: owner}
	}
	fence := room.Fence{InstanceID: instanceID, Token: lease.FencingToken}

	rs, ok := m.rules[stored.RuleSet]
	if !ok {
		m.releaseLease(roomID, fence)
		return nil, fmt.Errorf("lobby: room %q has unknown ruleset %q", roomID, stored.RuleSet)
	}
	hist, rec, err := m.store.LoadRoom(ctx, roomID)
	if err != nil {
		m.releaseLease(roomID, fence)
		return nil, fmt.Errorf("lobby: load room %q: %w", roomID, err)
	}
	handle, err := room.Resume(rs, hist, rec, m.roomOptions(fence))
	if err != nil {
		m.releaseLease(roomID, fence)
		return nil, fmt.Errorf("lobby: resume room %q: %w", roomID, err)
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		handle.Close()
		m.releaseLease(roomID, fence)
		return nil, ErrClosed
	}
	if existing, ok := m.handles[roomID]; ok {
		m.mu.Unlock()
		handle.Close()
		m.releaseLease(roomID, fence)
		return existing, nil
	}
	m.handles[roomID] = handle
	m.fences[roomID] = fence
	m.mu.Unlock()
	m.logger.Info("room_acquired", "room_id", roomID, "instance_id", instanceID, "fencing_token", fence.Token)
	return handle, nil
}

// CreateRoom validates the ruleset config, deals the room durably and
// registers it. Replaying the same IdempotencyKey returns the original room.
func (m *Manager) CreateRoom(ctx context.Context, req CreateRoomRequest) (RoomInfo, error) {
	if m == nil {
		return RoomInfo{}, errors.New("lobby: nil manager")
	}
	rs, ok := m.rules[req.RuleSet]
	if !ok {
		return RoomInfo{}, fmt.Errorf("%w: unknown rule_set %q", engine.ErrInvalidConfig, req.RuleSet)
	}
	if req.CreatorID != "" && !slices.Contains(req.Players, req.CreatorID) {
		return RoomInfo{}, fmt.Errorf("%w: creator %q is not in players", ErrNotMember, req.CreatorID)
	}
	if err := ctx.Err(); err != nil {
		return RoomInfo{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return RoomInfo{}, ErrClosed
	}
	if req.IdempotencyKey != "" {
		existing, err := m.store.GetRoomByCreateKey(ctx, req.IdempotencyKey)
		switch {
		case err == nil:
			if existing.Closed {
				return RoomInfo{}, ErrRoomNotFound
			}
			if !sameCreateRequest(existing, req) {
				return RoomInfo{}, ErrIdempotencyConflict
			}
			h, ok := m.handles[existing.RoomID]
			if !ok {
				owner, oerr := m.ownerOf(ctx, existing.RoomID)
				if oerr == nil && owner.InstanceID != m.instanceID {
					return RoomInfo{}, &RemoteRoomError{Owner: owner}
				}
				return RoomInfo{}, ErrRoomNotFound
			}
			return m.buildInfo(ctx, h, existing)
		case !errors.Is(err, ErrRoomNotFound):
			return RoomInfo{}, fmt.Errorf("lobby: lookup idempotency key: %w", err)
		}
	}

	roomID, err := newRoomID()
	if err != nil {
		return RoomInfo{}, fmt.Errorf("lobby: generate room id: %w", err)
	}
	seed := int64(0)
	if req.Seed != nil {
		seed = *req.Seed
	} else {
		seed, err = newSeed()
		if err != nil {
			return RoomInfo{}, fmt.Errorf("lobby: generate seed: %w", err)
		}
	}
	cfg := engine.GameConfig{
		RoomID:   roomID,
		Players:  slices.Clone(req.Players),
		Seed:     seed,
		Settings: maps.Clone(req.Settings),
		Options:  maps.Clone(req.Options),
		Hints:    maps.Clone(req.Hints),
	}
	if _, err := rs.NewGame(cfg); err != nil {
		return RoomInfo{}, err
	}

	now := time.Now().UTC()
	stored := StoredRoom{
		RoomID:    roomID,
		RuleSet:   req.RuleSet,
		Config:    cfg,
		CreateKey: req.IdempotencyKey,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := m.store.InsertRoom(ctx, stored); err != nil {
		return RoomInfo{}, fmt.Errorf("lobby: insert room: %w", err)
	}
	fence := room.Fence{}
	lease := Lease{}
	haveLease := false
	if m.leases != nil {
		lease, ok, err = m.leases.TryAcquireLease(ctx, roomID, m.instanceID, m.endpoint, m.leaseTTL)
		if err != nil || !ok {
			_ = m.store.DeleteRoom(context.Background(), roomID)
			if err != nil {
				return RoomInfo{}, fmt.Errorf("lobby: acquire lease for room %q: %w", roomID, err)
			}
			return RoomInfo{}, fmt.Errorf("lobby: room %q already has an owner", roomID)
		}
		fence = room.Fence{InstanceID: m.instanceID, Token: lease.FencingToken}
		haveLease = true
	}
	handle, err := room.New(rs, cfg, m.roomOptions(fence))
	if err != nil {
		if haveLease {
			m.releaseLease(roomID, fence)
		}
		_ = m.store.DeleteRoom(context.Background(), roomID)
		return RoomInfo{}, fmt.Errorf("lobby: create room: %w", err)
	}
	m.handles[roomID] = handle
	if haveLease {
		m.fences[roomID] = fence
	}
	return m.buildInfo(ctx, handle, stored)
}

// JoinRoom verifies membership and returns the room's public info.
func (m *Manager) JoinRoom(ctx context.Context, req JoinRequest) (RoomInfo, error) {
	if req.RoomID == "" || req.PlayerID == "" {
		return RoomInfo{}, fmt.Errorf("%w: room_id and player_id are required", ErrInvalidRequest)
	}
	stored, err := m.store.GetRoom(ctx, req.RoomID)
	if err != nil {
		return RoomInfo{}, err
	}
	if stored.Closed {
		return RoomInfo{}, ErrRoomNotFound
	}
	if !slices.Contains(stored.Config.Players, req.PlayerID) {
		return RoomInfo{}, ErrNotMember
	}
	h, err := m.ensureLocal(ctx, req.RoomID)
	if err != nil {
		return RoomInfo{}, err
	}
	return m.buildInfo(ctx, h, stored)
}

// GetRoom returns public room info by id.
func (m *Manager) GetRoom(ctx context.Context, roomID string) (RoomInfo, error) {
	stored, err := m.store.GetRoom(ctx, roomID)
	if err != nil {
		return RoomInfo{}, err
	}
	if stored.Closed {
		return RoomInfo{}, ErrRoomNotFound
	}
	h, err := m.ensureLocal(ctx, roomID)
	if err != nil {
		return RoomInfo{}, err
	}
	return m.buildInfo(ctx, h, stored)
}

// ListRooms returns public info for rooms owned by this instance ordered by
// room id. Other replicas' rooms are reachable through Route/forwarding.
func (m *Manager) ListRooms(ctx context.Context) ([]RoomInfo, error) {
	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}
	stored, err := m.store.ListRooms(ctx)
	if err != nil {
		return nil, fmt.Errorf("lobby: list rooms: %w", err)
	}
	sort.Slice(stored, func(i, j int) bool { return stored[i].RoomID < stored[j].RoomID })
	out := make([]RoomInfo, 0, len(stored))
	for _, rec := range stored {
		if rec.Closed {
			continue
		}
		h, ok := m.Lookup(rec.RoomID)
		if !ok {
			continue
		}
		info, err := m.buildInfo(ctx, h, rec)
		if err != nil {
			if errors.Is(err, room.ErrClosed) {
				continue
			}
			return nil, err
		}
		out = append(out, info)
	}
	return out, nil
}

// CloseRoom requires playerID to be a member of the room. It closes the actor,
// marks the room closed and releases the ownership lease.
func (m *Manager) CloseRoom(ctx context.Context, roomID, playerID string) error {
	if roomID == "" || playerID == "" {
		return fmt.Errorf("%w: room_id and player_id are required", ErrInvalidRequest)
	}
	stored, err := m.store.GetRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if !slices.Contains(stored.Config.Players, playerID) {
		return ErrNotMember
	}
	if _, err := m.ensureLocal(ctx, roomID); err != nil {
		return err
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrClosed
	}
	h, ok := m.handles[roomID]
	if !ok {
		m.mu.Unlock()
		return ErrRoomNotFound
	}
	delete(m.handles, roomID)
	fence := m.fences[roomID]
	delete(m.fences, roomID)
	m.mu.Unlock()

	h.Close()
	if err := m.store.CloseRoom(ctx, roomID); err != nil {
		return fmt.Errorf("lobby: close room: %w", err)
	}
	if fence.Token != 0 {
		return m.releaseLeaseErr(roomID, fence)
	}
	return nil
}

// ForceCloseRoom is the admin-only escape hatch. Transport layers must verify
// an admin credential before calling it; normal players use CloseRoom above,
// which enforces membership.
func (m *Manager) ForceCloseRoom(ctx context.Context, roomID string) error {
	if roomID == "" {
		return fmt.Errorf("%w: room_id is required", ErrInvalidRequest)
	}
	if _, err := m.store.GetRoom(ctx, roomID); err != nil {
		return err
	}
	if _, err := m.ensureLocal(ctx, roomID); err != nil {
		return err
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrClosed
	}
	h, ok := m.handles[roomID]
	if !ok {
		m.mu.Unlock()
		return ErrRoomNotFound
	}
	delete(m.handles, roomID)
	fence := m.fences[roomID]
	delete(m.fences, roomID)
	m.mu.Unlock()
	h.Close()
	if err := m.store.CloseRoom(ctx, roomID); err != nil {
		return fmt.Errorf("lobby: close room: %w", err)
	}
	if fence.Token != 0 {
		return m.releaseLeaseErr(roomID, fence)
	}
	return nil
}

// SubmitAction routes an action to the room owner with durable idempotency.
func (m *Manager) SubmitAction(ctx context.Context, req ActionSubmitRequest) (room.Event, bool, error) {
	h, err := m.Route(ctx, req.RoomID)
	if err != nil {
		return room.Event{}, false, err
	}
	req.Action.ActorID = req.PlayerID
	key := strings.TrimSpace(req.ClientMsgID)
	keys, hasKeys := m.store.(ActionKeyStore)

	if key != "" && hasKeys {
		seq, found, err := keys.FindActionKey(ctx, req.RoomID, req.PlayerID, key)
		if err != nil {
			return room.Event{}, false, err
		}
		if found {
			if ev, ok := replayEvent(ctx, h, seq); ok {
				return ev, true, nil
			}
		}
	}

	var ev room.Event
	if key != "" {
		ev, err = h.SubmitWithKey(ctx, req.Action, key)
	} else {
		ev, err = h.Submit(ctx, req.Action)
	}
	if err != nil {
		if key != "" && hasKeys && errors.Is(err, room.ErrDuplicateAction) {
			seq, found, ferr := keys.FindActionKey(ctx, req.RoomID, req.PlayerID, key)
			if ferr == nil && found {
				if replayed, ok := replayEvent(ctx, h, seq); ok {
					return replayed, true, nil
				}
			}
		}
		if errors.Is(err, room.ErrLeaseLost) {
			m.dropIfCurrent(req.RoomID, h)
		}
		return room.Event{}, false, err
	}
	return ev, false, nil
}

func replayEvent(ctx context.Context, h RoomHandle, seq uint64) (room.Event, bool) {
	if seq == 0 {
		return room.Event{}, false
	}
	events, err := h.EventsSince(ctx, seq-1)
	if err != nil {
		return room.Event{}, false
	}
	for _, ev := range events {
		if ev.Seq == seq {
			return ev, true
		}
	}
	return room.Event{}, false
}

func (m *Manager) ownerOf(ctx context.Context, roomID string) (Lease, error) {
	if m.leases == nil {
		return Lease{}, ErrNoOwner
	}
	return m.leases.GetLease(ctx, roomID)
}

func (m *Manager) buildInfo(ctx context.Context, h RoomHandle, stored StoredRoom) (RoomInfo, error) {
	status, err := h.Status(ctx)
	if err != nil {
		return RoomInfo{}, err
	}
	view, err := h.View(ctx, "lobby")
	if err != nil {
		return RoomInfo{}, err
	}
	players := make([]PlayerInfo, 0, len(view.Players))
	for _, p := range view.Players {
		players = append(players, PlayerInfo{ID: p.ID, Seat: p.Seat, Alive: p.Alive})
	}
	owner := m.instanceID
	if owner == "" {
		owner = "local"
	}
	var fencingToken uint64
	if m.leases != nil {
		if lease, lerr := m.leases.GetLease(ctx, stored.RoomID); lerr == nil {
			owner = lease.InstanceID
			fencingToken = lease.FencingToken
		}
	}
	return RoomInfo{
		RoomID:       stored.RoomID,
		Owner:        owner,
		FencingToken: fencingToken,
		RuleSet:      stored.RuleSet,
		Phase:        status.Phase,
		Round:        status.Round,
		Finished:     status.Finished,
		Winner:       status.Winner,
		Players:      players,
		LatestSeq:    status.LatestSeq,
		Deadline:     status.Deadline,
		CreatedAt:    stored.CreatedAt,
		UpdatedAt:    stored.UpdatedAt,
	}, nil
}

func sameCreateRequest(existing StoredRoom, req CreateRoomRequest) bool {
	cfg := existing.Config
	if existing.RuleSet != req.RuleSet || !slices.Equal(cfg.Players, req.Players) {
		return false
	}
	if req.Seed != nil && cfg.Seed != *req.Seed {
		return false
	}
	return maps.Equal(cfg.Settings, req.Settings) &&
		maps.Equal(cfg.Options, req.Options) &&
		maps.Equal(cfg.Hints, req.Hints)
}

func newRoomID() (string, error) {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "r_" + hex.EncodeToString(b[:]), nil
}

func newSeed() (int64, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	return int64(binary.LittleEndian.Uint64(b[:])), nil
}
