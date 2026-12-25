package gateway

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestGateway_MatchmakingCreatesRoom(t *testing.T) {
	srv, _ := newTestServer(t, Options{AdminToken: "admin-secret"})
	guests := []Guest{guest(t, srv.URL), guest(t, srv.URL), guest(t, srv.URL), guest(t, srv.URL)}
	var matched struct {
		Status  string   `json:"status"`
		RoomID  string   `json:"room_id"`
		Players []string `json:"players"`
	}
	for i, g := range guests {
		resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/v1/matchmaking/join", g.Token, "", map[string]any{
			"rule_set": "killer3",
			"seats":    4,
			"settings": map[string]int{"killers": 1},
		})
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
			t.Fatalf("join %d status=%d body=%s", i, resp.StatusCode, data)
		}
		if i == 3 {
			if err := json.Unmarshal(data, &matched); err != nil {
				t.Fatalf("decode match: %v", err)
			}
			if resp.StatusCode != http.StatusCreated || matched.Status != "matched" || matched.RoomID == "" {
				t.Fatalf("match status=%d body=%s", resp.StatusCode, data)
			}
		}
	}
	if len(matched.Players) != 4 {
		t.Fatalf("matched players=%v", matched.Players)
	}
	resp, data := doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms/"+matched.RoomID, guests[0].Token, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get matched room status=%d body=%s", resp.StatusCode, data)
	}
	spec := guest(t, srv.URL)
	resp, data = doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms/"+matched.RoomID+"/spectate", spec.Token, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("spectate status=%d body=%s", resp.StatusCode, data)
	}
	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/admin/rooms/"+matched.RoomID, nil)
	req.Header.Set("X-Admin-Token", "admin-secret")
	closeResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("admin close: %v", err)
	}
	defer closeResp.Body.Close()
	if closeResp.StatusCode != http.StatusOK {
		t.Fatalf("admin close status=%d", closeResp.StatusCode)
	}
}
