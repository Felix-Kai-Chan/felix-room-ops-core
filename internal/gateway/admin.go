package gateway

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"

	"felix-room-ops-core/internal/identity"
	"felix-room-ops-core/internal/lobby"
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

// handleAdminRooms is the read-only backoffice room list. Mutating admin APIs
// stay out of scope until RBAC/audit requirements are settled.
func (g *Gateway) handleAdminRooms(w http.ResponseWriter, r *http.Request) {
	if !g.requireAdmin(w, r) {
		return
	}
	rooms, err := g.backend.ListRooms(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	if rooms == nil {
		rooms = []lobby.RoomInfo{}
	}
	writeJSON(w, http.StatusOK, rooms)
}

// handleAdminUsers lists OIDC-linked accounts for support/backoffice.
func (g *Gateway) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	if !g.requireAdmin(w, r) {
		return
	}
	limit := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if g.opts.Users == nil {
		writeJSON(w, http.StatusOK, []identity.User{})
		return
	}
	users, err := g.opts.Users.ListUsers(r.Context(), limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	if users == nil {
		users = []identity.User{}
	}
	writeJSON(w, http.StatusOK, users)
}
