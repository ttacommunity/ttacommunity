// Unit tests of a player's seat statistics, worked out from their counts by seat: no database.
package store

import (
	"fmt"
	"testing"
)

func TestSeatStats(t *testing.T) {
	counts := []seatCount{
		{playerCount: 2, seat: 1, games: 2, cultureGames: 2, wins: 1, draws: 1, avgCulture: 140, p1: 2},
		{playerCount: 2, seat: 2, games: 1, cultureGames: 1, avgCulture: 110, p2: 1},
		{playerCount: 3, seat: 1, games: 1, cultureGames: 1, wins: 1, avgCulture: 200, p1: 1},
	}
	got := seatStats("ann", true, true, counts)
	if got.Name != "ann" || !got.Unrated || len(got.Groups) != 3 {
		t.Fatalf("stats = %+v, want ann's, unrated, a group for each of 2, 3 and 4 players", got)
	}
	o := got.Overall
	if o.TotalGames != 4 || o.TotalWins != 2 || o.TotalDraws != 1 || o.WinRate != 50 || !culture(o.AvgCulture, 147.5) {
		t.Errorf("overall = %+v, want 4 games, 2 wins, 1 draw, 50%%, culture 147.5 weighted by games", o)
	}
	two := got.Groups[0]
	if two.TotalGames != 3 || two.WinRate != 33.33 || !culture(two.AvgCulture, 130) {
		t.Errorf("two-player group = %+v, want 3 games, 33.33%%, culture 130", two)
	}
	seat1 := two.Seats[0]
	if seat1.WinRate != 50 || seat1.DeltaWinRate != 16.67 || len(seat1.Places) != 2 || seat1.Places[0].Rate != 100 {
		t.Errorf("two-player seat 1 = %+v, want 50%%, 16.67 above its group, first both times", seat1)
	}
	if empty := got.Groups[2]; empty.TotalGames != 0 || len(empty.Seats) != 4 || len(empty.Seats[3].Places) != 4 || empty.Seats[3].Places[3].Count != 0 {
		t.Errorf("four-player group = %+v, want every seat and place shown at nought", empty)
	}
	if o.StrongestSeat == nil || o.StrongestSeat.PlayerCount != 2 || o.StrongestSeat.Seat != 1 {
		t.Errorf("strongest = %+v, want two-player seat 1", o.StrongestSeat)
	}
	if o.WeakestSeat == nil || o.WeakestSeat.PlayerCount != 2 || o.WeakestSeat.Seat != 2 {
		t.Errorf("weakest = %+v, want two-player seat 2", o.WeakestSeat)
	}
}

func TestSeatStatsWithoutGames(t *testing.T) {
	got := seatStats("ann", true, false, nil)
	if got.Overall.TotalGames != 0 || got.Overall.WinRate != 0 || got.Overall.StrongestSeat != nil || got.Overall.WeakestSeat != nil {
		t.Errorf("overall = %+v, want nothing and no strongest or weakest seat", got.Overall)
	}
}

func TestSeatStatsAverageCultureOverTheGamesThatRecordedIt(t *testing.T) {
	counts := []seatCount{
		{playerCount: 3, seat: 1, games: 4, cultureGames: 3, avgCulture: 100, p1: 4},
		{playerCount: 3, seat: 2, games: 2, cultureGames: 0, p2: 2},
		{playerCount: 3, seat: 3, games: 1, cultureGames: 1, avgCulture: 200, p3: 1},
	}
	got := seatStats("ann", true, false, counts)
	three := got.Groups[1]
	for _, tt := range []struct {
		name string
		got  *float64
		want float64
		none bool
	}{
		{name: "a seat with some placings only: its culture games' average", got: three.Seats[0].AvgCulture, want: 100},
		{name: "a seat of placings only: none", got: three.Seats[1].AvgCulture, none: true},
		{name: "the group: weighted by culture games, 3 of 100 and 1 of 200", got: three.AvgCulture, want: 125},
		{name: "overall: the same games", got: got.Overall.AvgCulture, want: 125},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.none && tt.got != nil || !tt.none && !culture(tt.got, tt.want) {
				t.Errorf("average culture = %s, want %v (none: %v)", cultureText(tt.got), tt.want, tt.none)
			}
		})
	}
	if three.TotalGames != 7 || three.Seats[1].Games != 2 {
		t.Errorf("games = %d, seat 2's %d, want 7 and 2: placings-only games still count", three.TotalGames, three.Seats[1].Games)
	}
}

// culture says whether an average culture is there and equals want.
func culture(got *float64, want float64) bool { return got != nil && *got == want }

// cultureText writes an average culture for a failure message: its value, or none.
func cultureText(c *float64) string {
	if c == nil {
		return "none"
	}
	return fmt.Sprint(*c)
}
