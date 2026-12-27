package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"

	"felix-room-ops-core/internal/agent"
	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/identity"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/matchmaking"
	"felix-room-ops-core/internal/rewards"
	"felix-room-ops-core/internal/room"
)

// Options configures the HTTP/WS gateway. Time zero values take sensible
// defaults; TokenSecret is required.
type Options struct {
	TokenSecret    string
	TokenSecrets   []string
	TokenTTL       time.Duration
	AdminToken     string
	RateRPS        float64
	RateBurst      int
	WSPollInterval time.Duration
	ActionTimeout  time.Duration
	DedupTTL       time.Duration
	MaxBodyBytes   int64
	Logger         *slog.Logger
	Now            func() time.Time
	CheckOrigin    func(*http.Request) bool
	// SharedLimiter, when set, enforces per-player rate limits across replicas
	// (e.g. PostgreSQL-backed). Errors fall back to the in-process limiter.
	SharedLimiter SharedRateLimiter
	// Agent, when set, exposes the M4 agent run/approval/audit API.
	Agent *agent.Service
	// OIDC enables optional real-account login; Users persists the identity map.
	OIDC  *OIDCConfig
	Users identity.Store
}

// SharedRateLimiter is a cluster-wide token bucket implementation.
type SharedRateLimiter interface {
	AllowRate(ctx context.Context, key string, rps float64, burst int) (bool, error)
}

// Gateway serves the M2 single HTTP + WebSocket protocol over a lobby.Backend.
type Gateway struct {
	backend lobby.Backend
	opts    Options
	tokens  *tokenService
	limiter *rateLimiter
	dedup   *actionDedup
	metrics *metrics
	logger  *slog.Logger
	upgrade websocket.Upgrader
	agent   *agent.Service
	oidc    *oidcRuntime
	match   *matchmaking.Queue
	rewards *rewards.Service
}

func New(backend lobby.Backend, opts Options) (*Gateway, error) {
	if backend == nil {
		return nil, errors.New("gateway: nil lobby backend")
	}
	if opts.TokenTTL <= 0 {
		opts.TokenTTL = 24 * time.Hour
	}
	if opts.WSPollInterval <= 0 {
		opts.WSPollInterval = 100 * time.Millisecond
	}
	if opts.ActionTimeout <= 0 {
		opts.ActionTimeout = 5 * time.Second
	}
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = 1 << 20
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	tokenSecrets := opts.TokenSecrets
	if len(tokenSecrets) == 0 {
		tokenSecrets = []string{opts.TokenSecret}
	}
	tokens, err := newTokenServiceWithSecrets(tokenSecrets, opts.TokenTTL, opts.Now)
	if err != nil {
		return nil, err
	}
	g := &Gateway{
		backend: backend,
		opts:    opts,
		tokens:  tokens,
		limiter: newRateLimiter(opts.RateRPS, opts.RateBurst, opts.Now),
		dedup:   newActionDedup(opts.DedupTTL, opts.Now),
		metrics: newMetrics(),
		logger:  opts.Logger,
		agent:   opts.Agent,
		match:   matchmaking.New(opts.Now),
		rewards: rewards.NewFromEnv(opts.Now),
	}
	if opts.OIDC.enabled() {
		g.oidc = newOIDCRuntime(opts.OIDC, opts.Users, opts.Now, opts.Logger)
		g.oidc.issuer = tokens
	}
	g.upgrade = websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin: func(r *http.Request) bool {
			if opts.CheckOrigin != nil {
				return opts.CheckOrigin(r)
			}
			return true
		},
	}
	return g, nil
}

