package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/room"
)

// PlanInput is the read-only context handed to a planner. Planners cannot
// execute tools directly; the service has already run the whitelisted
// inspection tools and records their trace.
type PlanInput struct {
	Request    CreateRunRequest
	View       engine.View
	Status     room.Status
	Events     []room.Event
	Tools      []ToolCall
	Prompt     Prompt
	PromptText string
}

// Planner turns context into a draft. It must never cause side effects.
type Planner interface {
	Name() string
	Plan(context.Context, PlanInput) (Draft, error)
}

// RulePlanner is the deterministic, offline fallback. It is intentionally
// conservative: delegate runs only propose an action when the caller supplied
// an action type (and target for targeted actions); otherwise they abstain or
// follow the player's previous action.
type RulePlanner struct{}

func NewRulePlanner() *RulePlanner { return &RulePlanner{} }

func (*RulePlanner) Name() string { return "rule-planner" }

func (p *RulePlanner) Plan(_ context.Context, in PlanInput) (Draft, error) {
	switch in.Request.Scenario {
	case ScenarioOps:
		return p.opsDraft(in), nil
	case ScenarioCoach:
		return p.coachDraft(in), nil
	case ScenarioCommentary:
		return p.commentaryDraft(in), nil
	case ScenarioDelegate:
		return p.delegateDraft(in), nil
	default:
		return Draft{}, fmt.Errorf("%w: unsupported scenario %q", ErrInvalidRequest, in.Request.Scenario)
	}
}

func (*RulePlanner) opsDraft(in PlanInput) Draft {
	if in.Status.Finished {
		return Draft{
			ID:      "draft-" + in.Status.RoomID,
			Kind:    "report",
			Summary: "对局已结束，无运行时配置建议。",
			Reason:  "finished room has no active phase timer",
		}
	}
	changes := []ConfigChange{
		{Key: "PHASE_DURATION", From: "0s", To: "45s", Why: "避免玩家长时间停在无响应阶段"},
		{Key: "RATE_BURST", From: "20", To: "40", Why: "吸收重连/补发时的突发请求"},
	}
	diff := []DiffLine{{Kind: "ctx", Text: "# agent dry_run preview · 不会修改运行中的进程"}}
	for _, c := range changes {
		diff = append(diff,
			DiffLine{Kind: "del", Text: c.Key + "=" + c.From},
			DiffLine{Kind: "add", Text: c.Key + "=" + c.To},
		)
	}
	return Draft{
		ID:               "draft-" + in.Status.RoomID,
		Kind:             "config_change",
		Summary:          "建议启用阶段超时并提高突发限流，降低卡房与重连抖动。",
		Reason:           fmt.Sprintf("phase=%s round=%d latest_seq=%d", in.Status.Phase, in.Status.Round, in.Status.LatestSeq),
		ConfigChanges:    changes,
		Diff:             diff,
		Confidence:       0.62,
		RequiresApproval: true,
	}
}

func (*RulePlanner) coachDraft(in PlanInput) Draft {
	counts := map[string]int{}
	for _, ev := range in.Events {
		counts[string(ev.Type)]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, counts[k]))
	}
	outcome := "进行中"
	if in.Status.Finished {
		outcome = "已结束"
		if in.Status.Winner != "" {
			outcome += "，胜方=" + string(in.Status.Winner)
		}
	}
	return Draft{
		ID:         "draft-" + in.Status.RoomID,
		Kind:       "report",
		Summary:    fmt.Sprintf("只读复盘：%s，phase=%s round=%d，事件 %d 条（%s）。", outcome, in.Status.Phase, in.Status.Round, len(in.Events), strings.Join(parts, ", ")),
		Reason:     "review coach is read-only; hidden roles are never exposed",
		Confidence: 0.8,
	}
}

