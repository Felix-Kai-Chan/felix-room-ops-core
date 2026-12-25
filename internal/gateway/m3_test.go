package gateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/lobby"
	"felix-room-ops-core/internal/room"
	"felix-room-ops-core/internal/ruleset/killer3"
	"felix-room-ops-core/internal/store"
)

type m3Replica struct {
	instance string
	endpoint string
	mgr      *lobby.Manager
	srv      *http.Server
	ln       net.Listener
}

func startM3Replica(t *testing.T, pg *store.PG, instance, secret string, ttl, renew time.Duration) *m3Replica {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	endpoint := "http://" + ln.Addr().String()
	mgr, err := lobby.NewManager([]engine.RuleSet{killer3.New()}, pg, lobby.Options{
		CheckpointEvery: 2,
		Leases:          pg,
		InstanceID:      instance,
		Endpoint:        endpoint,
		LeaseTTL:        ttl,
		LeaseRenew:      renew,
	})
	if err != nil {
		t.Fatalf("NewManager %s: %v", instance, err)
	}
	if err := mgr.Recover(context.Background()); err != nil {
		t.Fatalf("Recover %s: %v", instance, err)
	}
	gw, err := New(mgr, Options{TokenSecret: secret, WSPollInterval: 5 * time.Millisecond})
	if err != nil {
		t.Fatalf("gateway.New %s: %v", instance, err)
	}
	srv := &http.Server{Handler: gw.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	r := &m3Replica{instance: instance, endpoint: endpoint, mgr: mgr, srv: srv, ln: ln}
	t.Cleanup(func() {
		_ = srv.Close()
		_ = mgr.Shutdown(context.Background())
	})
	return r
}

func (r *m3Replica) stop(t *testing.T) {
	t.Helper()
	if err := r.srv.Close(); err != nil {
		t.Fatalf("stop %s: %v", r.instance, err)
	}
}

func TestM3_GatewayForwardsRoomsAndTakesOverAfterOwnerLoss(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pg, err := store.OpenPG(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPG: %v", err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	var raw [6]byte
	_, _ = rand.Read(raw[:])
	suffix := hex.EncodeToString(raw[:])
	secret := "m3-secret-" + suffix

	a := startM3Replica(t, pg, "A-"+suffix, secret, 300*time.Millisecond, time.Hour)
	b := startM3Replica(t, pg, "B-"+suffix, secret, 300*time.Millisecond, time.Hour)

	// Issue guests and create the room on B; A must forward to B.
	guest := func() Guest {
		resp, data := postJSON(t, b.endpoint+"/api/v1/auth/guest", "", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("guest status=%d body=%s", resp.StatusCode, data)
		}
		var g Guest
		if err := json.Unmarshal(data, &g); err != nil {
			t.Fatalf("decode guest: %v", err)
		}
		return g
	}
	players := []Guest{guest(), guest(), guest(), guest()}
	ids := make([]string, len(players))
	for i, p := range players {
		ids[i] = p.PlayerID
	}
	resp, data := postJSON(t, b.endpoint+"/api/v1/rooms", players[0].Token, map[string]any{
		"rule_set": killer3.Name,
		"players":  ids,
		"settings": map[string]int{killer3.SettingKillers: 1, killer3.SettingPolices: 0, killer3.SettingDoctors: 0, killer3.SettingSnipers: 0},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create room status=%d body=%s", resp.StatusCode, data)
	}
	var info lobby.RoomInfo
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatalf("decode room: %v", err)
	}
	t.Cleanup(func() { _ = pg.DeleteRoom(context.Background(), info.RoomID) })

	// A forwards to B; owner header identifies the replica that served it.
	req, _ := http.NewRequest(http.MethodGet, a.endpoint+"/api/v1/rooms/"+info.RoomID+"/view", nil)
	req.Header.Set("Authorization", "Bearer "+players[0].Token)
	httpResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("A view: %v", err)
	}
	body, _ := io.ReadAll(httpResp.Body)
	_ = httpResp.Body.Close()
	if httpResp.StatusCode != http.StatusOK || httpResp.Header.Get("X-Felix-Owner") != "B-"+suffix {
		t.Fatalf("A forwarded view status=%d owner=%q body=%s", httpResp.StatusCode, httpResp.Header.Get("X-Felix-Owner"), body)
	}

	// WebSocket upgrades must also be proxied transparently to the owner.
	wsEndpoint := strings.Replace(a.endpoint, "http", "ws", 1)
	wsURL := wsEndpoint + "/api/v1/rooms/" + info.RoomID + "/ws?token=" + url.QueryEscape(players[0].Token) + "&after=0"
	conn, wsResp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		status := 0
		if wsResp != nil {
			status = wsResp.StatusCode
		}
		t.Fatalf("A forwarded websocket dial: %v (status=%d)", err, status)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var welcome wsFrame
	if err := conn.ReadJSON(&welcome); err != nil {
		_ = conn.Close()
		t.Fatalf("read forwarded welcome: %v", err)
	}
	_ = conn.Close()
	if welcome.Type != "welcome" {
		t.Fatalf("forwarded ws frame = %+v, want welcome", welcome)
	}

	// B "crashes": stop its HTTP endpoint without releasing the lease. Once the
	// lease expires, A must acquire, resume from PG and serve locally.
	b.stop(t)
	takeoverDeadline := time.Now().Add(5 * time.Second)
	var lastStatus int
	var lastBody []byte
	for time.Now().Before(takeoverDeadline) {
		req, _ = http.NewRequest(http.MethodGet, a.endpoint+"/api/v1/rooms/"+info.RoomID+"/view", nil)
		req.Header.Set("Authorization", "Bearer "+players[0].Token)
		httpResp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("A view after takeover: %v", err)
		}
		lastBody, _ = io.ReadAll(httpResp.Body)
		_ = httpResp.Body.Close()
		lastStatus = httpResp.StatusCode
		if lastStatus == http.StatusOK {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if lastStatus != http.StatusOK {
		t.Fatalf("A takeover view status=%d body=%s", lastStatus, lastBody)
	}
	if lease, err := pg.GetLease(ctx, info.RoomID); err != nil || lease.InstanceID != "A-"+suffix {
		t.Fatalf("lease after gateway takeover = %+v err=%v", lease, err)
	}

	// Simulate a client that was connected through the old owner: the proxied
	// socket breaks when B disappears, then reconnect to A must backfill the
	// event produced before the move instead of silently losing it.
	resp, data = postJSON(t, a.endpoint+"/api/v1/rooms/"+info.RoomID+"/advance", players[0].Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("advance before reconnect status=%d body=%s", resp.StatusCode, data)
	}
	var advanced struct {
		Events []room.Event `json:"events"`
	}
	if err := json.Unmarshal(data, &advanced); err != nil || len(advanced.Events) == 0 {
		t.Fatalf("advance decode = %+v err=%v body=%s", advanced, err, data)
	}
	lastSeq := advanced.Events[len(advanced.Events)-1].Seq
	wsURL = wsEndpoint + "/api/v1/rooms/" + info.RoomID + "/ws?token=" + url.QueryEscape(players[0].Token) + "&after=" + strconv.FormatUint(lastSeq-1, 10)
	conn2, wsResp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		status := 0
		if wsResp != nil {
			status = wsResp.StatusCode
		}
		t.Fatalf("reconnect websocket after owner move: %v (status=%d)", err, status)
	}
	defer conn2.Close()
	_ = conn2.SetReadDeadline(time.Now().Add(5 * time.Second))
	var welcome2 wsFrame
	if err := conn2.ReadJSON(&welcome2); err != nil || welcome2.Type != "welcome" {
		t.Fatalf("reconnect welcome = %+v err=%v", welcome2, err)
	}
	found := false
	for !found {
		var frame wsFrame
		_ = conn2.SetReadDeadline(time.Now().Add(5 * time.Second))
		if err := conn2.ReadJSON(&frame); err != nil {
			t.Fatalf("reconnect backfill read: %v", err)
		}
		if frame.Type != "events" {
			continue
		}
		for _, ev := range frame.Events {
			if ev.Seq == lastSeq {
				found = true
			}
		}
	}
}

func postJSON(t *testing.T, url, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(http.MethodPost, url, reader)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, data
}
