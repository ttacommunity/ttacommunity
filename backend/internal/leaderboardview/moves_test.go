package leaderboardview

import (
	"fmt"
	"slices"
	"testing"

	"ttacommunity/backend/internal/store"
)

// onList is a player on a run's list at cRating, last playing on lastPlayed, with 40 opponents.
func onList(name string, cRating float64, lastPlayed string) store.LeaderboardRow {
	r := row(name, cRating, 40, lastPlayed, "", "")
	r.List = &store.ListFigures{CRating: cRating}
	return r
}

// placesOf writes each place as "name was>place".
func placesOf(places []store.ListPlace) []string {
	var got []string
	for _, p := range places {
		got = append(got, fmt.Sprintf("%s %d>%d", p.Name, p.Was, p.Place))
	}
	return got
}

func TestMovesComparePlacesWithTheMonthBefore(t *testing.T) {
	// p01 to p101 at 1999 down to 1899 in both months; the others move around them.
	var rows []store.LeaderboardRow
	var before []store.HistoryRow
	for i := 1; i <= 101; i++ {
		name, c := fmt.Sprintf("p%02d", i), 2000-float64(i)
		rows, before = append(rows, onList(name, c, "2026-12-01")), append(before, store.HistoryRow{Name: name, CRating: c})
	}
	// Two smaller rises, above and below riser's, that change no place.
	before[1].CRating, before[59].CRating = 1997.9, 1939.5
	rows = append(rows,
		onList("riser", 1996.5, "2026-12-01"),
		onList("newcomer", 1950.5, "2026-12-01"),
		onList("gone quiet", 1999.5, "2025-12-15"),
		onList("below the board", 1500, "2026-12-01"),
	)
	before = append(before, store.HistoryRow{Name: "riser", CRating: 1800}, store.HistoryRow{Name: "gone quiet", CRating: 1999.5},
		store.HistoryRow{Name: "below the board", CRating: 1000}, store.HistoryRow{Name: "since hidden", CRating: 2500})

	got := MovesOf(rows, day("2026-12-31"), before, day("2026-11-30"))
	wantTop := []string{"p01 2>1", "p02 3>2", "p03 4>3", "riser 103>4", "p04 5>5", "p05 6>6", "p06 7>7", "p07 8>8", "p08 9>9", "p09 10>10"}
	if top := placesOf(got.Top); !slices.Equal(top, wantTop) {
		t.Errorf("top 10 = %q, want %q", top, wantTop)
	}
	if out := placesOf(got.Out); !slices.Equal(out, []string{"gone quiet 1>0"}) {
		t.Errorf("out of the top 10 = %q, want gone quiet, now inactive", out)
	}
	if entered := placesOf(got.New); !slices.Equal(entered, []string{"riser 103>4", "newcomer 0>51"}) {
		t.Errorf("new in the top 100 = %q, want riser from 103rd and newcomer from nowhere", entered)
	}
	if c := got.Climber; c == nil || c.Name != "riser" || c.Changed != 196.5 {
		t.Errorf("climber = %+v, want riser by 196.5: a bigger rise below the top 100 does not count", c)
	}
}

func TestNobodyMovesWithoutAMonthBefore(t *testing.T) {
	got := MovesOf([]store.LeaderboardRow{onList("ann", 1900, "2026-12-01")}, day("2026-12-31"), nil, day("0001-01-01"))
	if top := placesOf(got.Top); !slices.Equal(top, []string{"ann 1>1"}) || got.Climber != nil || got.New != nil || got.Out != nil {
		t.Errorf("moves = %+v, want ann first and nobody moved", got)
	}
}
