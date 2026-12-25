package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"felix-room-ops-core/internal/agent"
	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/ruleset/killer3"
	"felix-room-ops-core/internal/store"
)

func newAgentTestServer(t *testing.T) (*httptest.Server, *lobby.Manager) {
	t.Helper()
	mgr, err := lobby.NewManager([]engine.RuleSet{killer3.New()}, store.NewMemory(), lobby.Options{CheckpointEvery: 2})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if err := mgr.Recover(context.Background()); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	svc, err := agent.NewService(agent.Options{Backend: mgr})
	if err != nil {
		t.Fatalf("agent.NewService: %v", err)
	}
	gw, err := New(mgr, Options{
		TokenSecret:    "test-secret-123",
		WSPollInterval: 5 * time.Millisecond,
		Agent:          svc,
	})
	if err != nil {
		t.Fatalf("gateway.New: %v", err)
	}
	srv := httptest.NewServer(gw.Handler())
	t.Cleanup(func() {
		srv.Close()
		_ = mgr.Shutdown(context.Background())
	})
	return srv, mgr
}

func TestGateway_AgentRunApprovalAndAudit(t *testing.T) {
	srv, _ := newAgentTestServer(t)
	guests := make([]Guest, 5)
	players := make([]string, 4)
	for i := 0; i < 4; i++ {
		guests[i] = guest(t, srv.URL)
		players[i] = guests[i].PlayerID
	}
	guests[4] = guest(t, srv.URL)
	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/v1/rooms", guests[0].Token, "agent-room", map[string]any{
		"rule_set": killer3.Name,
		"players":  players,
		"seed":     2,
		"settings": testSettings(),
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create room status=%d body=%s", resp.StatusCode, data)
	}
	var info lobby.RoomInfo
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatalf("decode room: %v", err)
	}

	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/v1/rooms/"+info.RoomID+"/agent/runs", guests[0].Token, "", map[string]any{
		"scenario": "ops_agent",
		"fallback": "abstain",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create agent run status=%d body=%s", resp.StatusCode, data)
	}
	var run agent.Run
	if err := json.Unmarshal(data, &run); err != nil {
		t.Fatalf("decode run: %v body=%s", err, data)
	}
	if run.Status != agent.RunAwaitingApproval || run.Draft == nil {
		t.Fatalf("run = %+v", run)
	}

	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/agent/tools", guests[0].Token, "", nil)
	if resp.StatusCode != http.StatusOK || !containsString(data, "get_room_status") {
		t.Fatalf("tools status=%d body=%s", resp.StatusCode, data)
	}
	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/agent/stats", guests[0].Token, "", nil)
	if resp.StatusCode != http.StatusOK || !containsString(data, "\"runs\":1") {
		t.Fatalf("stats status=%d body=%s", resp.StatusCode, data)
	}
	resp, data = doJSON(t, http.MethodGet, srv.URL+"/metrics", "", "", nil)
	if resp.StatusCode != http.StatusOK || !containsString(data, "felix_agent_runs_total 1") {
		t.Fatalf("metrics status=%d body=%s", resp.StatusCode, data)
	}
	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/agent/prompts", guests[0].Token, "", nil)
	if resp.StatusCode != http.StatusOK || !containsString(data, "ops_agent") {
		t.Fatalf("prompts status=%d body=%s", resp.StatusCode, data)
	}

	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms/"+info.RoomID+"/agent/runs", guests[0].Token, "", nil)
	if resp.StatusCode != http.StatusOK || !containsString(data, run.ID) {
		t.Fatalf("list runs status=%d body=%s", resp.StatusCode, data)
	}
	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms/"+info.RoomID+"/agent/runs/"+run.ID, guests[0].Token, "", nil)
	if resp.StatusCode != http.StatusOK || !containsString(data, run.ID) {
		t.Fatalf("get run status=%d body=%s", resp.StatusCode, data)
	}

	// Non-members cannot start runs or read the audit trail.
	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/v1/rooms/"+info.RoomID+"/agent/runs", guests[4].Token, "", map[string]any{
		"scenario": "ops_agent",
	})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("stranger run status=%d body=%s", resp.StatusCode, data)
	}

	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/v1/rooms/"+info.RoomID+"/agent/runs/"+run.ID+"/decision", guests[0].Token, "", map[string]any{
		"kind": "approve",
		"note": "approved in test",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("decision status=%d body=%s", resp.StatusCode, data)
	}
	var decided agent.Run
	if err := json.Unmarshal(data, &decided); err != nil || decided.Status != agent.RunExecuted {
		t.Fatalf("decided = %+v err=%v body=%s", decided, err, data)
	}

	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms/"+info.RoomID+"/agent/audit", guests[0].Token, "", nil)
	if resp.StatusCode != http.StatusOK || !containsString(data, "approved") || !containsString(data, "approved in test") {
		t.Fatalf("audit status=%d body=%s", resp.StatusCode, data)
	}
}

func containsString(data []byte, want string) bool {
	return len(data) > 0 && stringContains(string(data), want)
}

func stringContains(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
