// Package winchance computes deterministic 2- to 4-player finishing-place probabilities
// and RD-driven uncertainty bands from Glicko-2 ratings, seat offsets and per-place exponents
// using Gauss-Hermite quadrature over a Plackett-Luce model (Lo and Bacon-Shone's form).
package winchance

import (
	"errors"
	"math"
	"slices"
)

const (
	// GlickoScale converts between display ratings and Glicko-2 mu/phi units.
	GlickoScale = 173.7178
	// DefaultRating is the Glicko-2 unrated starting rating.
	DefaultRating = 1500.0
	// DefaultRD is the Glicko-2 unrated starting rating deviation.
	DefaultRD = 350.0
)

// Player is one seat's Glicko-2 rating and rating deviation.
type Player struct {
	Rating float64
	RD     float64
}

// PlaceProb is one player's probability and uncertainty (standard deviation across
// the players' rating distributions) for finishing in Place (1-indexed).
type PlaceProb struct {
	Place  int
	Chance float64
	SD     float64
}

// PlayerResult holds one player's finishing-place distribution.
type PlayerResult struct {
	Places []PlaceProb
}

// TableResult holds the table's place distributions both with random/unknown seating
// and with players seated in the order provided.
type TableResult struct {
	SeatsUnknown []PlayerResult
	SeatsOrdered []PlayerResult
	// LikelyUnknown and LikelyOrdered are the single most likely finishing order, seats unknown and as given.
	LikelyUnknown Order
	LikelyOrdered Order
}

// Order is a finishing order, players by index from first place, and its chance.
type Order struct {
	Players []int
	Chance  float64
}

// 5-point Gauss-Hermite quadrature nodes (scaled by sqrt(2)) and weights (divided by sqrt(pi))
// for integrating against the standard normal N(0, 1).
var (
	ghNodes = [5]float64{
		-2.0201828704560856 * math.Sqrt2,
		-0.9585724646138185 * math.Sqrt2,
		0.0,
		0.9585724646138185 * math.Sqrt2,
		2.0201828704560856 * math.Sqrt2,
	}
	ghWeights = [5]float64{
		0.019953242059045913 / math.SqrtPi,
		0.39361932315224116 / math.SqrtPi,
		0.9453087204829419 / math.SqrtPi,
		0.39361932315224116 / math.SqrtPi,
		0.019953242059045913 / math.SqrtPi,
	}
)

