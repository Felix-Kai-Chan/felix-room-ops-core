package killer3_test

import (
	"errors"
	"slices"
	"strconv"
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/killer3"
)

func ids(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "p" + strconv.Itoa(i)
	}
	return out
}

func start(t *testing.T, n int, settings map[string]int, options map[string]string, seed int64) (*engine.State, *killer3.RuleSet) {
	t.Helper()
	rs := killer3.New()
	s, err := rs.NewGame(engine.GameConfig{
		RoomID:   "room-1",
		Players:  ids(n),
		Seed:     seed,
		Settings: settings,
		Options:  options,
	})
	if err != nil {
		t.Fatalf("NewGame: %v", err)
	}
	return s, rs
}

func mustStart(t *testing.T, n int, settings map[string]int, seed int64) (*engine.State, *killer3.RuleSet) {
	t.Helper()
	return start(t, n, settings, nil, seed)
}

// simpleBoard returns settings for a classic killer-vs-villagers board with
// no doctor or sniper, handy for compact flow tests.
func simpleBoard(killers, polices int) map[string]int {
	return map[string]int{
		killer3.SettingKillers: killers,
		killer3.SettingPolices: polices,
		killer3.SettingDoctors: 0,
		killer3.SettingSnipers: 0,
	}
}

func byRole(s *engine.State, role engine.Role) []*engine.Player {
	var out []*engine.Player
	for _, p := range s.Players {
		if p.Role == role {
			out = append(out, p)
		}
	}
	return out
}

func roleCounts(s *engine.State) map[engine.Role]int {
	counts := map[engine.Role]int{}
	for _, p := range s.Players {
		counts[p.Role]++
	}
	return counts
}

func applyOK(t *testing.T, rs *killer3.RuleSet, s *engine.State, act engine.Action) {
	t.Helper()
	if err := rs.Apply(s, act); err != nil {
		t.Fatalf("Apply(%+v): unexpected error: %v", act, err)
	}
}

func applyErr(t *testing.T, rs *killer3.RuleSet, s *engine.State, act engine.Action, want error) {
	t.Helper()
	err := rs.Apply(s, act)
	if !errors.Is(err, want) {
		t.Fatalf("Apply(%+v) error = %v, want %v", act, err, want)
	}
}

func advanceTo(t *testing.T, rs *killer3.RuleSet, s *engine.State, want engine.Phase) {
	t.Helper()
	for i := 0; i < 30; i++ {
		if s.Phase == want {
			return
		}
		rs.Advance(s)
	}
	t.Fatalf("phase %q not reached, stuck at %q", want, s.Phase)
}

func viewOfPlayer(t *testing.T, v engine.View, id string) engine.PlayerView {
	t.Helper()
	for _, pv := range v.Players {
		if pv.ID == id {
			return pv
		}
	}
	t.Fatalf("player %q not present in view", id)
	return engine.PlayerView{}
}

func checksOf(v engine.View) map[string]bool {
	checks, _ := v.Private["checks"].(map[string]bool)
	return checks
}

func teammatesOf(v engine.View) []string {
	teammates, _ := v.Private["teammates"].([]string)
	return teammates
}

func emptyShotsOf(v engine.View) map[string]int {
	shots, _ := v.Private["empty_shots"].(map[string]int)
	return shots
}

func bulletsOf(t *testing.T, v engine.View) int {
	t.Helper()
	bullets, ok := v.Private["bullets_left"].(int)
	if !ok {
		t.Fatalf("bullets_left missing or wrong type: %#v", v.Private["bullets_left"])
	}
	return bullets
}

func infoStrings(v engine.View, key string) []string {
	got, _ := v.Info[key].([]string)
	return got
}

func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

func mustContain(t *testing.T, got []string, want string) {
	t.Helper()
	if !slices.Contains(got, want) {
		t.Fatalf("%v does not contain %q", got, want)
	}
}
