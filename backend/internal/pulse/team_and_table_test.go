// How a 3- or 4-player game's places, ties, timeouts and forfeits, and a 2v2 game's team result, move ratings.
package pulse

import (
	"math"
	"testing"
	"time"
)

var tableAt = time.Date(2031, 1, 1, 12, 0, 0, 0, time.UTC)

// seat is a finished seat for player id at place (0 for none), timed out when out.
func seat(id int64, place int, out bool) FinishedPlayer {
	p := FinishedPlayer{PlayerID: id, Name: "p" + string(rune('0'+id)), Result: "finished", Score: intPtr(100)}
	if place > 0 {
		p.Standing = &place
	}
	if out {
		p.Result = "timed_out"
	}
	return p
}

// rated rates one game of mode among new players and returns each player's rating after it.
func rated(t *testing.T, mode MatchMode, game FinishedMatch) map[int64]float64 {
	t.Helper()
	game.MatchID, game.Mode, game.FinishedAt = 1, mode, tableAt
	out := NewRatingEngine().RateMode(mode, []FinishedMatch{game}, tableAt, false)
	got := map[int64]float64{}
	for _, r := range out.Individual {
		got[r.PlayerID] = r.Rating
	}
	return got
}

func TestATableGameRatesEachPlayerAgainstEveryOther(t *testing.T) {
	forfeit := int64(1)
	tests := []struct {
		name  string
		mode  MatchMode
		game  FinishedMatch
		order []int64 // players from the best result to the worst; an equal pair is in equal
		equal [2]int64
	}{
		{"three places in order", Match3p, FinishedMatch{Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false)}}, []int64{1, 2, 3}, [2]int64{}},
		{"four places in order", Match4p, FinishedMatch{Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false), seat(4, 4, false)}}, []int64{1, 2, 3, 4}, [2]int64{}},
		{"two sharing first draw with each other", Match3p, FinishedMatch{Players: []FinishedPlayer{seat(1, 1, false), seat(2, 1, false), seat(3, 3, false)}}, []int64{1, 3}, [2]int64{1, 2}},
		{"a timeout is last whatever its place", Match4p, FinishedMatch{Players: []FinishedPlayer{seat(1, 1, true), seat(2, 2, false), seat(3, 3, false), seat(4, 4, false)}}, []int64{2, 3, 4, 1}, [2]int64{}},
		{"a player ruled to forfeit for a pact is last", Match3p, FinishedMatch{RulingForfeitPlayerID: &forfeit, Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false)}}, []int64{2, 3, 1}, [2]int64{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rated(t, tt.mode, tt.game)
			for i := 1; i < len(tt.order); i++ {
				if better, worse := tt.order[i-1], tt.order[i]; got[better] <= got[worse] {
					t.Errorf("player %d (%.1f) is not above player %d (%.1f): %v", better, got[better], worse, got[worse], got)
				}
			}
			if a, b := tt.equal[0], tt.equal[1]; a != 0 && got[a] != got[b] {
				t.Errorf("players %d and %d sharing a place have %.1f and %.1f, want the same", a, b, got[a], got[b])
			}
			if first, last := got[tt.order[0]], got[tt.order[len(tt.order)-1]]; first <= 1500 || last >= 1500 {
				t.Errorf("the best result %.1f and the worst %.1f, want above and below the start of 1500", first, last)
			}
		})
	}
}

func TestATableWinWeighsEachOpponentLessThanAWholeGame(t *testing.T) {
	weights := []struct {
		players int
		want    float64
	}{
		{2, 1.0},
		{3, math.Phi / 2.0},
		{4, (math.Phi * math.Phi) / 3.0},
	}
	for _, tc := range weights {
		if got := glickoDPairWeight(tc.players); math.Abs(got-tc.want) > 1e-12 {
			t.Errorf("glickoDPairWeight(%d) = %.12f, want %.12f", tc.players, got, tc.want)
		}
	}

	duel := rated(t, Match1v1, FinishedMatch{Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false)}})[1] - 1500
	three := rated(t, Match3p, FinishedMatch{Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false)}})[1] - 1500
	four := rated(t, Match4p, FinishedMatch{Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false), seat(4, 4, false)}})[1] - 1500

	w3 := math.Phi / 2.0
	w4 := (math.Phi * math.Phi) / 3.0
	want3R, _, _, _ := updateGlicko2Batch(1500, 350, 0.06, []matchOppGroup{{matchID: 1, opps: []oppOutcome{
		{rating: 1500, rd: 350, score: 1, teamScale: 1, weight: w3},
		{rating: 1500, rd: 350, score: 1, teamScale: 1, weight: w3},
	}}})
	want4R, _, _, _ := updateGlicko2Batch(1500, 350, 0.06, []matchOppGroup{{matchID: 1, opps: []oppOutcome{
		{rating: 1500, rd: 350, score: 1, teamScale: 1, weight: w4},
		{rating: 1500, rd: 350, score: 1, teamScale: 1, weight: w4},
		{rating: 1500, rd: 350, score: 1, teamScale: 1, weight: w4},
	}}})
	want3 := want3R - 1500
	want4 := want4R - 1500

	if three <= duel || four <= three {
		t.Errorf("winners gained 1v1 %.1f, 3p %.1f, 4p %.1f; want each more than the last", duel, three, four)
	}
	if math.Abs(three-want3) > 0.1 {
		t.Errorf("3p winner gained %.1f, want %.1f (Glicko-D weight phi/2)", three, want3)
	}
	if math.Abs(four-want4) > 0.1 {
		t.Errorf("4p winner gained %.1f, want %.1f (Glicko-D weight phi^2/3)", four, want4)
	}
}