// Handler returns the HTTP router, including /healthz, /metrics and /api/v1.
func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		if !g.requireAdmin(w, r) {
			return
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		g.metrics.WritePrometheus(w)
		if g.agent != nil {
			writeAgentPrometheus(w, g.agent.Stats())
		}
	})
	mux.HandleFunc("POST /api/v1/auth/guest", g.handleGuest)
	mux.HandleFunc("POST /api/v1/auth/refresh", g.handleRefresh)
	mux.HandleFunc("GET /api/v1/auth/oidc/login", g.handleOIDCLogin)
	mux.HandleFunc("GET /api/v1/auth/oidc/callback", g.handleOIDCCallback)
	mux.HandleFunc("GET /api/v1/admin/rooms", g.handleAdminRooms)
	mux.HandleFunc("DELETE /api/v1/admin/rooms/{roomID}", g.handleAdminCloseRoom)
	mux.HandleFunc("GET /api/v1/admin/users", g.handleAdminUsers)
	mux.HandleFunc("POST /api/v1/matchmaking/join", g.handleMatchJoin)
	mux.HandleFunc("DELETE /api/v1/matchmaking/leave", g.handleMatchLeave)
	mux.HandleFunc("GET /api/v1/matchmaking/status", g.handleMatchStatus)
	mux.HandleFunc("GET /api/v1/rooms/{roomID}/spectate", g.handleSpectate)
	mux.HandleFunc("GET /api/v1/ads/rewarded/config", g.handleRewardConfig)
	mux.HandleFunc("GET /api/v1/me/wallet", g.handleWallet)
	mux.HandleFunc("POST /api/v1/me/identity/redeem", g.handleRedeemIdentity)
	mux.HandleFunc("POST /api/v1/ads/rewarded/mock-ssv", g.handleMockSSV)
	mux.HandleFunc("POST /api/v1/rooms", g.handleCreateRoom)
	mux.HandleFunc("GET /api/v1/rooms", g.handleListRooms)
	mux.HandleFunc("GET /api/v1/rooms/{roomID}", g.roomRoute(g.handleGetRoom))
	mux.HandleFunc("POST /api/v1/rooms/{roomID}/join", g.roomRoute(g.handleJoinRoom))
	mux.HandleFunc("DELETE /api/v1/rooms/{roomID}", g.roomRoute(g.handleCloseRoom))
	mux.HandleFunc("GET /api/v1/rooms/{roomID}/view", g.roomRoute(g.handleView))
	mux.HandleFunc("GET /api/v1/rooms/{roomID}/events", g.roomRoute(g.handleEvents))
	mux.HandleFunc("POST /api/v1/rooms/{roomID}/actions", g.roomRoute(g.handleAction))
	mux.HandleFunc("POST /api/v1/rooms/{roomID}/advance", g.roomRoute(g.handleAdvance))
	mux.HandleFunc("GET /api/v1/rooms/{roomID}/ws", g.roomRoute(g.handleWS))
	mux.HandleFunc("GET /api/v1/agent/tools", g.handleAgentTools)
	mux.HandleFunc("GET /api/v1/agent/stats", g.handleAgentStats)
	mux.HandleFunc("GET /api/v1/agent/prompts", g.handleAgentPrompts)
	mux.HandleFunc("POST /api/v1/rooms/{roomID}/agent/runs", g.roomRoute(g.handleAgentCreateRun))
	mux.HandleFunc("GET /api/v1/rooms/{roomID}/agent/runs", g.roomRoute(g.handleAgentListRuns))
	mux.HandleFunc("GET /api/v1/rooms/{roomID}/agent/runs/{runID}", g.roomRoute(g.handleAgentGetRun))
	mux.HandleFunc("POST /api/v1/rooms/{roomID}/agent/runs/{runID}/decision", g.roomRoute(g.handleAgentDecision))
	mux.HandleFunc("GET /api/v1/rooms/{roomID}/agent/audit", g.roomRoute(g.handleAgentAudit))
	mux.HandleFunc("PUT /api/v1/rooms/{roomID}/agent/policy", g.roomRoute(g.handleAgentPolicy))
	return g.observe(mux)
}

// roomRoute forwards room-scoped requests to the owning replica before any
// handler runs, so Authorization, bodies and WebSocket upgrades are preserved
// end-to-end. The owner re-authenticates the forwarded request.
func (g *Gateway) roomRoute(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID := r.PathValue("roomID")
		if roomID != "" {
			if owner, ok := g.remoteOwner(r.Context(), roomID); ok {
				g.forward(w, r, owner)
				return
			}
		}
		next(w, r)
	}
}

