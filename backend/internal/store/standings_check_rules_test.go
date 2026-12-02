// Unit tests of how a standings check names a difference and counts each stage: no database.
package store

import "testing"

func TestDifferenceKind(t *testing.T) {
	first, second := Places{P2: []int{1, 0}}, Places{P2: []int{0, 1}}
	tests := []struct {
		name                    string
		onCGE, held, otherGames bool
		cge, ours               Places
		timeout                 bool
		want                    string
	}{
		{"agree", true, true, false, first, first, false, ""},
		{"agree after a timeout", true, true, false, first, first, true, ""},
		{"we hold none", true, false, true, first, Places{}, false, DiffNotHeld},
		{"CGE lacks them", false, true, true, Places{}, first, false, DiffNotOnCGE},
		{"other games", true, true, true, first, second, false, DiffGames},
		{"other places", true, true, false, first, second, false, DiffPlaces},
		{"other places after a timeout", true, true, false, first, second, true, DiffPlacesTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := differenceKind(tt.onCGE, tt.held, tt.otherGames, tt.cge, tt.ours, tt.timeout); got != tt.want {
				t.Errorf("differenceKind = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAddCheckRow(t *testing.T) {
	var stages []StageCheck
	for _, r := range []checkRow{
		{tournament: 21, season: 7, name: "Bronze", user: 1, player: "ann", onCGE: true, held: true, cgeGames: 1, heldGames: 1, heldPlayed: 1},
		{tournament: 21, season: 7, name: "Bronze", user: 2, player: "bob", onCGE: true, held: true, cgeGames: 2, heldGames: 1, heldPlayed: 1, cgePoints: 4},
		{tournament: 21, season: 7, name: "Bronze", user: 3, player: "cy", onCGE: true, held: true, cgeGames: 2, heldGames: 3, heldPlayed: 2},
		{tournament: 19, season: 3, name: "Gold", user: 1, player: "ann", onCGE: true, held: true},
	} {
		stages = addCheckRow(stages, r)
	}
	if len(stages) != 2 || stages[0].Players != 3 || stages[0].Agree != 2 || stages[1].Players != 1 || stages[1].Agree != 1 {
		t.Fatalf("stages = %+v, want 21/7 with 3 players, 2 agreeing (cy's unplayed game counts as CGE counts it), and 19/3 with 1", stages)
	}
	d := stages[0].Differences[0]
	if d.Player != "bob" || d.Kind != DiffGames || d.CGEGames != 2 || d.HeldGames != 1 || d.HeldNeverPlayed != 0 || d.CGEPoints != 4 {
		t.Errorf("difference = %+v, want bob's other games with both sides", d)
	}
}
