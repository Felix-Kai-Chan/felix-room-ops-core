package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/room"
)

const wsWriteTimeout = 10 * time.Second

// handleWS upgrades an authenticated room member to a WebSocket session.
// Protocol:
//   - server sends {"type":"welcome","view":...,"latest_seq":N}
//   - server pushes {"type":"events","events":[...]} for events after ?after=
//     (reconnect backfill) and then polls for new events
//   - client sends {"type":"action","client_msg_id":"x","action":{...}}
//     -> server replies {"type":"ack","client_msg_id":"x","seq":N} or error
//   - client sends {"type":"advance","client_msg_id":"x"} -> ack
//   - client sends {"type":"resync","after_seq":N} -> events frame
func (g *Gateway) handleWS(w http.ResponseWriter, r *http.Request) {
	playerID, err := g.authenticatePlayer(r, true)
	if err != nil {
		writeErr(w, err)
		return
	}
	if !g.allowRate(r.Context(), playerID) {
		g.metrics.rateLimited.Add(1)
		writeErr(w, ErrRateLimited)
		return
	}
	roomID := r.PathValue("roomID")
	handle, err := g.requireRoom(r.Context(), roomID, playerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	after, err := parseAfter(r.URL.Query().Get("after"))
	if err != nil {
		writeErr(w, err)
		return
	}

	conn, err := g.upgrade.Upgrade(w, r, nil)
	if err != nil {
		g.logger.Warn("ws_upgrade_failed", "error", err.Error())
		return
	}
	g.metrics.wsActive.Add(1)
	defer g.metrics.wsActive.Add(-1)
	defer conn.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	view, err := handle.View(ctx, playerID)
	if err != nil {
		_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
		_ = conn.WriteJSON(errorFrame("", err))
		return
	}
	status, err := handle.Status(ctx)
	if err != nil {
		_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
		_ = conn.WriteJSON(errorFrame("", err))
		return
	}

	out := make(chan wsFrame, 64)
	send := func(frame wsFrame) bool {
		select {
		case out <- frame:
			return true
		case <-ctx.Done():
			return false
		}
	}
	if !send(wsFrame{Type: "welcome", View: &view, LatestSeq: status.LatestSeq}) {
		return
	}

	// Closing the connection on cancellation unblocks ReadJSON and stalled writes.
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()

	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		g.wsWriter(ctx, conn, out)
	}()
	pollerDone := make(chan struct{})
	go func() {
		defer close(pollerDone)
		g.wsPoller(ctx, handle, after, send)
	}()

	for {
		var cmd wsCommand
		if err := conn.ReadJSON(&cmd); err != nil {
			break
		}
		if !send(g.handleWSCommand(ctx, handle, roomID, playerID, cmd)) {
			break
		}
	}

	cancel()
	_ = conn.Close()
	<-writerDone
	<-pollerDone
}

func (g *Gateway) wsWriter(ctx context.Context, conn *websocket.Conn, out <-chan wsFrame) {
	for {
		select {
		case <-ctx.Done():
			return
		case frame := <-out:
			_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
			if err := conn.WriteJSON(frame); err != nil {
				_ = conn.Close()
				return
			}
		}
	}
}

func (g *Gateway) wsPoller(ctx context.Context, handle lobby.RoomHandle, after uint64, send func(wsFrame) bool) {
	ticker := time.NewTicker(g.opts.WSPollInterval)
	defer ticker.Stop()
	last := after
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		events, err := handle.EventsSince(ctx, last)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if !send(errorFrame("", err)) {
				return
			}
			if errors.Is(err, room.ErrClosed) || errors.Is(err, lobby.ErrRoomNotFound) {
				return
			}
			continue
		}
		if len(events) == 0 {
			continue
		}
		last = events[len(events)-1].Seq
		if !send(wsFrame{Type: "events", Events: events}) {
			return
		}
	}
}

func (g *Gateway) handleWSCommand(ctx context.Context, handle lobby.RoomHandle, roomID, playerID string, cmd wsCommand) wsFrame {
	switch cmd.Type {
	case "action":
		if cmd.Action == nil {
			return errorFrame(cmd.ClientMsgID, fmt.Errorf("%w: action is required", lobby.ErrInvalidRequest))
		}
		if cmd.ClientMsgID != "" {
			if ev, ok := g.dedup.Get(roomID, playerID, cmd.ClientMsgID); ok {
				return wsFrame{Type: "ack", ClientMsgID: cmd.ClientMsgID, Seq: ev.Seq}
			}
		}
		actx, cancel := context.WithTimeout(ctx, g.opts.ActionTimeout)
		defer cancel()
		ev, deduped, err := g.backend.SubmitAction(actx, lobby.ActionSubmitRequest{
			RoomID:      roomID,
			PlayerID:    playerID,
			ClientMsgID: cmd.ClientMsgID,
			Action: engine.Action{
				ActorID:  playerID,
				Type:     cmd.Action.Type,
				TargetID: cmd.Action.TargetID,
			},
		})
		if err != nil {
			g.metrics.actionsErr.Add(1)
			return errorFrame(cmd.ClientMsgID, err)
		}
		if cmd.ClientMsgID != "" {
			g.dedup.Put(roomID, playerID, cmd.ClientMsgID, ev)
		}
		g.metrics.actionsOK.Add(1)
		frame := wsFrame{Type: "ack", ClientMsgID: cmd.ClientMsgID, Seq: ev.Seq}
		if deduped {
			frame.Deduplicated = true
		}
		return frame
	case "advance":
		actx, cancel := context.WithTimeout(ctx, g.opts.ActionTimeout)
		defer cancel()
		events, err := handle.Advance(actx)
		if err != nil {
			return errorFrame(cmd.ClientMsgID, err)
		}
		var seq uint64
		if len(events) > 0 {
			seq = events[len(events)-1].Seq
		}
		return wsFrame{Type: "ack", ClientMsgID: cmd.ClientMsgID, Seq: seq}
	case "resync":
		events, err := handle.EventsSince(ctx, cmd.AfterSeq)
		if err != nil {
			return errorFrame(cmd.ClientMsgID, err)
		}
		if events == nil {
			events = []room.Event{}
		}
		return wsFrame{Type: "events", Events: events}
	case "ping":
		return wsFrame{Type: "pong"}
	default:
		return errorFrame(cmd.ClientMsgID, fmt.Errorf("%w: unknown ws command %q", lobby.ErrInvalidRequest, cmd.Type))
	}
}

func errorFrame(clientMsgID string, err error) wsFrame {
	_, apiErr := classifyError(err)
	return wsFrame{Type: "error", ClientMsgID: clientMsgID, Error: &apiErr}
}
