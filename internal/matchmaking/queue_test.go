package matchmaking

import "testing"

func TestQueueMatchesExactlySeats(t *testing.T) {
	q := New(nil)
	players := []string{"p1", "p2", "p3", "p4"}
	for i, p := range players {
		_, ready, err := q.Join(p, "killer3", 4)
		if err != nil {
			t.Fatalf("join %s: %v", p, err)
		}
		if i < 3 && ready != nil {
			t.Fatalf("unexpected early match at %d", i)
		}
		if i == 3 {
			if ready == nil || len(ready.Players) != 4 {
				t.Fatalf("ready=%+v", ready)
			}
			for j, want := range players {
				if ready.Players[j] != want {
					t.Fatalf("players=%v want=%v", ready.Players, players)
				}
			}
		}
	}
	if _, ok := q.Status("p1"); ok {
		t.Fatal("matched player still queued")
	}
}

func TestQueueLeaveAndInvalid(t *testing.T) {
	q := New(nil)
	if _, _, err := q.Join("p1", "killer3", 1); err == nil {
		t.Fatal("expected invalid seats")
	}
	if _, _, err := q.Join("p1", "killer3", 4); err != nil {
		t.Fatalf("join: %v", err)
	}
	if !q.Leave("p1") {
		t.Fatal("leave should remove ticket")
	}
	if _, ok := q.Status("p1"); ok {
		t.Fatal("ticket still present after leave")
	}
}

func TestMatchedStatusVisibleToEveryTicket(t *testing.T) {
	q := New(nil)
	if _, ready, err := q.Join("p0", "killer3", 2); err != nil || ready != nil {
		t.Fatalf("p0 join: ready=%v err=%v", ready, err)
	}
	_, ready, err := q.Join("p1", "killer3", 2)
	if err != nil || ready == nil {
		t.Fatalf("p1 join: ready=%v err=%v", ready, err)
	}
	q.Match(*ready, "r1")
	for _, id := range []string{"p0", "p1"} {
		ticket, ok := q.Status(id)
		if !ok || ticket.RoomID != "r1" {
			t.Fatalf("%s status = %+v, %v", id, ticket, ok)
		}
	}
}
