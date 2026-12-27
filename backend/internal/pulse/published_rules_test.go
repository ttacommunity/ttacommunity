// The rules the Pulse guide (web/site/src/pages/pulse/info/index.astro) and FAQ (15-pulse-recalibration.mdx) state
// in words: a change here changes what they promise, so update both with it.
package pulse

import "testing"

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
