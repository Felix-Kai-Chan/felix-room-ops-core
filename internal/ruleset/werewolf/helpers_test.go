package werewolf_test

import (
	"errors"
	"strconv"
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/werewolf"
)

func ids(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "p" + strconv.Itoa(i)
	}
	return out
}

func start(t *testing.T, n int, settings map[string]int, options map[string]string, seed int64) (*engine.State, *werewolf.RuleSet) {
	t.Helper()
	rs := werewolf.New()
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

func mustStart(t *testing.T, n int, settings map[string]int, seed int64) (*engine.State, *werewolf.RuleSet) {
	t.Helper()
	return start(t, n, settings, nil, seed)
}

func standard(t *testing.T, seed int64) (*engine.State, *werewolf.RuleSet) {
	t.Helper()
	return start(t, 12, werewolf.Preset12(), nil, seed)
}

// board builds explicit settings for all six roles.
func board(wolves, seers, witches, hunters, idiots, villagers int) map[string]int {
	return map[string]int{
		werewolf.SettingWolves:    wolves,
		werewolf.SettingSeers:     seers,
		werewolf.SettingWitches:   witches,
		werewolf.SettingHunters:   hunters,
		werewolf.SettingIdiots:    idiots,
		werewolf.SettingVillagers: villagers,
	}
}

// villagersOnly builds a board containing only wolves and villagers.
func villagersOnly(wolves, villagers int) map[string]int {
	return board(wolves, 0, 0, 0, 0, villagers)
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

func applyOK(t *testing.T, rs *werewolf.RuleSet, s *engine.State, act engine.Action) {
	t.Helper()
	if err := rs.Apply(s, act); err != nil {
		t.Fatalf("Apply(%+v): unexpected error: %v", act, err)
	}
}

func applyErr(t *testing.T, rs *werewolf.RuleSet, s *engine.State, act engine.Action, want error) {
	t.Helper()
	err := rs.Apply(s, act)
	if !errors.Is(err, want) {
		t.Fatalf("Apply(%+v) error = %v, want %v", act, err, want)
	}
}

func advanceTo(t *testing.T, rs *werewolf.RuleSet, s *engine.State, want engine.Phase) {
	t.Helper()
	for i := 0; i < 40; i++ {
		if s.Phase == want {
			return
		}
		rs.Advance(s)
	}
	t.Fatalf("phase %q not reached, stuck at %q", want, s.Phase)
}

// toNextNight advances until the state reaches phase night of the next round.
func toNextNight(t *testing.T, rs *werewolf.RuleSet, s *engine.State) {
	t.Helper()
	startRound := s.Round
	for i := 0; i < 40; i++ {
		if s.Phase == werewolf.PhaseNight && s.Round == startRound+1 {
			return
		}
		rs.Advance(s)
	}
	t.Fatalf("did not reach night of round %d, stuck at round=%d phase=%q", startRound+1, s.Round, s.Phase)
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

func teammatesOf(v engine.View) []string {
	mates, _ := v.Private["teammates"].([]string)
	return mates
}

func checksOf(v engine.View) map[string]bool {
	checks, _ := v.Private["checks"].(map[string]bool)
	return checks
}

func antidoteLeft(t *testing.T, v engine.View) bool {
	t.Helper()
	left, ok := v.Private["antidote_left"].(bool)
	if !ok {
		t.Fatalf("antidote_left missing or wrong type: %#v", v.Private["antidote_left"])
	}
	return left
}

func poisonLeft(t *testing.T, v engine.View) bool {
	t.Helper()
	left, ok := v.Private["poison_left"].(bool)
	if !ok {
		t.Fatalf("poison_left missing or wrong type: %#v", v.Private["poison_left"])
	}
	return left
}

func wolfTargetOf(v engine.View) (string, bool) {
	target, ok := v.Private["wolf_target"].(string)
	return target, ok
}

func canShootOf(t *testing.T, v engine.View) bool {
	t.Helper()
	can, ok := v.Private["can_shoot"].(bool)
	if !ok {
		t.Fatalf("can_shoot missing or wrong type: %#v", v.Private["can_shoot"])
	}
	return can
}

func infoStrings(v engine.View, key string) []string {
	got, _ := v.Info[key].([]string)
	return got
}

func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}
