package lobby

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrNoOwner means a room has no live owner lease in the directory.
var ErrNoOwner = errors.New("lobby: room has no owner")

// Lease describes which instance owns the single writer for a room.
type Lease struct {
	RoomID       string    `json:"room_id"`
	InstanceID   string    `json:"instance_id"`
	Endpoint     string    `json:"endpoint,omitempty"`
	FencingToken uint64    `json:"fencing_token"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// RemoteRoomError is returned when a room is hosted by another instance.
// Gateways either forward the request to Owner.Endpoint or redirect clients.
type RemoteRoomError struct {
	Owner Lease
}

func (e *RemoteRoomError) Error() string {
	return fmt.Sprintf("lobby: room %q is owned by instance %q (%s)", e.Owner.RoomID, e.Owner.InstanceID, e.Owner.Endpoint)
}

// LeaseStore is the shared room directory used by multi-replica deployments.
// Implementations must make TryAcquireLease atomic: at most one live owner per
// room, and every successful acquisition bumps FencingToken.
type LeaseStore interface {
	TryAcquireLease(ctx context.Context, roomID, instanceID, endpoint string, ttl time.Duration) (Lease, bool, error)
	RenewLease(ctx context.Context, roomID, instanceID string, token uint64, ttl time.Duration) (Lease, bool, error)
	ReleaseLease(ctx context.Context, roomID, instanceID string, token uint64) error
	GetLease(ctx context.Context, roomID string) (Lease, error)
}

// ActionKeyStore persists client idempotency keys together with the action
// event, so replays after a restart or on another instance return the original
// event instead of applying the action twice.
type ActionKeyStore interface {
	FindActionKey(ctx context.Context, roomID, playerID, clientMsgID string) (seq uint64, found bool, err error)
}
