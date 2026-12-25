package agent

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
)

type toolDef struct {
	Spec ToolSpec
	Run  func(context.Context, map[string]any) (any, error)
}

func (s *Service) newTools() map[string]toolDef {
	return map[string]toolDef{
		"get_room_status": {
			Spec: ToolSpec{
				Name:        "get_room_status",
				Description: "Read room phase/round/seq/deadline. Read-only.",
				Category:    "room",
				ReadOnly:    true,
				InputSchema: objectSchema(
					map[string]any{"room_id": stringProp("room id")},
					"room_id",
				),
			},
			Run: func(ctx context.Context, args map[string]any) (any, error) {
				handle, err := s.backend.Route(ctx, strArg(args, "room_id"))
				if err != nil {
					return nil, err
				}
				return handle.Status(ctx)
			},
		},
		"read_events": {
			Spec: ToolSpec{
				Name:        "read_events",
				Description: "Read the append-only public event log, newest window first.",
				Category:    "room",
				ReadOnly:    true,
				InputSchema: objectSchema(
					map[string]any{
						"room_id":   stringProp("room id"),
						"after_seq": map[string]any{"type": "integer", "minimum": float64(0)},
						"limit":     map[string]any{"type": "integer", "minimum": float64(1), "maximum": float64(500)},
					},
					"room_id",
				),
			},
			Run: func(ctx context.Context, args map[string]any) (any, error) {
				handle, err := s.backend.Route(ctx, strArg(args, "room_id"))
				if err != nil {
					return nil, err
				}
				after := uint64(intArg(args, "after_seq", 0))
				limit := intArg(args, "limit", 100)
				events, err := handle.EventsSince(ctx, after)
				if err != nil {
					return nil, err
				}
				if limit > 0 && len(events) > limit {
					events = events[len(events)-limit:]
				}
				return events, nil
			},
		},
		"get_room_view": {
			Spec: ToolSpec{
				Name:        "get_room_view",
				Description: "Project the room as one viewer. Read-only and role-filtered by the ruleset.",
				Category:    "room",
				ReadOnly:    true,
				InputSchema: objectSchema(
					map[string]any{
						"room_id":   stringProp("room id"),
						"viewer_id": stringProp("viewer/player id"),
					},
					"room_id", "viewer_id",
				),
			},
			Run: func(ctx context.Context, args map[string]any) (any, error) {
				handle, err := s.backend.Route(ctx, strArg(args, "room_id"))
				if err != nil {
					return nil, err
				}
				return handle.View(ctx, strArg(args, "viewer_id"))
			},
		},
		"check_metrics": {
			Spec: ToolSpec{
				Name:        "check_metrics",
				Description: "Snapshot agent run/tool/token/approval quality metrics.",
				Category:    "observability",
				ReadOnly:    true,
				InputSchema: objectSchema(
					map[string]any{
						"window": map[string]any{"type": "string", "enum": []any{"5m", "15m", "1h"}},
					},
				),
			},
			Run: func(context.Context, map[string]any) (any, error) {
				return s.Stats(), nil
			},
		},
		"list_agent_runs": {
			Spec: ToolSpec{
				Name:        "list_agent_runs",
				Description: "List recent agent runs in a room for audit.",
				Category:    "agent",
				ReadOnly:    true,
				InputSchema: objectSchema(
					map[string]any{
						"room_id": stringProp("room id"),
						"limit":   map[string]any{"type": "integer", "minimum": float64(1), "maximum": float64(100)},
					},
					"room_id",
				),
			},
			Run: func(ctx context.Context, args map[string]any) (any, error) {
				return s.store.ListRuns(ctx, strArg(args, "room_id"), ListFilter{Limit: intArg(args, "limit", 20)})
			},
		},
		"read_agent_audit": {
			Spec: ToolSpec{
				Name:        "read_agent_audit",
				Description: "Read the append-only agent audit trail for a room.",
				Category:    "agent",
				ReadOnly:    true,
				InputSchema: objectSchema(
					map[string]any{
						"room_id": stringProp("room id"),
						"limit":   map[string]any{"type": "integer", "minimum": float64(1), "maximum": float64(100)},
					},
					"room_id",
				),
			},
			Run: func(ctx context.Context, args map[string]any) (any, error) {
				return s.store.ListAudit(ctx, strArg(args, "room_id"), intArg(args, "limit", 50))
			},
		},
	}
}

func objectSchema(properties map[string]any, required ...string) map[string]any {
	req := make([]any, 0, len(required))
	for _, key := range required {
		req = append(req, key)
	}
	return map[string]any{
		"type":                 "object",
		"properties":           properties,
		"required":             req,
		"additionalProperties": false,
	}
}

func stringProp(description string) map[string]any {
	return map[string]any{"type": "string", "minLength": float64(1), "maxLength": float64(128), "description": description}
}

func (s *Service) Tools() []ToolSpec {
	out := make([]ToolSpec, 0, len(s.tools))
	for _, t := range s.tools {
		out = append(out, t.Spec)
	}
	sortToolSpecs(out)
	return out
}

func sortToolSpecs(out []ToolSpec) {
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
}

func (s *Service) executeTool(ctx context.Context, name string, args map[string]any) (any, ToolCall, error) {
	call := ToolCall{
		ID:   newID("call"),
		Name: name,
		Args: cloneArgs(args),
		At:   nowUTC(),
	}
	tool, ok := s.tools[name]
	if !ok || !tool.Spec.ReadOnly {
		return nil, call, fmt.Errorf("%w: %q", ErrToolNotAllowed, name)
	}
	if err := validateSchema(args, tool.Spec.InputSchema); err != nil {
		call.Error = err.Error()
		s.stats.toolErrors.Add(1)
		return nil, call, err
	}
	ctx, span := otel.Tracer("felix/agent").Start(ctx, "agent.tool")
	defer span.End()
	span.SetAttributes(attribute.String("tool.name", name))
	start := time.Now()
	result, err := tool.Run(ctx, args)
	call.DurationMS = time.Since(start).Milliseconds()
	call.Result = result
	s.stats.toolCalls.Add(1)
	if err != nil {
		call.Error = err.Error()
		s.stats.toolErrors.Add(1)
		span.SetAttributes(attribute.Bool("tool.error", true))
		return nil, call, err
	}
	return result, call, nil
}

func strArg(args map[string]any, key string) string {
	if v, ok := args[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func intArg(args map[string]any, key string, fallback int) int {
	if v, ok := number(args[key]); ok {
		return int(v)
	}
	return fallback
}

func cloneArgs(args map[string]any) map[string]any {
	if args == nil {
		return nil
	}
	out := make(map[string]any, len(args))
	for k, v := range args {
		out[k] = v
	}
	return out
}
