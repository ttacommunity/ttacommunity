// Tests for TTA Pulse Upset Shield: earning, capped storage, proportional loss mitigation, 3p/4p, 2v2, seal and Overall.
package pulse

import (
	"math"
	"testing"
	"time"
)

func TestUpsetShieldEarningAndCap(t *testing.T) {
	now := time.Date(2031, 3, 1, 12, 0, 0, 0, time.UTC)

	t.Run("calibrated heavy favorite earns one charge per win up to cap with zero extra rating", func(t *testing.T) {
		fav := &ratingState{id: 1, name: "Fav", rating: 1950, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
		favPlain := *fav
		for game := 1; game <= 12; game++ {
			opp := &ratingState{id: int64(100 + game), name: "Dog", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
			oppPlain := *opp
			pass := passResult{
				indiv:  map[int64]*ratingState{1: fav, opp.id: opp},
				pairs:  map[pairKey]*ratingState{},
				deltas: map[MatchPlayerKey]MatchDelta{},
			}
			applyForwardMatches(&pass, []FinishedMatch{{
				MatchID:    int64(game),
				Mode:       Match1v1,
				FinishedAt: now.Add(time.Duration(game) * time.Hour),
				Players:    []FinishedPlayer{seat(1, 1, false), seat(opp.id, 2, false)},
			}}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)

			updateGlicko2(&favPlain, []oppOutcome{{rating: oppPlain.rating, rd: oppPlain.rd, score: 1, teamScale: 1, weight: 1}})
			if math.Abs(fav.rating-favPlain.rating) > 1e-9 || math.Abs(fav.rd-favPlain.rd) > 1e-9 {
				t.Fatalf("game %d: shielded favorite rating/rd = (%.4f, %.4f), want pure Glicko-2 (%.4f, %.4f)", game, fav.rating, fav.rd, favPlain.rating, favPlain.rd)
			}
			d := pass.deltas[MatchPlayerKey{MatchID: int64(game), PlayerID: 1}]
			wantAfter := min(game, UpsetShieldMax)
			wantDelta := 1
			if game > UpsetShieldMax {
				wantDelta = 0
			}
			if d.ShieldDelta != wantDelta || d.ShieldAfter != wantAfter || fav.upsetShield != wantAfter {
				t.Fatalf("game %d: shield delta=%d after=%d state=%d, want delta=%d after=%d", game, d.ShieldDelta, d.ShieldAfter, fav.upsetShield, wantDelta, wantAfter)
			}
			dogDelta := pass.deltas[MatchPlayerKey{MatchID: int64(game), PlayerID: opp.id}]
			if dogDelta.ShieldDelta != 0 || opp.upsetShield != 0 {
				t.Fatalf("game %d: underdog shield delta=%d state=%d, want 0", game, dogDelta.ShieldDelta, opp.upsetShield)
			}
		}
	})

	t.Run("moderate favorite below threshold neither earns nor spends", func(t *testing.T) {
		fav := &ratingState{id: 1, name: "Fav", rating: 1700, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5, upsetShield: 4}
		dog := &ratingState{id: 2, name: "Dog", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
		pass := passResult{
			indiv:  map[int64]*ratingState{1: fav, 2: dog},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&pass, []FinishedMatch{
			{MatchID: 1, Mode: Match1v1, FinishedAt: now, Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false)}},
			{MatchID: 2, Mode: Match1v1, FinishedAt: now.Add(time.Hour), Players: []FinishedPlayer{seat(1, 2, false), seat(2, 1, false)}},
		}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
		if fav.upsetShield != 4 {
			t.Errorf("upsetShield = %d, want 4 unchanged", fav.upsetShield)
		}
		for _, id := range []int64{1, 2} {
			if d := pass.deltas[MatchPlayerKey{MatchID: id, PlayerID: 1}]; d.ShieldDelta != 0 {
				t.Errorf("match %d ShieldDelta = %d, want 0", id, d.ShieldDelta)
			}
		}
	})

	t.Run("uncalibrated heavy favorite neither earns nor spends", func(t *testing.T) {
		fav := &ratingState{id: 1, name: "Fav", rating: 2000, rd: 250, vol: 0.06, hasRD: true, games: 2, calCredits: 2}
		dog := &ratingState{id: 2, name: "Dog", rating: 1400, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
		pass := passResult{
			indiv:  map[int64]*ratingState{1: fav, 2: dog},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&pass, []FinishedMatch{
			{MatchID: 1, Mode: Match1v1, FinishedAt: now, Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false)}},
		}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
		if fav.upsetShield != 0 || pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].ShieldDelta != 0 {
			t.Errorf("uncalibrated player got shield=%d delta=%d, want 0", fav.upsetShield, pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].ShieldDelta)
		}
	})

	t.Run("draw against heavy underdog is neutral", func(t *testing.T) {
		fav := &ratingState{id: 1, name: "Fav", rating: 1950, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5, upsetShield: 3}
		dog := &ratingState{id: 2, name: "Dog", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
		pass := passResult{
			indiv:  map[int64]*ratingState{1: fav, 2: dog},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&pass, []FinishedMatch{
			{MatchID: 1, Mode: Match1v1, FinishedAt: now, Players: []FinishedPlayer{seat(1, 1, false), seat(2, 1, false)}},
		}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
		if fav.upsetShield != 3 || pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].ShieldDelta != 0 {
			t.Errorf("draw changed shield to %d (delta %d), want 3 (0)", fav.upsetShield, pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].ShieldDelta)
		}
	})
}

