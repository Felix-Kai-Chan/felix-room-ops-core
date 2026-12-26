// Package lobby owns the room directory and creation contract.
//
// The interface is deliberately storage- and process-agnostic: M2 ships an
// in-process Manager backed by a PG or in-memory Store, and later milestones
// can swap the directory/routing implementation behind the same contracts.
package lobby

import (
	"context"
	"errors"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/room"
)

var (
	ErrRoomNotFound        = errors.New("lobby: room not found")
	ErrRoomExists          = errors.New("lobby: room already exists")
	ErrNotMember           = errors.New("lobby: player is not a member of the room")
	ErrIdempotencyConflict = errors.New("lobby: idempotency key reused with a different request")
	ErrClosed              = errors.New("lobby: manager closed")
	ErrInvalidRequest      = errors.New("lobby: invalid request")
)

// RoomHandle is the actor surface the lobby/router needs. *room.Room
// satisfies it.
type RoomHandle interface {
	Submit(ctx context.Context, act engine.Action) (room.Event, error)
	SubmitWithKey(ctx context.Context, act engine.Action, clientMsgID string) (room.Event, error)
	Advance(ctx context.Context) ([]room.Event, error)
	View(ctx context.Context, viewerID string) (engine.View, error)
	EventsSince(ctx context.Context, afterSeq uint64) ([]room.Event, error)
	History(ctx context.Context) (room.History, error)
	Status(ctx context.Context) (room.Status, error)
	Close()
}

// Router resolves room ids to live handles. Replicas return a
// *RemoteRoomError when another instance owns the room; gateways can then
// forward the request to the owner instead of assuming process locality.
type Router interface {
	Lookup(roomID string) (RoomHandle, bool)
	Route(ctx context.Context, roomID string) (RoomHandle, error)
}

// Lobby is the create/join/query/close contract for rooms.
type Lobby interface {
	CreateRoom(ctx context.Context, req CreateRoomRequest) (RoomInfo, error)
	JoinRoom(ctx context.Context, req JoinRequest) (RoomInfo, error)
	GetRoom(ctx context.Context, roomID string) (RoomInfo, error)
	ListRooms(ctx context.Context) ([]RoomInfo, error)
	CloseRoom(ctx context.Context, roomID, playerID string) error
}

// Backend is the lobby surface consumed by transport gateways.
type Backend interface {
	Lobby
	Router
	ActionSubmitter
}

// ActionSubmitRequest is a player action plus its optional client-side
// idempotency key. The actor is always derived from the authenticated token.
type ActionSubmitRequest struct {
	RoomID      string
	PlayerID    string
	ClientMsgID string
	Action      engine.Action
}

// ActionSubmitter submits actions through the router with durable idempotency.
// The bool result reports whether a stored replay was returned.
type ActionSubmitter interface {
	SubmitAction(ctx context.Context, req ActionSubmitRequest) (room.Event, bool, error)
}

// CreateRoomRequest starts a room with a full seat list. IdempotencyKey is
// optional; replaying the same key returns the original room.
type CreateRoomRequest struct {
	CreatorID      string                       `json:"creator_id,omitempty"`
	RuleSet        string                       `json:"rule_set"`
	Players        []string                     `json:"players"`
	Seed           *int64                       `json:"seed,omitempty"`
	Settings       map[string]int               `json:"settings,omitempty"`
	Options        map[string]string            `json:"options,omitempty"`
	Hints          map[string]engine.PlayerHint `json:"hints,omitempty"`
	IdempotencyKey string                       `json:"idempotency_key,omitempty"`
}

// JoinRequest verifies membership and returns the current public room info.
// Seats are fixed at creation; joining does not mutate the roster.
type JoinRequest struct {
	RoomID   string `json:"room_id"`
	PlayerID string `json:"player_id"`
}

// PlayerInfo is the public roster entry exposed by the lobby (no roles).
type PlayerInfo struct {
	ID    string `json:"id"`
	Seat  int    `json:"seat"`
	Alive bool   `json:"alive"`
}

// RoomInfo is the lobby view of a room. It never contains roles or private
// ruleset data.
type RoomInfo struct {
	RoomID       string         `json:"room_id"`
	Owner        string         `json:"owner"`
	FencingToken uint64         `json:"fencing_token"`
	RuleSet      string         `json:"rule_set"`
	Phase        engine.Phase   `json:"phase"`
	Round        int            `json:"round"`
	Finished     bool           `json:"finished"`
	Winner       engine.Faction `json:"winner,omitempty"`
	Players      []PlayerInfo   `json:"players"`
	LatestSeq    uint64         `json:"latest_seq"`
	Deadline     time.Time      `json:"deadline,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

// StoredRoom is the durable lobby metadata for one room.
type StoredRoom struct {
	RoomID    string
	RuleSet   string
	Config    engine.GameConfig
	CreateKey string
	Closed    bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Repository persists lobby metadata/idempotency keys.
type Repository interface {
	InsertRoom(ctx context.Context, rec StoredRoom) error
	DeleteRoom(ctx context.Context, roomID string) error
	GetRoom(ctx context.Context, roomID string) (StoredRoom, error)
	GetRoomByCreateKey(ctx context.Context, key string) (StoredRoom, error)
	// ListRooms returns non-closed rooms ordered by room id.
	ListRooms(ctx context.Context) ([]StoredRoom, error)
	CloseRoom(ctx context.Context, roomID string) error
}

// Store is everything the lobby/actor persistence needs: metadata CRUD,
// atomic actor commits and history loading for recovery.
type Store interface {
	Repository
	room.Durability
	LoadRoom(ctx context.Context, roomID string) (room.History, room.RoomRecord, error)
}
