package gateway

import (
	"net/http"

	"felix-room-ops-core/internal/rewards"
)

func (g *Gateway) handleRewardConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, g.rewards.Config())
}

func (g *Gateway) handleWallet(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, g.rewards.Balance(playerID))
}

type redeemIdentityRequest struct {
	RuleSet string `json:"rule_set"`
	Role    string `json:"role"`
}

type redeemIdentityResponse struct {
	Wallet  rewards.Wallet `json:"wallet"`
	RuleSet string         `json:"rule_set"`
	Role    string         `json:"role"`
	Cost    int64          `json:"cost"`
}

var redeemableRoles = map[string]map[string]struct{}{
	"werewolf": {
		"wolf": {}, "seer": {}, "witch": {}, "hunter": {}, "idiot": {}, "villager": {},
	},
	"killer3": {
		"killer": {}, "police": {}, "doctor": {}, "sniper": {}, "civilian": {},
	},
}

func (g *Gateway) handleRedeemIdentity(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	var req redeemIdentityRequest
	if err := decodeJSON(r, g.opts.MaxBodyBytes, &req); err != nil {
		writeErr(w, err)
		return
	}
	roles, knownRuleSet := redeemableRoles[req.RuleSet]
	if !knownRuleSet {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: APIError{Code: "invalid_rule_set", Message: "unknown rule_set"}})
		return
	}
	if _, ok := roles[req.Role]; !ok {
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: APIError{Code: "invalid_identity", Message: "unknown identity role"}})
		return
	}
	wallet, err := g.rewards.RedeemIdentity(playerID, req.RuleSet, req.Role)
	if err != nil {
		if err == rewards.ErrInsufficientPoints {
			writeJSON(w, http.StatusPaymentRequired, ErrorResponse{Error: APIError{Code: "insufficient_points", Message: "watch an ad to earn more points first"}})
			return
		}
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: APIError{Code: "invalid_redeem", Message: err.Error()}})
		return
	}
	writeJSON(w, http.StatusOK, redeemIdentityResponse{
		Wallet:  wallet,
		RuleSet: req.RuleSet,
		Role:    req.Role,
		Cost:    g.rewards.Config().IdentityCost,
	})
}

type mockSSVRequest struct {
	AdID  string `json:"ad_id"`
	Nonce string `json:"nonce"`
}

func (g *Gateway) handleMockSSV(w http.ResponseWriter, r *http.Request) {
	playerID, ok := g.authenticate(w, r, false)
	if !ok {
		return
	}
	var req mockSSVRequest
	if err := decodeJSON(r, g.opts.MaxBodyBytes, &req); err != nil {
		writeErr(w, err)
		return
	}
	wallet, err := g.rewards.ClaimMockSSV(playerID, req.AdID, req.Nonce)
	if err != nil {
		if err == rewards.ErrMockDisabled {
			writeJSON(w, http.StatusForbidden, ErrorResponse{Error: APIError{Code: "mock_ssv_disabled", Message: err.Error()}})
			return
		}
		writeJSON(w, http.StatusBadRequest, ErrorResponse{Error: APIError{Code: "invalid_reward", Message: err.Error()}})
		return
	}
	writeJSON(w, http.StatusOK, wallet)
}