func TestDoubleTimeoutPairIsOmittedInTableMatch(t *testing.T) {
	w3 := math.Phi / 2.0
	wantR, wantRD, _, _ := updateGlicko2Batch(1500, 350, 0.06, []matchOppGroup{{matchID: 1, opps: []oppOutcome{
		{rating: 1500, rd: 350, score: 0, teamScale: 1, weight: w3},
	}}})

	m3 := FinishedMatch{
		MatchID:    1,
		Mode:       Match3p,
		FinishedAt: tableAt,
		Players:    []FinishedPlayer{seat(1, 1, false), seat(2, 2, true), seat(3, 3, true)},
	}
	out3 := NewRatingEngine().RateMode(Match3p, []FinishedMatch{m3}, tableAt, false)
	for _, id := range []int64{2, 3} {
		var row StandingRow
		for _, r := range out3.Individual {
			if r.PlayerID == id {
				row = r
			}
		}
		if math.Abs(row.Rating-wantR) > 0.1 {
			t.Errorf("3p timed-out player %d rating = %.1f, want %.1f (single loss vs player 1 at phi/2)", id, row.Rating, wantR)
		}
		if row.RD == nil || math.Abs(*row.RD-wantRD) > 0.1 {
			t.Errorf("3p timed-out player %d RD = %v, want %.1f", id, row.RD, wantRD)
		}
	}

	m2 := FinishedMatch{
		MatchID:    2,
		Mode:       Match1v1,
		FinishedAt: tableAt,
		Players:    []FinishedPlayer{seat(1, 1, true), seat(2, 2, true)},
	}
	out2 := NewRatingEngine().RateMode(Match1v1, []FinishedMatch{m2}, tableAt, false)
	for _, r := range out2.Individual {
		if r.Rating != 1500.0 {
			t.Errorf("2p double-timeout player %d rating = %.1f, want 1500.0", r.PlayerID, r.Rating)
		}
		if r.RD == nil || *r.RD != 350.0 {
			t.Errorf("2p double-timeout player %d RD = %v, want 350.0", r.PlayerID, r.RD)
		}
		if d := out2.MatchDeltas[MatchPlayerKey{MatchID: 2, PlayerID: r.PlayerID}].Delta; d != 0.0 {
			t.Errorf("2p double-timeout player %d delta = %.1f, want 0.0", r.PlayerID, d)
		}
	}
}

