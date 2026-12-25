package identity

import (
	"context"
	"testing"
)

func TestMemoryStore_UpsertStableUserID(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	first, err := st.UpsertUser(ctx, User{Provider: "https://issuer.example", Subject: "sub-1", Email: "a@example.com"})
	if err != nil {
		t.Fatalf("UpsertUser: %v", err)
	}
	if first.ID != UserID("https://issuer.example", "sub-1") {
		t.Fatalf("user id = %q", first.ID)
	}
	second, err := st.UpsertUser(ctx, User{Provider: "https://issuer.example", Subject: "sub-1", Email: "b@example.com"})
	if err != nil {
		t.Fatalf("UpsertUser again: %v", err)
	}
	if second.ID != first.ID || second.Email != "b@example.com" {
		t.Fatalf("second=%+v first=%+v", second, first)
	}
	got, err := st.GetUser(ctx, first.ID)
	if err != nil || got.Email != "b@example.com" {
		t.Fatalf("GetUser = %+v err=%v", got, err)
	}
}
