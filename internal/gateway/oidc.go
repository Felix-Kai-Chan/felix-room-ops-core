package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"felix-room-ops-core/internal/identity"
)

// OIDCConfig enables the optional real-account login path. When Issuer and
// ClientID are empty the gateway keeps guest HMAC sessions only.
type OIDCConfig struct {
	Issuer           string
	ClientID         string
	ClientSecret     string
	RedirectURL      string
	FrontendRedirect string
	Scopes           []string
}

func (c *OIDCConfig) enabled() bool {
	return c != nil && strings.TrimSpace(c.Issuer) != "" && strings.TrimSpace(c.ClientID) != ""
}

type oidcRuntime struct {
	cfg    OIDCConfig
	users  identity.Store
	now    func() time.Time
	logger *slog.Logger

	mu       sync.Mutex
	states   map[string]time.Time
	provider *oidc.Provider
	oauth    *oauth2.Config
	issuer   *tokenService
}

func newOIDCRuntime(cfg *OIDCConfig, users identity.Store, now func() time.Time, logger *slog.Logger) *oidcRuntime {
	if users == nil {
		users = identity.NewMemoryStore()
	}
	if now == nil {
		now = time.Now
	}
	return &oidcRuntime{cfg: *cfg, users: users, now: now, logger: logger, states: map[string]time.Time{}}
}

func (o *oidcRuntime) load(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider != nil {
		return o.provider, o.oauth, nil
	}
	provider, err := oidc.NewProvider(ctx, o.cfg.Issuer)
	if err != nil {
		return nil, nil, fmt.Errorf("oidc discovery: %w", err)
	}
	scopes := o.cfg.Scopes
	if len(scopes) == 0 {
		scopes = []string{oidc.ScopeOpenID, "email", "profile"}
	}
	o.provider = provider
	o.oauth = &oauth2.Config{
		ClientID:     o.cfg.ClientID,
		ClientSecret: o.cfg.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  o.cfg.RedirectURL,
		Scopes:       scopes,
	}
	return o.provider, o.oauth, nil
}

func (o *oidcRuntime) begin(ctx context.Context) (string, error) {
	_, oauthCfg, err := o.load(ctx)
	if err != nil {
		return "", err
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	state := hex.EncodeToString(raw[:])
	o.mu.Lock()
	for k, exp := range o.states {
		if o.now().After(exp) {
			delete(o.states, k)
		}
	}
	o.states[state] = o.now().Add(10 * time.Minute)
	o.mu.Unlock()
	return oauthCfg.AuthCodeURL(state, oauth2.AccessTypeOnline), nil
}

func (o *oidcRuntime) consumeState(state string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	exp, ok := o.states[state]
	if !ok || o.now().After(exp) {
		delete(o.states, state)
		return false
	}
	delete(o.states, state)
	return true
}

type oidcClaims struct {
	Subject string `json:"sub"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Role    string `json:"role"`
}

func (o *oidcRuntime) complete(ctx context.Context, state, code string) (identity.User, Guest, error) {
	if !o.consumeState(state) {
		return identity.User{}, Guest{}, ErrUnauthorized
	}
	provider, oauthCfg, err := o.load(ctx)
	if err != nil {
		return identity.User{}, Guest{}, fmt.Errorf("%w: %v", ErrUnauthorized, err)
	}
	token, err := oauthCfg.Exchange(ctx, code)
	if err != nil {
		return identity.User{}, Guest{}, fmt.Errorf("%w: oidc exchange: %v", ErrUnauthorized, err)
	}
	rawID, _ := token.Extra("id_token").(string)
	if rawID == "" {
		return identity.User{}, Guest{}, fmt.Errorf("%w: id_token missing", ErrUnauthorized)
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: o.cfg.ClientID}).Verify(ctx, rawID)
	if err != nil {
		return identity.User{}, Guest{}, fmt.Errorf("%w: id_token verify: %v", ErrUnauthorized, err)
	}
	var claims oidcClaims
	if err := idToken.Claims(&claims); err != nil || claims.Subject == "" {
		return identity.User{}, Guest{}, fmt.Errorf("%w: invalid claims", ErrUnauthorized)
	}
	user, err := o.users.UpsertUser(ctx, identity.User{
		Provider: o.cfg.Issuer,
		Subject:  claims.Subject,
		Email:    claims.Email,
		Name:     claims.Name,
		Role:     identity.NormalizeRole(claims.Role),
	})
	if err != nil {
		return identity.User{}, Guest{}, err
	}
	guest, err := o.issue(user.ID)
	if err != nil {
		return identity.User{}, Guest{}, err
	}
	return user, guest, nil
}

// issue is wired by Gateway so the OIDC path shares the same HMAC token ring.
func (o *oidcRuntime) issue(playerID string) (Guest, error) {
	if o.issuer == nil {
		return Guest{}, ErrUnauthorized
	}
	return o.issuer.Issue(playerID)
}

func (g *Gateway) handleOIDCLogin(w http.ResponseWriter, r *http.Request) {
	if g.oidc == nil {
		writeErr(w, fmt.Errorf("%w: oidc is not configured", ErrUnauthorized))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	url, err := g.oidc.begin(ctx)
	if err != nil {
		g.logger.Warn("oidc_login_failed", "error", err.Error())
		writeErr(w, ErrUnauthorized)
		return
	}
	http.Redirect(w, r, url, http.StatusFound)
}

func (g *Gateway) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	if g.oidc == nil {
		writeErr(w, fmt.Errorf("%w: oidc is not configured", ErrUnauthorized))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	user, guest, err := g.oidc.complete(ctx, r.URL.Query().Get("state"), r.URL.Query().Get("code"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if g.oidc.cfg.FrontendRedirect != "" {
		target := strings.TrimRight(g.oidc.cfg.FrontendRedirect, "/") + "/?token=" + guest.Token
		http.Redirect(w, r, target, http.StatusFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "session": guest})
}
