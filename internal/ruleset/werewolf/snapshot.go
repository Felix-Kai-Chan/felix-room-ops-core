package werewolf

import (
	"encoding/json"
	"fmt"

	"felix-room-ops-core/internal/engine"
)

type snapPlayer struct {
	ID    string      `json:"id"`
	Seat  int         `json:"seat"`
	Role  engine.Role `json:"role"`
	Alive bool        `json:"alive"`
}

type snapData struct {
	TieMode            string                     `json:"tie_mode"`
	WolfKills          map[string]string          `json:"wolf_kills"`
	SeerChecks         map[string]string          `json:"seer_checks"`
	WitchSaveTarget    string                     `json:"witch_save_target"`
	WitchPoisonTarget  string                     `json:"witch_poison_target"`
	WolfTarget         string                     `json:"wolf_target"`
	NightDeaths        []string                   `json:"night_deaths"`
	Checks             map[string]map[string]bool `json:"checks"`
	AntidoteUsed       bool                       `json:"antidote_used"`
	PoisonUsed         bool                       `json:"poison_used"`
	Poisoned           map[string]bool            `json:"poisoned"`
	HunterShotUsed     map[string]bool            `json:"hunter_shot_used"`
	IdiotRevealed      map[string]bool            `json:"idiot_revealed"`
	Votes              map[string]string          `json:"votes"`
	PKCandidates       []string                   `json:"pk_candidates"`
	VoteVictim         string                     `json:"vote_victim"`
	LastRevealedIdiot  string                     `json:"last_revealed_idiot"`
	HunterShotVictim   string                     `json:"hunter_shot_victim"`
	PendingHunterID    string                     `json:"pending_hunter_id"`
	HunterShotTarget   string                     `json:"hunter_shot_target"`
	HunterCtx          engine.Phase               `json:"hunter_ctx"`
	LastWordsAfterVote bool                       `json:"last_words_after_vote"`
}

type snapState struct {
	RoomID       string       `json:"room_id"`
	RuleSet      string       `json:"rule_set"`
	Phase        engine.Phase `json:"phase"`
	Round        int          `json:"round"`
	Finished     bool         `json:"finished"`
	Winner       string       `json:"winner"`
	PityGranted  []string     `json:"pity_granted"`
	PityFallback []string     `json:"pity_fallback"`
	Players      []snapPlayer `json:"players"`
	Data         snapData     `json:"data"`
}

// Snapshot serializes the full authoritative state (including the ruleset
// extension data and Deal summary) for checkpoints.
func (r *RuleSet) Snapshot(s *engine.State) ([]byte, error) {
	d, ok := s.Data.(*stateData)
	if !ok {
		return nil, fmt.Errorf("werewolf: state carries no werewolf data")
	}
	snap := snapState{
		RoomID:       s.RoomID,
		RuleSet:      s.RuleSet,
		Phase:        s.Phase,
		Round:        s.Round,
		Finished:     s.Finished,
		Winner:       string(s.Winner),
		PityGranted:  s.Deal.PityGranted,
		PityFallback: s.Deal.PityFallback,
		Players:      make([]snapPlayer, len(s.Players)),
		Data: snapData{
			TieMode:            d.TieMode,
			WolfKills:          d.WolfKills,
			SeerChecks:         d.SeerChecks,
			WitchSaveTarget:    d.WitchSaveTarget,
			WitchPoisonTarget:  d.WitchPoisonTarget,
			WolfTarget:         d.WolfTarget,
			NightDeaths:        d.NightDeaths,
			Checks:             d.Checks,
			AntidoteUsed:       d.AntidoteUsed,
			PoisonUsed:         d.PoisonUsed,
			Poisoned:           d.Poisoned,
			HunterShotUsed:     d.HunterShotUsed,
			IdiotRevealed:      d.IdiotRevealed,
			Votes:              d.Votes,
			PKCandidates:       d.PKCandidates,
			VoteVictim:         d.VoteVictim,
			LastRevealedIdiot:  d.LastRevealedIdiot,
			HunterShotVictim:   d.HunterShotVictim,
			PendingHunterID:    d.PendingHunterID,
			HunterShotTarget:   d.HunterShotTarget,
			HunterCtx:          d.hunterCtx,
			LastWordsAfterVote: d.LastWordsAfterVote,
		},
	}
	for i, p := range s.Players {
		snap.Players[i] = snapPlayer{ID: p.ID, Seat: p.Seat, Role: p.Role, Alive: p.Alive}
	}
	return json.Marshal(snap)
}

// Restore rebuilds a state previously produced by Snapshot.
func (r *RuleSet) Restore(data []byte) (*engine.State, error) {
	var snap snapState
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("werewolf: restore snapshot: %w", err)
	}
	if snap.RuleSet != Name {
		return nil, fmt.Errorf("werewolf: snapshot belongs to ruleset %q", snap.RuleSet)
	}
	players := make([]*engine.Player, len(snap.Players))
	for i, p := range snap.Players {
		players[i] = &engine.Player{ID: p.ID, Seat: p.Seat, Role: p.Role, Alive: p.Alive}
	}
	checks := snap.Data.Checks
	if checks == nil {
		checks = map[string]map[string]bool{}
	}
	d := &stateData{
		TieMode:            snap.Data.TieMode,
		WolfKills:          normalizeMap(snap.Data.WolfKills),
		SeerChecks:         normalizeMap(snap.Data.SeerChecks),
		WitchSaveTarget:    snap.Data.WitchSaveTarget,
		WitchPoisonTarget:  snap.Data.WitchPoisonTarget,
		WolfTarget:         snap.Data.WolfTarget,
		NightDeaths:        snap.Data.NightDeaths,
		Checks:             checks,
		AntidoteUsed:       snap.Data.AntidoteUsed,
		PoisonUsed:         snap.Data.PoisonUsed,
		Poisoned:           normalizeMap(snap.Data.Poisoned),
		HunterShotUsed:     normalizeMap(snap.Data.HunterShotUsed),
		IdiotRevealed:      normalizeMap(snap.Data.IdiotRevealed),
		Votes:              normalizeMap(snap.Data.Votes),
		PKCandidates:       snap.Data.PKCandidates,
		VoteVictim:         snap.Data.VoteVictim,
		LastRevealedIdiot:  snap.Data.LastRevealedIdiot,
		HunterShotVictim:   snap.Data.HunterShotVictim,
		PendingHunterID:    snap.Data.PendingHunterID,
		HunterShotTarget:   snap.Data.HunterShotTarget,
		hunterCtx:          snap.Data.HunterCtx,
		LastWordsAfterVote: snap.Data.LastWordsAfterVote,
	}
	return &engine.State{
		RoomID:   snap.RoomID,
		RuleSet:  snap.RuleSet,
		Phase:    snap.Phase,
		Round:    snap.Round,
		Players:  players,
		Finished: snap.Finished,
		Winner:   engine.Faction(snap.Winner),
		Deal: engine.DealSummary{
			PityGranted:  snap.PityGranted,
			PityFallback: snap.PityFallback,
		},
		Data: d,
	}, nil
}

func normalizeMap[K comparable, V any](m map[K]V) map[K]V {
	if m == nil {
		return map[K]V{}
	}
	return m
}
