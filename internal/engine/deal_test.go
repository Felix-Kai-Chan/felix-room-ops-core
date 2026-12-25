package engine_test

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"felix-room-ops-core/internal/engine"
)

func dealPlayers(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "p" + strconv.Itoa(i)
	}
	return out
}

func dealPool(killers, villagers int) []engine.DealRole {
	pool := make([]engine.DealRole, 0, killers+villagers)
	add := func(role engine.Role, faction engine.Faction, n int) {
		for range n {
			pool = append(pool, engine.DealRole{Role: role, Faction: faction})
		}
	}
	add("killer", "killer", killers)
	add("villager", "village", villagers)
	return pool
}

func countRoles(roles map[string]engine.Role) map[engine.Role]int {
	out := map[engine.Role]int{}
	for _, r := range roles {
		out[r]++
	}
	return out
}

func TestDealRoles_ExactQuotasHintsAndDeterminism(t *testing.T) {
	players := dealPlayers(12)
	pool := dealPool(4, 8)
	hints := map[string]engine.PlayerHint{
		"p0": {Preference: "killer"},
		"p1": {PityRole: "killer"},
		"p2": {Preference: "village"},
		"p3": {PityRole: "doctor"}, // not in the pool -> fallback, dealt normally
	}
	roles, summary, err := engine.DealRoles(players, pool, hints, 42)
	if err != nil {
		t.Fatalf("DealRoles: %v", err)
	}
	if len(roles) != 12 {
		t.Fatalf("assigned %d players, want 12", len(roles))
	}
	if got := countRoles(roles); got["killer"] != 4 || got["villager"] != 8 {
		t.Fatalf("role counts = %v, want 4 killers and 8 villagers", got)
	}
	if roles["p1"] != "killer" {
		t.Fatalf("pity role not honoured: p1 = %q", roles["p1"])
	}
	if roles["p3"] == "" {
		t.Fatalf("fallback player must still be dealt normally")
	}
	if !reflect.DeepEqual(summary.PityGranted, []string{"p1"}) {
		t.Fatalf("PityGranted = %v, want [p1]", summary.PityGranted)
	}
	if !reflect.DeepEqual(summary.PityFallback, []string{"p3"}) {
		t.Fatalf("PityFallback = %v, want [p3]", summary.PityFallback)
	}

	roles2, summary2, err := engine.DealRoles(players, pool, hints, 42)
	if err != nil {
		t.Fatalf("DealRoles replay: %v", err)
	}
	if !reflect.DeepEqual(roles, roles2) || !reflect.DeepEqual(summary, summary2) {
		t.Fatalf("same seed must replay identically:\n%v\n%v", roles, roles2)
	}

	distinct := map[string]bool{}
	for seed := int64(0); seed < 10; seed++ {
		r, _, err := engine.DealRoles(players, pool, hints, seed)
		if err != nil {
			t.Fatalf("DealRoles seed %d: %v", seed, err)
		}
		key := ""
		for _, p := range players {
			key += string(r[p]) + ","
		}
		distinct[key] = true
	}
	if len(distinct) < 2 {
		t.Fatalf("different seeds should produce different deals")
	}
}

