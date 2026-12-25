// Package werewolf implements the standard 12-player "预女猎白" board:
// 4 wolves, seer, witch, hunter, idiot and 4 villagers.
//
// Phase flow (sheriff election is intentionally not modelled yet):
//
//	night -> announce -> [hunter_shoot] -> [last_words] -> speech -> vote
//	      -> [vote_pk | hunter_shoot | last_words] -> check_winner
//	      -> (night | finished)
//
// Bracketed phases depend on the round outcome: last words happen for
// first-night deaths and voted-out players; hunter_shoot fires when a hunter
// dies and was not poisoned; vote_pk fires on a tied vote (default tie_mode).
package werewolf

import "felix-room-ops-core/internal/engine"

const Name = "werewolf"

const (
	RoleWolf     engine.Role = "wolf"
	RoleSeer     engine.Role = "seer"
	RoleWitch    engine.Role = "witch"
	RoleHunter   engine.Role = "hunter"
	RoleIdiot    engine.Role = "idiot"
	RoleVillager engine.Role = "villager"
)

const (
	FactionWolf engine.Faction = "wolf"
	FactionGood engine.Faction = "good"
)

const (
	PhaseNight       engine.Phase = "night"
	PhaseAnnounce    engine.Phase = "announce"
	PhaseHunterShoot engine.Phase = "hunter_shoot"
	PhaseLastWords   engine.Phase = "last_words"
	PhaseSpeech      engine.Phase = "speech"
	PhaseVote        engine.Phase = "vote"
	PhaseVotePK      engine.Phase = "vote_pk"
	PhaseCheckWinner engine.Phase = "check_winner"
	PhaseFinished    engine.Phase = "finished"
)

const (
	ActionWolfKill    engine.ActionType = "wolf_kill"
	ActionSeerCheck   engine.ActionType = "seer_check"
	ActionWitchSave   engine.ActionType = "witch_save"
	ActionWitchPoison engine.ActionType = "witch_poison"
	ActionHunterShoot engine.ActionType = "hunter_shoot"
	ActionVote        engine.ActionType = "vote"
)

// Numeric settings accepted in engine.GameConfig.Settings. When "villagers"
// is omitted it is derived as the remaining seats.
const (
	SettingWolves    = "wolves"
	SettingSeers     = "seers"
	SettingWitches   = "witches"
	SettingHunters   = "hunters"
	SettingIdiots    = "idiots"
	SettingVillagers = "villagers"
)

// String options accepted in engine.GameConfig.Options.
const (
	OptionTieMode = "tie_mode"
)

const (
	TieModePK            = "pk"
	TieModeNoElimination = "no_elimination"
)

// RuleSet is the Werewolf implementation of engine.RuleSet.
type RuleSet struct{}

var _ engine.RuleSet = (*RuleSet)(nil)

func New() *RuleSet { return &RuleSet{} }

func (*RuleSet) Name() string { return Name }

// Preset12 returns the standard 预女猎白 board: 4 wolves, 1 seer, 1 witch,
// 1 hunter, 1 idiot and 4 villagers.
func Preset12() map[string]int {
	return map[string]int{
		SettingWolves:    4,
		SettingSeers:     1,
		SettingWitches:   1,
		SettingHunters:   1,
		SettingIdiots:    1,
		SettingVillagers: 4,
	}
}

type stateData struct {
	TieMode string

	// Per-night choices, cleared at every round boundary.
	WolfKills         map[string]string // wolfID -> targetID
	SeerChecks        map[string]string // seerID -> targetID
	WitchSaveTarget   string
	WitchPoisonTarget string

	// Per-night resolved, cleared at every round boundary.
	WolfTarget  string
	NightDeaths []string

	// Persistent across rounds.
	Checks         map[string]map[string]bool // seerID -> targetID -> isWolf
	AntidoteUsed   bool
	PoisonUsed     bool
	Poisoned       map[string]bool // died by poison this game (hunter cannot shoot)
	HunterShotUsed map[string]bool
	IdiotRevealed  map[string]bool

	// Per-round day state, cleared at every round boundary.
	Votes              map[string]string
	PKCandidates       []string
	VoteVictim         string
	LastRevealedIdiot  string
	HunterShotVictim   string
	PendingHunterID    string
	HunterShotTarget   string
	hunterCtx          engine.Phase // PhaseAnnounce or PhaseVote: origin of the pending shot
	LastWordsAfterVote bool
}
