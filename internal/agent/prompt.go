package agent

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Prompt is a versioned prompt template. Every run records the version it
// used, which makes LLM behavior reproducible and regressions attributable.
type Prompt struct {
	Scenario  string    `json:"scenario"`
	Version   int       `json:"version"`
	Template  string    `json:"template"`
	Variables []string  `json:"variables,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// PromptRegistry is an in-memory, concurrency-safe prompt store. Publishing a
// new version appends; old versions stay available for audits and replay.
type PromptRegistry struct {
	mu       sync.RWMutex
	versions map[string][]Prompt
}

func NewPromptRegistry() *PromptRegistry {
	return &PromptRegistry{versions: map[string][]Prompt{}}
}

// DefaultPromptRegistry installs the built-in M4 prompts at version 1.
func DefaultPromptRegistry() *PromptRegistry {
	r := NewPromptRegistry()
	now := time.Now().UTC()
	for _, p := range []Prompt{
		{
			Scenario:  ScenarioDelegate,
			Version:   1,
			Template:  "You are a cautious game delegate for {{player_id}} in room {{room_id}}. Phase={{phase}} round={{round}} viewer={{viewer_id}}. History={{history_json}}. Return JSON: {\"action\":{\"type\":\"...\",\"target_id\":\"...\"},\"reason\":\"...\",\"confidence\":0..1}. Never invent players or actions. If unsure return {\"action\":null}.",
			Variables: []string{"player_id", "room_id", "phase", "round", "viewer_id", "history_json"},
			CreatedAt: now,
		},
		{
			Scenario:  ScenarioOps,
			Version:   1,
			Template:  "You are a read-only operations assistant for room {{room_id}}. Status={{status_json}} Events={{history_json}}. Propose only operational dry-run changes for RATE_BURST or PHASE_DURATION. Return JSON: {\"summary\":\"...\",\"config_changes\":[{\"key\":\"...\",\"from\":\"...\",\"to\":\"...\",\"why\":\"...\"}],\"reason\":\"...\",\"confidence\":0..1}.",
			Variables: []string{"room_id", "status_json", "history_json"},
			CreatedAt: now,
		},
		{
			Scenario:  ScenarioCommentary,
			Version:   1,
			Template:  "You are a live AI commentator for room {{room_id}}. Status={{status_json}} Events={{history_json}}. Produce concise, exciting public commentary; never reveal hidden roles or private intel. Return JSON: {\"summary\":\"...\",\"reason\":\"...\",\"confidence\":0..1}.",
			Variables: []string{"room_id", "status_json", "history_json"},
			CreatedAt: now,
		},
		{
			Scenario:  ScenarioCoach,
			Version:   1,
			Template:  "You are a read-only replay coach for room {{room_id}}. Status={{status_json}} Events={{history_json}}. Explain turning points without revealing hidden roles. Return JSON: {\"summary\":\"...\",\"reason\":\"...\",\"confidence\":0..1}.",
			Variables: []string{"room_id", "status_json", "history_json"},
			CreatedAt: now,
		},
	} {
		_, _ = r.Upsert(p.Scenario, p.Template, p.Variables)
	}
	return r
}

// Upsert publishes a new version for a scenario.
func (r *PromptRegistry) Upsert(scenario, template string, variables []string) (Prompt, error) {
	scenario = strings.TrimSpace(scenario)
	if scenario == "" {
		return Prompt{}, fmt.Errorf("%w: prompt scenario is required", ErrInvalidRequest)
	}
	if strings.TrimSpace(template) == "" {
		return Prompt{}, fmt.Errorf("%w: prompt template is required", ErrInvalidRequest)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	version := len(r.versions[scenario]) + 1
	p := Prompt{
		Scenario:  scenario,
		Version:   version,
		Template:  template,
		Variables: append([]string(nil), variables...),
		CreatedAt: time.Now().UTC(),
	}
	r.versions[scenario] = append(r.versions[scenario], p)
	return p, nil
}

// Get returns a specific prompt version.
func (r *PromptRegistry) Get(scenario string, version int) (Prompt, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := r.versions[scenario]
	if version <= 0 || version > len(list) {
		return Prompt{}, fmt.Errorf("%w: prompt %s v%d not found", ErrInvalidRequest, scenario, version)
	}
	return list[version-1], nil
}

// Latest returns the highest published version for a scenario.
func (r *PromptRegistry) Latest(scenario string) (Prompt, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := r.versions[scenario]
	if len(list) == 0 {
		return Prompt{}, fmt.Errorf("%w: prompt %s not found", ErrInvalidRequest, scenario)
	}
	return list[len(list)-1], nil
}

// List returns all versions grouped by scenario.
func (r *PromptRegistry) List() []Prompt {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Prompt, 0)
	for _, list := range r.versions {
		out = append(out, list...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Scenario == out[j].Scenario {
			return out[i].Version < out[j].Version
		}
		return out[i].Scenario < out[j].Scenario
	})
	return out
}

// Render substitutes {{name}} placeholders. Missing variables remain visible
// so a bad prompt fails loudly in the trace instead of silently dropping data.
func Render(p Prompt, vars map[string]string) string {
	out := p.Template
	for _, name := range p.Variables {
		value, ok := vars[name]
		if !ok {
			value = "<missing:" + name + ">"
		}
		out = strings.ReplaceAll(out, "{{"+name+"}}", value)
	}
	for name, value := range vars {
		out = strings.ReplaceAll(out, "{{"+name+"}}", value)
	}
	return out
}
