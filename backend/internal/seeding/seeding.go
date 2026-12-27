// Package seeding orders a tournament's players into seeds and deals the seeds into groups.
package seeding

import (
	"cmp"
	"errors"
	"slices"
)

// Order is what orders the seeds.
type Order string

// The orders: the official ratings, players with no rank after the rest by lot; a lot; and as the names were given.
const (
	ByRatings Order = "ratings"
	ByLot     Order = "random"
	AsPasted  Order = "pasted"
)

// Deal is how seeds are dealt into groups.
type Deal string

// The deals: a snake (1 to 8 forward, 9 to 16 back); pots of as many players as there are groups, best first, each
// group taking one of each pot by lot; the best together in group 1; and all by lot.
const (
	Snake    Deal = "snake"
	Pots     Deal = "pots"
	Together Deal = "together"
	Random   Deal = "random"
)

// ErrOrder means an unknown order.
var ErrOrder = errors.New("an unknown order")

// ErrDeal means players who do not fill groups of two or more, or an unknown deal.
var ErrDeal = errors.New("the players must fill groups of two or more, by a known deal")

// Seeds returns the players, each by their place in ranks, in seeding order. A player's rank is nil for none, and lots
// holds each player's lot.
func Seeds(order Order, ranks []*int, lots []float64) ([]int, error) {
	seeds := upTo(len(ranks))
	byLot := func(a, b int) int { return cmp.Compare(lots[a], lots[b]) }
	switch order {
	case AsPasted:
	case ByLot:
		slices.SortStableFunc(seeds, byLot)
	case ByRatings:
		slices.SortStableFunc(seeds, func(a, b int) int {
			switch ra, rb := ranks[a], ranks[b]; {
			case ra == nil && rb == nil:
				return byLot(a, b)
			case ra == nil:
				return 1
			case rb == nil:
				return -1
			default:
				return cmp.Compare(*ra, *rb)
			}
		})
	default:
		return nil, ErrOrder
	}
	return seeds, nil
}

// Groups deals as many seeds as there are lots, best first, into groups, and returns each seed's group from 1.
func Groups(deal Deal, groups int, lots []float64) ([]int, error) {
	if groups < 1 || len(lots) < 2*groups || len(lots)%groups != 0 {
		return nil, ErrDeal
	}
	dealt := upTo(len(lots))
	byLot := func(a, b int) int { return cmp.Compare(lots[a], lots[b]) }
	switch deal {
	case Snake, Together:
	case Pots:
		for pot := range slices.Chunk(dealt, groups) {
			slices.SortStableFunc(pot, byLot)
		}
	case Random:
		slices.SortStableFunc(dealt, byLot)
	default:
		return nil, ErrDeal
	}
	group := make([]int, len(lots))
	for i, seed := range dealt {
		row, at := i/groups, i%groups
		switch {
		case deal == Snake && row%2 == 1:
			at = groups - 1 - at
		case deal == Together:
			at = i / (len(lots) / groups)
		}
		group[seed] = at + 1
	}
	return group, nil
}

// upTo returns 0 to n-1.
func upTo(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}
