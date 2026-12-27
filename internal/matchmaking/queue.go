package matchmaking

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
	"time"

	"felix-room-ops-core/internal/engine"
)

var (
	ErrInvalidRuleSet = errors.New("matchmaking: invalid rule set")
	ErrInvalidSeats   = errors.New("matchmaking: seats must be between 2 and 16")
)

// Ticket is a durable-shaped matchmaking request. The in-memory queue is the
// first implementation; the interface is intentionally small so a PG/Redis
// queue can replace it without changing the gateway contract.
type Ticket struct {
	ID        string      `json:"ticket_id"`
	PlayerID  string      `json:"player_id"`
	RuleSet   string      `json:"rule_set"`
	Seats     int         `json:"seats"`
	PityRole  engine.Role `json:"pity_role,omitempty"`
	CreatedAt time.Time   `json:"created_at"`
	RoomID    string      `json:"room_id,omitempty"`
}

// Ready is returned when a full group is available.
type Ready struct {
	RuleSet string
	Seats   int
	Tickets []Ticket
	Players []string
}

type Queue struct {
	mu        sync.Mutex
	byPlayer  map[string]Ticket
	queues    map[string][]Ticket
	matched   map[string]Ticket
	matchedAt map[string]time.Time
	now       func() time.Time
}

func New(now func() time.Time) *Queue {
	if now == nil {
		now = time.Now
	}
	return &Queue{
		byPlayer:  map[string]Ticket{},
		queues:    map[string][]Ticket{},
		matched:   map[string]Ticket{},
		matchedAt: map[string]time.Time{},
		now:       now,
	}
}

func (q *Queue) Join(playerID, ruleSet string, seats int) (Ticket, *Ready, error) {
	return q.JoinWithHint(playerID, ruleSet, seats, "")
}

// JoinWithHint queues a player and carries an optional redeemed role hint
// (from a points-based identity redemption) into the matched room.
func (q *Queue) JoinWithHint(playerID, ruleSet string, seats int, pityRole engine.Role) (Ticket, *Ready, error) {
	if playerID == "" || ruleSet == "" || seats < 2 || seats > 16 {
		return Ticket{}, nil, ErrInvalidSeats
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if existing, ok := q.byPlayer[playerID]; ok {
		if existing.RuleSet == ruleSet && existing.Seats == seats {
			if pityRole != "" && existing.PityRole != pityRole {
				existing.PityRole = pityRole
				q.updateTicketLocked(existing)
			}
			return existing, nil, nil
		}
		q.removeLocked(playerID)
	}
	if matched, ok := q.matchedStatusLocked(playerID); ok {
		return matched, nil, nil
	}
	ticket := Ticket{
		ID:        newID("mt"),
		PlayerID:  playerID,
		RuleSet:   ruleSet,
		Seats:     seats,
		PityRole:  pityRole,
		CreatedAt: q.now().UTC(),
	}
	q.byPlayer[playerID] = ticket
	key := queueKey(ruleSet, seats)
	q.queues[key] = append(q.queues[key], ticket)

	if len(q.queues[key]) < seats {
		return ticket, nil, nil
	}
	group := append([]Ticket(nil), q.queues[key][:seats]...)
	q.queues[key] = append([]Ticket(nil), q.queues[key][seats:]...)
	ready := &Ready{RuleSet: ruleSet, Seats: seats, Tickets: group, Players: make([]string, 0, len(group))}
	for _, t := range group {
		delete(q.byPlayer, t.PlayerID)
		ready.Players = append(ready.Players, t.PlayerID)
	}
	return ticket, ready, nil
}

// Match marks a ready group with the created room id.
func (q *Queue) Match(ready Ready, roomID string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, t := range ready.Tickets {
		t.RoomID = roomID
		q.matched[t.PlayerID] = t
		q.matchedAt[t.PlayerID] = q.now().UTC()
	}
}

// Requeue restores a ready group after room creation failed.
func (q *Queue) Requeue(ready Ready) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, t := range ready.Tickets {
		if _, ok := q.byPlayer[t.PlayerID]; ok {
			continue
		}
		t.RoomID = ""
		q.byPlayer[t.PlayerID] = t
		key := queueKey(t.RuleSet, t.Seats)
		q.queues[key] = append(q.queues[key], t)
	}
}

func (q *Queue) Leave(playerID string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	removed := q.removeLocked(playerID)
	delete(q.matched, playerID)
	delete(q.matchedAt, playerID)
	return removed
}

func (q *Queue) updateTicketLocked(updated Ticket) {
	key := queueKey(updated.RuleSet, updated.Seats)
	list := q.queues[key]
	for i, t := range list {
		if t.PlayerID == updated.PlayerID {
			list[i] = updated
			break
		}
	}
}

func (q *Queue) removeLocked(playerID string) bool {
	ticket, ok := q.byPlayer[playerID]
	if !ok {
		return false
	}
	delete(q.byPlayer, playerID)
	key := queueKey(ticket.RuleSet, ticket.Seats)
	list := q.queues[key]
	for i, t := range list {
		if t.PlayerID == playerID {
			q.queues[key] = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(q.queues[key]) == 0 {
		delete(q.queues, key)
	}
	return true
}

func (q *Queue) Status(playerID string) (Ticket, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if t, ok := q.byPlayer[playerID]; ok {
		return t, true
	}
	return q.matchedStatusLocked(playerID)
}

// matchedStatusLocked lets every member of a ready group learn the room id.
// Tickets are retained briefly so clients can poll after the joining player.
func (q *Queue) matchedStatusLocked(playerID string) (Ticket, bool) {
	t, ok := q.matched[playerID]
	if !ok {
		return Ticket{}, false
	}
	if q.now().Sub(q.matchedAt[playerID]) > 5*time.Minute {
		delete(q.matched, playerID)
		delete(q.matchedAt, playerID)
		return Ticket{}, false
	}
	return t, true
}

// Snapshot returns queued tickets sorted by creation time (admin/debug).
func (q *Queue) Snapshot(ruleSet string, seats int) []Ticket {
	q.mu.Lock()
	defer q.mu.Unlock()
	list := append([]Ticket(nil), q.queues[queueKey(ruleSet, seats)]...)
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.Before(list[j].CreatedAt) })
	return list
}

func queueKey(ruleSet string, seats int) string {
	return ruleSet + "/" + strconvItoa(seats)
}

func newID(prefix string) string {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return prefix + "_fallback"
	}
	return prefix + "_" + hex.EncodeToString(raw[:])
}

func strconvItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
