package engine

import (
	"fmt"
	"math/rand"
	"sort"
)

const (
	baseRoleWeight      = 10
	preferredRoleWeight = 15 // 1.5x: preference shifts odds, never guarantees
	// PityThreshold is the number of consecutive civilian games that earns
	// one "choose identity" redemption.
	PityThreshold = 5
)

// PlayerHint carries optional per-player deal metadata supplied by the lobby.
type PlayerHint struct {
	// Preference is a paid faction preference. It only boosts the weight of
	// roles in that faction; it never guarantees a role.
	Preference Faction `json:"preference,omitempty"`
	// PityRole is the concrete role the player chose by redeeming a pity
	// token. If that role's quota is already exhausted the token is not
	// consumed (see DealSummary.PityFallback).
	PityRole Role `json:"pity_role,omitempty"`
}

// DealRole is one slot in the role pool handed to DealRoles.
type DealRole struct {
	Role    Role
	Faction Faction
}

// DealSummary records how hint-driven parts of a deal resolved.
type DealSummary struct {
	// PityGranted lists player ids that received their chosen PityRole, in
	// seat order. Their pity token is consumed.
	PityGranted []string `json:"pity_granted,omitempty"`
	// PityFallback lists player ids whose chosen PityRole was unavailable;
	// they keep their token and are dealt normally.
	PityFallback []string `json:"pity_fallback,omitempty"`
}

// NextPityStreak updates the consecutive-civilian counter after a game.
// Playing a non-civilian role or redeeming a pity token resets the streak.
func NextPityStreak(streak int, gotCivilian, redeemed bool) int {
	if redeemed || !gotCivilian {
		return 0
	}
	return streak + 1
}

// PityTokenReady reports whether the streak is eligible for one
// "choose identity" redemption.
func PityTokenReady(streak int) bool { return streak >= PityThreshold }

// DealRoles assigns the exact role pool to players deterministically.
//
// Rules:
//   - Pity redemptions are honoured first, in seat order, consuming one slot
//     of the requested role while quota remains; otherwise the player is
//     reported in DealSummary.PityFallback and dealt normally.
//   - Remaining seats are filled by weighted selection without replacement.
//     Roles matching the player's preferred faction weigh 1.5x, all others
//     1x. The seed makes the whole deal replayable.
func DealRoles(players []string, pool []DealRole, hints map[string]PlayerHint, seed int64) (map[string]Role, DealSummary, error) {
	if len(players) == 0 || len(players) != len(pool) {
		return nil, DealSummary{}, fmt.Errorf("%w: deal needs %d roles for %d players", ErrInvalidConfig, len(players), len(players))
	}
	playerSet := make(map[string]struct{}, len(players))
	for _, id := range players {
		if id == "" {
			return nil, DealSummary{}, fmt.Errorf("%w: deal has empty player id", ErrInvalidConfig)
		}
		if _, dup := playerSet[id]; dup {
			return nil, DealSummary{}, fmt.Errorf("%w: deal has duplicate player id %q", ErrInvalidConfig, id)
		}
		playerSet[id] = struct{}{}
	}
	for id := range hints {
		if _, ok := playerSet[id]; !ok {
			return nil, DealSummary{}, fmt.Errorf("%w: hint for unknown player %q", ErrInvalidConfig, id)
		}
	}

	remaining := append([]DealRole(nil), pool...)
	sort.SliceStable(remaining, func(i, j int) bool { return remaining[i].Role < remaining[j].Role })

	roles := make(map[string]Role, len(players))
	var summary DealSummary

	for _, id := range players {
		want := hints[id].PityRole
		if want == "" {
			continue
		}
		idx := -1
		for i, slot := range remaining {
			if slot.Role == want {
				idx = i
				break
			}
		}
		if idx < 0 {
			summary.PityFallback = append(summary.PityFallback, id)
			continue
		}
		roles[id] = want
		remaining = append(remaining[:idx], remaining[idx+1:]...)
		summary.PityGranted = append(summary.PityGranted, id)
	}

	rng := rand.New(rand.NewSource(seed))
	for _, id := range players {
		if _, done := roles[id]; done {
			continue
		}
		pref := hints[id].Preference
		weights := make([]int, len(remaining))
		total := 0
		for i, slot := range remaining {
			w := baseRoleWeight
			if pref != "" && slot.Faction == pref {
				w = preferredRoleWeight
			}
			weights[i] = w
			total += w
		}
		pick := rng.Intn(total)
		chosen := len(remaining) - 1
		acc := 0
		for i, w := range weights {
			acc += w
			if pick < acc {
				chosen = i
				break
			}
		}
		roles[id] = remaining[chosen].Role
		remaining = append(remaining[:chosen], remaining[chosen+1:]...)
	}
	return roles, summary, nil
}
