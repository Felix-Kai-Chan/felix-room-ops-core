package killer3_test

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"felix-room-ops-core/internal/engine"
	"felix-room-ops-core/internal/ruleset/killer3"
)

func TestRuleSet_Name(t *testing.T) {
	if got := killer3.New().Name(); got != "killer3" {
		t.Fatalf("Name = %q, want killer3", got)
	}
}

func TestNewGame_Presets(t *testing.T) {
	tests := []struct {
		name     string
		players  int
		settings map[string]int
		want     map[engine.Role]int
	}{
		{
			name:     "preset 9",
			players:  9,
			settings: killer3.Preset9(),
			want: map[engine.Role]int{
				killer3.RoleKiller: 2, killer3.RolePolice: 2,
				killer3.RoleDoctor: 1, killer3.RoleCivilian: 4,
			},
		},
		{
			name:     "preset 12",
			players:  12,
			settings: killer3.Preset12(),
			want: map[engine.Role]int{
				killer3.RoleKiller: 3, killer3.RolePolice: 3,
				killer3.RoleDoctor: 1, killer3.RoleSniper: 1, killer3.RoleCivilian: 4,
			},
		},
		{
			name:     "preset 16",
			players:  16,
			settings: killer3.Preset16(),
			want: map[engine.Role]int{
				killer3.RoleKiller: 4, killer3.RolePolice: 4,
				killer3.RoleDoctor: 1, killer3.RoleSniper: 1, killer3.RoleCivilian: 6,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := startOK(t, tt.players, tt.settings, nil, 1)
			if got := roleCounts(s); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("role counts = %v, want %v", got, tt.want)
			}
		})
	}

	// Preset helpers must return fresh maps.
	p := killer3.Preset16()
	delete(p, killer3.SettingKillers)
	if _, ok := killer3.Preset16()[killer3.SettingKillers]; !ok {
		t.Fatalf("Preset16 leaked a shared map")
	}
}

func startOK(t *testing.T, n int, settings map[string]int, options map[string]string, seed int64) *engine.State {
	t.Helper()
	s, _ := start(t, n, settings, options, seed)
	return s
}

func TestNewGame_DefaultQuotas(t *testing.T) {
	tests := []struct {
		players int
		want    map[engine.Role]int
	}{
		{8, map[engine.Role]int{killer3.RoleKiller: 2, killer3.RolePolice: 2, killer3.RoleDoctor: 1, killer3.RoleSniper: 1, killer3.RoleCivilian: 2}},
		{9, map[engine.Role]int{killer3.RoleKiller: 2, killer3.RolePolice: 2, killer3.RoleDoctor: 1, killer3.RoleCivilian: 4}},
		{12, map[engine.Role]int{killer3.RoleKiller: 3, killer3.RolePolice: 3, killer3.RoleDoctor: 1, killer3.RoleSniper: 1, killer3.RoleCivilian: 4}},
		{16, map[engine.Role]int{killer3.RoleKiller: 4, killer3.RolePolice: 4, killer3.RoleDoctor: 1, killer3.RoleSniper: 1, killer3.RoleCivilian: 6}},
	}
	for _, tt := range tests {
		s := startOK(t, tt.players, nil, nil, 1)
		if got := roleCounts(s); !reflect.DeepEqual(got, tt.want) {
			t.Fatalf("%d players: role counts = %v, want %v", tt.players, got, tt.want)
		}
	}
}

func TestNewGame_StartingState(t *testing.T) {
	s := startOK(t, 12, killer3.Preset12(), nil, 7)
	if s.RoomID != "room-1" || s.RuleSet != killer3.Name {
		t.Fatalf("room=%q ruleset=%q", s.RoomID, s.RuleSet)
	}
	if s.Phase != killer3.PhaseNight || s.Round != 1 || s.Finished || s.Winner != "" {
		t.Fatalf("phase=%q round=%d finished=%v winner=%q", s.Phase, s.Round, s.Finished, s.Winner)
	}
	if len(s.Players) != 12 {
		t.Fatalf("players = %d", len(s.Players))
	}
	for i, p := range s.Players {
		if p.Seat != i || !p.Alive || p.ID != "p"+strconv.Itoa(i) {
			t.Fatalf("player[%d] = %+v", i, p)
		}
	}
}

func TestNewGame_DeterministicBySeed(t *testing.T) {
	deal := func(seed int64) []engine.Role {
		s := startOK(t, 16, killer3.Preset16(), nil, seed)
		sk := make([]engine.Role, len(s.Players))
		for i, p := range s.Players {
			sk[i] = p.Role
		}
		return sk
	}

	a := deal(42)
	b := deal(42)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("same seed produced different deals:\n%v\n%v", a, b)
	}

	distinct := map[string]bool{}
	for seed := int64(0); seed < 6; seed++ {
		sk := deal(seed)
		key := ""
		for _, r := range sk {
			key += string(r) + ","
		}
		distinct[key] = true
	}
	if len(distinct) < 2 {
		t.Fatalf("expected different seeds to produce different deals, got only one")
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
		{"too few players", []string{"a", "b", "c"}, nil, nil},
		{"empty player id", []string{"a", "b", "", "d"}, simpleBoard(1, 0), nil},
		{"duplicate player id", []string{"a", "b", "a", "d"}, simpleBoard(1, 0), nil},
		{"unknown setting", players(6), map[string]int{"wolves": 1}, nil},
		{"unknown option", players(6), nil, map[string]string{"foo": "bar"}},
		{"invalid win_mode", players(6), nil, map[string]string{"win_mode": "nope"}},
		{"invalid tie_mode", players(6), nil, map[string]string{"tie_mode": "nope"}},
		{"invalid clear_shot_on_save", players(6), nil, map[string]string{"clear_shot_on_save": "yes"}},
		{"zero killers", players(6), map[string]int{"killers": 0}, nil},
		{"negative polices", players(6), map[string]int{"killers": 1, "polices": -1}, nil},
		{"two doctors", players(6), map[string]int{"killers": 1, "doctors": 2}, nil},
		{"two snipers", players(6), map[string]int{"killers": 1, "snipers": 2}, nil},
		{"roles exceed players", players(8), map[string]int{"killers": 4, "polices": 4, "doctors": 1}, nil},
		{"zero sniper bullets", players(6), map[string]int{"killers": 1, "snipers": 1, "sniper_bullets": 0}, nil},
		{"bullets without sniper", players(6), map[string]int{"killers": 1, "snipers": 0, "sniper_bullets": 2}, nil},
		{"parity already holds at deal", players(4), map[string]int{"killers": 2, "polices": 0, "doctors": 0, "snipers": 0}, nil},
		{"kill_all_police already holds at deal", players(5), map[string]int{"killers": 1, "polices": 0, "doctors": 0, "snipers": 0}, map[string]string{"win_mode": "kill_all_police"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := killer3.New().NewGame(engine.GameConfig{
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
