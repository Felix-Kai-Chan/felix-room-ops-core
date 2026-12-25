package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/ruleset/killer3"
	"felix-room-ops-core/internal/store"
)

func testSettings() map[string]int {
	return map[string]int{
		killer3.SettingKillers: 1,
		killer3.SettingPolices: 0,
		killer3.SettingDoctors: 0,
		killer3.SettingSnipers: 0,
	}
}

func newTestServer(t *testing.T, opts Options) (*httptest.Server, *lobby.Manager) {
	t.Helper()
	mgr, err := lobby.NewManager([]engine.RuleSet{killer3.New()}, store.NewMemory(), lobby.Options{CheckpointEvery: 2})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if err := mgr.Recover(context.Background()); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if opts.TokenSecret == "" {
		opts.TokenSecret = "test-secret-123"
	}
	if opts.WSPollInterval == 0 {
		opts.WSPollInterval = 5 * time.Millisecond
	}
	gw, err := New(mgr, opts)
	if err != nil {
		t.Fatalf("gateway.New: %v", err)
	}
	srv := httptest.NewServer(gw.Handler())
	t.Cleanup(func() {
		srv.Close()
		_ = mgr.Shutdown(context.Background())
	})
	return srv, mgr
}

func doJSON(t *testing.T, method, rawURL, token, idemKey string, body any) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, rawURL, reader)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, rawURL, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp, data
}

func guest(t *testing.T, base string) Guest {
	t.Helper()
	resp, data := doJSON(t, http.MethodPost, base+"/api/v1/auth/guest", "", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("guest auth status=%d body=%s", resp.StatusCode, data)
	}
	var g Guest
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatalf("decode guest: %v", err)
	}
	if g.PlayerID == "" || g.Token == "" || g.ExpiresAt.IsZero() {
		t.Fatalf("invalid guest response: %+v", g)
	}
	return g
}

// wsReader buffers frames that did not match an earlier predicate so tests
// never lose an event frame that raced with an ack.
type wsReader struct {
	t       *testing.T
	conn    *websocket.Conn
	pending []wsFrame
}

func newWSReader(t *testing.T, conn *websocket.Conn) *wsReader {
	return &wsReader{t: t, conn: conn}
}

func (r *wsReader) until(match func(wsFrame) bool) wsFrame {
	r.t.Helper()
	for {
		for i, f := range r.pending {
			if match(f) {
				r.pending = append(r.pending[:i], r.pending[i+1:]...)
				return f
			}
		}
		_ = r.conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		var frame wsFrame
		if err := r.conn.ReadJSON(&frame); err != nil {
			r.t.Fatalf("ReadJSON: %v", err)
		}
		if match(frame) {
			return frame
		}
		r.pending = append(r.pending, frame)
	}
}

func dialWS(t *testing.T, base, roomID, token string, after uint64) *websocket.Conn {
	t.Helper()
	wsBase := strings.Replace(base, "http://", "ws://", 1)
	u := wsBase + "/api/v1/rooms/" + url.PathEscape(roomID) + "/ws?token=" + url.QueryEscape(token)
	if after > 0 {
		u += "&after=" + url.QueryEscape(jsonNumber(after))
	}
	conn, resp, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("dial ws status=%d err=%v", status, err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func jsonNumber(n uint64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestGateway_AuthErrorsMetricsAndRateLimit(t *testing.T) {
	srv, _ := newTestServer(t, Options{})

	resp, data := doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms", "", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthorized status=%d body=%s", resp.StatusCode, data)
	}
	var errResp ErrorResponse
	if err := json.Unmarshal(data, &errResp); err != nil || errResp.Error.Code != "unauthorized" {
		t.Fatalf("unauthorized body=%s err=%v", data, err)
	}

	g := guest(t, srv.URL)
	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms", g.Token, "", nil)
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(data)) != "[]" {
		t.Fatalf("empty list status=%d body=%s", resp.StatusCode, data)
	}

	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/v1/rooms", g.Token, "", map[string]any{
		"rule_set": "unknown",
		"players":  []string{g.PlayerID, "p_other"},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid room status=%d body=%s", resp.StatusCode, data)
	}
	if err := json.Unmarshal(data, &errResp); err != nil || errResp.Error.Code != "invalid_config" {
		t.Fatalf("invalid room error body=%s err=%v", data, err)
	}

	if resp, _ := doJSON(t, http.MethodGet, srv.URL+"/healthz", "", "", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status=%d", resp.StatusCode)
	}
	if resp, data := doJSON(t, http.MethodGet, srv.URL+"/metrics", "", "", nil); resp.StatusCode != http.StatusOK || !strings.Contains(string(data), "felix_http_requests_total") {
		t.Fatalf("metrics status=%d body=%s", resp.StatusCode, data)
	}

	// A separate gateway with a tiny bucket demonstrates the rate limiter.
	limited, _ := newTestServer(t, Options{RateRPS: 0.001, RateBurst: 1})
	g2 := guest(t, limited.URL)
	if resp, data := doJSON(t, http.MethodGet, limited.URL+"/api/v1/rooms", g2.Token, "", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("first limited request status=%d body=%s", resp.StatusCode, data)
	}
	resp, data = doJSON(t, http.MethodGet, limited.URL+"/api/v1/rooms", g2.Token, "", nil)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("second limited request status=%d body=%s", resp.StatusCode, data)
	}
	if err := json.Unmarshal(data, &errResp); err != nil || errResp.Error.Code != "rate_limited" {
		t.Fatalf("rate limit body=%s err=%v", data, err)
	}
}