func Test3pSecondPlaceMovesWhenOpponentsDiffer(t *testing.T) {
	eq := FinishedMatch{
		MatchID:    1,
		Mode:       Match3p,
		FinishedAt: tableAt,
		Players:    []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false)},
	}
	outEq := NewRatingEngine().RateMode(Match3p, []FinishedMatch{eq}, tableAt, false)
	if d := outEq.MatchDeltas[MatchPlayerKey{MatchID: 1, PlayerID: 2}].Delta; d != 0.0 {
		t.Errorf("equal 3p 2nd place delta = %.1f, want 0.0", d)
	}
	for _, r := range outEq.Individual {
		if r.PlayerID == 2 && (r.RD == nil || *r.RD >= 350.0) {
			t.Errorf("equal 3p 2nd place RD = %v, want < 350.0", r.RD)
		}
	}

	p1 := &ratingState{id: 1, name: "Strong", rating: 1700, rd: 100, vol: 0.06, hasRD: true, games: 5}
	p2 := &ratingState{id: 2, name: "Mid", rating: 1500, rd: 150, vol: 0.06, hasRD: true, games: 5}
	p3 := &ratingState{id: 3, name: "Weak", rating: 1300, rd: 100, vol: 0.06, hasRD: true, games: 5}
	pass := passResult{
		indiv:  map[int64]*ratingState{1: p1, 2: p2, 3: p3},
		pairs:  map[pairKey]*ratingState{},
		deltas: map[MatchPlayerKey]MatchDelta{},
	}
	applyForwardMatches(&pass, []FinishedMatch{{
		MatchID:    2,
		Mode:       Match3p,
		FinishedAt: tableAt,
		Players:    []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false)},
	}}, updateGlicko2, MaxInactivityTierFFA, CalibrationThreshold3p, 0)

	w3 := math.Phi / 2.0
	wantR, _, _, _ := updateGlicko2Batch(1500, 150, 0.06, []matchOppGroup{{matchID: 2, opps: []oppOutcome{
		{rating: 1700, rd: 100, score: 0, teamScale: 1, weight: w3},
		{rating: 1300, rd: 100, score: 1, teamScale: 1, weight: w3},
	}}})
	wantDelta := round1(wantR - 1500)
	gotDelta := pass.deltas[MatchPlayerKey{MatchID: 2, PlayerID: 2}].Delta
	if gotDelta != wantDelta {
		t.Errorf("unequal 3p 2nd place delta = %.1f, want %.1f", gotDelta, wantDelta)
	}
	// Stronger 1st vs weaker 3rd means losing to 1st and beating 3rd still leaves a slight non-zero move when RDs differ,
	// so verify against exact asymmetric ratings too (1800 vs 1400).
	p1a := &ratingState{id: 1, name: "Strong", rating: 1800, rd: 100, vol: 0.06, hasRD: true, games: 5}
	p2a := &ratingState{id: 2, name: "Mid", rating: 1500, rd: 150, vol: 0.06, hasRD: true, games: 5}
	p3a := &ratingState{id: 3, name: "Weak", rating: 1400, rd: 100, vol: 0.06, hasRD: true, games: 5}
	passA := passResult{
		indiv:  map[int64]*ratingState{1: p1a, 2: p2a, 3: p3a},
		pairs:  map[pairKey]*ratingState{},
		deltas: map[MatchPlayerKey]MatchDelta{},
	}
	applyForwardMatches(&passA, []FinishedMatch{{
		MatchID:    3,
		Mode:       Match3p,
		FinishedAt: tableAt,
		Players:    []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false)},
	}}, updateGlicko2, MaxInactivityTierFFA, CalibrationThreshold3p, 0)
	wantRA, _, _, _ := updateGlicko2Batch(1500, 150, 0.06, []matchOppGroup{{matchID: 3, opps: []oppOutcome{
		{rating: 1800, rd: 100, score: 0, teamScale: 1, weight: w3},
		{rating: 1400, rd: 100, score: 1, teamScale: 1, weight: w3},
	}}})
	gotDeltaA := passA.deltas[MatchPlayerKey{MatchID: 3, PlayerID: 2}].Delta
	if gotDeltaA <= 0 || gotDeltaA != round1(wantRA-1500) {
		t.Errorf("asymmetric 3p 2nd place delta = %.1f, want positive %.1f", gotDeltaA, round1(wantRA-1500))
	}
}

func TestA2v2GameMovesBothTeammatesByTheTeamsResult(t *testing.T) {
	player := func(id int64, team, score int, out bool) FinishedPlayer {
		p := FinishedPlayer{PlayerID: id, Name: "p" + string(rune('0'+id)), Team: team, Result: "finished", Score: intPtr(score)}
		if out {
			p.Result = "timed_out"
		}
		return p
	}
	two := 2
	tests := []struct {
		name    string
		game    FinishedMatch
		winners []int64 // nil for a draw
		losers  []int64
	}{
		{"the higher culture sum wins", FinishedMatch{Players: []FinishedPlayer{player(1, 1, 200, false), player(2, 1, 160, false), player(3, 2, 180, false), player(4, 2, 150, false)}}, []int64{1, 2}, []int64{3, 4}},
		{"equal sums draw", FinishedMatch{Players: []FinishedPlayer{player(1, 1, 170, false), player(2, 1, 150, false), player(3, 2, 165, false), player(4, 2, 155, false)}}, nil, nil},
		{"a timeout forfeits the team however it scored", FinishedMatch{Players: []FinishedPlayer{player(1, 1, 300, true), player(2, 1, 160, false), player(3, 2, 100, false), player(4, 2, 100, false)}}, []int64{3, 4}, []int64{1, 2}},
		{"a pact ruling forfeits the team however it scored", FinishedMatch{RulingForfeitTeam: &two, Players: []FinishedPlayer{player(1, 1, 100, false), player(2, 1, 100, false), player(3, 2, 300, false), player(4, 2, 300, false)}}, []int64{1, 2}, []int64{3, 4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := rated(t, Match2v2, tt.game)
			if tt.winners == nil {
				for id, r := range got {
					if r != 1500 {
						t.Errorf("after a draw between equal teams player %d has %.1f, want 1500 unchanged", id, r)
					}
				}
				return
			}
			for _, id := range tt.winners {
				if got[id] <= 1500 {
					t.Errorf("winner %d has %.1f, want above 1500: %v", id, got[id], got)
				}
			}
			for _, id := range tt.losers {
				if got[id] >= 1500 {
					t.Errorf("loser %d has %.1f, want below 1500: %v", id, got[id], got)
				}
			}
		})
	}
}
