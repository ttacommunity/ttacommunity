package blitz_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"ttacommunity/backend/internal/blitz"
)

// pairText lists pairs as "a-b" in order.
func pairText(pairs [][2]int64) []string {
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = fmt.Sprintf("%d-%d", p[0], p[1])
	}
	return out
}

func TestFirstKnockoutPairsTheBestWithTheWorstInBracketOrder(t *testing.T) {
	tests := []struct {
		name   string
		seeded []int64
		want   []string
	}{
		{"a final", []int64{11, 12}, []string{"11-12"}},
		{"quarter-finals", []int64{11, 12, 13, 14, 15, 16, 17, 18}, []string{"11-18", "14-15", "12-17", "13-16"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := blitz.FirstKnockout(tt.seeded)
			if err != nil {
				t.Fatalf("FirstKnockout(%v): %v", tt.seeded, err)
			}
			if !slices.Equal(pairText(got), tt.want) {
				t.Errorf("FirstKnockout(%v) = %v, want %v", tt.seeded, pairText(got), tt.want)
			}
		})
	}
}

func TestNextKnockoutPairsNeighbouringWinners(t *testing.T) {
	tests := []struct {
		name    string
		winners []int64
		want    []string
	}{
		{"the semi-finals' winners", []int64{14, 12}, []string{"14-12"}},
		{"the quarter-finals' winners, upsets and all", []int64{18, 14, 12, 16}, []string{"18-14", "12-16"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := blitz.NextKnockout(tt.winners)
			if err != nil {
				t.Fatalf("NextKnockout(%v): %v", tt.winners, err)
			}
			if !slices.Equal(pairText(got), tt.want) {
				t.Errorf("NextKnockout(%v) = %v, want %v", tt.winners, pairText(got), tt.want)
			}
		})
	}
}

func TestAKnockoutIsRefusedWithoutAPowerOfTwo(t *testing.T) {
	tests := []struct {
		name    string
		pair    func([]int64) ([][2]int64, error)
		players []int64
	}{
		{"a first round of nobody", blitz.FirstKnockout, nil},
		{"a first round of one", blitz.FirstKnockout, []int64{1}},
		{"a first round of six", blitz.FirstKnockout, []int64{1, 2, 3, 4, 5, 6}},
		{"a next round from the champion alone", blitz.NextKnockout, []int64{1}},
		{"a next round from three winners", blitz.NextKnockout, []int64{1, 2, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := tt.pair(tt.players); !errors.Is(err, blitz.ErrBracket) {
				t.Errorf("pairing %v = %v, %v; want ErrBracket", tt.players, got, err)
			}
		})
	}
}

func TestWinnerAndLoserNameWhoGoesThroughAndWhoGoesOut(t *testing.T) {
	tests := []struct {
		name          string
		result        blitz.Result
		winner, loser int64
		ok            bool
	}{
		{"a win for a", blitz.WinA, 1, 2, true},
		{"a win for b", blitz.WinB, 2, 1, true},
		{"a draw", blitz.Draw, 0, 0, false},
		{"no result", blitz.Undecided, 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := blitz.Played{A: 1, B: 2, Result: tt.result}
			if got, ok := blitz.Winner(m); got != tt.winner || ok != tt.ok {
				t.Errorf("Winner(%s) = %d, %v; want %d, %v", tt.result, got, ok, tt.winner, tt.ok)
			}
			if got, ok := blitz.Loser(m); got != tt.loser || ok != tt.ok {
				t.Errorf("Loser(%s) = %d, %v; want %d, %v", tt.result, got, ok, tt.loser, tt.ok)
			}
		})
	}
}

func TestKnockoutRoundsCountsTheRoundsToTheFinal(t *testing.T) {
	for _, tt := range []struct {
		k    blitz.Knockout
		want int
	}{{blitz.Knockout{}, 0}, {blitz.Knockout{Size: 2}, 1}, {blitz.Knockout{Size: 4}, 2}, {blitz.Knockout{Size: 8}, 3}, {blitz.Knockout{Size: 32}, 5}, {blitz.Knockout{Size: 8, Stepladder: true}, 4}} {
		if got := tt.k.Rounds(); got != tt.want {
			t.Errorf("%+v.Rounds() = %d, want %d", tt.k, got, tt.want)
		}
	}
}

func TestAStepladderKnockoutStartsWithTheLowerHalf(t *testing.T) {
	got, err := blitz.FirstStepladder([]int64{11, 12, 13, 14, 15, 16, 17, 18})
	want := [][2]int64{{15, 18}, {16, 17}, {11, 0}, {12, 0}, {13, 0}, {14, 0}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("FirstStepladder = %v, %v; want 5 v 8, 6 v 7 and byes for seeds 1 to 4: %v", got, err, want)
	}
	if _, err := blitz.FirstStepladder([]int64{11, 12, 13, 14}); !errors.Is(err, blitz.ErrStepladder) {
		t.Errorf("FirstStepladder of four = %v, want ErrStepladder", err)
	}
}

func TestNextStepladderBringsInTheNextTwoSeeds(t *testing.T) {
	s := func(seeds ...int) []blitz.Seeded {
		var out []blitz.Seeded
		for _, n := range seeds {
			out = append(out, blitz.Seeded{ID: int64(10 + n), Seed: n})
		}
		return out
	}
	tests := []struct {
		name            string
		winners, rested []blitz.Seeded
		pick            int64
		want            [][2]int64
		err             error
	}{
		{"seeds 3 and 4 join: 3 meets the lowest seed left", s(5, 7), s(1, 2, 3, 4), 0, [][2]int64{{13, 17}, {14, 15}, {11, 0}, {12, 0}}, nil},
		{"whichever match the lowest seed came from", s(8, 6), s(1, 2, 3, 4), 0, [][2]int64{{13, 18}, {14, 16}, {11, 0}, {12, 0}}, nil},
		{"seeds 1 and 2 join: 1 meets the lowest seed left", s(3, 5), s(1, 2), 0, [][2]int64{{11, 15}, {12, 13}}, nil},
		{"seed 3 chose the other winner", s(5, 7), s(1, 2, 3, 4), 15, [][2]int64{{13, 15}, {14, 17}, {11, 0}, {12, 0}}, nil},
		{"seed 1 chose seed 3", s(3, 5), s(1, 2), 13, [][2]int64{{11, 13}, {12, 15}}, nil},
		{"a choice who is no longer a winner counts for nothing", s(5, 7), s(1, 2, 3, 4), 18, [][2]int64{{13, 17}, {14, 15}, {11, 0}, {12, 0}}, nil},
		{"the final, the higher seed first", s(4, 2), nil, 0, [][2]int64{{12, 14}}, nil},
		{"a winner missing", s(3), s(1, 2), 0, nil, blitz.ErrStepladder},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := blitz.NextStepladder(tt.winners, tt.rested, tt.pick)
			if !errors.Is(err, tt.err) || !slices.Equal(got, tt.want) {
				t.Errorf("NextStepladder = %v, %v; want %v, %v", got, err, tt.want, tt.err)
			}
		})
	}
}