func TestUpsetShieldProportionalSpendAndFullUnderdogCredit(t *testing.T) {
	now := time.Date(2031, 3, 2, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		banked    int
		wantSpent int
		wantAfter int
	}{
		{"one charge mitigates 10 percent", 1, 1, 0},
		{"three charges mitigate 30 percent", 3, 3, 0},
		{"five charges mitigate 50 percent", 5, 5, 0},
		{"eight charges cap spend at five leaving three", 8, 5, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fav := &ratingState{id: 1, name: "Fav", rating: 1950, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5, upsetShield: tc.banked}
			dog := &ratingState{id: 2, name: "Dog", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
			favUnshielded := *fav
			dogUnshielded := *dog

			pass := passResult{
				indiv:  map[int64]*ratingState{1: fav, 2: dog},
				pairs:  map[pairKey]*ratingState{},
				deltas: map[MatchPlayerKey]MatchDelta{},
			}
			applyForwardMatches(&pass, []FinishedMatch{
				{MatchID: 1, Mode: Match1v1, FinishedAt: now, Players: []FinishedPlayer{seat(1, 2, false), seat(2, 1, false)}},
			}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)

			scale := 1.0 - float64(tc.wantSpent)*UpsetShieldMitigationPerCharge
			favExpected := favUnshielded
			updateGlicko2(&favExpected, []oppOutcome{{rating: 1500, rd: 75, score: 0, teamScale: 1, weight: scale}})
			updateGlicko2(&favUnshielded, []oppOutcome{{rating: 1500, rd: 75, score: 0, teamScale: 1, weight: 1}})
			updateGlicko2(&dogUnshielded, []oppOutcome{{rating: 1950, rd: 75, score: 1, teamScale: 1, weight: 1}})

			dFav := pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}]
			if dFav.ShieldDelta != -tc.wantSpent || dFav.ShieldAfter != tc.wantAfter || fav.upsetShield != tc.wantAfter {
				t.Fatalf("shield delta=%d after=%d state=%d, want %d, %d", dFav.ShieldDelta, dFav.ShieldAfter, fav.upsetShield, -tc.wantSpent, tc.wantAfter)
			}
			if math.Abs(fav.rating-favExpected.rating) > 1e-9 || math.Abs(fav.vol-favExpected.vol) > 1e-9 {
				t.Errorf("fav got (r=%.4f, vol=%.6f), want scaled Glicko-2 (r=%.4f, vol=%.6f)", fav.rating, fav.vol, favExpected.rating, favExpected.vol)
			}
			if fav.rating <= favUnshielded.rating || fav.vol >= favUnshielded.vol {
				t.Errorf("shield did not soften drop/vol: got (r=%.2f, vol=%.5f) vs unshielded (r=%.2f, vol=%.5f)", fav.rating, fav.vol, favUnshielded.rating, favUnshielded.vol)
			}
			if math.Abs(dog.rating-dogUnshielded.rating) > 1e-9 {
				t.Errorf("underdog got r=%.4f, want full unshielded r=%.4f", dog.rating, dogUnshielded.rating)
			}
		})
	}
}

