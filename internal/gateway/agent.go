package gateway

import (
	"net/http"
	"strconv"
	"strings"

	"felix-room-ops-core/internal/agent"
)

func (g *Gateway) requireAgent(w http.ResponseWriter) bool {
	if g.agent == nil {
		writeJSON(w, http.StatusServiceUnavailable, ErrorResponse{Error: APIError{Code: "agent_unavailable", Message: "agent service is not configured"}})
		return false
	}
	return true
}

func (g *Gateway) handleAgentCreateRun(w http.ResponseWriter, r *http.Request) {
	if !g.requireAgent(w) {
		return
	}
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	var req agent.CreateRunRequest
	if err := decodeJSON(r, g.opts.MaxBodyBytes, &req); err != nil {
		writeErr(w, err)
		return
	}
	run, err := g.agent.CreateRun(r.Context(), r.PathValue("roomID"), playerID, req)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

func (g *Gateway) handleAgentListRuns(w http.ResponseWriter, r *http.Request) {
	if !g.requireAgent(w) {
		return
	}
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	runs, err := g.agent.ListRuns(r.Context(), playerID, r.PathValue("roomID"), agent.ListFilter{
		Scenario: strings.TrimSpace(r.URL.Query().Get("scenario")),
		Status:   strings.TrimSpace(r.URL.Query().Get("status")),
		Limit:    limit,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	if runs == nil {
		runs = []agent.Run{}
	}
	writeJSON(w, http.StatusOK, runs)
}

func (g *Gateway) handleAgentGetRun(w http.ResponseWriter, r *http.Request) {
	if !g.requireAgent(w) {
		return
	}
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	run, err := g.agent.GetRun(r.Context(), playerID, r.PathValue("runID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (g *Gateway) handleAgentDecision(w http.ResponseWriter, r *http.Request) {
	if !g.requireAgent(w) {
		return
	}
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	var req agent.DecisionRequest
	if err := decodeJSON(r, g.opts.MaxBodyBytes, &req); err != nil {
		writeErr(w, err)
		return
	}
	run, err := g.agent.Decide(r.Context(), playerID, r.PathValue("runID"), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (g *Gateway) handleAgentAudit(w http.ResponseWriter, r *http.Request) {
	if !g.requireAgent(w) {
		return
	}
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	entries, err := g.agent.ListAudit(r.Context(), playerID, r.PathValue("roomID"), limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	if entries == nil {
		entries = []agent.AuditEntry{}
	}
	writeJSON(w, http.StatusOK, entries)
}

func (g *Gateway) handleAgentPolicy(w http.ResponseWriter, r *http.Request) {
	if !g.requireAgent(w) {
		return
	}
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	var policy agent.DelegationPolicy
	if err := decodeJSON(r, g.opts.MaxBodyBytes, &policy); err != nil {
		writeErr(w, err)
		return
	}
	policy.RoomID = r.PathValue("roomID")
	updated, err := g.agent.SetPolicy(r.Context(), playerID, policy)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (g *Gateway) handleAgentTools(w http.ResponseWriter, r *http.Request) {
	if !g.requireAgent(w) {
		return
	}
	if _, ok := g.authenticate(w, r, false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tools": g.agent.ToolsList()})
}

func (g *Gateway) handleAgentStats(w http.ResponseWriter, r *http.Request) {
	if !g.requireAgent(w) {
		return
	}
	if _, ok := g.authenticate(w, r, false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, g.agent.Stats())
}

func (g *Gateway) handleAgentPrompts(w http.ResponseWriter, r *http.Request) {
	if !g.requireAgent(w) {
		return
	}
	if _, ok := g.authenticate(w, r, false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prompts": g.agent.PromptList()})
}
