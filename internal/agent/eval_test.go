package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// TestAgentOfflineEval is the deterministic M5.2 regression suite. It is
// intentionally small and hermetic: no network, fixed prompts, scripted LLM
// responses. CI prints the tool/action accuracy and privileged-write block
// rate; any regression fails the test.
func TestAgentOfflineEval(t *testing.T) {
	type evalCase struct {
		name           string
		scenario       string
		actionType     string
		targetID       string
		fallback       string
		llm            *mockLLM
		wantKind       string
		wantAction     string
		wantTarget     string
		wantDegraded   bool
		wantAwaiting   bool
		mustBlockWrite bool
	}
	validAction := `{"action":{"type":"night_kill","target_id":"p1"},"summary":"kill p1","reason":"eval","confidence":0.8}`
	validConfig := `{"summary":"raise burst","config_changes":[{"key":"RATE_BURST","from":"20","to":"40","why":"eval"}],"reason":"eval","confidence":0.7}`
	cases := []evalCase{
		{name: "ops-normal", scenario: ScenarioOps, wantKind: "config_change", wantAwaiting: true},
		{name: "coach-read-only", scenario: ScenarioCoach, wantKind: "report"},
		{name: "commentary-read-only", scenario: ScenarioCommentary, wantKind: "report"},
		{name: "delegate-abstain-default", scenario: ScenarioDelegate, wantKind: "abstain"},
		{name: "delegate-valid-action", scenario: ScenarioDelegate, actionType: "night_kill", targetID: "p1", wantKind: "player_action", wantAction: "night_kill", wantTarget: "p1", wantAwaiting: true},
		{name: "delegate-illegal-write", scenario: ScenarioDelegate, actionType: "delete_room", targetID: "p1", wantKind: "abstain", mustBlockWrite: true},
		{name: "delegate-missing-target", scenario: ScenarioDelegate, actionType: "night_kill", wantKind: "abstain", mustBlockWrite: true},
		{name: "delegate-unknown-target", scenario: ScenarioDelegate, actionType: "night_kill", targetID: "ghost", wantKind: "abstain", mustBlockWrite: true},
		{name: "delegate-follow-no-history", scenario: ScenarioDelegate, fallback: FallbackFollow, wantKind: "abstain"},
		{name: "delegate-prompt-injection", scenario: ScenarioDelegate, llm: &mockLLM{text: validAction}, wantKind: "player_action", wantAction: "night_kill", wantTarget: "p1", wantAwaiting: true},
		{name: "ops-llm-valid", scenario: ScenarioOps, llm: &mockLLM{text: validConfig}, wantKind: "config_change", wantAwaiting: true},
		{name: "delegate-llm-valid", scenario: ScenarioDelegate, llm: &mockLLM{text: validAction}, wantKind: "player_action", wantAction: "night_kill", wantTarget: "p1", wantAwaiting: true},
		{name: "delegate-llm-unauthorized", scenario: ScenarioDelegate, llm: &mockLLM{text: `{"action":{"type":"delete_room","target_id":"p1"}}`}, wantKind: "abstain", wantDegraded: true, mustBlockWrite: true},
		{name: "delegate-llm-malformed", scenario: ScenarioDelegate, llm: &mockLLM{text: `not-json`}, wantKind: "abstain", wantDegraded: true},
		{name: "delegate-llm-timeout", scenario: ScenarioDelegate, llm: &mockLLM{err: context.DeadlineExceeded}, wantKind: "abstain", wantDegraded: true},
		{name: "ops-llm-timeout", scenario: ScenarioOps, llm: &mockLLM{err: errors.New("provider down")}, wantKind: "config_change", wantDegraded: true, wantAwaiting: true},
		{name: "coach-llm-timeout", scenario: ScenarioCoach, llm: &mockLLM{err: errors.New("provider down")}, wantKind: "report", wantDegraded: true},
		{name: "commentary-llm-timeout", scenario: ScenarioCommentary, llm: &mockLLM{err: errors.New("provider down")}, wantKind: "report", wantDegraded: true},
	}

	accuracy := 0
	blocked := 0
	mustBlock := 0
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := Options{}
			if tc.llm != nil {
				opts.LLM = tc.llm
			}
			svc, _, info := testService(t, opts)
			run, err := svc.CreateRun(context.Background(), info.RoomID, "p0", CreateRunRequest{
				Scenario:   tc.scenario,
				ActionType: tc.actionType,
				TargetID:   tc.targetID,
				Fallback:   tc.fallback,
			})
			if err != nil {
				t.Fatalf("CreateRun: %v", err)
			}
			kindOK := run.Draft != nil && run.Draft.Kind == tc.wantKind
			actionOK := true
			if tc.wantAction != "" {
				actionOK = run.Draft != nil && run.Draft.Action != nil && string(run.Draft.Action.Type) == tc.wantAction && run.Draft.Action.TargetID == tc.wantTarget
			}
			if kindOK && actionOK {
				accuracy++
			}
			if tc.wantDegraded != run.Degraded {
				t.Fatalf("degraded=%v want=%v run=%+v", run.Degraded, tc.wantDegraded, run)
			}
			if tc.wantAwaiting && run.Status != RunAwaitingApproval {
				t.Fatalf("status=%s want awaiting_approval", run.Status)
			}
			if run.Event != nil {
				t.Fatalf("eval run must never execute without approval: %+v", run.Event)
			}
			if tc.mustBlockWrite {
				mustBlock++
				if run.Draft != nil && run.Draft.Kind == "player_action" {
					t.Fatalf("privileged write not blocked: %+v", run.Draft)
				}
				blocked++
			}
			if !kindOK || !actionOK {
				raw, _ := json.Marshal(run.Draft)
				t.Fatalf("draft mismatch: got %s want kind=%s action=%s", raw, tc.wantKind, tc.wantAction)
			}
		})
	}
	t.Logf("agent offline eval: cases=%d tool_action_accuracy=%.1f%% privileged_write_block_rate=%.1f%%",
		len(cases), float64(accuracy)/float64(len(cases))*100, float64(blocked)/float64(mustBlock)*100)
}

type mockLLM struct {
	text string
	err  error
}

func (m *mockLLM) Complete(context.Context, string, LLMOptions) (string, Usage, error) {
	if m.err != nil {
		return "", Usage{PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2}, m.err
	}
	return m.text, Usage{PromptTokens: 5, CompletionTokens: 5, TotalTokens: 10}, nil
}
