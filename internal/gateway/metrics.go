package gateway

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"

	"felix-room-ops-core/internal/agent"
)

// metrics is a tiny dependency-free Prometheus text exposition collector for
// the gateway's minimal operational signals.
type metrics struct {
	mu          sync.Mutex
	httpRequest map[string]int64 // "route\x00status"
	wsActive    atomic.Int64
	rateLimited atomic.Int64
	actionsOK   atomic.Int64
	actionsErr  atomic.Int64
}

func newMetrics() *metrics {
	return &metrics{httpRequest: map[string]int64{}}
}

func (m *metrics) IncHTTP(route string, status int) {
	key := fmt.Sprintf("%s\x00%d", route, status)
	m.mu.Lock()
	m.httpRequest[key]++
	m.mu.Unlock()
}

func (m *metrics) WritePrometheus(w interface{ Write([]byte) (int, error) }) {
	m.mu.Lock()
	keys := make([]string, 0, len(m.httpRequest))
	for k := range m.httpRequest {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	counts := make(map[string]int64, len(keys))
	for _, k := range keys {
		counts[k] = m.httpRequest[k]
	}
	m.mu.Unlock()

	fmt.Fprintln(w, "# TYPE felix_http_requests_total counter")
	for _, k := range keys {
		var route string
		var status int
		for i := 0; i < len(k); i++ {
			if k[i] == 0 {
				route = k[:i]
				fmt.Sscanf(k[i+1:], "%d", &status)
				break
			}
		}
		fmt.Fprintf(w, "felix_http_requests_total{route=%q,status=\"%d\"} %d\n", route, status, counts[k])
	}
	fmt.Fprintln(w, "# TYPE felix_ws_connections gauge")
	fmt.Fprintf(w, "felix_ws_connections %d\n", m.wsActive.Load())
	fmt.Fprintln(w, "# TYPE felix_rate_limited_total counter")
	fmt.Fprintf(w, "felix_rate_limited_total %d\n", m.rateLimited.Load())
	fmt.Fprintln(w, "# TYPE felix_room_actions_total counter")
	fmt.Fprintf(w, "felix_room_actions_total{result=\"ok\"} %d\n", m.actionsOK.Load())
	fmt.Fprintf(w, "felix_room_actions_total{result=\"error\"} %d\n", m.actionsErr.Load())
}

func writeAgentPrometheus(w interface{ Write([]byte) (int, error) }, s agent.Stats) {
	fmt.Fprintln(w, "# TYPE felix_agent_runs_total counter")
	fmt.Fprintf(w, "felix_agent_runs_total %d\n", s.Runs)
	fmt.Fprintln(w, "# TYPE felix_agent_runs_awaiting_approval gauge")
	fmt.Fprintf(w, "felix_agent_runs_awaiting_approval %d\n", s.AwaitingApproval)
	fmt.Fprintln(w, "# TYPE felix_agent_runs_executed_total counter")
	fmt.Fprintf(w, "felix_agent_runs_executed_total %d\n", s.Executed)
	fmt.Fprintln(w, "# TYPE felix_agent_runs_rejected_total counter")
	fmt.Fprintf(w, "felix_agent_runs_rejected_total %d\n", s.Rejected)
	fmt.Fprintln(w, "# TYPE felix_agent_runs_failed_total counter")
	fmt.Fprintf(w, "felix_agent_runs_failed_total %d\n", s.Failed)
	fmt.Fprintln(w, "# TYPE felix_agent_degraded_total counter")
	fmt.Fprintf(w, "felix_agent_degraded_total %d\n", s.Degraded)
	fmt.Fprintln(w, "# TYPE felix_agent_approvals_total counter")
	fmt.Fprintf(w, "felix_agent_approvals_total %d\n", s.Approvals)
	fmt.Fprintln(w, "# TYPE felix_agent_rejections_total counter")
	fmt.Fprintf(w, "felix_agent_rejections_total %d\n", s.Rejections)
	fmt.Fprintln(w, "# TYPE felix_agent_tool_calls_total counter")
	fmt.Fprintf(w, "felix_agent_tool_calls_total %d\n", s.ToolCalls)
	fmt.Fprintln(w, "# TYPE felix_agent_tool_errors_total counter")
	fmt.Fprintf(w, "felix_agent_tool_errors_total %d\n", s.ToolErrors)
	fmt.Fprintln(w, "# TYPE felix_agent_llm_attempts_total counter")
	fmt.Fprintf(w, "felix_agent_llm_attempts_total %d\n", s.LLMAttempts)
	fmt.Fprintln(w, "# TYPE felix_agent_tokens_total counter")
	fmt.Fprintf(w, "felix_agent_tokens_total{kind=\"prompt\"} %d\n", s.PromptTokens)
	fmt.Fprintf(w, "felix_agent_tokens_total{kind=\"completion\"} %d\n", s.CompletionTokens)
	fmt.Fprintf(w, "felix_agent_tokens_total{kind=\"total\"} %d\n", s.TotalTokens)
	fmt.Fprintln(w, "# TYPE felix_agent_cost_usd_total counter")
	fmt.Fprintf(w, "felix_agent_cost_usd_total %f\n", s.CostUSD)
	fmt.Fprintln(w, "# TYPE felix_agent_prompt_version gauge")
	fmt.Fprintf(w, "felix_agent_prompt_version %d\n", s.PromptVersion)
}