func TestDealRoles_PitySeatOrderAndQuotaFallback(t *testing.T) {
	players := dealPlayers(12)
	pool := dealPool(4, 8)
	hints := map[string]engine.PlayerHint{
		"p0": {PityRole: "killer"},
		"p1": {PityRole: "killer"},
		"p2": {PityRole: "killer"},
		"p4": {PityRole: "killer"},
		"p3": {PityRole: "killer"},
	}
	roles, summary, err := engine.DealRoles(players, pool, hints, 7)
	if err != nil {
		t.Fatalf("DealRoles: %v", err)
	}
	// Seat order: p0, p1, p2, p3 get the four killer slots; p4 falls back.
	wantGranted := []string{"p0", "p1", "p2", "p3"}
	if !reflect.DeepEqual(summary.PityGranted, wantGranted) {
		t.Fatalf("PityGranted = %v, want %v", summary.PityGranted, wantGranted)
	}
	if !reflect.DeepEqual(summary.PityFallback, []string{"p4"}) {
		t.Fatalf("PityFallback = %v, want [p4]", summary.PityFallback)
	}
	for _, id := range wantGranted {
		if roles[id] != "killer" {
			t.Fatalf("%s = %q, want killer", id, roles[id])
		}
	}
	if roles["p4"] == "killer" || roles["p4"] == "" {
		t.Fatalf("fallback player p4 = %q, want a normally dealt non-killer role", roles["p4"])
	}
	if got := countRoles(roles); got["killer"] != 4 {
		t.Fatalf("killer count = %d, want 4", got["killer"])
	}
}

func TestDealRoles_ValidationErrors(t *testing.T) {
	players := dealPlayers(4)
	pool := dealPool(1, 3)

	tests := []struct {
		name    string
		players []string
		pool    []engine.DealRole
		hints   map[string]engine.PlayerHint
	}{
		{"empty", nil, nil, nil},
		{"pool size mismatch", players, dealPool(1, 2), nil},
		{"duplicate players", []string{"a", "a", "b", "c"}, pool, nil},
		{"empty player id", []string{"a", "", "b", "c"}, pool, nil},
		{"hint for unknown player", players, pool, map[string]engine.PlayerHint{"ghost": {Preference: "killer"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := engine.DealRoles(tt.players, tt.pool, tt.hints, 1)
			if !errors.Is(err, engine.ErrInvalidConfig) {
				t.Fatalf("error = %v, want ErrInvalidConfig", err)
			}
		})
	}
}

func TestDealRoles_PreferenceBoostsWeightWithoutGuarantee(t *testing.T) {
	players := dealPlayers(12)
	pool := dealPool(4, 8)
	hints := map[string]engine.PlayerHint{"p0": {Preference: "killer"}}

	const trials = 300
	hits, misses := 0, 0
	for seed := int64(0); seed < trials; seed++ {
		roles, _, err := engine.DealRoles(players, pool, hints, seed)
		if err != nil {
			t.Fatalf("DealRoles seed %d: %v", seed, err)
		}
		if got := countRoles(roles); got["killer"] != 4 || got["villager"] != 8 {
			t.Fatalf("seed %d broke quotas: %v", seed, got)
		}
		if roles["p0"] == "killer" {
			hits++
		} else {
			misses++
		}
	}
	// Baseline 4/12 = 33.3%; boosted weight (1.5x) gives ~42.9%.
	rate := float64(hits) / trials
	if rate <= 0.383 {
		t.Fatalf("preference boost too weak: killer rate = %.3f over %d seeds", rate, trials)
	}
	if hits == trials || misses == 0 {
		t.Fatalf("preference must never guarantee the preferred faction (hits=%d misses=%d)", hits, misses)
	}
}

func TestPityStreakHelpers(t *testing.T) {
	if got := engine.NextPityStreak(0, true, false); got != 1 {
		t.Fatalf("NextPityStreak = %d, want 1", got)
	}
	if got := engine.NextPityStreak(4, true, false); got != 5 {
		t.Fatalf("NextPityStreak = %d, want 5", got)
	}
	if engine.PityTokenReady(4) {
		t.Fatalf("streak 4 must not be ready")
	}
	if !engine.PityTokenReady(5) {
		t.Fatalf("streak 5 must be ready")
	}
	if got := engine.NextPityStreak(5, true, true); got != 0 {
		t.Fatalf("redeeming a token must reset the streak, got %d", got)
	}
	if got := engine.NextPityStreak(3, false, false); got != 0 {
		t.Fatalf("a non-civilian game must reset the streak, got %d", got)
	}
	if got := engine.NextPityStreak(0, false, false); got != 0 {
		t.Fatalf("zero streak must stay zero, got %d", got)
	}
}
