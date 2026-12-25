package gateway

import (
	"sync"
	"time"

	"felix-room-ops-core/internal/room"
)

// actionDedup remembers successful action submissions by
// (room, player, client_msg_id) so transport retries do not execute twice.
// It is intentionally in-process for M2; cross-restart idempotency for
// economy writes lands with the PG transaction work.
type actionDedup struct {
	mu      sync.Mutex
	entries map[string]dedupEntry
	ttl     time.Duration
	now     func() time.Time
}

type dedupEntry struct {
	event   room.Event
	expires time.Time
}

func newActionDedup(ttl time.Duration, now func() time.Time) *actionDedup {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	if now == nil {
		now = time.Now
	}
	return &actionDedup{entries: map[string]dedupEntry{}, ttl: ttl, now: now}
}

func dedupKey(roomID, playerID, clientMsgID string) string {
	return roomID + "\x00" + playerID + "\x00" + clientMsgID
}

func (d *actionDedup) Get(roomID, playerID, clientMsgID string) (room.Event, bool) {
	if d == nil || clientMsgID == "" {
		return room.Event{}, false
	}
	key := dedupKey(roomID, playerID, clientMsgID)
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	entry, ok := d.entries[key]
	if !ok {
		return room.Event{}, false
	}
	if !entry.expires.After(now) {
		delete(d.entries, key)
		return room.Event{}, false
	}
	return entry.event, true
}

func (d *actionDedup) Put(roomID, playerID, clientMsgID string, ev room.Event) {
	if d == nil || clientMsgID == "" {
		return
	}
	key := dedupKey(roomID, playerID, clientMsgID)
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.entries) > 1024 && len(d.entries)%256 == 0 {
		for k, entry := range d.entries {
			if !entry.expires.After(now) {
				delete(d.entries, k)
			}
		}
	}
	d.entries[key] = dedupEntry{event: ev, expires: now.Add(d.ttl)}
}
