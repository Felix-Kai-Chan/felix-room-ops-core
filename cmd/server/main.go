package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/gateway"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/ruleset/killer3"
	"felix-room-ops-core/internal/ruleset/werewolf"
	"felix-room-ops-core/internal/store"
)

type config struct {
	HTTPAddr         string
	PprofAddr        string
	DatabaseURL      string
	SessionSecret    string
	SessionTTL       time.Duration
	RateRPS          float64
	RateBurst        int
	PhaseDuration    time.Duration
	CheckpointEvery  int
	InboxSize        int
	PersistTimeout   time.Duration
	WSPollInterval   time.Duration
	ShutdownTimeout  time.Duration
	InstanceID       string
	InstanceEndpoint string
	LeaseTTL         time.Duration
	LeaseRenew       time.Duration
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := loadConfig()
	if err != nil {
		logger.Error("invalid_config", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var st lobby.Store
	var leases lobby.LeaseStore
	var sharedLimiter gateway.SharedRateLimiter
	if cfg.DatabaseURL != "" {
		pg, err := store.OpenPG(ctx, cfg.DatabaseURL)
		if err != nil {
			logger.Error("postgres_open_failed", "error", err)
			os.Exit(1)
		}
		defer pg.Close()
		if err := pg.Migrate(ctx); err != nil {
			logger.Error("postgres_migrate_failed", "error", err)
			os.Exit(1)
		}
		st = pg
		leases = pg
		sharedLimiter = pg
		logger.Info("store_ready", "driver", "postgres")
	} else {
		st = store.NewMemory()
		logger.Warn("store_ready", "driver", "memory", "warning", "DATABASE_URL not set; state is lost on restart")
	}

	rules := []engine.RuleSet{killer3.New(), werewolf.New()}
	mgrOpts := lobby.Options{
		PhaseDuration:   cfg.PhaseDuration,
		CheckpointEvery: cfg.CheckpointEvery,
		InboxSize:       cfg.InboxSize,
		PersistTimeout:  cfg.PersistTimeout,
		Leases:          leases,
		InstanceID:      cfg.InstanceID,
		Endpoint:        cfg.InstanceEndpoint,
		LeaseTTL:        cfg.LeaseTTL,
		LeaseRenew:      cfg.LeaseRenew,
		Logger:          logger,
	}
	mgr, err := lobby.NewManager(rules, st, mgrOpts)
	if err != nil {
		logger.Error("lobby_init_failed", "error", err)
		os.Exit(1)
	}
	if err := mgr.Recover(ctx); err != nil {
		logger.Error("room_recovery_failed", "error", err)
		os.Exit(1)
	}

	gw, err := gateway.New(mgr, gateway.Options{
		TokenSecret:    cfg.SessionSecret,
		TokenTTL:       cfg.SessionTTL,
		RateRPS:        cfg.RateRPS,
		RateBurst:      cfg.RateBurst,
		WSPollInterval: cfg.WSPollInterval,
		Logger:         logger,
		SharedLimiter:  sharedLimiter,
	})
	if err != nil {
		logger.Error("gateway_init_failed", "error", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           gw.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	var adminSrv *http.Server
	if cfg.PprofAddr != "" {
		adminMux := http.NewServeMux()
		adminMux.HandleFunc("/debug/pprof/", pprof.Index)
		adminMux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		adminMux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		adminMux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		adminMux.HandleFunc("/debug/pprof/trace", pprof.Trace)
		adminMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		})
		adminSrv = &http.Server{
			Addr:              cfg.PprofAddr,
			Handler:           adminMux,
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			logger.Info("admin_listening", "addr", cfg.PprofAddr)
			if err := adminSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Error("admin_failed", "error", err)
				os.Exit(1)
			}
		}()
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("server_listening", "addr", cfg.HTTPAddr, "rulesets", []string{killer3.Name, werewolf.Name})
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown_signal_received")
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server_failed", "error", err)
			os.Exit(1)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("http_shutdown_failed", "error", err)
	}
	if adminSrv != nil {
		if err := adminSrv.Shutdown(shutdownCtx); err != nil {
			logger.Error("admin_shutdown_failed", "error", err)
		}
	}
	if err := mgr.Shutdown(shutdownCtx); err != nil {
		logger.Error("lobby_shutdown_failed", "error", err)
	}
	logger.Info("shutdown_complete")
}

func loadConfig() (config, error) {
	instanceID := os.Getenv("INSTANCE_ID")
	if instanceID == "" {
		if host, err := os.Hostname(); err == nil {
			instanceID = host
		} else {
			instanceID = "instance-1"
		}
	}
	cfg := config{
		HTTPAddr:         envOr("HTTP_ADDR", ":8080"),
		PprofAddr:        os.Getenv("PPROF_ADDR"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		SessionSecret:    envOr("SESSION_SECRET", "dev-insecure-secret-change-me"),
		SessionTTL:       envDurationOr("SESSION_TTL", 24*time.Hour),
		RateRPS:          envFloatOr("RATE_RPS", 10),
		RateBurst:        envIntOr("RATE_BURST", 20),
		PhaseDuration:    envDurationOr("PHASE_DURATION", 0),
		CheckpointEvery:  envIntOr("CHECKPOINT_EVERY", 16),
		InboxSize:        envIntOr("INBOX_SIZE", 64),
		PersistTimeout:   envDurationOr("PERSIST_TIMEOUT", 5*time.Second),
		WSPollInterval:   envDurationOr("WS_POLL_INTERVAL", 100*time.Millisecond),
		ShutdownTimeout:  envDurationOr("SHUTDOWN_TIMEOUT", 10*time.Second),
		InstanceID:       instanceID,
		InstanceEndpoint: os.Getenv("INSTANCE_ENDPOINT"),
		LeaseTTL:         envDurationOr("LEASE_TTL", 10*time.Second),
		LeaseRenew:       envDurationOr("LEASE_RENEW", 3*time.Second),
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envFloatOr(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

func envDurationOr(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		if ms, err2 := strconv.Atoi(v); err2 == nil {
			return time.Duration(ms) * time.Millisecond
		}
		return fallback
	}
	return d
}
