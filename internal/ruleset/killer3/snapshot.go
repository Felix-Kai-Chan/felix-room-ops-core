package killer3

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
	WinMode            string            `json:"win_mode"`
	TieMode            string            `json:"tie_mode"`
	ClearShotOnSave    bool              `json:"clear_shot_on_save"`
	NightKills         map[string]string `json:"night_kills"`
	NightChecks        map[string]string `json:"night_checks"`
	DoctorHeals        map[string]string `json:"doctor_heals"`
	SniperShots        map[string]string `json:"sniper_shots"`
	Votes              map[string]string `json:"votes"`
	NightDeaths        []string          `json:"night_deaths"`
	VoteVictim         string            `json:"vote_victim"`
	PKCandidates       []string          `json:"pk_candidates"`
	LastWordsAfterVote bool              `json:"last_words_after_vote"`
	Checks             map[string]bool   `json:"checks"`
	EmptyShots         map[string]int    `json:"empty_shots"`
	SniperBulletsLeft  int               `json:"sniper_bullets_left"`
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
		return nil, fmt.Errorf("killer3: state carries no killer3 data")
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
			WinMode:            d.WinMode,
			TieMode:            d.TieMode,
			ClearShotOnSave:    d.ClearShotOnSave,
			NightKills:         d.NightKills,
			NightChecks:        d.NightChecks,
			DoctorHeals:        d.DoctorHeals,
			SniperShots:        d.SniperShots,
			Votes:              d.Votes,
			NightDeaths:        d.NightDeaths,
			VoteVictim:         d.VoteVictim,
			PKCandidates:       d.PKCandidates,
			LastWordsAfterVote: d.LastWordsAfterVote,
			Checks:             d.Checks,
			EmptyShots:         d.EmptyShots,
			SniperBulletsLeft:  d.SniperBulletsLeft,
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
		return nil, fmt.Errorf("killer3: restore snapshot: %w", err)
	}
	if snap.RuleSet != Name {
		return nil, fmt.Errorf("killer3: snapshot belongs to ruleset %q", snap.RuleSet)
	}
	players := make([]*engine.Player, len(snap.Players))
	for i, p := range snap.Players {
		players[i] = &engine.Player{ID: p.ID, Seat: p.Seat, Role: p.Role, Alive: p.Alive}
	}
	d := &stateData{
		WinMode:            snap.Data.WinMode,
		TieMode:            snap.Data.TieMode,
		ClearShotOnSave:    snap.Data.ClearShotOnSave,
		NightKills:         normalizeMap(snap.Data.NightKills),
		NightChecks:        normalizeMap(snap.Data.NightChecks),
		DoctorHeals:        normalizeMap(snap.Data.DoctorHeals),
		SniperShots:        normalizeMap(snap.Data.SniperShots),
		Votes:              normalizeMap(snap.Data.Votes),
		NightDeaths:        snap.Data.NightDeaths,
		VoteVictim:         snap.Data.VoteVictim,
		PKCandidates:       snap.Data.PKCandidates,
		LastWordsAfterVote: snap.Data.LastWordsAfterVote,
		Checks:             normalizeMap(snap.Data.Checks),
		EmptyShots:         normalizeMap(snap.Data.EmptyShots),
		SniperBulletsLeft:  snap.Data.SniperBulletsLeft,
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
