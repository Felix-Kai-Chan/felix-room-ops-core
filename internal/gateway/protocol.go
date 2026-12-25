package gateway

import (
	"context"
	"errors"
	"net/http"

	"felix-room-ops-core/internal/agent"
	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/room"
)

// ActionRequest is the wire representation of a player action. The actor is
// always derived from the authenticated session, never trusted from the body.
type ActionRequest struct {
	Type     engine.ActionType `json:"type"`
	TargetID string            `json:"target_id,omitempty"`
}

// APIError is the stable error envelope for HTTP and WS.
type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorResponse is returned by HTTP handlers on failure.
type ErrorResponse struct {
	Error APIError `json:"error"`
}

// wsCommand is an inbound WebSocket frame.
type wsCommand struct {
	Type        string         `json:"type"`
	ClientMsgID string         `json:"client_msg_id,omitempty"`
	Action      *ActionRequest `json:"action,omitempty"`
	AfterSeq    uint64         `json:"after_seq,omitempty"`
}

// wsFrame is an outbound WebSocket frame.
type wsFrame struct {
	Type         string       `json:"type"`
	ClientMsgID  string       `json:"client_msg_id,omitempty"`
	View         *engine.View `json:"view,omitempty"`
	Events       []room.Event `json:"events,omitempty"`
	Seq          uint64       `json:"seq,omitempty"`
	LatestSeq    uint64       `json:"latest_seq,omitempty"`
	Error        *APIError    `json:"error,omitempty"`
	Deduplicated bool         `json:"deduplicated,omitempty"`
}

func classifyError(err error) (int, APIError) {
	var remote *lobby.RemoteRoomError
	if errors.As(err, &remote) {
		return http.StatusMisdirectedRequest, APIError{Code: "room_redirected", Message: "room is owned by another instance"}
	}
	switch {
	case errors.Is(err, ErrUnauthorized):
		return http.StatusUnauthorized, APIError{Code: "unauthorized", Message: "missing or invalid token"}
	case errors.Is(err, ErrRateLimited):
		return http.StatusTooManyRequests, APIError{Code: "rate_limited", Message: "too many requests"}
	case errors.Is(err, lobby.ErrRoomNotFound):
		return http.StatusNotFound, APIError{Code: "room_not_found", Message: "room not found"}
	case errors.Is(err, agent.ErrRunNotFound):
		return http.StatusNotFound, APIError{Code: "agent_run_not_found", Message: "agent run not found"}
	case errors.Is(err, agent.ErrRunNotPending):
		return http.StatusConflict, APIError{Code: "agent_run_not_pending", Message: "agent run is not awaiting approval"}
	case errors.Is(err, agent.ErrRunExpired):
		return http.StatusGone, APIError{Code: "agent_run_expired", Message: "agent approval window expired"}
	case errors.Is(err, agent.ErrRunStale):
		return http.StatusConflict, APIError{Code: "agent_run_stale", Message: "room changed since the draft was produced"}
	case errors.Is(err, agent.ErrNotRunOwner):
		return http.StatusForbidden, APIError{Code: "agent_not_owner", Message: "only the run owner can decide"}
	case errors.Is(err, agent.ErrRateLimited):
		return http.StatusTooManyRequests, APIError{Code: "agent_rate_limited", Message: "too many agent runs"}
	case errors.Is(err, agent.ErrToolNotAllowed):
		return http.StatusForbidden, APIError{Code: "tool_not_allowed", Message: "agent tool is not whitelisted"}
	case errors.Is(err, agent.ErrInvalidToolArgs):
		return http.StatusUnprocessableEntity, APIError{Code: "invalid_tool_args", Message: err.Error()}
	case errors.Is(err, agent.ErrInvalidRequest):
		return http.StatusBadRequest, APIError{Code: "agent_invalid_request", Message: err.Error()}
	case errors.Is(err, lobby.ErrNotMember):
		return http.StatusForbidden, APIError{Code: "not_member", Message: "player is not a member of the room"}
	case errors.Is(err, lobby.ErrIdempotencyConflict):
		return http.StatusConflict, APIError{Code: "idempotency_conflict", Message: "idempotency key was reused with a different request"}
	case errors.Is(err, lobby.ErrInvalidRequest):
		return http.StatusBadRequest, APIError{Code: "invalid_request", Message: err.Error()}
	case errors.Is(err, lobby.ErrRoomExists):
		return http.StatusConflict, APIError{Code: "room_exists", Message: "room already exists"}
	case errors.Is(err, lobby.ErrClosed):
		return http.StatusServiceUnavailable, APIError{Code: "lobby_closed", Message: "lobby is shutting down"}
	case errors.Is(err, lobby.ErrNoOwner):
		return http.StatusConflict, APIError{Code: "room_unowned", Message: "room has no owner"}
	case errors.Is(err, engine.ErrInvalidConfig):
		return http.StatusBadRequest, APIError{Code: "invalid_config", Message: err.Error()}
	case errors.Is(err, engine.ErrWrongPhase):
		return http.StatusConflict, APIError{Code: "wrong_phase", Message: err.Error()}
	case errors.Is(err, engine.ErrForbidden):
		return http.StatusForbidden, APIError{Code: "forbidden", Message: err.Error()}
	case errors.Is(err, engine.ErrActorNotInGame):
		return http.StatusForbidden, APIError{Code: "actor_not_in_game", Message: err.Error()}
	case errors.Is(err, engine.ErrActorDead):
		return http.StatusConflict, APIError{Code: "actor_dead", Message: err.Error()}
	case errors.Is(err, engine.ErrInvalidTarget):
		return http.StatusUnprocessableEntity, APIError{Code: "invalid_target", Message: err.Error()}
	case errors.Is(err, engine.ErrUnknownAction):
		return http.StatusUnprocessableEntity, APIError{Code: "unknown_action", Message: err.Error()}
	case errors.Is(err, engine.ErrGameFinished):
		return http.StatusConflict, APIError{Code: "game_finished", Message: err.Error()}
	case errors.Is(err, room.ErrInboxFull):
		return http.StatusServiceUnavailable, APIError{Code: "inbox_full", Message: "room is busy"}
	case errors.Is(err, room.ErrClosed):
		return http.StatusGone, APIError{Code: "room_closed", Message: "room closed"}
	case errors.Is(err, room.ErrPanic):
		return http.StatusInternalServerError, APIError{Code: "ruleset_panic", Message: "ruleset failed"}
	case errors.Is(err, room.ErrLeaseLost):
		return http.StatusConflict, APIError{Code: "lease_lost", Message: "room ownership moved to another instance; retry the request"}
	case errors.Is(err, room.ErrDuplicateAction):
		return http.StatusConflict, APIError{Code: "idempotency_conflict", Message: "action idempotency key was already committed"}
	case errors.Is(err, room.ErrPersistence):
		return http.StatusInternalServerError, APIError{Code: "persistence_failed", Message: "failed to persist room state"}
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, APIError{Code: "timeout", Message: "request timed out"}
	case errors.Is(err, context.Canceled):
		return 499, APIError{Code: "canceled", Message: "request canceled"}
	default:
		return http.StatusInternalServerError, APIError{Code: "internal", Message: "internal server error"}
	}
}
