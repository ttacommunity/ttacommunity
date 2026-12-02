// Unit tests of the win-chance readers' checks and tallies over what was read: no database.
package store

import (
	"errors"
	"slices"
	"testing"
)

func TestWinChanceTable(t *testing.T) {
	for n, want := range map[int]bool{0: false, 1: false, 2: true, 3: true, 4: true, 5: false} {
		if got := winChanceTable(n); got != want {
			t.Errorf("winChanceTable(%d) = %v, want %v", n, got, want)
		}
	}
}

func TestCheckWinChanceInputs(t *testing.T) {
	tests := []struct {
		name   string
		format int
		in     WinChanceInputs
		want   error
	}{
		{"two players need no exponents", 2, WinChanceInputs{SeatOffsets: []float64{0.04, -0.04}}, nil},
		{"three players with exponents", 3, WinChanceInputs{Exponents: []float64{1.2, 0.77}}, nil},
		{"three players without", 3, WinChanceInputs{}, ErrNoWinChance},
		{"four players without", 4, WinChanceInputs{}, ErrNoWinChance},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkWinChanceInputs(tt.format, tt.in); !errors.Is(err, tt.want) {
				t.Errorf("checkWinChanceInputs = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestTallySharedGames(t *testing.T) {
	out := SharedGames{Players: []SharedPlayerStats{{Name: "ann", Places: make([]int, 2)}, {Name: "bob", Places: make([]int, 2)}}}
	seats := []sharedSeat{
		{game: 1, tableSize: 2, idx: 1, place: 1}, {game: 1, tableSize: 2, idx: 2, place: 2},
		{game: 2, tableSize: 2, idx: 1, place: 2}, {game: 2, tableSize: 2, idx: 2, place: 1},
		{game: 3, tableSize: 3, idx: 1, place: 1}, {game: 3, tableSize: 3, idx: 2, place: 3},
		{game: 4, tableSize: 2, idx: 1, place: 0},
	}
	got := tallySharedGames(out, seats)
	if got.TotalGames != 4 || got.FormatGames != 3 {
		t.Errorf("games = %d in all, %d at two; want 4 and 3", got.TotalGames, got.FormatGames)
	}
	if ann := got.Players[0]; ann.Games != 3 || !slices.Equal(ann.Places, []int{1, 1}) {
		t.Errorf("ann = %+v, want 3 two-player games, first once and second once, a place of 0 not counted", ann)
	}
	if bob := got.Players[1]; bob.Games != 2 || !slices.Equal(bob.Places, []int{1, 1}) {
		t.Errorf("bob = %+v, want 2 two-player games, the three-player one left out", bob)
	}
}

func TestFormsByIndex(t *testing.T) {
	got := formsByIndex(3, []indexedForm{{idx: 2, form: PlayerForm{Sum: 1.5, Weight: 3}}, {idx: 0, form: PlayerForm{Sum: -1, Weight: 2}}, {idx: 7}, {idx: -1}})
	want := []PlayerForm{{Sum: -1, Weight: 2}, {}, {Sum: 1.5, Weight: 3}}
	if !slices.Equal(got, want) {
		t.Errorf("formsByIndex = %+v, want %+v: each by its player's index, none outside them", got, want)
	}
}
