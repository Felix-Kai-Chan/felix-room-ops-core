package matchmaking

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
	"time"
)

var (
	ErrInvalidRuleSet = errors.New("matchmaking: invalid rule set")
	ErrInvalidSeats   = errors.New("matchmaking: seats must be between 2 and 12")
)

// Ticket is a durable-shaped matchmaking request. The in-memory queue is the
// first implementation; the interface is intentionally small so a PG/Redis
// queue can replace it without changing the gateway contract.
type Ticket struct {
	ID        string    `json:"ticket_id"`
	PlayerID  string    `json:"player_id"`
	RuleSet   string    `json:"rule_set"`
	Seats     int       `json:"seats"`
	CreatedAt time.Time `json:"created_at"`
	RoomID    string    `json:"room_id,omitempty"`
}

// Ready is returned when a full group is available.
type Ready struct {
	RuleSet string
	Seats   int
	Tickets []Ticket
	Players []string
}

type Queue struct {
	mu       sync.Mutex
	byPlayer map[string]Ticket
	queues   map[string][]Ticket
	now      func() time.Time
}

func New(now func() time.Time) *Queue {
	if now == nil {
		now = time.Now
	}
	return &Queue{byPlayer: map[string]Ticket{}, queues: map[string][]Ticket{}, now: now}
}

func (q *Queue) Join(playerID, ruleSet string, seats int) (Ticket, *Ready, error) {
	if playerID == "" || ruleSet == "" || seats < 2 || seats > 12 {
		return Ticket{}, nil, ErrInvalidSeats
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if existing, ok := q.byPlayer[playerID]; ok {
		if existing.RuleSet == ruleSet && existing.Seats == seats {
			return existing, nil, nil
		}
		q.removeLocked(playerID)
	}
	ticket := Ticket{
		ID:        newID("mt"),
		PlayerID:  playerID,
		RuleSet:   ruleSet,
		Seats:     seats,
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
	for i := range ready.Tickets {
		ready.Tickets[i].RoomID = roomID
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
	return q.removeLocked(playerID)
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
	t, ok := q.byPlayer[playerID]
	return t, ok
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
