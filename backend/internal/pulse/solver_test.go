package pulse

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

// duelSeason is n 1v1 matches, half an hour apart, among players of invented strengths: the stronger wins more often.
func duelSeason(seed uint64, players, n int) []FinishedMatch {
	rng := rand.New(rand.NewPCG(seed, seed+1))
	strength := make([]float64, players)
	for i := range strength {
		strength[i] = 1500 + rng.NormFloat64()*200
	}
	start := time.Date(2031, 1, 1, 12, 0, 0, 0, time.UTC)
	season := make([]FinishedMatch, n)
	for m := range season {
		a := rng.IntN(players)
		b := (a + 1 + rng.IntN(players-1)) % players
		winner, loser := a, b
		if rng.Float64() > 1/(1+math.Pow(10, (strength[b]-strength[a])/400)) {
			winner, loser = b, a
		}
		first, second, won, lost := 1, 2, 180, 150
		season[m] = FinishedMatch{MatchID: int64(m + 1), Mode: Match1v1, FinishedAt: start.Add(time.Duration(m) * 30 * time.Minute), Players: []FinishedPlayer{
			{PlayerID: int64(winner + 1), Name: fmt.Sprintf("p%03d", winner+1), Result: "finished", Standing: &first, Score: &won},
			{PlayerID: int64(loser + 1), Name: fmt.Sprintf("p%03d", loser+1), Result: "finished", Standing: &second, Score: &lost},
		}}
	}
	return season
}

func TestTheCalibrationSolverRunsUntilThePriorsSettle(t *testing.T) {
	for _, c := range []struct{ players, matches int }{{30, 200}, {100, 1000}} {
		t.Run(fmt.Sprintf("%d players, %d matches", c.players, c.matches), func(t *testing.T) {
			season := duelSeason(3, c.players, c.matches)
			maxTier, target, maxPerOpp := MaxInactivityTierForMode(Match1v1), CalibrationThresholdForMode(Match1v1), CalibrationMaxPerOpponentForMode(Match1v1)
			priors, pairs, looIndiv, looPairs, settled := solveCalibratedPriors(season, nil, maxTier, target, maxPerOpp, false)
			if !settled {
				t.Fatal("the solver gave up before the priors settled")
			}
			again := runPass(true, true, season, updateGlicko2, priors, pairs, looIndiv, looPairs, nil, true, false, maxTier, target, maxPerOpp)
			moved := 0.0
			for id, next := range again.calibratedIndiv {
				moved = math.Max(moved, math.Abs(next.rating-priors[id].rating))
			}
			if moved >= 1 {
				t.Errorf("one more round moves a prior by %.2f points, want under 1: the priors had not settled", moved)
			}
		})
	}
}

func TestStandingsSayWhetherTheSolverSettled(t *testing.T) {
	if got := NewRatingEngine().RateMode(Match1v1, duelSeason(3, 30, 200), time.Date(2031, 1, 10, 0, 0, 0, 0, time.UTC), false); !got.Settled {
		t.Error("Settled = false for an ordinary season, want true")
	}
}
