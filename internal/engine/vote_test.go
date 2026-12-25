package engine_test

import (
	"reflect"
	"testing"

	"felix-room-ops-core/internal/engine"
)

func TestTallyChoices(t *testing.T) {
	tests := []struct {
		name      string
		choices   map[string]string
		valid     func(string) bool
		wantTop   []string
		wantCount map[string]int
	}{
		{
			name:      "unique winner",
			choices:   map[string]string{"a": "x", "b": "x", "c": "y"},
			wantTop:   []string{"x"},
			wantCount: map[string]int{"x": 2, "y": 1},
		},
		{
			name:      "tie sorted by id",
			choices:   map[string]string{"a": "z", "b": "y"},
			wantTop:   []string{"y", "z"},
			wantCount: map[string]int{"y": 1, "z": 1},
		},
		{
			name:      "empty",
			choices:   nil,
			wantTop:   nil,
			wantCount: map[string]int{},
		},
		{
			name:      "invalid targets ignored",
			choices:   map[string]string{"a": "x", "b": "dead", "c": "x"},
			valid:     func(id string) bool { return id != "dead" },
			wantTop:   []string{"x"},
			wantCount: map[string]int{"x": 2},
		},
		{
			name:      "all invalid",
			choices:   map[string]string{"a": "dead"},
			valid:     func(string) bool { return false },
			wantTop:   nil,
			wantCount: map[string]int{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := engine.TallyChoices(tt.choices, tt.valid)
			if !reflect.DeepEqual(got.Top, tt.wantTop) {
				t.Fatalf("Top = %v, want %v", got.Top, tt.wantTop)
			}
			if !reflect.DeepEqual(got.Counts, tt.wantCount) {
				t.Fatalf("Counts = %v, want %v", got.Counts, tt.wantCount)
			}
		})
	}
}

func TestVoteTallyHelpers(t *testing.T) {
	unique := engine.TallyChoices(map[string]string{"a": "x", "b": "x"}, nil)
	if unique.UniqueTarget() != "x" || unique.Tied() {
		t.Fatalf("unique tally: target=%q tied=%v", unique.UniqueTarget(), unique.Tied())
	}

	tie := engine.TallyChoices(map[string]string{"a": "x", "b": "y"}, nil)
	if tie.UniqueTarget() != "" || !tie.Tied() {
		t.Fatalf("tie tally: target=%q tied=%v", tie.UniqueTarget(), tie.Tied())
	}

	none := engine.TallyChoices(nil, nil)
	if none.UniqueTarget() != "" || none.Tied() {
		t.Fatalf("empty tally: target=%q tied=%v", none.UniqueTarget(), none.Tied())
	}
}
