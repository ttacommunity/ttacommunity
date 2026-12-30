// The rules the Pulse guide (web/site/src/pages/pulse/info/index.astro) and FAQ (15-pulse-recalibration.mdx) state
// in words: a change here changes what they promise, so update both with it.
package pulse

import (
	"testing"
	"time"
)

func TestTheCalibrationGamesAreAsTheGuideSays(t *testing.T) {
	for mode, want := range map[MatchMode]int{MatchOverall: 5, Match1v1: 5, Match2v2: 5, Match3p: 4, Match4p: 3} {
		if got := CalibrationThresholdForMode(mode); got != want {
			t.Errorf("calibration in %s = %d games, the guide and FAQ say %d", mode, got, want)
		}
	}
	for mode, want := range map[MatchMode]int{MatchOverall: 2, Match1v1: 2, Match2v2: 2, Match3p: 0, Match4p: 0} {
		if got := CalibrationMaxPerOpponentForMode(mode); got != want {
			t.Errorf("max calibration games per opponent in %s = %d, the guide and FAQ say %d", mode, got, want)
		}
	}
}

func TestTheInactivityTiersAreAsTheGuideSays(t *testing.T) {
	for mode, want := range map[MatchMode]int{MatchOverall: 5, Match1v1: 5, Match2v2: 5, Match3p: 3, Match4p: 3} {
		if got := MaxInactivityTierForMode(mode); got != want {
			t.Errorf("the top inactivity tier in %s = %d, the guide says %d", mode, got, want)
		}
	}
	for tier, want := range []float64{0, 15, 55, 120, 215, 350} {
		if got := InactivityPenaltyForTier(tier); got != want {
			t.Errorf("the penalty at tier %d = %v points, the guide says %v", tier, got, want)
		}
	}
	if got := InactivityPenaltyForTier(99); got != 350 {
		t.Errorf("the penalty past the top tier = %v points, want the top tier's 350", got)
	}
}

func TestOverallSecondaryFormulaIsAsTheGuideSays(t *testing.T) {
	if OverallSecondaryWeight != 0.07 {
		t.Errorf("OverallSecondaryWeight = %v, want 0.07", OverallSecondaryWeight)
	}
	if OverallNeutralFloor != 900.0 {
		t.Errorf("OverallNeutralFloor = %v, want 900.0", OverallNeutralFloor)
	}
	cases := []struct {
		name     string
		baseCons float64
		credits  int
		target   int
		want     float64
	}{
		{"unplayed", 1300, 0, 4, 0},
		{"calibrated 1300", 1300, 4, 4, 28},
		{"calibrated neutral 900", 900, 4, 4, 0},
		{"half-calibrated 1100", 1100, 2, 4, 7},
		{"1 of 4 at 600", 600, 1, 4, -5.25},
		{"capped at 1 past target", 1300, 6, 4, 28},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := OverallSecondaryUplift(tc.baseCons, tc.credits, tc.target); got < tc.want-0.01 || got > tc.want+0.01 {
				t.Errorf("OverallSecondaryUplift(%v, %d, %d) = %.4f, want %.4f", tc.baseCons, tc.credits, tc.target, got, tc.want)
			}
		})
	}
}

func TestUpsetShieldRulesAreAsTheGuideSays(t *testing.T) {
	if UpsetShieldMinExpected != 0.90 || UpsetShieldMax != 10 || UpsetShieldMaxSpend != 5 || UpsetShieldMitigationPerCharge != 0.10 {
		t.Fatalf("constants = (%v, %d, %d, %v), want (0.90, 10, 5, 0.10)",
			UpsetShieldMinExpected, UpsetShieldMax, UpsetShieldMaxSpend, UpsetShieldMitigationPerCharge)
	}
	runSequence := func(startShield int, useShield bool) (consDeltas []float64, rawDeltas []float64, shields []int) {
		fav := &ratingState{id: 1, name: "Fav", rating: 1950, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5, upsetShield: startShield}
		now := time.Date(2031, 4, 1, 12, 0, 0, 0, time.UTC)
		results := []bool{true, true, true, false, true}
		for i, won := range results {
			opp := &ratingState{id: int64(100 + i), name: "Dog", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
			if !useShield {
				before, beforeRD := fav.rating, fav.rd
				score := 1.0
				if !won {
					score = 0.0
				}
				updateGlicko2(fav, []oppOutcome{{rating: opp.rating, rd: opp.rd, score: score, teamScale: 1, weight: 1}})
				rawDeltas = append(rawDeltas, round1(fav.rating-before))
				consDeltas = append(consDeltas, round1((fav.rating-ConservativeMultiplier*fav.rd)-(before-ConservativeMultiplier*beforeRD)))
				shields = append(shields, 0)
				continue
			}
			pass := passResult{
				indiv:  map[int64]*ratingState{1: fav, opp.id: opp},
				pairs:  map[pairKey]*ratingState{},
				deltas: map[MatchPlayerKey]MatchDelta{},
			}
			players := []FinishedPlayer{seat(1, 1, false), seat(opp.id, 2, false)}
			if !won {
				players = []FinishedPlayer{seat(1, 2, false), seat(opp.id, 1, false)}
			}
			applyForwardMatches(&pass, []FinishedMatch{{
				MatchID:    int64(i + 1),
				Mode:       Match1v1,
				FinishedAt: now.Add(time.Duration(i) * time.Hour),
				Players:    players,
			}}, updateGlicko2, MaxInactivityTier, CalibrationThreshold)
			d := pass.deltas[MatchPlayerKey{MatchID: int64(i + 1), PlayerID: 1}]
			rawDeltas = append(rawDeltas, d.Delta)
			consDeltas = append(consDeltas, d.ConservativeDelta)
			shields = append(shields, d.ShieldAfter)
		}
		return consDeltas, rawDeltas, shields
	}
	uCons, uRaw, _ := runSequence(0, false)
	sCons, sRaw, sAfter := runSequence(0, true)
	bCons, bRaw, bAfter := runSequence(5, true)
	checkSeq := func(label string, got, want []float64) {
		t.Helper()
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s game %d = %.1f, want %.1f (all: %v)", label, i+1, got[i], want[i], got)
			}
		}
	}
	checkSeq("unshielded cons", uCons, []float64{1.6, 1.6, 1.6, -30.8, 2.2})
	checkSeq("unshielded raw", uRaw, []float64{2.4, 2.3, 2.3, -30.0, 2.7})
	checkSeq("shield(0) cons", sCons, []float64{1.6, 1.6, 1.6, -22.3, 2.0})
	checkSeq("shield(0) raw", sRaw, []float64{2.4, 2.3, 2.3, -21.1, 2.6})
	checkSeq("shield(5) cons", bCons, []float64{1.6, 1.6, 1.6, -16.6, 1.9})
	checkSeq("shield(5) raw", bRaw, []float64{2.4, 2.3, 2.3, -15.1, 2.5})
	wantSAfter := []int{1, 2, 3, 0, 1}
	wantBAfter := []int{6, 7, 8, 3, 4}
	for i := range wantSAfter {
		if sAfter[i] != wantSAfter[i] {
			t.Errorf("shield(0) after game %d = %d, want %d", i+1, sAfter[i], wantSAfter[i])
		}
		if bAfter[i] != wantBAfter[i] {
			t.Errorf("shield(5) after game %d = %d, want %d", i+1, bAfter[i], wantBAfter[i])
		}
	}
}