func (g *Gateway) remoteOwner(ctx context.Context, roomID string) (lobby.Lease, bool) {
	_, err := g.backend.Route(ctx, roomID)
	var remote *lobby.RemoteRoomError
	if errors.As(err, &remote) {
		return remote.Owner, true
	}
	return lobby.Lease{}, false
}

func (g *Gateway) forward(w http.ResponseWriter, r *http.Request, owner lobby.Lease) {
	target, err := ownerTarget(owner.Endpoint)
	if err != nil {
		g.logger.Warn("route_forward_invalid_owner", "room_id", owner.RoomID, "instance_id", owner.InstanceID, "error", err.Error())
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Error: APIError{Code: "route_unavailable", Message: "room owner endpoint is not configured"}})
		return
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = target.Host
			pr.SetXForwarded()
		},
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Set("X-Felix-Owner", owner.InstanceID)
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, err error) {
			g.logger.Warn("route_forward_failed", "room_id", owner.RoomID, "instance_id", owner.InstanceID, "error", err.Error())
			writeJSON(rw, http.StatusBadGateway, ErrorResponse{Error: APIError{Code: "route_forward_failed", Message: "failed to reach room owner"}})
		},
	}
	proxy.ServeHTTP(w, r)
}

func ownerTarget(endpoint string) (*url.URL, error) {
	if strings.TrimSpace(endpoint) == "" {
		return nil, errors.New("empty owner endpoint")
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported owner endpoint scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return nil, errors.New("owner endpoint has no host")
	}
	return u, nil
}

func (g *Gateway) observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if requestID == "" {
			requestID = fmt.Sprintf("req_%d", start.UnixNano())
		}
		r.Header.Set("X-Request-ID", requestID)
		w.Header().Set("X-Request-ID", requestID)

		ctx, span := otel.Tracer("felix/gateway").Start(r.Context(), "http.request")
		defer span.End()
		r = r.WithContext(ctx)
		otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(r.Header))

		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		status := sw.status
		if status == 0 {
			status = http.StatusOK
		}
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		span.SetAttributes(
			attribute.String("http.method", r.Method),
			attribute.String("http.route", route),
			attribute.Int("http.status_code", status),
			attribute.String("request.id", requestID),
		)
		g.metrics.IncHTTP(route, status)
		level := slog.LevelInfo
		if status >= 500 {
			level = slog.LevelError
		}
		g.logger.Log(r.Context(), level, "http_request",
			"request_id", requestID,
			"trace_id", span.SpanContext().TraceID().String(),
			"method", r.Method,
			"route", route,
			"status", status,
			"bytes", sw.bytes,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	return n, err
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("gateway: response writer does not support hijacking")
	}
	conn, rw, err := h.Hijack()
	if err == nil {
		w.status = http.StatusSwitchingProtocols
	}
	return conn, rw, err
}

func (g *Gateway) handleGuest(w http.ResponseWriter, r *http.Request) {
	guest, err := g.tokens.IssueGuest()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, guest)
}

func (g *Gateway) handleRefresh(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	guest, err := g.tokens.Issue(playerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, guest)
}

func (g *Gateway) handleCreateRoom(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	data, err := readBodyBytes(r, g.opts.MaxBodyBytes)
	if err != nil {
		writeErr(w, err)
		return
	}
	var req lobby.CreateRoomRequest
	if err := decodeJSONBytes(data, &req); err != nil {
		writeErr(w, err)
		return
	}
	req.CreatorID = playerID
	if key := strings.TrimSpace(r.Header.Get("Idempotency-Key")); key != "" {
		req.IdempotencyKey = key
	}
	redeemed := ""
	if req.Hints == nil {
		req.Hints = map[string]engine.PlayerHint{}
	}
	if hint, ok := req.Hints[playerID]; !ok || hint.PityRole == "" {
		if role, ok := g.rewards.PendingIdentity(playerID, req.RuleSet); ok {
			hint.PityRole = engine.Role(role)
			req.Hints[playerID] = hint
			redeemed = role
			if encoded, merr := json.Marshal(req); merr == nil {
				data = encoded
			}
		}
	}
	info, err := g.backend.CreateRoom(r.Context(), req)
	if err != nil {
		var remote *lobby.RemoteRoomError
		if errors.As(err, &remote) {
			r.Body = io.NopCloser(bytes.NewReader(data))
			g.forward(w, r, remote.Owner)
			return
		}
		writeErr(w, err)
		return
	}
	if redeemed != "" {
		g.rewards.ClearIdentity(playerID, req.RuleSet)
	}
	writeJSON(w, http.StatusCreated, info)
}

