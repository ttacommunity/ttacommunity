// Glicko-anchored joint pairwise logistic regression (Card Elo) across logged games.
package store

import (
	"math"
	"strings"

	"ttacommunity/backend/internal/ttacards"
)

const (
	// cardEloScale matches Glicko-2's logit-to-rating scale constant (400 / ln(10)).
	cardEloScale = 173.7178
	// cardEloPriorStd is the Ridge prior standard deviation on each card effect, in Elo points.
	cardEloPriorStd = 50.0
	// cardEloLambda = (cardEloScale / cardEloPriorStd)^2 ≈ 12.07115 on the logit scale.
	cardEloLambda = (cardEloScale / cardEloPriorStd) * (cardEloScale / cardEloPriorStd)
	// cardEloSeatLambda mildly regularizes the starting-seat nuisance indicators.
	cardEloSeatLambda = 4.0
	// minCardEloPairs is the minimum number of fitted pairwise comparisons required to emit Card Elo.
	minCardEloPairs = 10
	// cardEloMaxIter bounds the damped Newton-Raphson iterations.
	cardEloMaxIter = 12
	// cardEloTol stops iteration when the largest parameter step falls below this value.
	cardEloTol = 1e-6
	// cardEloDefaultRating matches Glicko-2's baseline rating center.
	cardEloDefaultRating = 1500.0
)

// CardEloEstimate holds one card's joint-adjusted strength estimate and standard error in Elo points.
type CardEloEstimate struct {
	Elo float64
	SE  float64
}

type eloFeature struct {
	idx int
	val float64
}

type eloPair struct {
	feats  []eloFeature
	offset float64
	y      float64
	w      float64
}

// cardEloSeatParam maps (playerCount, seat) to a nuisance parameter index in 0..5, leaving the last seat at 0.
func cardEloSeatParam(playerCount, seat int) int {
	switch playerCount {
	case 2:
		if seat == 1 {
			return 0
		}
	case 3:
		if seat == 1 {
			return 1
		}
		if seat == 2 {
			return 2
		}
	case 4:
		if seat == 1 {
			return 3
		}
		if seat == 2 {
			return 4
		}
		if seat == 3 {
			return 5
		}
	}
	return -1
}

