package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"

	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/room"
)

// Options configures the agent service.
type Options struct {
	Backend Backend
	Store   RunStore
	Planner Planner
	LLM     LLMClient
	Prompts *PromptRegistry
	Limiter *TokenBucketLimiter
	Metrics Metrics
	Logger  *slog.Logger
	Now     func() time.Time

	RunTTL    time.Duration
	Timeout   time.Duration
	RateRPS   float64
	RateBurst int

	LLMModel        string
	LLMTemperature  float64
	LLMMaxTokens    int
	PromptPer1K     float64
	CompletionPer1K float64
}

// Service owns agent runs, approval and audit. It is safe for concurrent use.
type Service struct {
	backend Backend
	store   RunStore
	planner Planner
	llm     LLMClient
	prompts *PromptRegistry
	limiter *TokenBucketLimiter
	metrics Metrics
	logger  *slog.Logger
	now     func() time.Time
	runTTL  time.Duration
	timeout time.Duration
	tools   map[string]toolDef
	stats   *counters
	opts    Options
}

func NewService(opts Options) (*Service, error) {
	if opts.Backend == nil {
		return nil, errors.New("agent: nil backend")
	}
	if opts.Store == nil {
		opts.Store = NewMemoryRunStore()
	}
	if opts.Planner == nil {
		opts.Planner = NewRulePlanner()
	}
	if opts.Prompts == nil {
		opts.Prompts = DefaultPromptRegistry()
	}
	if opts.Metrics == nil {
		opts.Metrics = NoopMetrics{}
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if opts.Now == nil {
		opts.Now = func() time.Time { return time.Now().UTC() }
	}
	if opts.RunTTL <= 0 {
		opts.RunTTL = 10 * time.Minute
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 15 * time.Second
	}
	if opts.RateBurst <= 0 {
		opts.RateBurst = 4
	}
	if opts.LLMMaxTokens <= 0 {
		opts.LLMMaxTokens = 512
	}
	if opts.PromptPer1K <= 0 {
		opts.PromptPer1K = 0.0005
	}
	if opts.CompletionPer1K <= 0 {
		opts.CompletionPer1K = 0.0015
	}
	if opts.LLMModel == "" {
		opts.LLMModel = "rule-based"
	}
	if opts.Limiter == nil {
		opts.Limiter = NewTokenBucketLimiter(opts.RateRPS, opts.RateBurst, opts.Now)
	}
	s := &Service{
		backend: opts.Backend,
		store:   opts.Store,
		planner: opts.Planner,
		llm:     opts.LLM,
		prompts: opts.Prompts,
		limiter: opts.Limiter,
		metrics: opts.Metrics,
		logger:  opts.Logger,
		now:     opts.Now,
		runTTL:  opts.RunTTL,
		timeout: opts.Timeout,
		stats:   &counters{},
		opts:    opts,
	}
	s.tools = s.newTools()
	if latest, err := s.prompts.Latest(ScenarioDelegate); err == nil {
		s.stats.promptVersion = latest.Version
	}
	return s, nil
}

// Stats returns a metrics snapshot for the Ops Agent and HTTP API.
func (s *Service) Stats() Stats { return s.stats.snapshot() }

// ToolsList returns the whitelist (sorted by name).
func (s *Service) ToolsList() []ToolSpec {
	out := make([]ToolSpec, 0, len(s.tools))
	for _, t := range s.tools {
		out = append(out, t.Spec)
	}
	sortToolSpecs(out)
	return out
}

// Prompts returns all prompt versions.
func (s *Service) PromptList() []Prompt { return s.prompts.List() }

// CreateRun executes read-only tools, obtains a draft from the planner, and
// stores it. Player actions and config drafts stop at awaiting_approval.
func (s *Service) CreateRun(ctx context.Context, roomID, actorID string, req CreateRunRequest) (Run, error) {
	roomID = strings.TrimSpace(roomID)
	actorID = strings.TrimSpace(actorID)
	ctx, span := otel.Tracer("felix/agent").Start(ctx, "agent.create_run")
	defer span.End()
	span.SetAttributes(
		attribute.String("room.id", roomID),
		attribute.String("actor.id", actorID),
		attribute.String("agent.scenario", req.Scenario),
	)
	if roomID == "" || actorID == "" {
		return Run{}, fmt.Errorf("%w: room_id and player_id are required", ErrInvalidRequest)
	}
	req.Scenario = normalizeScenario(req.Scenario)
	if !validScenario(req.Scenario) {
		return Run{}, fmt.Errorf("%w: scenario must be delegate, ops_agent, review_coach or commentary", ErrInvalidRequest)
	}
	if req.SubjectID != "" && req.SubjectID != actorID {
		return Run{}, fmt.Errorf("%w: subject_id must equal the authenticated player", ErrNotRunOwner)
	}
	req.Fallback = normalizeFallback(req.Fallback)
	if !s.limiter.Allow("agent:" + actorID) {
		return Run{}, ErrRateLimited
	}
	if _, err := s.backend.JoinRoom(ctx, lobby.JoinRequest{RoomID: roomID, PlayerID: actorID}); err != nil {
		return Run{}, err
	}
	handle, err := s.backend.Route(ctx, roomID)
	if err != nil {
		return Run{}, err
	}
	runCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	status, err := handle.Status(runCtx)
	if err != nil {
		return Run{}, err
	}
	view, err := handle.View(runCtx, actorID)
	if err != nil {
		return Run{}, err
	}
	after := uint64(0)
	if status.LatestSeq > 100 {
		after = status.LatestSeq - 100
	}
	calls := make([]ToolCall, 0, 4)
	if _, call, err := s.executeTool(runCtx, "get_room_status", map[string]any{"room_id": roomID}); err == nil {
		calls = append(calls, call)
	} else {
		calls = append(calls, call)
		return Run{}, err
	}
	events := []room.Event{}
	if result, call, err := s.executeTool(runCtx, "read_events", map[string]any{"room_id": roomID, "after_seq": float64(after), "limit": float64(100)}); err == nil {
		calls = append(calls, call)
		if evs, ok := result.([]room.Event); ok {
			events = evs
		}
	} else {
		calls = append(calls, call)
	}
	if _, call, err := s.executeTool(runCtx, "get_room_view", map[string]any{"room_id": roomID, "viewer_id": actorID}); err == nil {
		calls = append(calls, call)
	} else {
		calls = append(calls, call)
		return Run{}, err
	}
	if req.Scenario == ScenarioOps {
		if _, call, err := s.executeTool(runCtx, "check_metrics", map[string]any{"window": "5m"}); err == nil {
			calls = append(calls, call)
		} else {
			calls = append(calls, call)
		}
	}

	prompt, err := s.selectPrompt(req.Scenario, req.PromptVersion)
	if err != nil {
		return Run{}, err
	}
	statusJSON, _ := json.Marshal(status)
	historyJSON, _ := json.Marshal(events)
	promptText := Render(prompt, map[string]string{
		"player_id":    actorID,
		"room_id":      roomID,
		"phase":        string(status.Phase),
		"round":        fmt.Sprintf("%d", status.Round),
		"viewer_id":    actorID,
		"history_json": string(historyJSON),
		"status_json":  string(statusJSON),
	})
	in := PlanInput{
		Request:    req,
		View:       view,
		Status:     status,
		Events:     events,
		Tools:      calls,
		Prompt:     prompt,
		PromptText: promptText,
	}
	draft, usage, degraded, planErr := s.plan(runCtx, in)
	if planErr != nil {
		s.metrics.IncAgentErrors(req.Scenario, "planner")
	}
	now := s.now()
	run := Run{
		ID:       newID("run"),
		RoomID:   roomID,
		PlayerID: actorID,
		ViewerID: actorID,
		Scenario: req.Scenario,
		Mode:     normalizeMode(req.Mode),
		Fallback: req.Fallback,
		Status:   RunExecuted,
		RoomVersion: RoomVersion{
			Phase:     string(status.Phase),
			Round:     status.Round,
			Finished:  status.Finished,
			LatestSeq: status.LatestSeq,
		},
		Draft:         &draft,
		ToolCalls:     calls,
		Usage:         usage,
		PromptVersion: prompt.Version,
		Model:         s.opts.LLMModel,
		Degraded:      degraded,
		CreatedAt:     now,
		UpdatedAt:     now,
		ExpiresAt:     now.Add(s.runTTL),
	}
	if draft.NeedsApproval() {
		run.Status = RunAwaitingApproval
		s.stats.awaitingApproval.Add(1)
	} else {
		s.stats.executed.Add(1)
	}
	if degraded {
		run.Degraded = true
		s.stats.degraded.Add(1)
		if planErr != nil {
			run.Error = planErr.Error()
		}
	}
	if err := s.store.CreateRun(ctx, run); err != nil {
		return Run{}, err
	}
	s.stats.runs.Add(1)
	s.stats.promptVersion = prompt.Version
	s.stats.llmAttempts.Add(int64(usage.Attempts))
	s.stats.promptTokens.Add(int64(usage.PromptTokens))
	s.stats.completionTokens.Add(int64(usage.CompletionTokens))
	s.stats.totalTokens.Add(int64(usage.TotalTokens))
	s.stats.costMicros.Add(int64(usage.CostUSD * 1_000_000))
	s.metrics.IncAgentRuns(req.Scenario, string(run.Status))
	s.metrics.AddAgentTokens(req.Scenario, usage.TotalTokens)
	s.audit(ctx, AuditEntry{
		RoomID: roomID, RunID: run.ID, ActorID: actorID, ViewerID: actorID,
		Scenario: req.Scenario, Action: "run_created", DraftKind: draft.Kind,
		Summary: draft.Summary,
		Detail: map[string]any{
			"status":         run.Status,
			"prompt_version": prompt.Version,
			"model":          run.Model,
			"degraded":       degraded,
			"tokens":         usage.TotalTokens,
			"cost_usd":       usage.CostUSD,
			"fallback":       req.Fallback,
		},
	})
	if degraded {
		errText := ""
		if planErr != nil {
			errText = planErr.Error()
		}
		s.audit(ctx, AuditEntry{
			RoomID: roomID, RunID: run.ID, ActorID: actorID, ViewerID: actorID,
			Scenario: req.Scenario, Action: "fallback", DraftKind: draft.Kind,
			Summary: draft.Summary, Note: errText,
		})
	}
	span.SetAttributes(
		attribute.String("agent.run_id", run.ID),
		attribute.String("agent.status", string(run.Status)),
		attribute.String("agent.draft_kind", draftKind(run.Draft)),
		attribute.Bool("agent.degraded", run.Degraded),
	)
	return run, nil
}

func (s *Service) plan(ctx context.Context, in PlanInput) (Draft, Usage, bool, error) {
	if s.llm == nil {
		draft, err := s.planner.Plan(ctx, in)
		return draft, Usage{}, false, err
	}
	start := time.Now()
	text, usage, err := s.llm.Complete(ctx, in.PromptText, LLMOptions{
		Model:       s.opts.LLMModel,
		Temperature: s.opts.LLMTemperature,
		MaxTokens:   s.opts.LLMMaxTokens,
	})
	s.metrics.ObserveAgentLatency(in.Request.Scenario, time.Since(start))
	usage.CostUSD = EstimateCost(usage, s.opts.PromptPer1K, s.opts.CompletionPer1K)
	if err == nil {
		draft, perr := ParsePlannerOutput(text, in.Request.Scenario)
		if perr == nil {
			return draft, usage, false, nil
		}
		err = perr
	}
	fallback, ferr := s.planner.Plan(ctx, in)
	if ferr != nil {
		err = fmt.Errorf("%v; fallback planner: %w", err, ferr)
	}
	return fallback, usage, true, err
}

func (s *Service) selectPrompt(scenario string, version int) (Prompt, error) {
	if version > 0 {
		return s.prompts.Get(scenario, version)
	}
	return s.prompts.Latest(scenario)
}

// GetRun returns an owned run and expires stale approval windows lazily.
func (s *Service) GetRun(ctx context.Context, actorID, runID string) (Run, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return Run{}, err
	}
	if _, err := s.backend.JoinRoom(ctx, lobby.JoinRequest{RoomID: run.RoomID, PlayerID: actorID}); err != nil {
		return Run{}, err
	}
	return s.expireIfNeeded(ctx, run), nil
}