func (g *Gateway) handleListRooms(w http.ResponseWriter, r *http.Request) {
	if _, ok := g.authenticate(w, r, false); !ok {
		return
	}
	rooms, err := g.backend.ListRooms(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	if rooms == nil {
		rooms = []lobby.RoomInfo{}
	}
	writeJSON(w, http.StatusOK, rooms)
}

func (g *Gateway) handleGetRoom(w http.ResponseWriter, r *http.Request) {
	if _, ok := g.authenticate(w, r, false); !ok {
		return
	}
	info, err := g.backend.GetRoom(r.Context(), r.PathValue("roomID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (g *Gateway) handleJoinRoom(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	info, err := g.backend.JoinRoom(r.Context(), lobby.JoinRequest{
		RoomID:   r.PathValue("roomID"),
		PlayerID: playerID,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (g *Gateway) handleCloseRoom(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	if err := g.backend.CloseRoom(r.Context(), r.PathValue("roomID"), playerID); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (g *Gateway) handleView(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	handle, err := g.requireRoom(r.Context(), r.PathValue("roomID"), playerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	view, err := handle.View(r.Context(), playerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

type eventsResponse struct {
	Events    []room.Event `json:"events"`
	LatestSeq uint64       `json:"latest_seq"`
}

func (g *Gateway) handleEvents(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	after, err := parseAfter(r.URL.Query().Get("after"))
	if err != nil {
		writeErr(w, err)
		return
	}
	handle, err := g.requireRoom(r.Context(), r.PathValue("roomID"), playerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	events, err := handle.EventsSince(r.Context(), after)
	if err != nil {
		writeErr(w, err)
		return
	}
	if events == nil {
		events = []room.Event{}
	}
	status, err := handle.Status(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, eventsResponse{Events: events, LatestSeq: status.LatestSeq})
}

type actionBody struct {
	ClientMsgID string `json:"client_msg_id,omitempty"`
	ActionRequest
}

type actionResponse struct {
	Event        room.Event `json:"event"`
	Seq          uint64     `json:"seq"`
	Deduplicated bool       `json:"deduplicated,omitempty"`
}

func (g *Gateway) handleAction(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	var body actionBody
	if err := decodeJSON(r, g.opts.MaxBodyBytes, &body); err != nil {
		writeErr(w, err)
		return
	}
	callbackID := strings.TrimSpace(body.ClientMsgID)
	if key := strings.TrimSpace(r.Header.Get("Idempotency-Key")); key != "" {
		callbackID = key
	}
	roomID := r.PathValue("roomID")
	if _, err := g.requireRoom(r.Context(), roomID, playerID); err != nil {
		writeErr(w, err)
		return
	}
	if callbackID != "" {
		if ev, hit := g.dedup.Get(roomID, playerID, callbackID); hit {
			writeJSON(w, http.StatusOK, actionResponse{Event: ev, Seq: ev.Seq, Deduplicated: true})
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), g.opts.ActionTimeout)
	defer cancel()
	ev, deduped, err := g.backend.SubmitAction(ctx, lobby.ActionSubmitRequest{
		RoomID:      roomID,
		PlayerID:    playerID,
		ClientMsgID: callbackID,
		Action: engine.Action{
			ActorID:  playerID,
			Type:     body.Type,
			TargetID: body.TargetID,
		},
	})
	if err != nil {
		g.metrics.actionsErr.Add(1)
		writeErr(w, err)
		return
	}
	if callbackID != "" {
		g.dedup.Put(roomID, playerID, callbackID, ev)
	}
	g.metrics.actionsOK.Add(1)
	writeJSON(w, http.StatusOK, actionResponse{Event: ev, Seq: ev.Seq, Deduplicated: deduped})
}

func (g *Gateway) handleAdvance(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	handle, err := g.requireRoom(r.Context(), r.PathValue("roomID"), playerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), g.opts.ActionTimeout)
	defer cancel()
	events, err := handle.Advance(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	if events == nil {
		events = []room.Event{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

// authenticate verifies the bearer token (or ?token= for WS) and applies the
// per-player rate limit.
func (g *Gateway) authenticate(w http.ResponseWriter, r *http.Request, allowQuery bool) (string, bool) {
	playerID, err := g.authenticatePlayer(r, allowQuery)
	if err != nil {
		writeErr(w, err)
		return "", false
	}
	if !g.allowRate(r.Context(), playerID) {
		g.metrics.rateLimited.Add(1)
		writeErr(w, ErrRateLimited)
		return "", false
	}
	return playerID, true
}

func (g *Gateway) allowRate(ctx context.Context, playerID string) bool {
	if g.opts.SharedLimiter != nil && g.opts.RateRPS > 0 && g.opts.RateBurst > 0 {
		allowed, err := g.opts.SharedLimiter.AllowRate(ctx, playerID, g.opts.RateRPS, g.opts.RateBurst)
		if err == nil {
			return allowed
		}
		g.logger.Warn("shared_rate_limiter_failed", "error", err.Error())
	}
	return g.limiter.Allow(playerID)
}

func (g *Gateway) authenticatePlayer(r *http.Request, allowQuery bool) (string, error) {
	token := ""
	if auth := r.Header.Get("Authorization"); auth != "" {
		const prefix = "Bearer "
		if len(auth) > len(prefix) && strings.EqualFold(auth[:len(prefix)], prefix) {
			token = strings.TrimSpace(auth[len(prefix):])
		} else {
			return "", ErrUnauthorized
		}
	} else if allowQuery {
		token = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	if token == "" {
		return "", ErrUnauthorized
	}
	return g.tokens.Verify(token)
}

func (g *Gateway) requireRoom(ctx context.Context, roomID, playerID string) (lobby.RoomHandle, error) {
	if roomID == "" {
		return nil, fmt.Errorf("%w: room id is required", lobby.ErrInvalidRequest)
	}
	if _, err := g.backend.JoinRoom(ctx, lobby.JoinRequest{RoomID: roomID, PlayerID: playerID}); err != nil {
		return nil, err
	}
	handle, err := g.backend.Route(ctx, roomID)
	if err != nil {
		return nil, err
	}
	return handle, nil
}

func parseAfter(raw string) (uint64, error) {
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid after cursor", lobby.ErrInvalidRequest)
	}
	return n, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	status, body := classifyError(err)
	writeJSON(w, status, ErrorResponse{Error: body})
}

func readBodyBytes(r *http.Request, maxBytes int64) ([]byte, error) {
	if r.Body == nil {
		return nil, fmt.Errorf("%w: empty request body", lobby.ErrInvalidRequest)
	}
	if r.ContentLength > maxBytes {
		return nil, fmt.Errorf("%w: request body too large", lobby.ErrInvalidRequest)
	}
	limited := io.LimitReader(r.Body, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("%w: read body: %v", lobby.ErrInvalidRequest, err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: request body too large", lobby.ErrInvalidRequest)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, fmt.Errorf("%w: empty request body", lobby.ErrInvalidRequest)
	}
	return data, nil
}

func decodeJSON(r *http.Request, maxBytes int64, dst any) error {
	data, err := readBodyBytes(r, maxBytes)
	if err != nil {
		return err
	}
	return decodeJSONBytes(data, dst)
}

func decodeJSONBytes(data []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: invalid json: %v", lobby.ErrInvalidRequest, err)
	}
	return nil
}
