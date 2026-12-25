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
	"strings"
	"syscall"
	"time"

	"felix-room-ops-core/internal/agent"
	"felix-room-ops-core/internal/agent/agentstore"
	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/gateway"
	"felix-room-ops-core/internal/identity"
	"felix-room-ops-core/internal/identity/identitystore"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/observability"
	"felix-room-ops-core/internal/ruleset/killer3"
	"felix-room-ops-core/internal/ruleset/werewolf"
	"felix-room-ops-core/internal/store"
)

type config struct {
	HTTPAddr         string
	PprofAddr        string
	DatabaseURL      string
	SessionSecret    string
	SessionSecrets   []string
	AdminToken       string
	SessionTTL       time.Duration
	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	OIDCRedirectURL  string
	OIDCFrontendURL  string
	OIDCScopes       []string
	OTELEndpoint     string
	OTELServiceName  string
	OTELInsecure     bool
	OTELSampleRatio  float64
	OTELHeaders      map[string]string
	RateRPS          float64
	RateBurst        int
	PhaseDuration    time.Duration
	CheckpointEvery  int
	InboxSize        int
	PersistTimeout   time.Duration
	WSPollInterval   time.Duration
	ShutdownTimeout  time.Duration
	CleanupInterval  time.Duration
	ActionKeyTTL     time.Duration
	RateBucketTTL    time.Duration
	InstanceID       string
	InstanceEndpoint string
	LeaseTTL         time.Duration
	LeaseRenew       time.Duration

	AgentRateRPS         float64
	AgentRateBurst       int
	AgentTimeout         time.Duration
	AgentRunTTL          time.Duration
	AgentLLMBaseURL      string
	AgentLLMAPIKey       string
	AgentLLMModel        string
	AgentLLMTemperature  float64
	AgentPromptPer1K     float64
	AgentCompletionPer1K float64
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

	shutdownTracing, err := observability.InitTracing(ctx, observability.TracingConfig{
		Endpoint:    cfg.OTELEndpoint,
		Insecure:    cfg.OTELInsecure,
		ServiceName: cfg.OTELServiceName,
		SampleRatio: cfg.OTELSampleRatio,
		Headers:     cfg.OTELHeaders,
	})
	if err != nil {
		logger.Error("tracing_init_failed", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := shutdownTracing(context.Background()); err != nil {
			logger.Warn("tracing_shutdown_failed", "error", err)
		}
	}()
	logger.Info("tracing_ready", "enabled", cfg.OTELEndpoint != "", "endpoint", cfg.OTELEndpoint)

	var st lobby.Store
	var leases lobby.LeaseStore
	var sharedLimiter gateway.SharedRateLimiter
	var agentStore agent.RunStore
	var identityStore identity.Store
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
		agentStore = agentstore.New(pg.DB())
		identityStore = identitystore.New(pg.DB())
		go pg.CleanupLoop(ctx, cfg.CleanupInterval, cfg.ActionKeyTTL, cfg.RateBucketTTL)
		logger.Info("store_ready", "driver", "postgres")
	} else {
		st = store.NewMemory()
		identityStore = identity.NewMemoryStore()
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

	var llmClient agent.LLMClient
	if cfg.AgentLLMBaseURL != "" && cfg.AgentLLMAPIKey != "" {
		llmClient = &agent.RetryLLMClient{
			Client: &agent.OpenAICompatibleClient{
				BaseURL: cfg.AgentLLMBaseURL,
				APIKey:  cfg.AgentLLMAPIKey,
			},
			MaxAttempts: 2,
		}
		logger.Info("agent_llm_ready", "base_url", cfg.AgentLLMBaseURL, "model", cfg.AgentLLMModel)
	} else {
		logger.Info("agent_llm_disabled", "reason", "AGENT_LLM_BASE_URL/AGENT_LLM_API_KEY not set; using rule planner")
	}
	agentSvc, err := agent.NewService(agent.Options{
		Backend:         mgr,
		Store:           agentStore,
		LLM:             llmClient,
		Logger:          logger,
		RunTTL:          cfg.AgentRunTTL,
		Timeout:         cfg.AgentTimeout,
		RateRPS:         cfg.AgentRateRPS,
		RateBurst:       cfg.AgentRateBurst,
		LLMModel:        cfg.AgentLLMModel,
		LLMTemperature:  cfg.AgentLLMTemperature,
		PromptPer1K:     cfg.AgentPromptPer1K,
		CompletionPer1K: cfg.AgentCompletionPer1K,
	})
	if err != nil {
		logger.Error("agent_init_failed", "error", err)
		os.Exit(1)
	}

	var oidcCfg *gateway.OIDCConfig
	if cfg.OIDCIssuer != "" && cfg.OIDCClientID != "" {
		oidcCfg = &gateway.OIDCConfig{
			Issuer:           cfg.OIDCIssuer,
			ClientID:         cfg.OIDCClientID,
			ClientSecret:     cfg.OIDCClientSecret,
			RedirectURL:      cfg.OIDCRedirectURL,
			FrontendRedirect: cfg.OIDCFrontendURL,
			Scopes:           cfg.OIDCScopes,
		}
	}
	gw, err := gateway.New(mgr, gateway.Options{
		TokenSecret:    cfg.SessionSecret,
		TokenSecrets:   cfg.SessionSecrets,
		AdminToken:     cfg.AdminToken,
		TokenTTL:       cfg.SessionTTL,
		OIDC:           oidcCfg,
		Users:          identityStore,
		RateRPS:        cfg.RateRPS,
		RateBurst:      cfg.RateBurst,
		WSPollInterval: cfg.WSPollInterval,
		Logger:         logger,
		SharedLimiter:  sharedLimiter,
		Agent:          agentSvc,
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
		HTTPAddr:         envOr("HTTP_ADDR", ":10000"),
		PprofAddr:        os.Getenv("PPROF_ADDR"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		SessionSecret:    envOr("SESSION_SECRET", "dev-insecure-secret-change-me"),
		SessionSecrets:   splitCSV(os.Getenv("SESSION_SECRETS")),
		AdminToken:       os.Getenv("ADMIN_TOKEN"),
		SessionTTL:       envDurationOr("SESSION_TTL", 24*time.Hour),
		OIDCIssuer:       os.Getenv("OIDC_ISSUER"),
		OIDCClientID:     os.Getenv("OIDC_CLIENT_ID"),
		OIDCClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		OIDCRedirectURL:  os.Getenv("OIDC_REDIRECT_URL"),
		OIDCFrontendURL:  os.Getenv("OIDC_FRONTEND_REDIRECT"),
		OIDCScopes:       splitCSV(envOr("OIDC_SCOPES", "openid,email,profile")),
		OTELEndpoint:     os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		OTELServiceName:  envOr("OTEL_SERVICE_NAME", "felix-room-ops-core"),
		OTELInsecure:     envBoolOr("OTEL_INSECURE", false),
		OTELSampleRatio:  envFloatOr("OTEL_SAMPLE_RATIO", 1),
		OTELHeaders:      parseKV(os.Getenv("OTEL_EXPORTER_OTLP_HEADERS")),
		RateRPS:          envFloatOr("RATE_RPS", 10),
		RateBurst:        envIntOr("RATE_BURST", 20),
		PhaseDuration:    envDurationOr("PHASE_DURATION", 0),
		CheckpointEvery:  envIntOr("CHECKPOINT_EVERY", 16),
		InboxSize:        envIntOr("INBOX_SIZE", 64),
		PersistTimeout:   envDurationOr("PERSIST_TIMEOUT", 5*time.Second),
		WSPollInterval:   envDurationOr("WS_POLL_INTERVAL", 100*time.Millisecond),
		ShutdownTimeout:  envDurationOr("SHUTDOWN_TIMEOUT", 10*time.Second),
		CleanupInterval:  envDurationOr("CLEANUP_INTERVAL", 5*time.Minute),
		ActionKeyTTL:     envDurationOr("ACTION_KEY_TTL", 24*time.Hour),
		RateBucketTTL:    envDurationOr("RATE_LIMIT_BUCKET_TTL", time.Hour),
		InstanceID:       instanceID,
		InstanceEndpoint: os.Getenv("INSTANCE_ENDPOINT"),
		LeaseTTL:         envDurationOr("LEASE_TTL", 10*time.Second),
		LeaseRenew:       envDurationOr("LEASE_RENEW", 3*time.Second),

		AgentRateRPS:         envFloatOr("AGENT_RATE_RPS", 2),
		AgentRateBurst:       envIntOr("AGENT_RATE_BURST", 4),
		AgentTimeout:         envDurationOr("AGENT_TIMEOUT", 15*time.Second),
		AgentRunTTL:          envDurationOr("AGENT_RUN_TTL", 10*time.Minute),
		AgentLLMBaseURL:      os.Getenv("AGENT_LLM_BASE_URL"),
		AgentLLMAPIKey:       os.Getenv("AGENT_LLM_API_KEY"),
		AgentLLMModel:        envOr("AGENT_LLM_MODEL", "gpt-4o-mini"),
		AgentLLMTemperature:  envFloatOr("AGENT_LLM_TEMPERATURE", 0.2),
		AgentPromptPer1K:     envFloatOr("AGENT_PROMPT_COST_PER_1K", 0.0005),
		AgentCompletionPer1K: envFloatOr("AGENT_COMPLETION_COST_PER_1K", 0.0015),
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

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func envBoolOr(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func parseKV(raw string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(raw, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		if key = strings.TrimSpace(key); key != "" {
			out[key] = strings.TrimSpace(value)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