func TestGateway_HTTPAndWSRoomFlow(t *testing.T) {
	srv, _ := newTestServer(t, Options{})
	players := make([]string, 5)
	guests := make([]Guest, 5)
	for i := range guests {
		guests[i] = guest(t, srv.URL)
		players[i] = guests[i].PlayerID
	}
	roster := players[:4]
	createBody := map[string]any{
		"rule_set": killer3.Name,
		"players":  roster,
		"seed":     2,
		"settings": testSettings(),
	}

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/v1/rooms", guests[0].Token, "create-room-key", createBody)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create room status=%d body=%s", resp.StatusCode, data)
	}
	var info lobby.RoomInfo
	if err := json.Unmarshal(data, &info); err != nil || info.RoomID == "" {
		t.Fatalf("create room body=%s err=%v", data, err)
	}
	// Replaying the same idempotency key returns the same room.
	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/v1/rooms", guests[0].Token, "create-room-key", createBody)
	var replay lobby.RoomInfo
	if resp.StatusCode != http.StatusCreated || json.Unmarshal(data, &replay) != nil || replay.RoomID != info.RoomID {
		t.Fatalf("idempotent replay status=%d body=%s", resp.StatusCode, data)
	}
	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms", guests[0].Token, "", nil)
	var list []lobby.RoomInfo
	if resp.StatusCode != http.StatusOK || json.Unmarshal(data, &list) != nil || len(list) != 1 {
		t.Fatalf("room list status=%d body=%s", resp.StatusCode, data)
	}

	// Non-members cannot join or connect.
	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/v1/rooms/"+info.RoomID+"/join", guests[4].Token, "", nil)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(data), "not_member") {
		t.Fatalf("stranger join status=%d body=%s", resp.StatusCode, data)
	}
	wsURL := strings.Replace(srv.URL, "http://", "ws://", 1) + "/api/v1/rooms/" + info.RoomID + "/ws?token=" + url.QueryEscape(guests[4].Token)
	if _, r, err := websocket.DefaultDialer.Dial(wsURL, nil); err == nil {
		t.Fatalf("stranger ws dial should fail")
	} else if r == nil || r.StatusCode != http.StatusForbidden {
		t.Fatalf("stranger ws status = %v, err=%v", r, err)
	}

	// Reference deal to discover hidden roles for test actions.
	refCfg := engine.GameConfig{RoomID: info.RoomID, Players: roster, Seed: 2, Settings: testSettings()}
	state, err := killer3.New().NewGame(refCfg)
	if err != nil {
		t.Fatalf("reference NewGame: %v", err)
	}
	var killerID string
	var civs []string
	for _, p := range state.Players {
		switch p.Role {
		case killer3.RoleKiller:
			killerID = p.ID
		case killer3.RoleCivilian:
			civs = append(civs, p.ID)
		}
	}
	if killerID == "" || len(civs) == 0 {
		t.Fatalf("reference deal missing killer/civilians")
	}
	guestByID := map[string]Guest{}
	for _, g := range guests {
		guestByID[g.PlayerID] = g
	}

	// WebSocket: welcome projection must not leak other roles.
	killerConn := dialWS(t, srv.URL, info.RoomID, guestByID[killerID].Token, 0)
	kr := newWSReader(t, killerConn)
	welcome := kr.until(func(f wsFrame) bool { return f.Type == "welcome" })
	if welcome.View == nil || welcome.View.Viewer.Role != killer3.RoleKiller || welcome.View.ViewerID != killerID {
		t.Fatalf("welcome view = %+v", welcome.View)
	}
	for _, p := range welcome.View.Players {
		if p.ID != killerID && p.Role != "" {
			t.Fatalf("welcome leaked role %q for %q", p.Role, p.ID)
		}
	}
	backfill := kr.until(func(f wsFrame) bool {
		return f.Type == "events" && len(f.Events) > 0
	})
	if backfill.Events[0].Seq != 1 || backfill.Events[0].Type != "game_started" {
		t.Fatalf("initial backfill = %+v", backfill.Events)
	}

	// WS action -> ack seq 2 + event pushed by poller.
	if err := killerConn.WriteJSON(wsCommand{
		Type:        "action",
		ClientMsgID: "kill-1",
		Action:      &ActionRequest{Type: killer3.ActionNightKill, TargetID: civs[0]},
	}); err != nil {
		t.Fatalf("write ws action: %v", err)
	}
	ack := kr.until(func(f wsFrame) bool { return f.Type == "ack" && f.ClientMsgID == "kill-1" })
	if ack.Seq != 2 || ack.Error != nil {
		t.Fatalf("kill ack = %+v", ack)
	}
	evFrame := kr.until(func(f wsFrame) bool {
		if f.Type != "events" {
			return false
		}
		for _, ev := range f.Events {
			if ev.Seq == 2 && ev.Type == "action_applied" {
				return true
			}
		}
		return false
	})
	if len(evFrame.Events) == 0 {
		t.Fatalf("missing action event")
	}

	// Duplicate client_msg_id must not execute or log again.
	if err := killerConn.WriteJSON(wsCommand{
		Type:        "action",
		ClientMsgID: "kill-1",
		Action:      &ActionRequest{Type: killer3.ActionNightKill, TargetID: civs[0]},
	}); err != nil {
		t.Fatalf("write duplicate action: %v", err)
	}
	dupAck := kr.until(func(f wsFrame) bool { return f.Type == "ack" && f.ClientMsgID == "kill-1" })
	if dupAck.Seq != 2 {
		t.Fatalf("duplicate ack seq = %d, want 2", dupAck.Seq)
	}
	if err := killerConn.WriteJSON(wsCommand{Type: "advance", ClientMsgID: "adv-1"}); err != nil {
		t.Fatalf("write advance: %v", err)
	}
	advAck := kr.until(func(f wsFrame) bool { return f.Type == "ack" && f.ClientMsgID == "adv-1" })
	if advAck.Seq != 3 {
		t.Fatalf("advance ack seq = %d, want 3 (duplicate action must not log)", advAck.Seq)
	}
	kr.until(func(f wsFrame) bool {
		if f.Type != "events" {
			return false
		}
		for _, ev := range f.Events {
			if ev.Seq == 3 && ev.Type == "phase_advanced" && ev.Phase == killer3.PhaseAnnounce {
				return true
			}
		}
		return false
	})

	// REST view: victim is dead; no role leak to other players.
	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms/"+info.RoomID+"/view", guestByID[civs[0]].Token, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("view status=%d body=%s", resp.StatusCode, data)
	}
	var view engine.View
	if err := json.Unmarshal(data, &view); err != nil {
		t.Fatalf("decode view: %v (%s)", err, data)
	}
	if view.ViewerID != civs[0] || view.Phase != killer3.PhaseAnnounce {
		t.Fatalf("view header = %+v", view)
	}
	for _, p := range view.Players {
		if p.ID == civs[0] {
			if p.Alive {
				t.Fatalf("night victim should be dead")
			}
		} else if p.Role != "" {
			t.Fatalf("civilian view leaked role %q for %q", p.Role, p.ID)
		}
	}

	// REST wrong-phase action is mapped to a stable error code.
	resp, data = doJSON(t, http.MethodPost, srv.URL+"/api/v1/rooms/"+info.RoomID+"/actions", guestByID[civs[1]].Token, "", map[string]any{
		"type":      killer3.ActionVote,
		"target_id": killerID,
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("wrong-phase action status=%d body=%s", resp.StatusCode, data)
	}
	var apiErr ErrorResponse
	if err := json.Unmarshal(data, &apiErr); err != nil || apiErr.Error.Code != "wrong_phase" {
		t.Fatalf("wrong-phase body=%s err=%v", data, err)
	}

	// Reconnect with after=2 gets only the seq 3 suffix.
	reconn := dialWS(t, srv.URL, info.RoomID, guestByID[civs[1]].Token, 2)
	rr := newWSReader(t, reconn)
	welcome2 := rr.until(func(f wsFrame) bool { return f.Type == "welcome" })
	if welcome2.View == nil || welcome2.View.ViewerID != civs[1] {
		t.Fatalf("reconnect welcome = %+v", welcome2.View)
	}
	suffix := rr.until(func(f wsFrame) bool { return f.Type == "events" && len(f.Events) > 0 })
	if len(suffix.Events) != 1 || suffix.Events[0].Seq != 3 {
		t.Fatalf("reconnect suffix = %+v", suffix.Events)
	}
	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms/"+info.RoomID+"/events?after=2", guestByID[civs[1]].Token, "", nil)
	var events eventsResponse
	if resp.StatusCode != http.StatusOK || json.Unmarshal(data, &events) != nil || len(events.Events) != 1 || events.Events[0].Seq != 3 || events.LatestSeq != 3 {
		t.Fatalf("events backfill status=%d body=%s", resp.StatusCode, data)
	}

	if resp, data := doJSON(t, http.MethodGet, srv.URL+"/metrics", "", "", nil); resp.StatusCode != http.StatusOK || !strings.Contains(string(data), `felix_room_actions_total{result="ok"}`) {
		t.Fatalf("metrics missing action counter: %s", data)
	}

	// Member can close the room; afterwards it is gone.
	if resp, data := doJSON(t, http.MethodDelete, srv.URL+"/api/v1/rooms/"+info.RoomID, guests[0].Token, "", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("close room status=%d body=%s", resp.StatusCode, data)
	}
	if resp, _ := doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms/"+info.RoomID, guests[0].Token, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get closed room status=%d", resp.StatusCode)
	}
}