// Compute returns place probabilities and RD-driven standard deviations for 2 to 4 players.
// seatOffsets (in Glicko-2 mu units) may be nil/empty for equal seats, or have len(players).
// exponents sharpen (above 1) or blunt (below 1) each place's choice but the last's: nil/empty for
// plain Plackett-Luce, or len(players)-1 positive numbers.
func Compute(players []Player, seatOffsets, exponents []float64) (TableResult, error) {
	n := len(players)
	if n < 2 || n > 4 {
		return TableResult{}, errors.New("winchance requires between 2 and 4 players")
	}
	offsets := make([]float64, n)
	if len(seatOffsets) != 0 {
		if len(seatOffsets) != n {
			return TableResult{}, errors.New("seat offsets length must match player count")
		}
		copy(offsets, seatOffsets)
	}
	lambda := make([]float64, n-1)
	for k := range lambda {
		lambda[k] = 1
	}
	if len(exponents) != 0 {
		if len(exponents) != n-1 {
			return TableResult{}, errors.New("exponents length must be one less than the player count")
		}
		for k, e := range exponents {
			if !(e > 0) || math.IsInf(e, 0) {
				return TableResult{}, errors.New("exponents must be positive numbers")
			}
			lambda[k] = e
		}
	}

	mu := make([]float64, n)
	phi := make([]float64, n)
	for i, p := range players {
		mu[i] = (p.Rating - DefaultRating) / GlickoScale
		rd := p.RD
		if rd < 0 {
			rd = 0
		}
		phi[i] = rd / GlickoScale
	}

	hasOffsets := false
	for _, o := range offsets {
		if math.Abs(o) > 1e-12 {
			hasOffsets = true
			break
		}
	}

	perms := permutations(n)
	orderedMean := make([][]float64, n)
	orderedM2 := make([][]float64, n)
	unknownMean := make([][]float64, n)
	unknownM2 := make([][]float64, n)
	for i := range n {
		orderedMean[i] = make([]float64, n)
		orderedM2[i] = make([]float64, n)
		unknownMean[i] = make([]float64, n)
		unknownM2[i] = make([]float64, n)
	}

	baseStrength := make([]float64, n)
	seatedStrength := make([]float64, n)
	pOrd := make([][]float64, n)
	pUnk := make([][]float64, n)
	pTmp := make([][]float64, n)
	for i := range n {
		pOrd[i] = make([]float64, n)
		pUnk[i] = make([]float64, n)
		pTmp[i] = make([]float64, n)
	}

	orderedOrders := make([]float64, len(perms))
	unknownOrders := make([]float64, len(perms))
	oTmp := make([]float64, len(perms))

	var walk func(idx int, weight float64)
	walk = func(idx int, weight float64) {
		if idx == n {
			for i := range n {
				seatedStrength[i] = baseStrength[i] + offsets[i]
			}
			plackettLuce(seatedStrength, lambda, perms, pOrd, oTmp)
			accumulate(orderedMean, orderedM2, pOrd, weight)
			addScaled(orderedOrders, oTmp, weight)

			if !hasOffsets {
				accumulate(unknownMean, unknownM2, pOrd, weight)
				addScaled(unknownOrders, oTmp, weight)
				return
			}
			clearMatrix(pUnk)
			inv := 1.0 / float64(len(perms))
			for _, perm := range perms {
				for i := range n {
					seatedStrength[i] = baseStrength[i] + offsets[perm[i]]
				}
				plackettLuce(seatedStrength, lambda, perms, pTmp, oTmp)
				addScaled(unknownOrders, oTmp, weight*inv)
				for i := range n {
					for r := range n {
						pUnk[i][r] += pTmp[i][r] * inv
					}
				}
			}
			accumulate(unknownMean, unknownM2, pUnk, weight)
			return
		}
		for k := range ghNodes {
			baseStrength[idx] = mu[idx] + phi[idx]*ghNodes[k]
			walk(idx+1, weight*ghWeights[k])
		}
	}
	walk(0, 1.0)

	return TableResult{
		SeatsUnknown:  buildResults(unknownMean, unknownM2),
		SeatsOrdered:  buildResults(orderedMean, orderedM2),
		LikelyUnknown: likeliest(perms, unknownOrders),
		LikelyOrdered: likeliest(perms, orderedOrders),
	}, nil
}

// addScaled adds w times each of from to sum.
func addScaled(sum, from []float64, w float64) {
	for i, v := range from {
		sum[i] += w * v
	}
}

// likeliest is the order of perms with the biggest chance, the first such on a tie.
func likeliest(perms [][]int, chances []float64) Order {
	best := 0
	for i, c := range chances {
		if c > chances[best] {
			best = i
		}
	}
	return Order{Players: slices.Clone(perms[best]), Chance: clamp01(chances[best])}
}

func accumulate(mean, m2, p [][]float64, w float64) {
	for i := range p {
		for r, v := range p[i] {
			mean[i][r] += w * v
			m2[i][r] += w * v * v
		}
	}
}

func clearMatrix(m [][]float64) {
	for i := range m {
		clear(m[i])
	}
}