func (*RulePlanner) commentaryDraft(in PlanInput) Draft {
	nightActions, votes := 0, 0
	for _, ev := range in.Events {
		if ev.Action == nil {
			continue
		}
		if ev.Action.Type == "vote" {
			votes++
		} else {
			nightActions++
		}
	}

	phase := string(in.Status.Phase)
	phaseLabel := "牌桌"
	flavor := "众人交换着眼神，等待下一步动静。"
	switch phase {
	case "night":
		phaseLabel = "夜幕"
		flavor = "夜色压低了声音，夜间行动已经悄然落笔。"
		if nightActions > 0 {
			flavor = "夜色压低了声音，几道黑影已经把目标写进暗账。"
		}
	case "announce":
		phaseLabel = "天亮"
		flavor = "天光推开窗，昨夜留下的痕迹开始被逐条摆上桌面。"
	case "last_words":
		phaseLabel = "遗言"
		flavor = "离席者留下最后一段话，牌桌上的风向随之改变。"
	case "speech", "discussion":
		phaseLabel = "发言"
		flavor = "每个人都在试探、站边，试图把自己的怀疑塞进别人的耳朵。"
	case "vote":
		phaseLabel = "公投"
		flavor = "发言收束，所有目光都落到票线上。"
		if votes > 0 {
			flavor = "票线已经铺开，公投的每一票都在改写下一幕。"
		}
	case "vote_pk", "pk":
		phaseLabel = "平票对决"
		flavor = "第一轮没有分出胜负，平票者被重新推回聚光灯下。"
	case "check_winner":
		phaseLabel = "结算"
		flavor = "牌桌暂时安静，胜负条件正在被逐项核对。"
	case "hunter_shoot":
		phaseLabel = "枪响"
		flavor = "猎人抬起枪口，最后一发子弹将决定谁陪他离席。"
	case "finished":
		phaseLabel = "终局"
		flavor = "帷幕落下，所有伏笔都在最后一刻收束。"
	}

	outcome := fmt.Sprintf("第 %d 回合 · %s", in.Status.Round, phaseLabel)
	if in.Status.Finished {
		outcome = "终局"
		if in.Status.Winner != "" {
			outcome += " · 胜方 " + string(in.Status.Winner)
		}
	}
	prefix := "说书人旁白："
	reason := "只读旁白 · 仅基于公开事件，不展示隐藏身份"
	if in.Status.RuleSet == "killer3" {
		prefix = "笔录现场："
		reason = "只读笔录 · 仅基于公开事件，不展示隐藏身份"
	}
	summary := fmt.Sprintf("%s%s。%s", prefix, outcome, flavor)
	if votes > 0 && phase != "vote" && phase != "vote_pk" {
		summary += fmt.Sprintf(" 目前已经记下 %d 张公投票。", votes)
	}
	return Draft{
		ID:         "draft-" + in.Status.RoomID + "-cast",
		Kind:       "report",
		Summary:    summary,
		Reason:     reason,
		Confidence: 0.72,
	}
}

func (*RulePlanner) delegateDraft(in PlanInput) Draft {
	if in.Status.Finished || !in.View.Viewer.Alive {
		return abstainDraft(in, "对局已结束或当前玩家已出局")
	}
	actionType := strings.TrimSpace(in.Request.ActionType)
	if actionType == "" {
		if in.Request.Fallback == FallbackFollow {
			if draft, ok := followDraft(in); ok {
				return draft
			}
		}
		return abstainDraft(in, "未提供 action_type；降级为弃权")
	}
	if !allowedActionType(actionType) {
		return abstainDraft(in, "action_type 不在允许列表")
	}
	target := strings.TrimSpace(in.Request.TargetID)
	if actionType != "abstain" && target == "" {
		return abstainDraft(in, "目标动作缺少 target_id")
	}
	if target != "" && !viewHasPlayer(in.View, target) {
		return abstainDraft(in, "target_id 不在房间玩家列表中")
	}
	act := &engine.Action{Type: engine.ActionType(actionType), TargetID: target}
	return Draft{
		ID:               "draft-" + in.Status.RoomID,
		Kind:             "player_action",
		Summary:          fmt.Sprintf("代打玩家建议：%s → %s", actionType, target),
		Reason:           in.Request.Instruction,
		Action:           act,
		Confidence:       0.55,
		RequiresApproval: true,
		Fallback:         in.Request.Fallback,
	}
}

func abstainDraft(in PlanInput, reason string) Draft {
	return Draft{
		ID:       "draft-" + in.Status.RoomID,
		Kind:     "abstain",
		Summary:  "Agent 本轮弃权，不提交任何动作。",
		Reason:   reason,
		Fallback: in.Request.Fallback,
	}
}

