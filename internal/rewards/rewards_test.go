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

func TestRedeemIdentitySpendsPointsAndTracksPendingRole(t *testing.T) {
	svc := New(Config{DurationSeconds: 5, Points: 20, IdentityCost: 20, MockEnabled: true}, nil)
	if _, err := svc.RedeemIdentity("p1", "werewolf", "wolf"); err != ErrInsufficientPoints {
		t.Fatalf("redeem without points err = %v, want ErrInsufficientPoints", err)
	}
	if _, err := svc.ClaimMockSSV("p1", "ad1", "n1"); err != nil {
		t.Fatalf("claim ad: %v", err)
	}
	w, err := svc.RedeemIdentity("p1", "werewolf", "wolf")
	if err != nil {
		t.Fatalf("redeem identity: %v", err)
	}
	if w.Points != 0 {
		t.Fatalf("points after redeem = %d, want 0", w.Points)
	}
	if role, ok := svc.PendingIdentity("p1", "werewolf"); !ok || role != "wolf" {
		t.Fatalf("PendingIdentity = %q, %v; want wolf, true", role, ok)
	}
	if _, ok := svc.PendingIdentity("p1", "killer3"); ok {
		t.Fatalf("pending identity leaked across rule sets")
	}
	svc.ClearIdentity("p1", "werewolf")
	if _, ok := svc.PendingIdentity("p1", "werewolf"); ok {
		t.Fatalf("pending identity still set after clear")
	}
}
