// Command migrate applies embedded PostgreSQL migrations and exits. It is used
// by the Kubernetes migration Job before a rollout.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"felix-room-ops-core/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		logger.Error("migrate_failed", "error", "DATABASE_URL is required")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pg, err := store.OpenPG(ctx, dsn)
	if err != nil {
		logger.Error("migrate_failed", "error", err)
		os.Exit(1)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		logger.Error("migrate_failed", "error", err)
		os.Exit(1)
	}
	logger.Info("migrate_complete")
}