func TestUpsetShieldTableAnd2v2Rules(t *testing.T) {
	now := time.Date(2031, 3, 3, 12, 0, 0, 0, time.UTC)

	t.Run("3p beating two heavy underdogs earns at most one charge", func(t *testing.T) {
		fav := &ratingState{id: 1, name: "Fav", rating: 1950, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 4}
		d1 := &ratingState{id: 2, name: "D1", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 4}
		d2 := &ratingState{id: 3, name: "D2", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 4}
		pass := passResult{
			indiv:  map[int64]*ratingState{1: fav, 2: d1, 3: d2},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&pass, []FinishedMatch{
			{MatchID: 1, Mode: Match3p, FinishedAt: now, Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false)}},
		}, updateGlicko2, MaxInactivityTierFFA, CalibrationThreshold3p, 0)
		if fav.upsetShield != 1 || pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].ShieldDelta != 1 {
			t.Errorf("3p win shield=%d delta=%d, want 1 (+1)", fav.upsetShield, pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].ShieldDelta)
		}
	})

	t.Run("3p losing to equal rival while beating heavy underdog earns one and spends zero", func(t *testing.T) {
		fav := &ratingState{id: 1, name: "Fav", rating: 1950, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 4, upsetShield: 4}
		rival := &ratingState{id: 2, name: "Rival", rating: 1950, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 4}
		dog := &ratingState{id: 3, name: "Dog", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 4}
		pass := passResult{
			indiv:  map[int64]*ratingState{1: fav, 2: rival, 3: dog},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&pass, []FinishedMatch{
			{MatchID: 1, Mode: Match3p, FinishedAt: now, Players: []FinishedPlayer{seat(2, 1, false), seat(1, 2, false), seat(3, 3, false)}},
		}, updateGlicko2, MaxInactivityTierFFA, CalibrationThreshold3p, 0)
		if fav.upsetShield != 5 || pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].ShieldDelta != 1 {
			t.Errorf("3p 2nd shield=%d delta=%d, want 5 (+1)", fav.upsetShield, pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].ShieldDelta)
		}
	})

	t.Run("3p losing to heavy underdog while beating another shields only the upset loss", func(t *testing.T) {
		fav := &ratingState{id: 1, name: "Fav", rating: 1950, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 4, upsetShield: 5}
		d1 := &ratingState{id: 2, name: "D1", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 4}
		d2 := &ratingState{id: 3, name: "D2", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 4}
		pass := passResult{
			indiv:  map[int64]*ratingState{1: fav, 2: d1, 3: d2},
			pairs:  map[pairKey]*ratingState{},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&pass, []FinishedMatch{
			{MatchID: 1, Mode: Match3p, FinishedAt: now, Players: []FinishedPlayer{seat(2, 1, false), seat(1, 2, false), seat(3, 3, false)}},
		}, updateGlicko2, MaxInactivityTierFFA, CalibrationThreshold3p, 0)
		if fav.upsetShield != 0 || pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].ShieldDelta != -5 {
			t.Fatalf("3p mixed upset shield=%d delta=%d, want 0 (-5)", fav.upsetShield, pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}].ShieldDelta)
		}
		w3 := glickoDPairWeight(3)
		wantR, _, _, _ := updateGlicko2Batch(1950, 75, 0.06, []matchOppGroup{{matchID: 1, opps: []oppOutcome{
			{rating: 1500, rd: 75, score: 0, teamScale: 1, weight: w3 * 0.5},
			{rating: 1500, rd: 75, score: 1, teamScale: 1, weight: w3},
		}}})
		if math.Abs(fav.rating-wantR) > 1e-9 {
			t.Errorf("3p mixed upset rating = %.4f, want %.4f", fav.rating, wantR)
		}
	})

	t.Run("2v2 individual and fixed pair earn and spend shield with sqrt2 scaling", func(t *testing.T) {
		p := func(id int64, team, score int, fixed bool) FinishedPlayer {
			return FinishedPlayer{PlayerID: id, Name: "P", Team: team, IsFixedPair: fixed, Result: "finished", Score: intPtr(score)}
		}
		t1a := &ratingState{id: 1, name: "A1", rating: 1850, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
		t1b := &ratingState{id: 2, name: "A2", rating: 1850, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
		t2a := &ratingState{id: 3, name: "B1", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
		t2b := &ratingState{id: 4, name: "B2", rating: 1500, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
		fp := &ratingState{id: 0, name: "A1", nameB: "A2", rating: 1950, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5}
		k := pairKey{low: 1, high: 2}
		pass := passResult{
			indiv:  map[int64]*ratingState{1: t1a, 2: t1b, 3: t2a, 4: t2b},
			pairs:  map[pairKey]*ratingState{k: fp},
			deltas: map[MatchPlayerKey]MatchDelta{},
		}
		applyForwardMatches(&pass, []FinishedMatch{
			{MatchID: 1, Mode: Match2v2, FinishedAt: now, Players: []FinishedPlayer{p(1, 1, 200, true), p(2, 1, 200, true), p(3, 2, 100, false), p(4, 2, 100, false)}},
			{MatchID: 2, Mode: Match2v2, FinishedAt: now.Add(time.Hour), Players: []FinishedPlayer{p(1, 1, 100, true), p(2, 1, 100, true), p(3, 2, 200, false), p(4, 2, 200, false)}},
		}, updateGlicko2, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)

		dWin := pass.deltas[MatchPlayerKey{MatchID: 1, PlayerID: 1}]
		dLoss := pass.deltas[MatchPlayerKey{MatchID: 2, PlayerID: 1}]
		if dWin.ShieldDelta != 1 || dWin.ShieldAfter != 1 {
			t.Errorf("2v2 win shield delta=%d after=%d, want 1, 1", dWin.ShieldDelta, dWin.ShieldAfter)
		}
		if dLoss.ShieldDelta != -1 || dLoss.ShieldAfter != 0 || t1a.upsetShield != 0 {
			t.Errorf("2v2 loss shield delta=%d after=%d state=%d, want -1, 0, 0", dLoss.ShieldDelta, dLoss.ShieldAfter, t1a.upsetShield)
		}
		if fp.upsetShield != 0 {
			t.Errorf("fixed pair upsetShield = %d, want 0 after earning 1 and spending 1", fp.upsetShield)
		}
	})
}

func TestUpsetShieldInStandingsAndOverall(t *testing.T) {
	now := time.Date(2031, 3, 4, 12, 0, 0, 0, time.UTC)
	p1 := &ratingState{id: 1, name: "Fav", rating: 1950, rd: 75, vol: 0.06, hasRD: true, games: 10, calCredits: 5, upsetShield: 4, lastPlayed: now}
	pass := passResult{
		indiv:  map[int64]*ratingState{1: p1},
		pairs:  map[pairKey]*ratingState{{low: 1, high: 2}: {id: 0, name: "Fav", nameB: "Mate", rating: 1800, rd: 80, hasRD: true, games: 6, calCredits: 5, upsetShield: 2, lastPlayed: now}},
		deltas: map[MatchPlayerKey]MatchDelta{},
	}
	board := buildStandings(Match1v1, pass, nil, nil, nil, now, MaxInactivityTier, CalibrationThreshold, CalibrationMaxPerOpponent)
	if board.MaxUpsetShield != UpsetShieldMax {
		t.Errorf("MaxUpsetShield = %d, want %d", board.MaxUpsetShield, UpsetShieldMax)
	}
	if board.Individual[0].UpsetShield == nil || *board.Individual[0].UpsetShield != 4 {
		t.Errorf("individual UpsetShield = %v, want 4", board.Individual[0].UpsetShield)
	}
	if board.Pairs[0].UpsetShield != 2 {
		t.Errorf("pair UpsetShield = %d, want 2", board.Pairs[0].UpsetShield)
	}
	overall := NewRatingEngine().RateMode(MatchOverall, []FinishedMatch{
		{MatchID: 1, Mode: Match1v1, FinishedAt: now, Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false)}},
	}, now, false)
	if overall.MaxUpsetShield != UpsetShieldMax {
		t.Errorf("overall MaxUpsetShield = %d, want %d", overall.MaxUpsetShield, UpsetShieldMax)
	}
	for _, r := range overall.Individual {
		if r.UpsetShield != nil {
			t.Errorf("overall row %s UpsetShield = %v, want nil", r.Name, r.UpsetShield)
		}
	}
}

func TestUpsetShieldPersistsAcrossSeasonSeal(t *testing.T) {
	sealAt := time.Date(2031, 5, 15, 0, 0, 0, 0, time.UTC)
	preMatches := make([]FinishedMatch, 0, 16)
	t0 := sealAt.Add(-20 * 24 * time.Hour)
	mid := int64(1)
	// Calibrate favorite (1) and five opponents (2..6), then build favorite's rating high above 1500.
	for i := 0; i < 6; i++ {
		opp := int64(2 + (i % 5))
		preMatches = append(preMatches, FinishedMatch{
			MatchID:    mid,
			Mode:       Match1v1,
			FinishedAt: t0.Add(time.Duration(mid) * time.Hour),
			Players:    []FinishedPlayer{seat(1, 1, false), seat(opp, 2, false)},
		})
		mid++
	}
	for opp := int64(2); opp <= 6; opp++ {
		for other := opp + 1; other <= 6; other++ {
			preMatches = append(preMatches, FinishedMatch{
				MatchID:    mid,
				Mode:       Match1v1,
				FinishedAt: t0.Add(time.Duration(mid) * time.Hour),
				Players:    []FinishedPlayer{seat(opp, 1, false), seat(other, 2, false)},
			})
			mid++
		}
	}
	// Pre-seal upset-free games against calibrated lower opponents.
	preBoard := NewRatingEngine().RateModeAtSeal(Match1v1, preMatches, sealAt, sealAt)
	var preShield int
	for _, r := range preBoard.Individual {
		if r.PlayerID == 1 && r.UpsetShield != nil {
			preShield = *r.UpsetShield
		}
	}
	postMatches := append(append([]FinishedMatch(nil), preMatches...), FinishedMatch{
		MatchID:    mid,
		Mode:       Match1v1,
		FinishedAt: sealAt.Add(time.Hour),
		Players:    []FinishedPlayer{seat(1, 1, false), seat(6, 2, false)},
	})
	postBoard := NewRatingEngine().RateModeAtSeal(Match1v1, postMatches, sealAt.Add(2*time.Hour), sealAt)
	var postShield int
	for _, r := range postBoard.Individual {
		if r.PlayerID == 1 && r.UpsetShield != nil {
			postShield = *r.UpsetShield
		}
	}
	if postShield < preShield {
		t.Errorf("post-seal shield = %d, want >= pre-seal shield %d after winning post-seal match", postShield, preShield)
	}
	// Pre-seal match deltas must remain identical after post-seal games.
	for k, d := range preBoard.MatchDeltas {
		if got := postBoard.MatchDeltas[k]; got != d {
			t.Errorf("pre-seal delta %+v changed after seal: got %+v, want %+v", k, got, d)
		}
	}
}