// computeCardElo fits a Glicko-anchored regularized pairwise logistic model across all eligible logged games.
// It returns nil for player-, seat-, or matchup-filtered slices where joint card estimation is not defined.
func computeCardElo(f CardStatsFilter, seats []cardStatsSeatRow, ratings map[histRatingKey]Rated, tiers []CardStatsTierOption) map[string]CardEloEstimate {
	if strings.TrimSpace(f.Player) != "" || f.Seat != 0 || f.Matchup != "" {
		return nil
	}
	if len(ratings) == 0 || len(seats) == 0 {
		return nil
	}

	realCards := ttacards.All()
	skippedCards := ttacards.SkippedCards()
	numCards := len(realCards) + len(skippedCards)
	const numSeatParams = 6
	totalParams := numCards + numSeatParams

	cardIDs := make([]string, numCards)
	cardIndex := make(map[string]int, numCards)
	for i, c := range realCards {
		cardIDs[i] = c.ID
		cardIndex[c.ID] = i
	}
	for i, c := range skippedCards {
		idx := len(realCards) + i
		cardIDs[idx] = c.ID
		cardIndex[c.ID] = idx
	}

	byGame := make(map[int64][]cardStatsSeatRow)
	var gameOrder []int64
	for _, s := range seats {
		if _, ok := byGame[s.gameID]; !ok {
			gameOrder = append(gameOrder, s.gameID)
		}
		byGame[s.gameID] = append(byGame[s.gameID], s)
	}

	var pairs []eloPair
	seenCard := make([]bool, numCards)

	for _, gid := range gameOrder {
		gs := byGame[gid]
		n := len(gs)
		if n < 2 {
			continue
		}

		gameMaxAge := 0
		for _, s := range gs {
			for _, id := range s.leaders {
				if c, ok := ttacards.Lookup(id); ok {
					gameMaxAge = max(gameMaxAge, ttacards.AgeRank(c.Age))
				}
			}
			for _, id := range s.wonders {
				if c, ok := ttacards.Lookup(id); ok {
					gameMaxAge = max(gameMaxAge, ttacards.AgeRank(c.Age))
				}
			}
		}

		month := gs[0].date.UTC().Format("2006-01") + "-01"
		mus := make([]float64, n)
		phis := make([]float64, n)
		hasTableRating := true
		ratingSum := 0.0
		for i, s := range gs {
			r, ok := ratings[histRatingKey{playerID: s.playerID, playerCount: n, monthStart: month}]
			if !ok {
				hasTableRating = false
				break
			}
			mus[i] = (r.Rating - cardEloDefaultRating) / cardEloScale
			phis[i] = r.RD / cardEloScale
			ratingSum += r.Rating
		}
		if !hasTableRating {
			continue
		}
		if !tierMatches(f.Tier, ratingSum/float64(n), true, tiers) {
			continue
		}

		seatFeats := make([][]int, n)
		for i, s := range gs {
			if !s.hasCards {
				continue
			}
			var idxList []int
			for _, id := range s.leaders {
				if idx, ok := cardIndex[id]; ok {
					idxList = append(idxList, idx)
				}
			}
			for _, id := range s.wonders {
				if idx, ok := cardIndex[id]; ok {
					idxList = append(idxList, idx)
				}
			}
			ts := cardTargetSeat{
				leaders:    s.leaders,
				wonders:    s.wonders,
				gameMaxAge: gameMaxAge,
			}
			for _, sc := range skippedCards {
				if seatMatchesStatCard(ts, sc) {
					idxList = append(idxList, cardIndex[sc.ID])
				}
			}
			seatFeats[i] = idxList
		}

		w := 1.0 / float64(n-1)
		for i := 0; i < n; i++ {
			if !gs[i].hasCards {
				continue
			}
			for j := i + 1; j < n; j++ {
				if !gs[j].hasCards {
					continue
				}
				y := 0.5
				if gs[i].place < gs[j].place {
					y = 1.0
				} else if gs[i].place > gs[j].place {
					y = 0.0
				}
				// Symmetric Glicko-2 offset using both players' rating deviations.
				gPair := 1.0 / math.Sqrt(1.0+3.0*(phis[i]*phis[i]+phis[j]*phis[j])/(math.Pi*math.Pi))
				offset := gPair * (mus[i] - mus[j])

				diff := make(map[int]float64, len(seatFeats[i])+len(seatFeats[j])+2)
				for _, idx := range seatFeats[i] {
					diff[idx] += 1.0
					seenCard[idx] = true
				}
				for _, idx := range seatFeats[j] {
					diff[idx] -= 1.0
					seenCard[idx] = true
				}
				if gs[i].startingSeat > 0 && gs[j].startingSeat > 0 {
					if sp := cardEloSeatParam(n, gs[i].startingSeat); sp >= 0 {
						diff[numCards+sp] += 1.0
					}
					if sp := cardEloSeatParam(n, gs[j].startingSeat); sp >= 0 {
						diff[numCards+sp] -= 1.0
					}
				}
				feats := make([]eloFeature, 0, len(diff))
				for idx, val := range diff {
					if val != 0 {
						feats = append(feats, eloFeature{idx: idx, val: val})
					}
				}
				pairs = append(pairs, eloPair{feats: feats, offset: offset, y: y, w: w})
			}
		}
	}

	if len(pairs) < minCardEloPairs {
		return nil
	}

	lambda := make([]float64, totalParams)
	for i := 0; i < numCards; i++ {
		lambda[i] = cardEloLambda
	}
	for i := numCards; i < totalParams; i++ {
		lambda[i] = cardEloSeatLambda
	}

	beta := make([]float64, totalParams)
	grad := make([]float64, totalParams)
	hess := make([]float64, totalParams*totalParams)
	chol := make([]float64, totalParams*totalParams)
	step := make([]float64, totalParams)
	cand := make([]float64, totalParams)

	negLogLik := func(b []float64) float64 {
		var loss float64
		for _, p := range pairs {
			eta := p.offset
			for _, ft := range p.feats {
				eta += b[ft.idx] * ft.val
			}
			// Numerically stable log(1 + exp(eta)) - y*eta.
			var log1pExp float64
			if eta > 0 {
				log1pExp = eta + math.Log1p(math.Exp(-eta))
			} else {
				log1pExp = math.Log1p(math.Exp(eta))
			}
			loss += p.w * (log1pExp - p.y*eta)
		}
		for i := 0; i < totalParams; i++ {
			loss += 0.5 * lambda[i] * b[i] * b[i]
		}
		return loss
	}

	assemble := func(b []float64) {
		clear(grad)
		clear(hess)
		for i := 0; i < totalParams; i++ {
			grad[i] = lambda[i] * b[i]
			hess[i*totalParams+i] = lambda[i]
		}
		for _, p := range pairs {
			eta := p.offset
			for _, ft := range p.feats {
				eta += b[ft.idx] * ft.val
			}
			prob := sigmoid(eta)
			res := p.w * (prob - p.y)
			wt := p.w * prob * (1.0 - prob)
			for _, fi := range p.feats {
				grad[fi.idx] += res * fi.val
				row := fi.idx * totalParams
				wfv := wt * fi.val
				for _, fj := range p.feats {
					hess[row+fj.idx] += wfv * fj.val
				}
			}
		}
	}

	curLoss := negLogLik(beta)
	for iter := 0; iter < cardEloMaxIter; iter++ {
		assemble(beta)
		if !choleskyDecomp(hess, chol, totalParams) {
			break
		}
		choleskySolve(chol, grad, step, totalParams)

		alpha := 1.0
		accepted := false
		for ls := 0; ls < 8; ls++ {
			for i := 0; i < totalParams; i++ {
				cand[i] = beta[i] - alpha*step[i]
			}
			nextLoss := negLogLik(cand)
			if nextLoss <= curLoss+1e-12 {
				copy(beta, cand)
				curLoss = nextLoss
				accepted = true
				break
			}
			alpha *= 0.5
		}
		if !accepted {
			break
		}
		maxDelta := 0.0
		for i := 0; i < totalParams; i++ {
			if d := math.Abs(alpha * step[i]); d > maxDelta {
				maxDelta = d
			}
		}
		if maxDelta < cardEloTol {
			break
		}
	}

	assemble(beta)
	if !choleskyDecomp(hess, chol, totalParams) {
		return nil
	}

	out := make(map[string]CardEloEstimate, numCards)
	z := make([]float64, totalParams)
	for k := 0; k < numCards; k++ {
		if !seenCard[k] {
			continue
		}
		// Solve L * z = e_k so ||z||^2 equals (H^-1)_{k,k}.
		for i := k; i < totalParams; i++ {
			sum := 0.0
			if i == k {
				sum = 1.0
			}
			row := i * totalParams
			for j := k; j < i; j++ {
				sum -= chol[row+j] * z[j]
			}
			z[i] = sum / chol[row+i]
		}
		var diagInv float64
		for i := k; i < totalParams; i++ {
			diagInv += z[i] * z[i]
		}
		out[cardIDs[k]] = CardEloEstimate{
			Elo: cardEloScale * beta[k],
			SE:  cardEloScale * math.Sqrt(diagInv),
		}
	}
	return out
}

