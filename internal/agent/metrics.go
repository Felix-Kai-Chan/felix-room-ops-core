package agent

import (
	"sync"
	"sync/atomic"
	"time"
)

// Metrics is a small optional hook for Prometheus or another observer. The
// service keeps its own counters as well so /metrics-like stats work with no
// external dependency.
type Metrics interface {
	IncAgentRuns(scenario, status string)
	IncAgentDecisions(kind string)
	AddAgentTokens(scenario string, n int)
	IncAgentErrors(scenario, code string)
	ObserveAgentLatency(scenario string, d time.Duration)
}

type NoopMetrics struct{}

func (NoopMetrics) IncAgentRuns(string, string)               {}
func (NoopMetrics) IncAgentDecisions(string)                  {}
func (NoopMetrics) AddAgentTokens(string, int)                {}
func (NoopMetrics) IncAgentErrors(string, string)             {}
func (NoopMetrics) ObserveAgentLatency(string, time.Duration) {}

// Stats is a snapshot exposed to the Ops Agent tool and the HTTP API.
type Stats struct {
	Runs             int64   `json:"runs"`
	AwaitingApproval int64   `json:"awaiting_approval"`
	Executed         int64   `json:"executed"`
	Rejected         int64   `json:"rejected"`
	Failed           int64   `json:"failed"`
	Degraded         int64   `json:"degraded"`
	Approvals        int64   `json:"approvals"`
	Rejections       int64   `json:"rejections"`
	ToolCalls        int64   `json:"tool_calls"`
	ToolErrors       int64   `json:"tool_errors"`
	LLMAttempts      int64   `json:"llm_attempts"`
	PromptTokens     int64   `json:"prompt_tokens"`
	CompletionTokens int64   `json:"completion_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	CostUSD          float64 `json:"cost_usd"`
	PromptVersion    int     `json:"prompt_version"`
}

type counters struct {
	runs             atomic.Int64
	awaitingApproval atomic.Int64
	executed         atomic.Int64
	rejected         atomic.Int64
	failed           atomic.Int64
	degraded         atomic.Int64
	approvals        atomic.Int64
	rejections       atomic.Int64
	toolCalls        atomic.Int64
	toolErrors       atomic.Int64
	llmAttempts      atomic.Int64
	promptTokens     atomic.Int64
	completionTokens atomic.Int64
	totalTokens      atomic.Int64
	costMicros       atomic.Int64
	mu               sync.Mutex
	promptVersion    int
}

func (c *counters) snapshot() Stats {
	return Stats{
		Runs:             c.runs.Load(),
		AwaitingApproval: c.awaitingApproval.Load(),
		Executed:         c.executed.Load(),
		Rejected:         c.rejected.Load(),
		Failed:           c.failed.Load(),
		Degraded:         c.degraded.Load(),
		Approvals:        c.approvals.Load(),
		Rejections:       c.rejections.Load(),
		ToolCalls:        c.toolCalls.Load(),
		ToolErrors:       c.toolErrors.Load(),
		LLMAttempts:      c.llmAttempts.Load(),
		PromptTokens:     c.promptTokens.Load(),
		CompletionTokens: c.completionTokens.Load(),
		TotalTokens:      c.totalTokens.Load(),
		CostUSD:          float64(c.costMicros.Load()) / 1_000_000,
		PromptVersion:    c.promptVersion,
	}
}
