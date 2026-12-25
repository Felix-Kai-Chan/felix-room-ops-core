package gateway

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestGateway_RefreshAndTokenRotation(t *testing.T) {
	oldSvc, err := newTokenService("old-secret-123", time.Hour, func() time.Time { return time.Unix(1000, 0) })
	if err != nil {
		t.Fatalf("old token service: %v", err)
	}
	oldGuest, err := oldSvc.Issue("p_rotation")
	if err != nil {
		t.Fatalf("Issue old: %v", err)
	}
	rotated, err := newTokenServiceWithSecrets([]string{"new-secret-123", "old-secret-123"}, time.Hour, func() time.Time { return time.Unix(1000, 0) })
	if err != nil {
		t.Fatalf("rotated token service: %v", err)
	}
	if got, err := rotated.Verify(oldGuest.Token); err != nil || got != "p_rotation" {
		t.Fatalf("old token verify = %q, %v", got, err)
	}
}

func TestGateway_OIDCDisabled(t *testing.T) {
	srv, _ := newTestServer(t, Options{})
	resp, data := doJSON(t, http.MethodGet, srv.URL+"/api/v1/auth/oidc/login", "", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("oidc login status=%d body=%s", resp.StatusCode, data)
	}
}

func TestGateway_AuthRefreshAndAdminMetrics(t *testing.T) {
	srv, _ := newTestServer(t, Options{AdminToken: "admin-secret"})
	g := guest(t, srv.URL)

	resp, data := doJSON(t, http.MethodPost, srv.URL+"/api/v1/auth/refresh", g.Token, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("refresh status=%d body=%s", resp.StatusCode, data)
	}
	var refreshed Guest
	if err := json.Unmarshal(data, &refreshed); err != nil || refreshed.PlayerID != g.PlayerID || refreshed.Token == "" {
		t.Fatalf("refresh body=%s err=%v", data, err)
	}
	if resp, data := doJSON(t, http.MethodGet, srv.URL+"/api/v1/rooms", refreshed.Token, "", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("refreshed token request status=%d body=%s", resp.StatusCode, data)
	}

	if resp, _ := doJSON(t, http.MethodGet, srv.URL+"/metrics", "", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("metrics without admin token status=%d, want 401", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/metrics", nil)
	req.Header.Set("X-Admin-Token", "admin-secret")
	httpResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("admin metrics: %v", err)
	}
	defer httpResp.Body.Close()
	if httpResp.StatusCode != http.StatusOK {
		t.Fatalf("admin metrics status=%d", httpResp.StatusCode)
	}
}
