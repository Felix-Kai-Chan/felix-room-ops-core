package engine_test

import (
	"testing"

	"felix-room-ops-core/internal/engine"
)

func TestState_PlayerLookupAndAlivePlayers(t *testing.T) {
	s := &engine.State{Players: []*engine.Player{
		{ID: "a", Seat: 0, Alive: true},
		{ID: "b", Seat: 1, Alive: false},
		{ID: "c", Seat: 2, Alive: true},
	}}

	if p, ok := s.Player("b"); !ok || p.Seat != 1 {
		t.Fatalf("Player(b) = (%+v,%v)", p, ok)
	}
	if _, ok := s.Player("missing"); ok {
		t.Fatalf("Player(missing) should not be found")
	}

	alive := s.AlivePlayers()
	if len(alive) != 2 || alive[0].ID != "a" || alive[1].ID != "c" {
		t.Fatalf("AlivePlayers = %v", alive)
	}
}