func sigmoid(x float64) float64 {
	if x >= 0 {
		e := math.Exp(-x)
		return 1.0 / (1.0 + e)
	}
	e := math.Exp(x)
	return e / (1.0 + e)
}

func choleskyDecomp(a, l []float64, n int) bool {
	clear(l)
	for i := 0; i < n; i++ {
		rowI := i * n
		for j := 0; j <= i; j++ {
			rowJ := j * n
			sum := a[rowI+j]
			for k := 0; k < j; k++ {
				sum -= l[rowI+k] * l[rowJ+k]
			}
			if i == j {
				if sum <= 0 || math.IsNaN(sum) || math.IsInf(sum, 0) {
					return false
				}
				l[rowI+j] = math.Sqrt(sum)
			} else {
				l[rowI+j] = sum / l[rowJ+j]
			}
		}
	}
	return true
}

func choleskySolve(l, b, x []float64, n int) {
	// Forward substitution: L * y = b (stored in x).
	for i := 0; i < n; i++ {
		row := i * n
		sum := b[i]
		for j := 0; j < i; j++ {
			sum -= l[row+j] * x[j]
		}
		x[i] = sum / l[row+i]
	}
	// Back substitution: L^T * x = y.
	for i := n - 1; i >= 0; i-- {
		sum := x[i]
		for j := i + 1; j < n; j++ {
			sum -= l[j*n+i] * x[j]
		}
		x[i] = sum / l[i*n+i]
	}
}
