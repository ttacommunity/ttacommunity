package store

import (
	"maps"
	"testing"
)

func TestWhoIsEliminatedFromAKnockout(t *testing.T) {
	stage := func(season int64, label string, players ...int64) stagePlayed {
		return stagePlayed{Season: season, Label: label, Players: players}
	}
	labels := func(out map[int64]wentOut) map[int64]string {
		got := map[int64]string{}
		for p, o := range out {
			got[p] = o.Label
		}
		return got
	}
	for _, tt := range []struct {
		name    string
		at      []int64
		filling bool
		before  []stagePlayed
		want    map[int64]string
	}{
		{"by the last stage each was in", []int64{1}, false, []stagePlayed{stage(1, "Stage 1", 1, 2, 3, 4), stage(1, "Stage 2", 1, 2)},
			map[int64]string{2: "Stage 2", 3: "Stage 1", 4: "Stage 1"}},
		{"only since the knockout began, where new players came in", []int64{5}, false, []stagePlayed{stage(1, "Stage 1", 1, 2), stage(1, "Stage 2", 1, 5, 6), stage(1, "Stage 3", 5, 6)},
			map[int64]string{1: "Stage 2", 6: "Stage 3"}},
		{"nobody when players join between stages", []int64{1, 9}, false, []stagePlayed{stage(1, "Stage 1", 1, 2)}, map[int64]string{}},
		{"not from the season before", []int64{1}, false, []stagePlayed{stage(1, "Final", 1, 2, 3), stage(2, "Stage 1", 1, 2)}, map[int64]string{2: "Stage 1"}},
		{"nobody while the stage it is at has nobody", nil, false, []stagePlayed{stage(1, "Stage 1", 1, 2)}, map[int64]string{}},
		{"nobody yet from the last stage while the next one fills", []int64{1}, true, []stagePlayed{stage(1, "Stage 1", 1, 2, 3, 4), stage(1, "Stage 2", 1, 2)},
			map[int64]string{3: "Stage 1", 4: "Stage 1"}},
		{"nobody at the first stage", []int64{1}, false, nil, map[int64]string{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := labels(eliminatedBefore(tt.at, !tt.filling, tt.before)); !maps.Equal(got, tt.want) {
				t.Errorf("eliminated = %v, want %v", got, tt.want)
			}
		})
	}
}
