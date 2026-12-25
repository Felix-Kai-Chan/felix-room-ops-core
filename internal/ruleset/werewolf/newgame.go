package werewolf

import (
	"fmt"
	"slices"

	"felix-room-ops-core/internal/engine"
)

const minPlayers = 6

func roleFaction(role engine.Role) engine.Faction {
	switch role {
	case RoleWolf:
		return FactionWolf
	case RoleSeer, RoleWitch, RoleHunter, RoleIdiot, RoleVillager:
		return FactionGood
	}
	return ""
}

func validateHints(hints map[string]engine.PlayerHint) error {
	for id, h := range hints {
		switch h.Preference {
		case "", FactionWolf, FactionGood:
		default:
			return fmt.Errorf("%w: hint for %q has invalid faction preference %q", engine.ErrInvalidConfig, id, h.Preference)
		}
		if h.PityRole != "" && roleFaction(h.PityRole) == "" {
			return fmt.Errorf("%w: hint for %q has invalid pity role %q", engine.ErrInvalidConfig, id, h.PityRole)
		}
	}
	return nil
}

func buildRolePool(wolves, seers, witches, hunters, idiots, villagers int) []engine.DealRole {
	pool := make([]engine.DealRole, 0, wolves+seers+witches+hunters+idiots+villagers)
	add := func(role engine.Role, count int) {
		for range count {
			pool = append(pool, engine.DealRole{Role: role, Faction: roleFaction(role)})
		}
	}
	add(RoleWolf, wolves)
	add(RoleSeer, seers)
	add(RoleWitch, witches)
	add(RoleHunter, hunters)
	add(RoleIdiot, idiots)
	add(RoleVillager, villagers)
	return pool
}

func parseOptions(opts map[string]string) (tieMode string, err error) {
	tieMode = TieModePK
	for k, v := range opts {
		switch k {
		case OptionTieMode:
			if v != TieModePK && v != TieModeNoElimination {
				return "", fmt.Errorf("%w: invalid %s %q", engine.ErrInvalidConfig, k, v)
			}
			tieMode = v
		default:
			return "", fmt.Errorf("%w: unknown option %q", engine.ErrInvalidConfig, k)
		}
	}
	return tieMode, nil
}

// NewGame validates cfg, deals roles deterministically from cfg.Seed and
// returns a state in PhaseNight of round 1.
func (r *RuleSet) NewGame(cfg engine.GameConfig) (*engine.State, error) {
	n := len(cfg.Players)
	if n < minPlayers {
		return nil, fmt.Errorf("%w: need at least %d players, got %d", engine.ErrInvalidConfig, minPlayers, n)
	}
	seen := make(map[string]struct{}, n)
	for _, id := range cfg.Players {
		if id == "" {
			return nil, fmt.Errorf("%w: empty player id", engine.ErrInvalidConfig)
		}
		if _, dup := seen[id]; dup {
			return nil, fmt.Errorf("%w: duplicate player id %q", engine.ErrInvalidConfig, id)
		}
		seen[id] = struct{}{}
	}

	tieMode, err := parseOptions(cfg.Options)
	if err != nil {
		return nil, err
	}
	if err := validateHints(cfg.Hints); err != nil {
		return nil, err
	}

	wolves := n / 3
	if wolves < 1 {
		wolves = 1
	}
	seers, witches, hunters, idiots := 1, 1, 1, 1
	villagers := 0
	villagersSet := false

	for k, v := range cfg.Settings {
		switch k {
		case SettingWolves:
			wolves = v
		case SettingSeers:
			seers = v
		case SettingWitches:
			witches = v
		case SettingHunters:
			hunters = v
		case SettingIdiots:
			idiots = v
		case SettingVillagers:
			villagers = v
			villagersSet = true
		default:
			return nil, fmt.Errorf("%w: unknown setting %q", engine.ErrInvalidConfig, k)
		}
	}

	switch {
	case wolves < 1:
		return nil, fmt.Errorf("%w: wolves must be >= 1, got %d", engine.ErrInvalidConfig, wolves)
	case wolves >= n:
		return nil, fmt.Errorf("%w: need at least one good player, wolves=%d players=%d", engine.ErrInvalidConfig, wolves, n)
	case seers < 0:
		return nil, fmt.Errorf("%w: seers must be >= 0, got %d", engine.ErrInvalidConfig, seers)
	case witches < 0 || witches > 1:
		return nil, fmt.Errorf("%w: witches must be 0 or 1, got %d", engine.ErrInvalidConfig, witches)
	case hunters < 0 || hunters > 1:
		return nil, fmt.Errorf("%w: hunters must be 0 or 1, got %d", engine.ErrInvalidConfig, hunters)
	case idiots < 0 || idiots > 1:
		return nil, fmt.Errorf("%w: idiots must be 0 or 1, got %d", engine.ErrInvalidConfig, idiots)
	}

	special := wolves + seers + witches + hunters + idiots
	if villagersSet {
		if villagers < 0 {
			return nil, fmt.Errorf("%w: villagers must be >= 0, got %d", engine.ErrInvalidConfig, villagers)
		}
		if special+villagers != n {
			return nil, fmt.Errorf("%w: roles cover %d players, want %d", engine.ErrInvalidConfig, special+villagers, n)
		}
	} else {
		villagers = n - special
		if villagers < 0 {
			return nil, fmt.Errorf("%w: roles (%d) exceed players (%d)", engine.ErrInvalidConfig, special, n)
		}
	}

	pool := buildRolePool(wolves, seers, witches, hunters, idiots, villagers)
	roles, deal, err := engine.DealRoles(cfg.Players, pool, cfg.Hints, cfg.Seed)
	if err != nil {
		return nil, err
	}

	players := make([]*engine.Player, n)
	for i, id := range cfg.Players {
		players[i] = &engine.Player{ID: id, Seat: i, Role: roles[id], Alive: true}
	}

	return &engine.State{
		RoomID:  cfg.RoomID,
		RuleSet: Name,
		Phase:   PhaseNight,
		Round:   1,
		Players: players,
		Deal:    deal,
		Data: &stateData{
			TieMode:        tieMode,
			WolfKills:      map[string]string{},
			SeerChecks:     map[string]string{},
			Votes:          map[string]string{},
			Checks:         map[string]map[string]bool{},
			Poisoned:       map[string]bool{},
			HunterShotUsed: map[string]bool{},
			IdiotRevealed:  map[string]bool{},
		},
	}, nil
}

// helpers shared by Apply/Project stay close to the config parsing.

func isGod(role engine.Role) bool {
	return role == RoleSeer || role == RoleWitch || role == RoleHunter || role == RoleIdiot
}

func contains(list []string, id string) bool { return slices.Contains(list, id) }
