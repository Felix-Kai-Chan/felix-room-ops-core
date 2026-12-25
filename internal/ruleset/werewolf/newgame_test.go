package werewolf_test

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/werewolf"
)

func TestRuleSet_Name(t *testing.T) {
	if got := werewolf.New().Name(); got != "werewolf" {
		t.Fatalf("Name = %q, want werewolf", got)
	}
}

func TestNewGame_Preset12(t *testing.T) {
	s, _ := standard(t, 1)
	want := map[engine.Role]int{
		werewolf.RoleWolf: 4, werewolf.RoleSeer: 1, werewolf.RoleWitch: 1,
		werewolf.RoleHunter: 1, werewolf.RoleIdiot: 1, werewolf.RoleVillager: 4,
	}
	if got := roleCounts(s); !reflect.DeepEqual(got, want) {
		t.Fatalf("role counts = %v, want %v", got, want)
	}

	p := werewolf.Preset12()
	delete(p, werewolf.SettingWolves)
	if _, ok := werewolf.Preset12()[werewolf.SettingWolves]; !ok {
		t.Fatalf("Preset12 leaked a shared map")
	}
}

func TestNewGame_DefaultQuotas(t *testing.T) {
	tests := []struct {
		players int
		want    map[engine.Role]int
	}{
		{6, map[engine.Role]int{werewolf.RoleWolf: 2, werewolf.RoleSeer: 1, werewolf.RoleWitch: 1, werewolf.RoleHunter: 1, werewolf.RoleIdiot: 1}},
		{9, map[engine.Role]int{werewolf.RoleWolf: 3, werewolf.RoleSeer: 1, werewolf.RoleWitch: 1, werewolf.RoleHunter: 1, werewolf.RoleIdiot: 1, werewolf.RoleVillager: 2}},
		{12, map[engine.Role]int{werewolf.RoleWolf: 4, werewolf.RoleSeer: 1, werewolf.RoleWitch: 1, werewolf.RoleHunter: 1, werewolf.RoleIdiot: 1, werewolf.RoleVillager: 4}},
	}
	for _, tt := range tests {
		s, _ := mustStart(t, tt.players, nil, 1)
		if got := roleCounts(s); !reflect.DeepEqual(got, tt.want) {
			t.Fatalf("%d players: role counts = %v, want %v", tt.players, got, tt.want)
		}
	}
}

func TestNewGame_StartingState(t *testing.T) {
	s, _ := standard(t, 7)
	if s.RoomID != "room-1" || s.RuleSet != werewolf.Name {
		t.Fatalf("room=%q ruleset=%q", s.RoomID, s.RuleSet)
	}
	if s.Phase != werewolf.PhaseNight || s.Round != 1 || s.Finished || s.Winner != "" {
		t.Fatalf("phase=%q round=%d finished=%v winner=%q", s.Phase, s.Round, s.Finished, s.Winner)
	}
	for i, p := range s.Players {
		if p.Seat != i || !p.Alive || p.ID != "p"+strconv.Itoa(i) {
			t.Fatalf("player[%d] = %+v", i, p)
		}
	}
}

func TestNewGame_DeterministicBySeed(t *testing.T) {
	deal := func(seed int64) []engine.Role {
		s, _ := standard(t, seed)
		out := make([]engine.Role, len(s.Players))
		for i, p := range s.Players {
			out[i] = p.Role
		}
		return out
	}

	if a, b := deal(42), deal(42); !reflect.DeepEqual(a, b) {
		t.Fatalf("same seed produced different deals:\n%v\n%v", a, b)
	}

	distinct := map[string]bool{}
	for seed := int64(0); seed < 6; seed++ {
		key := ""
		for _, r := range deal(seed) {
			key += string(r) + ","
		}
		distinct[key] = true
	}
	if len(distinct) < 2 {
		t.Fatalf("expected different seeds to produce different deals")
	}
}

func TestNewGame_ValidationErrors(t *testing.T) {
	players := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = "p" + strconv.Itoa(i)
		}
		return out
	}

	tests := []struct {
		name     string
		players  []string
		settings map[string]int
		options  map[string]string
	}{
		{"too few players", []string{"a", "b", "c", "d", "e"}, nil, nil},
		{"empty player id", []string{"a", "b", "", "d", "e", "f"}, villagersOnly(1, 5), nil},
		{"duplicate player id", []string{"a", "b", "a", "d", "e", "f"}, villagersOnly(1, 5), nil},
		{"unknown setting", players(6), map[string]int{"foo": 1}, nil},
		{"unknown option", players(6), nil, map[string]string{"foo": "bar"}},
		{"invalid tie_mode", players(6), nil, map[string]string{"tie_mode": "nope"}},
		{"zero wolves", players(6), villagersOnly(0, 6), nil},
		{"all wolves", players(6), board(6, 0, 0, 0, 0, 0), nil},
		{"two witches", players(6), board(1, 0, 2, 0, 0, 3), nil},
		{"two hunters", players(6), board(1, 0, 0, 2, 0, 3), nil},
		{"two idiots", players(6), board(1, 0, 0, 0, 2, 3), nil},
		{"negative villagers", players(6), board(1, 0, 0, 0, 0, -1), nil},
		{"negative seers", players(6), map[string]int{"wolves": 1, "seers": -1}, nil},
		{"explicit villagers mismatch", players(6), board(1, 0, 0, 0, 0, 4), nil},
		{"roles exceed players", players(6), map[string]int{"wolves": 3, "seers": 2, "witches": 1, "hunters": 1, "idiots": 1}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := werewolf.New().NewGame(engine.GameConfig{
				RoomID:   "room-1",
				Players:  tt.players,
				Seed:     1,
				Settings: tt.settings,
				Options:  tt.options,
			})
			if !errors.Is(err, engine.ErrInvalidConfig) {
				t.Fatalf("error = %v, want ErrInvalidConfig", err)
			}
		})
	}
}
