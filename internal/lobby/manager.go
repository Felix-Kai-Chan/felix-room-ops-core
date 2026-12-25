package lobby

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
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
}

// Manager is the in-process Lobby/Router implementation backed by a Store.
type Manager struct {
	mu        sync.Mutex
	rules     map[string]engine.RuleSet
	store     Store
	opts      Options
	handles   map[string]RoomHandle
	recovered bool
	closed    bool
}

var _ Backend = (*Manager)(nil)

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
	return &Manager{
		rules:   reg,
		store:   store,
		opts:    opts,
		handles: map[string]RoomHandle{},
	}, nil
}

func (m *Manager) roomOptions() room.Options {
	return room.Options{
		InboxSize:       m.opts.InboxSize,
		CheckpointEvery: m.opts.CheckpointEvery,
		PhaseDuration:   m.opts.PhaseDuration,
		Durability:      m.store,
		PersistTimeout:  m.opts.PersistTimeout,
	}
}

// Recover resumes every non-closed room persisted in the store. It must run
// before serving requests and is idempotent.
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
	fail := func(err error) error {
		for _, h := range created {
			h.Close()
		}
		m.handles = map[string]RoomHandle{}
		return err
	}
	for _, rec := range stored {
		if rec.Closed {
			continue
		}
		rs, ok := m.rules[rec.RuleSet]
		if !ok {
			return fail(fmt.Errorf("lobby: recover room %q: unknown ruleset %q", rec.RoomID, rec.RuleSet))
		}
		h, rr, err := m.store.LoadRoom(ctx, rec.RoomID)
		if err != nil {
			return fail(fmt.Errorf("lobby: load room %q: %w", rec.RoomID, err))
		}
		handle, err := room.Resume(rs, h, rr, m.roomOptions())
		if err != nil {
			return fail(fmt.Errorf("lobby: resume room %q: %w", rec.RoomID, err))
		}
		created = append(created, handle)
		m.handles[rec.RoomID] = handle
	}
	m.recovered = true
	return nil
}

// Shutdown closes every live room actor without marking rooms closed so they
// can be recovered on the next boot.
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
	m.handles = map[string]RoomHandle{}
	m.mu.Unlock()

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
	return firstErr
}

// Lookup implements Router.
func (m *Manager) Lookup(roomID string) (RoomHandle, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, false
	}
	h, ok := m.handles[roomID]
	return h, ok
}

func (m *Manager) liveHandle(roomID string) (RoomHandle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, ErrClosed
	}
	h, ok := m.handles[roomID]
	if !ok {
		return nil, ErrRoomNotFound
	}
	return h, nil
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
	handle, err := room.New(rs, cfg, m.roomOptions())
	if err != nil {
		_ = m.store.DeleteRoom(context.Background(), roomID)
		return RoomInfo{}, fmt.Errorf("lobby: create room: %w", err)
	}
	m.handles[roomID] = handle
	return m.buildInfo(ctx, handle, stored)
}

// JoinRoom verifies membership and returns the room's public info.
func (m *Manager) JoinRoom(ctx context.Context, req JoinRequest) (RoomInfo, error) {
	if req.RoomID == "" || req.PlayerID == "" {
		return RoomInfo{}, fmt.Errorf("%w: room_id and player_id are required", ErrInvalidRequest)
	}
	h, err := m.liveHandle(req.RoomID)
	if err != nil {
		return RoomInfo{}, err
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
	return m.buildInfo(ctx, h, stored)
}

// GetRoom returns public room info by id.
func (m *Manager) GetRoom(ctx context.Context, roomID string) (RoomInfo, error) {
	h, err := m.liveHandle(roomID)
	if err != nil {
		return RoomInfo{}, err
	}
	stored, err := m.store.GetRoom(ctx, roomID)
	if err != nil {
		return RoomInfo{}, err
	}
	return m.buildInfo(ctx, h, stored)
}

// ListRooms returns public info for all live rooms ordered by room id.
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

// CloseRoom requires playerID to be a member of the room. It closes the actor
// and marks the room closed in the store.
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
	m.mu.Unlock()

	h.Close()
	if err := m.store.CloseRoom(ctx, roomID); err != nil {
		return fmt.Errorf("lobby: close room: %w", err)
	}
	return nil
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
	return RoomInfo{
		RoomID:    stored.RoomID,
		RuleSet:   stored.RuleSet,
		Phase:     status.Phase,
		Round:     status.Round,
		Finished:  status.Finished,
		Winner:    status.Winner,
		Players:   players,
		LatestSeq: status.LatestSeq,
		Deadline:  status.Deadline,
		CreatedAt: stored.CreatedAt,
		UpdatedAt: stored.UpdatedAt,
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
