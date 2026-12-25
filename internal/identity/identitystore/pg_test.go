package identitystore_test

import (
	"context"
	"os"
	"testing"
	"time"

	"felix-room-ops-core/internal/identity"
	"felix-room-ops-core/internal/identity/identitystore"
	"felix-room-ops-core/internal/store"
)

func TestPGIdentityStore_UpsertUser(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pg, err := store.OpenPG(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPG: %v", err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	st := identitystore.New(pg.DB())
	sub := "subject-" + time.Now().Format("150405.000000")
	t.Cleanup(func() {
		_, _ = pg.DB().ExecContext(context.Background(), `DELETE FROM users WHERE provider=$1 AND subject=$2`, "test", sub)
	})
	first, err := st.UpsertUser(ctx, identity.User{Provider: "test", Subject: sub, Email: "old@example.com", Name: "Old"})
	if err != nil {
		t.Fatalf("UpsertUser: %v", err)
	}
	second, err := st.UpsertUser(ctx, identity.User{Provider: "test", Subject: sub, Email: "new@example.com", Name: "New"})
	if err != nil {
		t.Fatalf("UpsertUser again: %v", err)
	}
	if first.ID != second.ID || second.Email != "new@example.com" {
		t.Fatalf("first=%+v second=%+v", first, second)
	}
	got, err := st.GetUser(ctx, first.ID)
	if err != nil || got.Email != "new@example.com" {
		t.Fatalf("GetUser = %+v err=%v", got, err)
	}
}
