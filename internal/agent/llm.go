package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// LLMClient is the only network dependency of the agent layer. Implementations
// must be safe for concurrent use.
type LLMClient interface {
	Complete(ctx context.Context, prompt string, opts LLMOptions) (string, Usage, error)
}

// LLMOptions is the small portable subset shared by OpenAI-compatible APIs.
type LLMOptions struct {
	Model       string
	Temperature float64
	MaxTokens   int
}

// NoopLLMClient makes the deterministic rule planner the default. This keeps
// local development and CI hermetic; set AGENT_LLM_* to enable a real model.
type NoopLLMClient struct{}

func (NoopLLMClient) Complete(context.Context, string, LLMOptions) (string, Usage, error) {
	return "", Usage{}, fmt.Errorf("%w: no LLM configured", ErrInvalidRequest)
}

// OpenAICompatibleClient calls POST {base}/chat/completions.
type OpenAICompatibleClient struct {
	BaseURL string
	APIKey  string
	Client  *http.Client
}

func (c *OpenAICompatibleClient) Complete(ctx context.Context, prompt string, opts LLMOptions) (string, Usage, error) {
	if c == nil || strings.TrimSpace(c.BaseURL) == "" || strings.TrimSpace(c.APIKey) == "" {
		return "", Usage{}, fmt.Errorf("%w: LLM base URL/key missing", ErrInvalidRequest)
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	body := map[string]any{
		"model": opts.Model,
		"messages": []map[string]string{
			{"role": "system", "content": "You are a constrained game operations agent. Output JSON only."},
			{"role": "user", "content": prompt},
		},
		"temperature": opts.Temperature,
		"max_tokens":  opts.MaxTokens,
	}
	data, err := json.Marshal(body)
	if err != nil {
		return "", Usage{}, err
	}
	url := strings.TrimRight(c.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return "", Usage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	resp, err := client.Do(req)
	if err != nil {
		return "", Usage{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", Usage{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", Usage{}, fmt.Errorf("llm: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", Usage{}, fmt.Errorf("llm: decode response: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", Usage{}, fmt.Errorf("llm: empty choices")
	}
	usage := Usage{
		PromptTokens:     out.Usage.PromptTokens,
		CompletionTokens: out.Usage.CompletionTokens,
		TotalTokens:      out.Usage.TotalTokens,
	}
	if usage.TotalTokens == 0 {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
	return out.Choices[0].Message.Content, usage, nil
}

// RetryLLMClient adds bounded exponential backoff. Rate-limit/availability
// failures degrade to the rule planner after the last attempt.
type RetryLLMClient struct {
	Client      LLMClient
	MaxAttempts int
	BaseDelay   time.Duration
}

func (c *RetryLLMClient) Complete(ctx context.Context, prompt string, opts LLMOptions) (string, Usage, error) {
	if c == nil || c.Client == nil {
		return "", Usage{}, fmt.Errorf("%w: nil LLM client", ErrInvalidRequest)
	}
	attempts := c.MaxAttempts
	if attempts <= 0 {
		attempts = 2
	}
	delay := c.BaseDelay
	if delay <= 0 {
		delay = 150 * time.Millisecond
	}
	var lastErr error
	var total Usage
	for i := 0; i < attempts; i++ {
		text, usage, err := c.Client.Complete(ctx, prompt, opts)
		total.PromptTokens += usage.PromptTokens
		total.CompletionTokens += usage.CompletionTokens
		total.TotalTokens += usage.TotalTokens
		total.Attempts++
		if err == nil {
			return text, total, nil
		}
		lastErr = err
		if i == attempts-1 {
			break
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", total, ctx.Err()
		case <-timer.C:
		}
		delay *= 2
	}
	return "", total, lastErr
}

// TokenBucketLimiter is a concurrency-safe process-local limiter for expensive
// agent runs. The gateway's per-player limiter still protects the HTTP plane.
type TokenBucketLimiter struct {
	mu      sync.Mutex
	rps     float64
	burst   float64
	buckets map[string]*tokenBucket
	now     func() time.Time
}

type tokenBucket struct {
	tokens float64
	last   time.Time
}

func NewTokenBucketLimiter(rps float64, burst int, now func() time.Time) *TokenBucketLimiter {
	if now == nil {
		now = time.Now
	}
	if burst <= 0 {
		burst = 1
	}
	return &TokenBucketLimiter{rps: rps, burst: float64(burst), buckets: map[string]*tokenBucket{}, now: now}
}

func (l *TokenBucketLimiter) Allow(key string) bool {
	if l == nil || l.rps <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[key]
	if b == nil {
		b = &tokenBucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * l.rps
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.last = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
