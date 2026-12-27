package seeding_test

import (
	"errors"
	"slices"
	"testing"

	"ttacommunity/backend/internal/seeding"
)

func TestSeedsOrdersThePlayers(t *testing.T) {
	first, second := 1, 2
	ranks := []*int{nil, &second, nil, &first}
	lots := []float64{.4, .1, .3, .2}
	tests := []struct {
		order seeding.Order
		want  []int
	}{
		{seeding.ByRatings, []int{3, 1, 2, 0}},
		{seeding.ByLot, []int{1, 3, 2, 0}},
		{seeding.AsPasted, []int{0, 1, 2, 3}},
	}
	for _, tt := range tests {
		t.Run(string(tt.order), func(t *testing.T) {
			got, err := seeding.Seeds(tt.order, ranks, lots)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("Seeds = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
	if _, err := seeding.Seeds("luck", ranks, lots); !errors.Is(err, seeding.ErrOrder) {
		t.Errorf("an unknown order = %v, want ErrOrder", err)
	}
}

func TestGroupsDealsTheSeeds(t *testing.T) {
	// Lots that put each pair of players the other way round.
	lots := []float64{.2, .1, .4, .3, .6, .5, .8, .7}
	tests := []struct {
		name            string
		deal            seeding.Deal
		groups, players int
		want            []int
	}{
		{"a snake", seeding.Snake, 2, 8, []int{1, 2, 2, 1, 1, 2, 2, 1}},
		{"a snake of three rows", seeding.Snake, 2, 6, []int{1, 2, 2, 1, 1, 2}},
		{"a snake of twos", seeding.Snake, 4, 8, []int{1, 2, 3, 4, 4, 3, 2, 1}},
		{"pots by lot", seeding.Pots, 2, 8, []int{2, 1, 2, 1, 2, 1, 2, 1}},
		{"the best together", seeding.Together, 2, 8, []int{1, 1, 1, 1, 2, 2, 2, 2}},
		{"one group", seeding.Snake, 1, 3, []int{1, 1, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := seeding.Groups(tt.deal, tt.groups, lots[:tt.players])
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("Groups = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}

func TestRandomIsByLotAloneAndPotsKeepTheSeedsApart(t *testing.T) {
	// Seeds 7 and 8 have the first lots.
	lots := []float64{.3, .4, .5, .6, .7, .8, .1, .2}
	for deal, want := range map[seeding.Deal][]int{seeding.Random: {3, 4, 1, 2, 3, 4, 1, 2}, seeding.Pots: {1, 2, 3, 4, 3, 4, 1, 2}} {
		if got, err := seeding.Groups(deal, 4, lots); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s's groups = %v, %v, want %v", deal, got, err, want)
		}
	}
}

func TestGroupsRefusesPlayersWhoDoNotFillThem(t *testing.T) {
	tests := []struct {
		name            string
		deal            seeding.Deal
		groups, players int
	}{
		{"too few for even groups", seeding.Snake, 2, 7},
		{"groups of one", seeding.Snake, 4, 4},
		{"nobody", seeding.Snake, 2, 0},
		{"no group", seeding.Snake, 0, 4},
		{"an unknown deal", "luck", 2, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := seeding.Groups(tt.deal, tt.groups, make([]float64, tt.players)); !errors.Is(err, seeding.ErrDeal) {
				t.Errorf("Groups = %v, %v, want ErrDeal", got, err)
			}
		})
	}
}
