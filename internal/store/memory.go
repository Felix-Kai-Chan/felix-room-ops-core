// Package store provides persistence implementations for the lobby contracts:
// an in-memory Store for tests/dev and a PostgreSQL Store for production use.
package store

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/room"
)

// Memory is an in-memory lobby.Store. It keeps the same semantics as the PG
// store (atomic commits, contiguous event seq, durable metadata) and is used
// by tests to simulate process restarts.
type Memory struct {
	mu    sync.RWMutex
	rooms map[string]lobby.StoredRoom
	logs  map[string]*memoryRoom
}

type memoryRoom struct {
	events      []room.Event
	checkpoints map[uint64][]byte
	record      room.RoomRecord
}

var _ lobby.Store = (*Memory)(nil)

func NewMemory() *Memory {
	return &Memory{
		rooms: map[string]lobby.StoredRoom{},
		logs:  map[string]*memoryRoom{},
	}
}

func (m *Memory) InsertRoom(ctx context.Context, rec lobby.StoredRoom) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rooms[rec.RoomID]; ok {
		return fmt.Errorf("%w: room %q", lobby.ErrRoomExists, rec.RoomID)
	}
	if rec.CreateKey != "" {
		for _, existing := range m.rooms {
			if existing.CreateKey == rec.CreateKey {
				return fmt.Errorf("%w: create key %q", lobby.ErrRoomExists, rec.CreateKey)
			}
		}
	}
	m.rooms[rec.RoomID] = cloneStoredRoom(rec)
	return nil
}

func (m *Memory) DeleteRoom(ctx context.Context, roomID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rooms, roomID)
	delete(m.logs, roomID)
	return nil
}

func (m *Memory) GetRoom(ctx context.Context, roomID string) (lobby.StoredRoom, error) {
	if err := ctx.Err(); err != nil {
		return lobby.StoredRoom{}, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.rooms[roomID]
	if !ok {
		return lobby.StoredRoom{}, lobby.ErrRoomNotFound
	}
	return cloneStoredRoom(rec), nil
}

func (m *Memory) GetRoomByCreateKey(ctx context.Context, key string) (lobby.StoredRoom, error) {
	if err := ctx.Err(); err != nil {
		return lobby.StoredRoom{}, err
	}
	if key == "" {
		return lobby.StoredRoom{}, lobby.ErrRoomNotFound
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, rec := range m.rooms {
		if rec.CreateKey == key {
			return cloneStoredRoom(rec), nil
		}
	}
	return lobby.StoredRoom{}, lobby.ErrRoomNotFound
}

func (m *Memory) ListRooms(ctx context.Context) ([]lobby.StoredRoom, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]lobby.StoredRoom, 0, len(m.rooms))
	for _, rec := range m.rooms {
		if rec.Closed {
			continue
		}
		out = append(out, cloneStoredRoom(rec))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].RoomID < out[j].RoomID })
	return out, nil
}

func (m *Memory) CloseRoom(ctx context.Context, roomID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.rooms[roomID]
	if !ok {
		return lobby.ErrRoomNotFound
	}
	rec.Closed = true
	rec.UpdatedAt = time.Now().UTC()
	m.rooms[roomID] = rec
	return nil
}

func (m *Memory) Commit(ctx context.Context, roomID string, c room.Commit) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.rooms[roomID]
	if !ok {
		return fmt.Errorf("%w: commit room %q", lobby.ErrRoomNotFound, roomID)
	}
	state := m.logs[roomID]
	if state == nil {
		state = &memoryRoom{checkpoints: map[uint64][]byte{}}
		m.logs[roomID] = state
	}
	next := uint64(len(state.events)) + 1
	for _, ev := range c.Events {
		if ev.Seq != next {
			return fmt.Errorf("store: non-contiguous event seq %d, want %d", ev.Seq, next)
		}
		state.events = append(state.events, cloneEvent(ev))
		next++
	}
	if c.CheckpointSeq != 0 {
		state.checkpoints[c.CheckpointSeq] = bytes.Clone(c.Checkpoint)
	}
	state.record = c.Record
	rec.UpdatedAt = time.Now().UTC()
	m.rooms[roomID] = rec
	return nil
}

func (m *Memory) LoadRoom(ctx context.Context, roomID string) (room.History, room.RoomRecord, error) {
	if err := ctx.Err(); err != nil {
		return room.History{}, room.RoomRecord{}, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.rooms[roomID]
	if !ok {
		return room.History{}, room.RoomRecord{}, lobby.ErrRoomNotFound
	}
	state := m.logs[roomID]
	h := room.History{
		RoomID:      roomID,
		RuleSet:     rec.RuleSet,
		Checkpoints: map[uint64][]byte{},
	}
	var rr room.RoomRecord
	if state != nil {
		h.Events = make([]room.Event, len(state.events))
		for i, ev := range state.events {
			h.Events[i] = cloneEvent(ev)
		}
		h.LatestSeq = uint64(len(state.events))
		for seq, data := range state.checkpoints {
			h.Checkpoints[seq] = bytes.Clone(data)
		}
		rr = state.record
	}
	return h, rr, nil
}

func cloneStoredRoom(rec lobby.StoredRoom) lobby.StoredRoom {
	out := rec
	out.Config.Players = append([]string(nil), rec.Config.Players...)
	if rec.Config.Settings != nil {
		out.Config.Settings = make(map[string]int, len(rec.Config.Settings))
		for k, v := range rec.Config.Settings {
			out.Config.Settings[k] = v
		}
	}
	if rec.Config.Options != nil {
		out.Config.Options = make(map[string]string, len(rec.Config.Options))
		for k, v := range rec.Config.Options {
			out.Config.Options[k] = v
		}
	}
	if rec.Config.Hints != nil {
		out.Config.Hints = make(map[string]engine.PlayerHint, len(rec.Config.Hints))
		for k, v := range rec.Config.Hints {
			out.Config.Hints[k] = v
		}
	}
	return out
}

func cloneEvent(ev room.Event) room.Event {
	out := ev
	if ev.Action != nil {
		a := *ev.Action
		out.Action = &a
	}
	return out
}
