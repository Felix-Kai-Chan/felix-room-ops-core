package gateway

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// requireAdmin protects operational endpoints when ADMIN_TOKEN is configured.
// An empty AdminToken keeps local development friction low; production
// manifests always set it from a Secret.
func (g *Gateway) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	want := strings.TrimSpace(g.opts.AdminToken)
	if want == "" {
		return true
	}
	got := strings.TrimSpace(r.Header.Get("X-Admin-Token"))
	if got == "" {
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			got = strings.TrimSpace(auth[len("bearer "):])
		}
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		writeErr(w, ErrUnauthorized)
		return false
	}
	return true
}
