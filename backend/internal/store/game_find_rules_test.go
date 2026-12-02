// Unit tests of how a game found to change, and a season's groups, are put together from what was read: no database.
package store

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSeatEntries(t *testing.T) {
	got := seatEntries([]string{"ann", "bob"}, []int{1, 2}, []string{"finished", "resigned"}, []float64{120, 0})
	want := []GameSeatEntry{{Player: "ann", Place: 1, Outcome: "finished", Score: 120}, {Player: "bob", Place: 2, Outcome: "resigned"}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("seats (-want +got):\n%s", diff)
	}
}

func TestAddSeasonGroup(t *testing.T) {
	var out []SeasonStage
	last := int64(0)
	for _, r := range []struct {
		stage int64
		label string
		g     SeasonGroup
	}{
		{1, "Stage 1", SeasonGroup{ID: 10, Name: "Group 1"}},
		{1, "Stage 1", SeasonGroup{ID: 11, Name: "Group 2"}},
		{2, "Final", SeasonGroup{ID: 20, Name: "Final"}},
	} {
		out, last = addSeasonGroup(out, last, r.stage, r.label, r.g)
	}
	if len(out) != 2 || out[0].Label != "Stage 1" || len(out[0].Groups) != 2 || out[1].Label != "Final" || out[1].Groups[0].ID != 20 {
		t.Errorf("stages = %+v, want Stage 1 with two groups, then Final", out)
	}
}
