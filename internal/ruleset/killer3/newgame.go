package killer3

import (
	"fmt"

	"felix-room-ops-core/internal/engine"
)

const minPlayers = 4

func roleFaction(role engine.Role) engine.Faction {
	switch role {
	case RoleKiller:
		return FactionKiller
	case RolePolice, RoleDoctor, RoleSniper, RoleCivilian:
		return FactionVillage
	}
	return ""
}

func validateHints(hints map[string]engine.PlayerHint) error {
	for id, h := range hints {
		switch h.Preference {
		case "", FactionKiller, FactionVillage:
		default:
			return fmt.Errorf("%w: hint for %q has invalid faction preference %q", engine.ErrInvalidConfig, id, h.Preference)
		}
		if h.PityRole != "" && roleFaction(h.PityRole) == "" {
			return fmt.Errorf("%w: hint for %q has invalid pity role %q", engine.ErrInvalidConfig, id, h.PityRole)
		}
	}
	return nil
}

func buildRolePool(killers, polices, doctors, snipers, n int) []engine.DealRole {
	pool := make([]engine.DealRole, 0, n)
	add := func(role engine.Role, count int) {
		for range count {
			pool = append(pool, engine.DealRole{Role: role, Faction: roleFaction(role)})
		}
	}
	add(RoleKiller, killers)
	add(RolePolice, polices)
	add(RoleDoctor, doctors)
	add(RoleSniper, snipers)
	add(RoleCivilian, n-killers-polices-doctors-snipers)
	return pool
}

func defaultCounts(n int) (killers, polices, doctors, snipers int) {
	// 9-player is the common demo board: no sniper, four civilians.
	if n == 9 {
		return 2, 2, 1, 0
	}
	killers = n / 4
	if killers < 1 {
		killers = 1
	}
	return killers, killers, 1, 1
}

func parseOptions(opts map[string]string) (winMode, tieMode string, clearShot bool, err error) {
	winMode = WinModeParity
	tieMode = TieModeNoElimination
	for k, v := range opts {
		switch k {
		case OptionWinMode:
			switch v {
			case WinModeParity, WinModeKillAllPolice, WinModeExterminate:
				winMode = v
			default:
				return "", "", false, fmt.Errorf("%w: invalid %s %q", engine.ErrInvalidConfig, k, v)
			}
		case OptionTieMode:
			switch v {
			case TieModeNoElimination, TieModePK:
				tieMode = v
			default:
				return "", "", false, fmt.Errorf("%w: invalid %s %q", engine.ErrInvalidConfig, k, v)
			}
		case OptionClearShotOnSave:
			switch v {
			case "true":
				clearShot = true
			case "false":
				clearShot = false
			default:
				return "", "", false, fmt.Errorf("%w: invalid %s %q", engine.ErrInvalidConfig, k, v)
			}
		default:
			return "", "", false, fmt.Errorf("%w: unknown option %q", engine.ErrInvalidConfig, k)
		}
	}
	return winMode, tieMode, clearShot, nil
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

	winMode, tieMode, clearShot, err := parseOptions(cfg.Options)
	if err != nil {
		return nil, err
	}
	if err := validateHints(cfg.Hints); err != nil {
		return nil, err
	}

	killers, polices, doctors, snipers := defaultCounts(n)
	sniperBullets := DefaultSniperBullets
	bulletsSet := false
	for k, v := range cfg.Settings {
		switch k {
		case SettingKillers:
			killers = v
		case SettingPolices:
			polices = v
		case SettingDoctors:
			doctors = v
		case SettingSnipers:
			snipers = v
		case SettingSniperBullets:
			sniperBullets = v
			bulletsSet = true
		default:
			return nil, fmt.Errorf("%w: unknown setting %q", engine.ErrInvalidConfig, k)
		}
	}

	if killers < 1 {
		return nil, fmt.Errorf("%w: killers must be >= 1, got %d", engine.ErrInvalidConfig, killers)
	}
	if polices < 0 {
		return nil, fmt.Errorf("%w: polices must be >= 0, got %d", engine.ErrInvalidConfig, polices)
	}
	if doctors < 0 || doctors > 1 {
		return nil, fmt.Errorf("%w: doctors must be 0 or 1, got %d", engine.ErrInvalidConfig, doctors)
	}
	if snipers < 0 || snipers > 1 {
		return nil, fmt.Errorf("%w: snipers must be 0 or 1, got %d", engine.ErrInvalidConfig, snipers)
	}
	special := killers + polices + doctors + snipers
	if special > n {
		return nil, fmt.Errorf("%w: roles (%d) exceed players (%d)", engine.ErrInvalidConfig, special, n)
	}
	if snipers == 0 {
		if bulletsSet {
			return nil, fmt.Errorf("%w: %s requires %s >= 1", engine.ErrInvalidConfig, SettingSniperBullets, SettingSnipers)
		}
		sniperBullets = 0
	} else if sniperBullets != UnlimitedBullets && sniperBullets < 1 {
		return nil, fmt.Errorf("%w: sniper bullets must be -1 or >= 1, got %d", engine.ErrInvalidConfig, sniperBullets)
	}

	pool := buildRolePool(killers, polices, doctors, snipers, n)
	roles, deal, err := engine.DealRoles(cfg.Players, pool, cfg.Hints, cfg.Seed)
	if err != nil {
		return nil, err
	}

	players := make([]*engine.Player, n)
	for i, id := range cfg.Players {
		players[i] = &engine.Player{ID: id, Seat: i, Role: roles[id], Alive: true}
	}

	// Reject boards whose win condition already holds before anyone acts,
	// e.g. 2 killers among 4 players under parity, or no police at all under
	// kill_all_police.
	if w, done := winnerOf(players, winMode); done {
		return nil, fmt.Errorf("%w: %s already holds at deal (winner=%s)", engine.ErrInvalidConfig, winMode, w)
	}

	state := &engine.State{
		RoomID:  cfg.RoomID,
		RuleSet: Name,
		Phase:   PhaseNight,
		Round:   1,
		Players: players,
		Deal:    deal,
		Data: &stateData{
			WinMode:           winMode,
			TieMode:           tieMode,
			ClearShotOnSave:   clearShot,
			NightKills:        map[string]string{},
			NightChecks:       map[string]string{},
			DoctorHeals:       map[string]string{},
			SniperShots:       map[string]string{},
			Votes:             map[string]string{},
			Checks:            map[string]bool{},
			EmptyShots:        map[string]int{},
			SniperBulletsLeft: sniperBullets,
		},
	}
	return state, nil
}
