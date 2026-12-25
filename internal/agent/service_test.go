package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/ruleset/killer3"
	"felix-room-ops-core/internal/store"
)

func testService(t *testing.T, opts Options) (*Service, *lobby.Manager, lobby.RoomInfo) {
	t.Helper()
	ctx := context.Background()
	mgr, err := lobby.NewManager([]engine.RuleSet{killer3.New()}, store.NewMemory(), lobby.Options{})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	players := []string{"p0", "p1", "p2", "p3", "p4", "p5", "p6", "p7", "p8"}
	seed := int64(42)
	info, err := mgr.CreateRoom(ctx, lobby.CreateRoomRequest{
		CreatorID: "p0",
		RuleSet:   killer3.Name,
		Players:   players,
		Seed:      &seed,
		Settings:  killer3.Preset9(),
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	opts.Backend = mgr
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.RateRPS == 0 {
		opts.RateRPS = 0 // explicitly disabled
	}
	svc, err := NewService(opts)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc, mgr, info
}

func TestService_OpsRunDryRunApprovalAndAudit(t *testing.T) {
	ctx := context.Background()
	svc, _, info := testService(t, Options{})
	run, err := svc.CreateRun(ctx, info.RoomID, "p0", CreateRunRequest{Scenario: ScenarioOps})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if run.Status != RunAwaitingApproval {
		t.Fatalf("status = %s, want awaiting_approval", run.Status)
	}
	if run.Draft == nil || run.Draft.Kind != "config_change" {
		t.Fatalf("draft = %+v, want config_change", run.Draft)
	}
	if len(run.ToolCalls) == 0 {
		t.Fatal("expected tool trace")
	}
	if run.PromptVersion != 1 {
		t.Fatalf("prompt version = %d, want 1", run.PromptVersion)
	}

	updated, err := svc.Decide(ctx, "p0", run.ID, DecisionRequest{Kind: "approve", Note: "looks safe"})
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if updated.Status != RunExecuted || updated.Event != nil {
		t.Fatalf("updated = status %s event %+v, want executed without event", updated.Status, updated.Event)
	}
	if updated.Decision == nil || updated.Decision.ActorID != "p0" {
		t.Fatalf("decision = %+v", updated.Decision)
	}
	audit, err := svc.ListAudit(ctx, "p0", info.RoomID, 20)
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	var sawApproved bool
	for _, entry := range audit {
		if entry.Action == "approved" && entry.ActorID == "p0" && entry.Detail["dry_run"] == true {
			sawApproved = true
		}
	}
	if !sawApproved {
		t.Fatalf("approval audit missing: %+v", audit)
	}
}

func TestService_DelegateApprovalSubmitsThroughLobby(t *testing.T) {
	ctx := context.Background()
	svc, mgr, info := testService(t, Options{})
	handle, err := mgr.Route(ctx, info.RoomID)
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	actor, actionType, target := findActorAction(t, ctx, handle)
	run, err := svc.CreateRun(ctx, info.RoomID, actor, CreateRunRequest{
		Scenario:   ScenarioDelegate,
		ActionType: actionType,
		TargetID:   target,
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if run.Status != RunAwaitingApproval || run.Draft == nil || run.Draft.Action == nil {
		t.Fatalf("run = %+v, want actionable draft", run)
	}
	updated, err := svc.Decide(ctx, actor, run.ID, DecisionRequest{Kind: "approve", Note: "delegate test"})
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	if updated.Status != RunExecuted || updated.Event == nil {
		t.Fatalf("updated = %+v, want executed event", updated)
	}
	if updated.Event.Action == nil || updated.Event.Action.ActorID != actor || updated.Event.Action.Type != engine.ActionType(actionType) {
		t.Fatalf("event action = %+v", updated.Event.Action)
	}
	status, err := handle.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if updated.Event.Seq != status.LatestSeq {
		t.Fatalf("event seq = %d latest = %d", updated.Event.Seq, status.LatestSeq)
	}

	if _, err := svc.Decide(ctx, "someone-else", run.ID, DecisionRequest{Kind: "approve"}); !errors.Is(err, lobby.ErrNotMember) {
		t.Fatalf("other player decision error = %v, want not_member", err)
	}
}

func TestService_PlannerFailureDegradesToFallback(t *testing.T) {
	ctx := context.Background()
	svc, _, info := testService(t, Options{
		LLM: &RetryLLMClient{Client: failingLLM{}, MaxAttempts: 2, BaseDelay: time.Millisecond},
	})
	run, err := svc.CreateRun(ctx, info.RoomID, "p0", CreateRunRequest{Scenario: ScenarioDelegate})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if !run.Degraded || run.Draft == nil || run.Draft.Kind != "abstain" {
		t.Fatalf("run = %+v, want degraded abstain", run)
	}
	if run.Status != RunExecuted {
		t.Fatalf("status = %s, want executed abstain", run.Status)
	}
	if svc.Stats().Degraded != 1 {
		t.Fatalf("degraded stats = %d, want 1", svc.Stats().Degraded)
	}
}

func TestService_RunRateLimitAndExpiry(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1000, 0)
	svc, _, info := testService(t, Options{
		Now:       func() time.Time { return now },
		RateRPS:   0.00001,
		RateBurst: 1,
		RunTTL:    time.Second,
	})
	if _, err := svc.CreateRun(ctx, info.RoomID, "p0", CreateRunRequest{Scenario: ScenarioCoach}); err != nil {
		t.Fatalf("first CreateRun: %v", err)
	}
	if _, err := svc.CreateRun(ctx, info.RoomID, "p0", CreateRunRequest{Scenario: ScenarioCoach}); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("second CreateRun error = %v, want rate limited", err)
	}

	svc2, _, info2 := testService(t, Options{
		Now:    func() time.Time { return now },
		RunTTL: time.Second,
	})
	run, err := svc2.CreateRun(ctx, info2.RoomID, "p0", CreateRunRequest{Scenario: ScenarioOps})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	now = now.Add(2 * time.Second)
	if _, err := svc2.Decide(ctx, "p0", run.ID, DecisionRequest{Kind: "approve"}); !errors.Is(err, ErrRunExpired) {
		t.Fatalf("expired decision error = %v, want ErrRunExpired", err)
	}
}

func TestValidateSchema_RejectsUnknownAndBadEnum(t *testing.T) {
	schema := objectSchema(map[string]any{
		"room_id": stringProp("room"),
		"window":  map[string]any{"type": "string", "enum": []any{"5m"}},
	}, "room_id")
	if err := validateSchema(map[string]any{"room_id": "r1", "window": "5m"}, schema); err != nil {
		t.Fatalf("valid args: %v", err)
	}
	if err := validateSchema(map[string]any{"room_id": "r1", "extra": true}, schema); !errors.Is(err, ErrInvalidToolArgs) {
		t.Fatalf("unknown field error = %v", err)
	}
	if err := validateSchema(map[string]any{"room_id": "r1", "window": "1h"}, schema); !errors.Is(err, ErrInvalidToolArgs) {
		t.Fatalf("bad enum error = %v", err)
	}
}

func TestRetryLLMClient_AttemptsAndUsage(t *testing.T) {
	client := &RetryLLMClient{Client: &flakyLLM{}, MaxAttempts: 3, BaseDelay: time.Millisecond}
	text, usage, err := client.Complete(context.Background(), "prompt", LLMOptions{})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if text != `{"action":null,"reason":"ok"}` {
		t.Fatalf("text = %q", text)
	}
	if usage.Attempts != 3 || usage.TotalTokens == 0 {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestPromptRegistry_VersionsAndRender(t *testing.T) {
	reg := DefaultPromptRegistry()
	p, err := reg.Latest(ScenarioDelegate)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if p.Version != 1 {
		t.Fatalf("version = %d", p.Version)
	}
	p2, err := reg.Upsert(ScenarioDelegate, "v2 {{player_id}}", []string{"player_id"})
	if err != nil || p2.Version != 2 {
		t.Fatalf("Upsert = %+v, %v", p2, err)
	}
	if got := Render(p2, map[string]string{"player_id": "p1"}); got != "v2 p1" {
		t.Fatalf("render = %q", got)
	}
}

type failingLLM struct{}

func (failingLLM) Complete(context.Context, string, LLMOptions) (string, Usage, error) {
	return "", Usage{PromptTokens: 3, CompletionTokens: 2, TotalTokens: 5}, errors.New("llm down")
}

type flakyLLM struct{ calls int }

func (f *flakyLLM) Complete(context.Context, string, LLMOptions) (string, Usage, error) {
	f.calls++
	if f.calls < 3 {
		return "", Usage{PromptTokens: 1, TotalTokens: 1}, errors.New("temporary")
	}
	return `{"action":null,"reason":"ok"}`, Usage{PromptTokens: 2, CompletionTokens: 3, TotalTokens: 5}, nil
}

func TestService_StaleApprovalRejected(t *testing.T) {
	ctx := context.Background()
	svc, mgr, info := testService(t, Options{})
	run, err := svc.CreateRun(ctx, info.RoomID, "p0", CreateRunRequest{Scenario: ScenarioOps})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	handle, err := mgr.Route(ctx, info.RoomID)
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	if _, err := handle.Advance(ctx); err != nil {
		t.Fatalf("Advance: %v", err)
	}
	updated, err := svc.Decide(ctx, "p0", run.ID, DecisionRequest{Kind: "approve"})
	if !errors.Is(err, ErrRunStale) {
		t.Fatalf("stale approve error = %v, want ErrRunStale", err)
	}
	if updated.Status != RunStale {
		t.Fatalf("stale run status = %s, want stale", updated.Status)
	}
	audit, err := svc.ListAudit(ctx, "p0", info.RoomID, 20)
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	found := false
	for _, entry := range audit {
		if entry.Action == "stale_rejected" {
			found = true
		}
	}
	if !found {
		t.Fatalf("stale_rejected audit missing: %+v", audit)
	}
}

func TestService_DelegateUsesSeatViewOnly(t *testing.T) {
	ctx := context.Background()
	svc, mgr, info := testService(t, Options{})
	handle, err := mgr.Route(ctx, info.RoomID)
	if err != nil {
		t.Fatalf("Route: %v", err)
	}
	actor := ""
	for _, id := range []string{"p0", "p1", "p2", "p3", "p4", "p5", "p6", "p7", "p8"} {
		v, err := handle.View(ctx, id)
		if err != nil {
			t.Fatalf("View %s: %v", id, err)
		}
		if v.Viewer.Role == killer3.RoleCivilian {
			actor = id
			break
		}
	}
	if actor == "" {
		t.Fatal("no civilian actor found")
	}
	run, err := svc.CreateRun(ctx, info.RoomID, actor, CreateRunRequest{Scenario: ScenarioDelegate})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	var got *engine.View
	for i := range run.ToolCalls {
		call := &run.ToolCalls[i]
		if call.Name != "get_room_view" {
			continue
		}
		view, ok := call.Result.(engine.View)
		if !ok {
			t.Fatalf("get_room_view result type = %T", call.Result)
		}
		got = &view
		if call.Args["viewer_id"] != actor {
			t.Fatalf("tool viewer_id = %v, want %s", call.Args["viewer_id"], actor)
		}
	}
	if got == nil {
		t.Fatal("get_room_view tool call missing")
	}
	if got.ViewerID != actor || got.Viewer.Role != killer3.RoleCivilian {
		t.Fatalf("viewer projection = %+v, want actor %s civilian", got, actor)
	}
	for _, p := range got.Players {
		if p.ID != actor && p.Role != "" {
			t.Fatalf("seat view leaked role for %s: %q", p.ID, p.Role)
		}
	}
}

func findActorAction(t *testing.T, ctx context.Context, handle lobby.RoomHandle) (actor, actionType, target string) {
	t.Helper()
	for _, id := range []string{"p0", "p1", "p2", "p3", "p4", "p5", "p6", "p7", "p8"} {
		view, err := handle.View(ctx, id)
		if err != nil {
			t.Fatalf("View %s: %v", id, err)
		}
		var typ string
		switch view.Viewer.Role {
		case killer3.RoleKiller:
			typ = string(killer3.ActionNightKill)
		case killer3.RolePolice:
			typ = string(killer3.ActionPoliceCheck)
		case killer3.RoleDoctor:
			typ = string(killer3.ActionDoctorHeal)
		case killer3.RoleSniper:
			typ = string(killer3.ActionSniperShoot)
		default:
			continue
		}
		for _, p := range view.Players {
			if p.Alive && p.ID != id {
				return id, typ, p.ID
			}
		}
	}
	t.Fatal("no actionable night role found")
	return "", "", ""
}
