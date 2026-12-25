package engine

import "sort"

// VoteTally summarizes a voter -> target choice map. It is shared by every
// ruleset that resolves night kills, police checks or daytime votes with the
// same "highest count wins, tie means no unique winner" semantics.
type VoteTally struct {
	// Top lists every target sharing the highest positive count, sorted by
	// target ID. Exactly one element means a unique winner; several elements
	// mean a tie; empty means no valid choice at all.
	Top    []string
	Counts map[string]int
}

// TallyChoices counts choices per target. Callers are responsible for
// filtering out dead/ineligible voters before calling. Targets rejected by
// valid (may be nil) are ignored.
func TallyChoices(choices map[string]string, valid func(targetID string) bool) VoteTally {
	counts := make(map[string]int, len(choices))
	for _, target := range choices {
		if valid != nil && !valid(target) {
			continue
		}
		counts[target]++
	}

	t := VoteTally{Counts: counts}
	best := 0
	for target, c := range counts {
		switch {
		case c > best:
			best = c
			t.Top = append(t.Top[:0], target)
		case c == best:
			t.Top = append(t.Top, target)
		}
	}
	sort.Strings(t.Top)
	return t
}

// UniqueTarget returns the single most-chosen target, or "" when nobody was
// chosen or the top is tied.
func (t VoteTally) UniqueTarget() string {
	if len(t.Top) == 1 {
		return t.Top[0]
	}
	return ""
}

// Tied reports whether the top vote is shared by two or more targets.
func (t VoteTally) Tied() bool { return len(t.Top) > 1 }