func followDraft(in PlanInput) (Draft, bool) {
	for i := len(in.Events) - 1; i >= 0; i-- {
		ev := in.Events[i]
		if ev.Action == nil {
			continue
		}
		if ev.Action.ActorID != in.View.ViewerID {
			continue
		}
		act := *ev.Action
		act.ActorID = ""
		return Draft{
			ID:               "draft-" + in.Status.RoomID,
			Kind:             "player_action",
			Summary:          fmt.Sprintf("超时跟随上一动作：%s → %s", act.Type, act.TargetID),
			Reason:           "fallback=follow",
			Action:           &act,
			Confidence:       0.4,
			RequiresApproval: true,
			Fallback:         FallbackFollow,
		}, true
	}
	return Draft{}, false
}

func viewHasPlayer(view engine.View, playerID string) bool {
	for _, p := range view.Players {
		if p.ID == playerID {
			return true
		}
	}
	return false
}

var actionTypeWhitelist = map[string]struct{}{
	"vote": {}, "night_kill": {}, "police_check": {}, "doctor_heal": {},
	"sniper_shoot": {}, "wolf_kill": {}, "seer_check": {}, "witch_save": {},
	"witch_poison": {}, "hunter_shoot": {},
}

func allowedActionType(name string) bool {
	_, ok := actionTypeWhitelist[name]
	return ok
}

// ParsePlannerOutput parses the compact JSON contract used by the LLM planner.
// Invalid JSON is an error so the service can degrade to the rule planner.
func ParsePlannerOutput(raw string, scenario string) (Draft, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```") {
		raw = strings.TrimPrefix(raw, "```json")
		raw = strings.TrimPrefix(raw, "```")
		raw = strings.TrimSuffix(raw, "```")
		raw = strings.TrimSpace(raw)
	}
	var body struct {
		Action *struct {
			Type     string `json:"type"`
			TargetID string `json:"target_id"`
		} `json:"action"`
		Summary       string         `json:"summary"`
		Reason        string         `json:"reason"`
		Confidence    float64        `json:"confidence"`
		ConfigChanges []ConfigChange `json:"config_changes"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		return Draft{}, fmt.Errorf("%w: planner json: %v", ErrInvalidRequest, err)
	}
	draft := Draft{
		ID:         "draft-" + scenario,
		Kind:       "report",
		Summary:    strings.TrimSpace(body.Summary),
		Reason:     strings.TrimSpace(body.Reason),
		Confidence: body.Confidence,
	}
	if field := body.Action; field != nil {
		if !allowedActionType(field.Type) {
			return Draft{}, fmt.Errorf("%w: planner action %q is not whitelisted", ErrInvalidToolArgs, field.Type)
		}
		if strings.TrimSpace(field.TargetID) == "" && field.Type != "abstain" {
			return Draft{}, fmt.Errorf("%w: planner action missing target_id", ErrInvalidToolArgs)
		}
		draft.Kind = "player_action"
		draft.Action = &engine.Action{Type: engine.ActionType(field.Type), TargetID: strings.TrimSpace(field.TargetID)}
		draft.RequiresApproval = true
		if draft.Summary == "" {
			draft.Summary = fmt.Sprintf("LLM 建议：%s → %s", field.Type, field.TargetID)
		}
	}
	if len(body.ConfigChanges) > 0 {
		draft.Kind = "config_change"
		draft.ConfigChanges = append([]ConfigChange(nil), body.ConfigChanges...)
		draft.RequiresApproval = true
		if draft.Summary == "" {
			draft.Summary = "LLM 建议的 dry-run 配置调整"
		}
	}
	if draft.Summary == "" {
		draft.Summary = "Agent 未给出可执行建议"
	}
	return draft, nil
}

// EstimateCost is intentionally a coarse, configurable estimate. The exact
// provider bill stays outside the hot path; this is for per-run observability.
func EstimateCost(usage Usage, promptPer1K, completionPer1K float64) float64 {
	return float64(usage.PromptTokens)/1000*promptPer1K + float64(usage.CompletionTokens)/1000*completionPer1K
}

// ParsePromptVersion is a tiny helper used by the API layer.
func ParsePromptVersion(raw string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(raw))
	return n
}

// nowUTC is a test seam for deterministic records.
var nowUTC = func() time.Time { return time.Now().UTC() }
