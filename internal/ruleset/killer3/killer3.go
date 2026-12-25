// Package killer3 implements Killer 3.0: killers, police, a doctor with
// empty-shot tracking, a bullet-limited sniper and civilians.
//
// Phase flow:
//
//	night -> announce -> [last_words] -> speech -> vote -> [vote_pk]
//	      -> [last_words] -> check_winner -> (night | finished)
//
// Bracketed phases are conditional: last words only happen for first-night
// deaths and for voted-out players; vote_pk only when tie_mode is "pk".
package killer3

import "felix-room-ops-core/internal/engine"

const Name = "killer3"

const (
	RoleKiller   engine.Role = "killer"
	RolePolice   engine.Role = "police"
	RoleDoctor   engine.Role = "doctor"
	RoleSniper   engine.Role = "sniper"
	RoleCivilian engine.Role = "civilian"
)

const (
	FactionKiller  engine.Faction = "killer"
	FactionVillage engine.Faction = "village"
)

const (
	PhaseNight       engine.Phase = "night"
	PhaseAnnounce    engine.Phase = "announce"
	PhaseLastWords   engine.Phase = "last_words"
	PhaseSpeech      engine.Phase = "speech"
	PhaseVote        engine.Phase = "vote"
	PhaseVotePK      engine.Phase = "vote_pk"
	PhaseCheckWinner engine.Phase = "check_winner"
	PhaseFinished    engine.Phase = "finished"
)

const (
	ActionNightKill   engine.ActionType = "night_kill"
	ActionPoliceCheck engine.ActionType = "police_check"
	ActionDoctorHeal  engine.ActionType = "doctor_heal"
	ActionSniperShoot engine.ActionType = "sniper_shoot"
	ActionVote        engine.ActionType = "vote"
)

// Numeric settings accepted in engine.GameConfig.Settings. Civilians are
// always the remaining seats and cannot be configured directly.
const (
	SettingKillers       = "killers"
	SettingPolices       = "polices"
	SettingDoctors       = "doctors"
	SettingSnipers       = "snipers"
	SettingSniperBullets = "sniper_bullets"
)

// String options accepted in engine.GameConfig.Options.
const (
	OptionWinMode         = "win_mode"
	OptionTieMode         = "tie_mode"
	OptionClearShotOnSave = "clear_shot_on_save"
)

const (
	// WinModeParity: killers win once alive killers >= alive good players.
	WinModeParity = "parity"
	// WinModeKillAllPolice: killers win once every police is dead.
	WinModeKillAllPolice = "kill_all_police"
	// WinModeExterminate: killers win once every good player is dead.
	WinModeExterminate = "exterminate"
)

const (
	// TieModeNoElimination: a tied vote is a peaceful day.
	TieModeNoElimination = "no_elimination"
	// TieModePK: tied top targets enter one runoff (vote_pk) with the same
	// candidates; a second tie means nobody is eliminated.
	TieModePK = "pk"
)

const (
	DefaultSniperBullets = 2
	// UnlimitedBullets lets the sniper shoot every night.
	UnlimitedBullets = -1
)

// RuleSet is the Killer 3.0 implementation of engine.RuleSet.
type RuleSet struct{}

var _ engine.RuleSet = (*RuleSet)(nil)

func New() *RuleSet { return &RuleSet{} }

func (*RuleSet) Name() string { return Name }

// Preset9 returns 2 killers, 2 polices, 1 doctor, no sniper (4 civilians left).
// 平民有 4 个，2v2 双神阵营对打才有足够长的逻辑线。
func Preset9() map[string]int {
	return map[string]int{
		SettingKillers: 2,
		SettingPolices: 2,
		SettingDoctors: 1,
		SettingSnipers: 0,
	}
}

// Preset12 returns 3 killers, 3 polices, 1 doctor, 1 sniper (4 civilians left).
func Preset12() map[string]int {
	return map[string]int{SettingKillers: 3, SettingPolices: 3, SettingDoctors: 1, SettingSnipers: 1}
}

// Preset16 returns the full 16-player board: 4 killers, 4 polices, 1 doctor,
// 1 sniper (6 civilians left).
func Preset16() map[string]int {
	return map[string]int{SettingKillers: 4, SettingPolices: 4, SettingDoctors: 1, SettingSnipers: 1}
}

// stateData is the Killer 3.0 extension stored in engine.State.Data.
type stateData struct {
	WinMode         string
	TieMode         string
	ClearShotOnSave bool

	// Per-round choices, cleared at every round boundary.
	NightKills  map[string]string // killerID -> targetID
	NightChecks map[string]string // policeID -> targetID
	DoctorHeals map[string]string // doctorID -> targetID
	SniperShots map[string]string // sniperID -> targetID
	Votes       map[string]string // voterID -> targetID

	// Per-round resolved results, cleared at every round boundary.
	NightDeaths        []string
	VoteVictim         string
	PKCandidates       []string
	LastWordsAfterVote bool

	// Persistent across rounds.
	Checks            map[string]bool // shared police intel: targetID -> isKiller
	EmptyShots        map[string]int  // playerID -> accumulated empty shots
	SniperBulletsLeft int             // -1 = unlimited
}
