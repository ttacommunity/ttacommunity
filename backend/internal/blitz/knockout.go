// The knockout after the Swiss rounds: the best seed meets the worst, in bracket order, and each later round pairs
// the winners of neighbouring matches until the final.
package blitz

import (
	"cmp"
	"errors"
	"slices"
)

// ErrBracket means a knockout round of a player count that is not a power of two, of at least two.
var ErrBracket = errors.New("a knockout round needs 2, 4, 8, 16 or 32 players")

// FirstKnockout pairs the knockout's first round from its players, best seed first: 1 v n, 2 v n-1 and so on,
// listed in bracket order so that neighbouring matches' winners meet next (for eight: 1-8, 4-5, 2-7, 3-6).
func FirstKnockout(seeded []int64) ([][2]int64, error) {
	if !powerOfTwo(len(seeded)) {
		return nil, ErrBracket
	}
	order := []int{1}
	for len(order) < len(seeded) {
		n := 2 * len(order)
		next := make([]int, 0, n)
		for _, s := range order {
			next = append(next, s, n+1-s)
		}
		order = next
	}
	pairs := make([][2]int64, 0, len(order)/2)
	for i := 0; i < len(order); i += 2 {
		pairs = append(pairs, [2]int64{seeded[order[i]-1], seeded[order[i+1]-1]})
	}
	return pairs, nil
}

// NextKnockout pairs the next knockout round from the winners of the one before, in its bracket order.
func NextKnockout(winners []int64) ([][2]int64, error) {
	if !powerOfTwo(len(winners)) {
		return nil, ErrBracket
	}
	pairs := make([][2]int64, 0, len(winners)/2)
	for i := 0; i < len(winners); i += 2 {
		pairs = append(pairs, [2]int64{winners[i], winners[i+1]})
	}
	return pairs, nil
}

// Winner returns who goes through from a match, and false when it has no winner: undecided, a draw or a double loss.
func Winner(m Played) (int64, bool) {
	switch m.Result {
	case WinA:
		return m.A, true
	case WinB:
		return m.B, true
	}
	return 0, false
}

// Loser returns who goes out of a match, and false when it has no winner.
func Loser(m Played) (int64, bool) {
	switch m.Result {
	case WinA:
		return m.B, true
	case WinB:
		return m.A, true
	}
	return 0, false
}

// Knockout is the knockout an edition's format gives it: its players, and whether it is a stepladder, in which the
// top seeds join in later rounds.
type Knockout struct {
	Size       int
	Stepladder bool
}

// stepladderIn is how many players are still in at each round of a stepladder of eight.
var stepladderIn = []int{8, 6, 4, 2}

// Rounds is how many rounds the knockout takes: 3 for 8 players, 4 as a stepladder, 0 for none.
func (k Knockout) Rounds() int {
	if k.Stepladder {
		return len(stepladderIn)
	}
	n := 0
	for size := k.Size; size > 1; size >>= 1 {
		n++
	}
	return n
}

// In is how many players are still in when round n of the knockout (from 1) starts, those sitting it out included;
// 1 after the final.
func (k Knockout) In(n int) int {
	switch {
	case n > k.Rounds():
		return 1
	case k.Stepladder:
		return stepladderIn[n-1]
	}
	return k.Size >> (n - 1)
}

// Joins is the knockout round (from 1) a seed plays first: in a stepladder, seeds 3 and 4 join in the second and 1
// and 2 in the third.
func (k Knockout) Joins(seed int) int {
	switch {
	case !k.Stepladder || seed > 4:
		return 1
	case seed > 2:
		return 2
	}
	return 3
}

// ErrStepladder means a stepladder round of the wrong number of players: it takes eight, and each round two winners.
var ErrStepladder = errors.New("a stepladder takes the top 8, and pairs each round from two winners")

// Seeded is a player with their knockout seed.
type Seeded struct {
	ID   int64
	Seed int
}

// FirstStepladder pairs a stepladder's first round from its eight players, best seed first: 5 v 8 and 6 v 7, then seeds
// 1 to 4 sitting it out, each paired with 0.
func FirstStepladder(seeded []int64) ([][2]int64, error) {
	if len(seeded) != 8 {
		return nil, ErrStepladder
	}
	return [][2]int64{{seeded[4], seeded[7]}, {seeded[5], seeded[6]}, {seeded[0], 0}, {seeded[1], 0}, {seeded[2], 0}, {seeded[3], 0}}, nil
}

// NextStepladder pairs a stepladder's next round from the last one's two winners and the seeds who sat it out: the two
// lowest of those join, the higher of them meeting pick, or the lowest seed left when pick is neither winner (0 for no
// choice made), and the other seed the other winner. The rest sit out again, paired with 0. With nobody left to join it is the
// final.
func NextStepladder(winners, rested []Seeded, pick int64) ([][2]int64, error) {
	if len(winners) != 2 || len(rested)%2 != 0 {
		return nil, ErrStepladder
	}
	bySeed := func(a, b Seeded) int { return cmp.Compare(a.Seed, b.Seed) }
	won, rest := slices.SortedFunc(slices.Values(winners), bySeed), slices.SortedFunc(slices.Values(rested), bySeed)
	if len(rest) == 0 {
		return [][2]int64{{won[0].ID, won[1].ID}}, nil
	}
	first, second := won[1].ID, won[0].ID
	if pick == second {
		first, second = second, first
	}
	n := len(rest) - 2
	pairs := [][2]int64{{rest[n].ID, first}, {rest[n+1].ID, second}}
	for _, r := range rest[:n] {
		pairs = append(pairs, [2]int64{r.ID, 0})
	}
	return pairs, nil
}

func powerOfTwo(n int) bool {
	return n >= 2 && n&(n-1) == 0
}