// ListRuns returns runs in a room after verifying membership.
func (s *Service) ListRuns(ctx context.Context, actorID, roomID string, filter ListFilter) ([]Run, error) {
	if _, err := s.backend.JoinRoom(ctx, lobby.JoinRequest{RoomID: roomID, PlayerID: actorID}); err != nil {
		return nil, err
	}
	return s.store.ListRuns(ctx, roomID, filter)
}

// ListAudit returns the audit trail in a room.
func (s *Service) ListAudit(ctx context.Context, actorID, roomID string, limit int) ([]AuditEntry, error) {
	if _, err := s.backend.JoinRoom(ctx, lobby.JoinRequest{RoomID: roomID, PlayerID: actorID}); err != nil {
		return nil, err
	}
	return s.store.ListAudit(ctx, roomID, limit)
}

// Decide approves or rejects a pending draft. Only the run owner may decide;
// player actions are submitted through the durable SubmitAction path with an
// idempotency key derived from the run id.
func (s *Service) Decide(ctx context.Context, actorID, runID string, req DecisionRequest) (Run, error) {
	ctx, span := otel.Tracer("felix/agent").Start(ctx, "agent.decide")
	defer span.End()
	span.SetAttributes(attribute.String("actor.id", actorID), attribute.String("agent.run_id", runID), attribute.String("agent.decision", req.Kind))
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return Run{}, err
	}
	if _, err := s.backend.JoinRoom(ctx, lobby.JoinRequest{RoomID: run.RoomID, PlayerID: actorID}); err != nil {
		return Run{}, err
	}
	if run.PlayerID != actorID {
		return Run{}, ErrNotRunOwner
	}
	run = s.expireIfNeeded(ctx, run)
	if run.Status == RunExpired {
		return run, ErrRunExpired
	}
	if run.Status != RunAwaitingApproval {
		return run, ErrRunNotPending
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind != "approve" && kind != "reject" {
		return run, fmt.Errorf("%w: kind must be approve or reject", ErrInvalidRequest)
	}
	if kind == "approve" {
		handle, err := s.backend.Route(ctx, run.RoomID)
		if err != nil {
			return run, err
		}
		status, err := handle.Status(ctx)
		if err != nil {
			return run, err
		}
		if roomVersionChanged(run.RoomVersion, status) {
			updated, updateErr := s.store.UpdateRun(ctx, runID, func(r *Run) error {
				if r.Status != RunAwaitingApproval {
					return ErrRunNotPending
				}
				r.Status = RunStale
				r.Error = "room changed since the draft was produced"
				r.UpdatedAt = s.now()
				return nil
			})
			if updateErr != nil {
				return Run{}, updateErr
			}
			s.stats.failed.Add(1)
			s.stats.awaitingApproval.Add(-1)
			s.audit(ctx, AuditEntry{
				RoomID: run.RoomID, RunID: run.ID, ActorID: actorID, ViewerID: run.ViewerID,
				Scenario: run.Scenario, Action: "stale_rejected", DraftKind: draftKind(run.Draft),
				Summary: draftSummary(run.Draft), Note: req.Note,
				Detail: map[string]any{
					"draft_phase":   run.RoomVersion.Phase,
					"draft_round":   run.RoomVersion.Round,
					"draft_seq":     run.RoomVersion.LatestSeq,
					"current_phase": string(status.Phase),
					"current_round": status.Round,
					"current_seq":   status.LatestSeq,
				},
			})
			return updated, ErrRunStale
		}
	}
	now := s.now()
	decision := Decision{Kind: kind, ActorID: actorID, ViewerID: run.ViewerID, Note: req.Note, At: now}
	if kind == "reject" {
		updated, err := s.store.UpdateRun(ctx, runID, func(r *Run) error {
			if r.Status != RunAwaitingApproval {
				return ErrRunNotPending
			}
			r.Status = RunRejected
			r.Decision = &decision
			r.UpdatedAt = now
			return nil
		})
		if err != nil {
			return Run{}, err
		}
		s.stats.rejected.Add(1)
		s.stats.rejections.Add(1)
		s.stats.awaitingApproval.Add(-1)
		s.metrics.IncAgentDecisions("reject")
		s.audit(ctx, AuditEntry{
			RoomID: run.RoomID, RunID: run.ID, ActorID: actorID, ViewerID: run.ViewerID,
			Scenario: run.Scenario, Action: "rejected", DraftKind: draftKind(run.Draft),
			Summary: draftSummary(run.Draft), Note: req.Note,
		})
		return updated, nil
	}

	// Approve: config drafts are always dry-run; player actions execute.
	var event *room.Event
	if run.Draft != nil && run.Draft.Kind == "player_action" && run.Draft.Action != nil {
		act := *run.Draft.Action
		act.ActorID = run.PlayerID
		ev, _, submitErr := s.backend.SubmitAction(ctx, lobby.ActionSubmitRequest{
			RoomID:      run.RoomID,
			PlayerID:    run.PlayerID,
			ClientMsgID: "agent-" + run.ID,
			Action:      act,
		})
		if submitErr != nil {
			updated, updateErr := s.store.UpdateRun(ctx, runID, func(r *Run) error {
				r.Status = RunFailed
				r.Decision = &decision
				r.Error = submitErr.Error()
				r.UpdatedAt = now
				return nil
			})
			if updateErr != nil {
				return Run{}, updateErr
			}
			s.stats.failed.Add(1)
			s.stats.awaitingApproval.Add(-1)
			s.metrics.IncAgentDecisions("approve")
			s.metrics.IncAgentErrors(run.Scenario, "submit")
			s.audit(ctx, AuditEntry{
				RoomID: run.RoomID, RunID: run.ID, ActorID: actorID, ViewerID: run.ViewerID,
				Scenario: run.Scenario, Action: "failed", DraftKind: draftKind(run.Draft),
				Summary: draftSummary(run.Draft), Note: submitErr.Error(),
			})
			return updated, submitErr
		}
		event = &ev
	}
	updated, err := s.store.UpdateRun(ctx, runID, func(r *Run) error {
		if r.Status != RunAwaitingApproval {
			return ErrRunNotPending
		}
		r.Status = RunExecuted
		r.Decision = &decision
		r.Event = event
		r.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Run{}, err
	}
	s.stats.executed.Add(1)
	s.stats.approvals.Add(1)
	s.stats.awaitingApproval.Add(-1)
	s.metrics.IncAgentDecisions("approve")
	detail := map[string]any{"dry_run": run.Draft != nil && run.Draft.Kind == "config_change"}
	if event != nil {
		detail["seq"] = event.Seq
	}
	s.audit(ctx, AuditEntry{
		RoomID: run.RoomID, RunID: run.ID, ActorID: actorID, ViewerID: run.ViewerID,
		Scenario: run.Scenario, Action: "approved", DraftKind: draftKind(run.Draft),
		Summary: draftSummary(run.Draft), Note: req.Note, Detail: detail,
	})
	return updated, nil
}

// SetPolicy updates the current player's delegation fallback policy.
func (s *Service) SetPolicy(ctx context.Context, actorID string, policy DelegationPolicy) (DelegationPolicy, error) {
	if policy.RoomID == "" {
		return DelegationPolicy{}, fmt.Errorf("%w: room_id is required", ErrInvalidRequest)
	}
	if policy.PlayerID == "" {
		policy.PlayerID = actorID
	}
	if policy.PlayerID != actorID {
		return DelegationPolicy{}, ErrNotRunOwner
	}
	policy.Fallback = normalizeFallback(policy.Fallback)
	if _, err := s.backend.JoinRoom(ctx, lobby.JoinRequest{RoomID: policy.RoomID, PlayerID: actorID}); err != nil {
		return DelegationPolicy{}, err
	}
	policy.UpdatedAt = s.now()
	if err := s.store.UpsertPolicy(ctx, policy); err != nil {
		return DelegationPolicy{}, err
	}
	s.audit(ctx, AuditEntry{
		RoomID: policy.RoomID, ActorID: actorID, ViewerID: actorID,
		Scenario: ScenarioDelegate, Action: "policy_updated",
		Detail: map[string]any{"enabled": policy.Enabled, "fallback": policy.Fallback},
	})
	return policy, nil
}

func (s *Service) expireIfNeeded(ctx context.Context, run Run) Run {
	if run.Status != RunAwaitingApproval || run.ExpiresAt.IsZero() || s.now().Before(run.ExpiresAt) {
		return run
	}
	updated, err := s.store.UpdateRun(ctx, run.ID, func(r *Run) error {
		if r.Status == RunAwaitingApproval {
			r.Status = RunExpired
		}
		return nil
	})
	if err != nil {
		return run
	}
	s.stats.awaitingApproval.Add(-1)
	s.audit(ctx, AuditEntry{
		RoomID: run.RoomID, RunID: run.ID, ActorID: run.PlayerID, ViewerID: run.ViewerID,
		Scenario: run.Scenario, Action: "expired", DraftKind: draftKind(run.Draft),
		Summary: draftSummary(run.Draft),
	})
	return updated
}

func (s *Service) audit(ctx context.Context, entry AuditEntry) {
	entry.ID = newID("audit")
	entry.At = s.now()
	if err := s.store.AppendAudit(ctx, entry); err != nil {
		s.logger.Warn("agent_audit_failed", "error", err.Error())
	}
	s.logger.Info("agent_audit",
		"room_id", entry.RoomID,
		"run_id", entry.RunID,
		"actor_id", entry.ActorID,
		"viewer_id", entry.ViewerID,
		"scenario", entry.Scenario,
		"action", entry.Action,
		"draft_kind", entry.DraftKind,
		"note", entry.Note,
	)
}

func roomVersionChanged(draft RoomVersion, current room.Status) bool {
	return draft.Phase != string(current.Phase) ||
		draft.Round != current.Round ||
		draft.Finished != current.Finished ||
		draft.LatestSeq != current.LatestSeq
}

func normalizeScenario(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "delegate", "delegated_player", "player":
		return ScenarioDelegate
	case "ops", "ops_agent", "ops-agent":
		return ScenarioOps
	case "coach", "review_coach", "review", "replay":
		return ScenarioCoach
	case "commentary", "commentator", "ai_commentary", "caster":
		return ScenarioCommentary
	default:
		return strings.ToLower(strings.TrimSpace(s))
	}
}

func validScenario(s string) bool {
	return s == ScenarioDelegate || s == ScenarioOps || s == ScenarioCoach || s == ScenarioCommentary
}

func normalizeFallback(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "follow":
		return FallbackFollow
	default:
		return FallbackAbstain
	}
}

func normalizeMode(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), "auto") {
		return "auto"
	}
	return "suggest"
}

func draftKind(d *Draft) string {
	if d == nil {
		return ""
	}
	return d.Kind
}

func draftSummary(d *Draft) string {
	if d == nil {
		return ""
	}
	return d.Summary
}

func newID(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}