func buildResults(mean, m2 [][]float64) []PlayerResult {
	n := len(mean)
	out := make([]PlayerResult, n)
	for i := range n {
		places := make([]PlaceProb, n)
		for r := range n {
			c := clamp01(mean[i][r])
			variance := m2[i][r] - c*c
			if variance < 0 {
				variance = 0
			}
			places[r] = PlaceProb{
				Place:  r + 1,
				Chance: c,
				SD:     math.Sqrt(variance),
			}
		}
		out[i] = PlayerResult{Places: places}
	}
	return out
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// plackettLuce fills out[player][place] with exact finishing-place probabilities for the
// log-strength vector s, each place's choice among those left sharpened by lambda[place],
// and orders[i] with the chance of the finishing order perms[i].
func plackettLuce(s, lambda []float64, perms [][]int, out [][]float64, orders []float64) {
	clearMatrix(out)
	n := len(s)
	maxS := s[0]
	for _, v := range s[1:] {
		if v > maxS {
			maxS = v
		}
	}
	var w [3][4]float64
	for k, l := range lambda {
		for i := range n {
			w[k][i] = math.Exp(l * (s[i] - maxS))
		}
	}
	for pi, perm := range perms {
		prob := 1.0
		for r := range lambda {
			rem := 0.0
			for _, q := range perm[r:] {
				rem += w[r][q]
			}
			prob *= w[r][perm[r]] / rem
		}
		orders[pi] = prob
		for r, p := range perm {
			out[p][r] += prob
		}
	}
}

func permutations(n int) [][]int {
	var res [][]int
	cur := make([]int, n)
	for i := range n {
		cur[i] = i
	}
	var gen func(k int)
	gen = func(k int) {
		if k == n {
			cp := make([]int, n)
			copy(cp, cur)
			res = append(res, cp)
			return
		}
		for i := k; i < n; i++ {
			cur[k], cur[i] = cur[i], cur[k]
			gen(k + 1)
			cur[k], cur[i] = cur[i], cur[k]
		}
	}
	gen(0)
	return res
}

const (
	// H2HPriorGames is the Bayesian prior weight (in virtual games) anchoring pairwise H2H
	// adjustments to the Glicko-D expectation.
	H2HPriorGames = 20.0
	// MaxH2HPairRatingOffset caps a single pairwise H2H adjustment in rating points.
	MaxH2HPairRatingOffset = 100.0
)

// PairwiseRecord summarizes all played head-to-head meetings between players[A] and players[B].
type PairwiseRecord struct {
	A, B   int
	Games  int
	ScoreA float64
}

// ApplyPairwiseOffsets returns a copy of players whose ratings are nudged by their shrunk,
// capped pairwise H2H residuals (observed score minus Glicko expected score) and the net
// offset applied to each player in rating points.
func ApplyPairwiseOffsets(players []Player, records []PairwiseRecord) ([]Player, []float64) {
	n := len(players)
	adjusted := slices.Clone(players)
	offsets := make([]float64, n)
	if n < 2 || len(records) == 0 {
		return adjusted, offsets
	}

	sum := make([]float64, n)
	for _, rec := range records {
		if rec.Games <= 0 || rec.A < 0 || rec.B < 0 || rec.A >= n || rec.B >= n || rec.A == rec.B {
			continue
		}
		a, b := players[rec.A], players[rec.B]
		muA := (a.Rating - DefaultRating) / GlickoScale
		muB := (b.Rating - DefaultRating) / GlickoScale
		phi := math.Hypot(max(a.RD, 0)/GlickoScale, max(b.RD, 0)/GlickoScale)
		g := 1.0 / math.Sqrt(1.0+3.0*phi*phi/(math.Pi*math.Pi))
		expected := 1.0 / (1.0 + math.Exp(-g*(muA-muB)))

		observed := clamp01(rec.ScoreA / float64(rec.Games))
		weight := float64(rec.Games) / (float64(rec.Games) + H2HPriorGames)
		adjProb := clampProb(expected + weight*(observed-expected))

		deltaMu := (logit(adjProb) - logit(clampProb(expected))) / g
		deltaPts := clampAbs(deltaMu*GlickoScale, MaxH2HPairRatingOffset)
		sum[rec.A] += deltaPts
		sum[rec.B] -= deltaPts
	}

	denom := float64(n - 1)
	for i := range adjusted {
		offsets[i] = sum[i] / denom
		adjusted[i].Rating += offsets[i]
	}
	return adjusted, offsets
}

func clampProb(p float64) float64 {
	const eps = 1e-4
	if p < eps {
		return eps
	}
	if p > 1-eps {
		return 1 - eps
	}
	return p
}

func logit(p float64) float64 {
	return math.Log(p / (1 - p))
}

func clampAbs(v, limit float64) float64 {
	if v > limit {
		return limit
	}
	if v < -limit {
		return -limit
	}
	return v
}
