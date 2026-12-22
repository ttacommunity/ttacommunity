// How a 3- or 4-player game's places, ties, timeouts and forfeits, and a 2v2 game's team result, move ratings.
package pulse

import (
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
	out := NewRatingEngine("glicko2").RateMode(mode, []FinishedMatch{game}, tableAt, false)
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
	duel := rated(t, Match1v1, FinishedMatch{Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false)}})[1] - 1500
	three := rated(t, Match3p, FinishedMatch{Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false)}})[1] - 1500
	four := rated(t, Match4p, FinishedMatch{Players: []FinishedPlayer{seat(1, 1, false), seat(2, 2, false), seat(3, 3, false), seat(4, 4, false)}})[1] - 1500
	// Each opponent weighs 1/sqrt(n-1): beating two is 1.25 duels' gain and three 1.41; whole weights would give 1.52 and 1.85.
	if three <= duel || three >= 1.4*duel || four <= three || four >= 1.6*duel {
		t.Errorf("winners gained 1v1 %.1f, 3p %.1f, 4p %.1f; want each more than the last, 3p under 1.4 duels and 4p under 1.6", duel, three, four)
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
