package rewards

import "testing"

func TestClaimMockSSVIdempotent(t *testing.T) {
	svc := New(Config{DurationSeconds: 5, Points: 10, MockEnabled: true}, nil)
	w, err := svc.ClaimMockSSV("p1", "ad1", "n1")
	if err != nil || w.Points != 10 {
		t.Fatalf("first claim = %+v, %v", w, err)
	}
	w, err = svc.ClaimMockSSV("p1", "ad1", "n1")
	if err != nil || w.Points != 10 {
		t.Fatalf("duplicate claim = %+v, %v", w, err)
	}
}
