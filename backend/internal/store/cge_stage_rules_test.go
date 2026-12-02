// Unit tests of how CGE's stage settings and names are merged onto our stages: no database.
package store

import (
	"slices"
	"testing"
	"ttacommunity/backend/internal/cgeextract"
)

func TestMergeStageSettings(t *testing.T) {
	least := 50.0
	first := cgeextract.StageSettings{TimeoutPenalty: -1, IgnoreAI: true, Points: map[int][]float64{2: {1, 0}},
		EachPlays: map[int]int{2: 1}, Tiebreak2p: "winnerScore", WinnerScoreMinimum: &least}
	other := first
	other.TimeoutPenalty, other.EachPlays = -50, map[int]int{2: 2}
	alone := cgeextract.StageSettings{Points: map[int][]float64{3: {5, 2, 0}}}
	writes := mergeStageSettings([]foundStage{{id: 1, s: first}, {id: 2, s: alone}, {id: 1, s: other}})
	if len(writes) != 2 || writes[0].StageID != 1 || writes[1].StageID != 2 {
		t.Fatalf("writes = %+v, want stage 1 then 2, each once", writes)
	}
	if want := []string{"each_plays_2p", "timeout_penalty"}; !slices.Equal(writes[0].Disagree, want) {
		t.Errorf("stage 1 disagrees on %q, want %q, sorted", writes[0].Disagree, want)
	}
	if _, ok := writes[0].Settings["timeout_penalty"]; ok {
		t.Error("stage 1 writes a timeout penalty its CGE stages disagree on, want it left")
	}
	if got := writes[0].Settings["winner_score_minimum"]; got != 50.0 {
		t.Errorf("stage 1's winner score minimum = %v, want the 50 they agree on", got)
	}
	if got := writes[1].Settings["winner_score_minimum"]; got != nil || len(writes[1].Disagree) != 0 {
		t.Errorf("stage 2 = %+v, want none for no minimum and no disagreement", writes[1])
	}
}

func TestAgreedName(t *testing.T) {
	tests := []struct {
		name  string
		names []string
		want  any
	}{
		{"one name", []string{"Stage 1 of 2"}, "Stage 1 of 2"},
		{"the same name twice", []string{"Final", "Final"}, "Final"},
		{"names that differ", []string{"Stage 2 of 2", ""}, "none"},
		{"no name", []string{""}, "none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got any = "none"
			if n := agreedName(tt.names); n != nil {
				got = *n
			}
			if got != tt.want {
				t.Errorf("agreedName(%q) = %v, want %v", tt.names, got, tt.want)
			}
		})
	}
}
