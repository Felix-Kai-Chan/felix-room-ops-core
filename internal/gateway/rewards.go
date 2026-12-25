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
