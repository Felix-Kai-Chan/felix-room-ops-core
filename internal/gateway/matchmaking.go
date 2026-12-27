package gateway

import (
	"net/http"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/matchmaking"
)

type matchJoinRequest struct {
	RuleSet  string                       `json:"rule_set"`
	Seats    int                          `json:"seats"`
	Seed     *int64                       `json:"seed,omitempty"`
	Settings map[string]int               `json:"settings,omitempty"`
	Options  map[string]string            `json:"options,omitempty"`
	Hints    map[string]engine.PlayerHint `json:"hints,omitempty"`
}

type matchResponse struct {
	Status   string              `json:"status"`
	Ticket   *matchmaking.Ticket `json:"ticket,omitempty"`
	RoomID   string              `json:"room_id,omitempty"`
	Players  []string            `json:"players,omitempty"`
	Position int                 `json:"position,omitempty"`
}

func (g *Gateway) handleMatchJoin(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	var req matchJoinRequest
	if err := decodeJSON(r, g.opts.MaxBodyBytes, &req); err != nil {
		writeErr(w, err)
		return
	}
	if req.RuleSet == "" {
		req.RuleSet = "killer3"
	}
	pityRole, _ := g.rewards.PendingIdentity(playerID, req.RuleSet)
	if req.Hints != nil {
		if hint, ok := req.Hints[playerID]; ok && hint.PityRole != "" {
			pityRole = string(hint.PityRole)
		}
	}
	ticket, ready, err := g.match.JoinWithHint(playerID, req.RuleSet, req.Seats, engine.Role(pityRole))
	if err != nil {
		writeErr(w, err)
		return
	}
	if ready == nil {
		position := len(g.match.Snapshot(req.RuleSet, req.Seats))
		writeJSON(w, http.StatusOK, matchResponse{Status: "queued", Ticket: &ticket, Position: position})
		return
	}
	hints := map[string]engine.PlayerHint{}
	for id, hint := range req.Hints {
		hints[id] = hint
	}
	redeemedPlayers := map[string]string{}
	for _, t := range ready.Tickets {
		if h, ok := hints[t.PlayerID]; ok && h.PityRole != "" {
			continue
		}
		if t.PityRole != "" {
			hints[t.PlayerID] = engine.PlayerHint{PityRole: t.PityRole}
			redeemedPlayers[t.PlayerID] = string(t.PityRole)
			continue
		}
		if role, ok := g.rewards.PendingIdentity(t.PlayerID, req.RuleSet); ok {
			hints[t.PlayerID] = engine.PlayerHint{PityRole: engine.Role(role)}
			redeemedPlayers[t.PlayerID] = role
		}
	}
	var roomHints map[string]engine.PlayerHint
	if len(hints) > 0 {
		roomHints = hints
	}
	room, err := g.backend.CreateRoom(r.Context(), lobby.CreateRoomRequest{
		CreatorID:      ready.Tickets[0].PlayerID,
		RuleSet:        ready.RuleSet,
		Players:        ready.Players,
		Seed:           req.Seed,
		Settings:       req.Settings,
		Options:        req.Options,
		Hints:          roomHints,
		IdempotencyKey: "match:" + ready.Tickets[0].ID,
	})
	if err != nil {
		// Keep the queue consistent: restore the whole group so one player can
		// retry without dropping the other seats.
		g.match.Requeue(*ready)
		writeErr(w, err)
		return
	}
	for id := range redeemedPlayers {
		g.rewards.ClearIdentity(id, req.RuleSet)
	}
	g.match.Match(*ready, room.RoomID)
	writeJSON(w, http.StatusCreated, matchResponse{Status: "matched", RoomID: room.RoomID, Players: ready.Players})
}

func (g *Gateway) handleMatchLeave(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"left": g.match.Leave(playerID)})
}

func (g *Gateway) handleMatchStatus(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	ticket, found := g.match.Status(playerID)
	if !found {
		writeJSON(w, http.StatusOK, matchResponse{Status: "idle"})
		return
	}
	if ticket.RoomID != "" {
		writeJSON(w, http.StatusOK, matchResponse{Status: "matched", RoomID: ticket.RoomID, Ticket: &ticket})
		return
	}
	writeJSON(w, http.StatusOK, matchResponse{Status: "queued", Ticket: &ticket})
}

// handleSpectate returns the public projection for any authenticated guest.
// It never uses a player identity, so ruleset Project cannot reveal private
// intel; writes still require room membership.
func (g *Gateway) handleSpectate(w http.ResponseWriter, r *http.Request) {
	if _, ok := g.authenticate(w, r, false); !ok {
		return
	}
	handle, err := g.backend.Route(r.Context(), r.PathValue("roomID"))
	if err != nil {
		writeErr(w, err)
		return
	}
	view, err := handle.View(r.Context(), "")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
