package leaderboardview

import (
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

func row(name string, cRating float64, opponents int, lastPlayed string, country, title string) store.LeaderboardRow {
	r := store.LeaderboardRow{Name: name, CRating: cRating, Rating: cRating + 100, Opponents: opponents, WinRate: 50}
	if lastPlayed != "" {
		d := day(lastPlayed)
		r.LastPlayed = &d
	}
	if country != "" {
		r.Country = &country
	}
	if title != "" {
		r.Title = &store.Title{Code: title}
	}
	return r
}

func names(rows []Row) []string {
	var got []string
	for _, r := range rows {
		got = append(got, r.Name)
	}
	return got
}

var cutoff = day("2025-05-31")

var defaults = Query{Status: "active", MinOpps: 30, Sort: "rank", Order: "asc", InactiveOnOrBefore: cutoff}

func TestSelectKeepsTheSamePoolAsTheSite(t *testing.T) {
	rows := []store.LeaderboardRow{
		row("active", 1800, 40, "2026-01-01", "", ""),
		row("few", 1990, 29, "2026-01-01", "", ""),
		row("retired", 1900, 50, "2025-05-31", "", ""),
		row("never", 1950, 50, "", "", ""),
		row("gm", 1700, 40, "2026-01-01", "", "GM"),
	}
	tests := []struct {
		name  string
		query Query
		want  []string
		ranks []int
	}{
		{name: "defaults", query: defaults, want: []string{"active", "gm"}, ranks: []int{1, 2}},
		{name: "inactive", query: Query{Status: "inactive", MinOpps: 30, Sort: "rank", Order: "asc", InactiveOnOrBefore: cutoff}, want: []string{"never", "retired"}},
		{name: "all", query: Query{Status: "all", Sort: "rank", Order: "asc", InactiveOnOrBefore: cutoff}, want: []string{"few", "never", "retired", "active", "gm"}},
		{name: "title", query: Query{Status: "active", MinOpps: 30, Title: "GM", Sort: "rank", Order: "asc", InactiveOnOrBefore: cutoff}, want: []string{"gm"}, ranks: []int{1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Select(rows, tt.query)
			if !slices.Equal(names(got), tt.want) {
				t.Errorf("Select = %q, want %q", names(got), tt.want)
			}
			for i, want := range tt.ranks {
				if got[i].DisplayRank != want {
					t.Errorf("%s's rank = %d, want %d", got[i].Name, got[i].DisplayRank, want)
				}
			}
		})
	}
}

func TestSelectMarksActivePlayers(t *testing.T) {
	got := Select([]store.LeaderboardRow{row("new", 1500, 5, "2026-01-01", "", ""), row("old", 1400, 5, "2020-01-01", "", "")},
		Query{Status: "all", Sort: "rank", Order: "asc", InactiveOnOrBefore: cutoff})
	if !got[0].Active || got[1].Active {
		t.Errorf("active = %t, %t; want true, false", got[0].Active, got[1].Active)
	}
}

func TestSelectSearchesNamesAndCountries(t *testing.T) {
	rows := []store.LeaderboardRow{
		row("Annika", 1900, 40, "2026-01-01", "PL", ""),
		row("ann", 1800, 40, "2026-01-01", "", ""),
		row("Bob", 1700, 40, "2026-01-01", "DE", ""),
		row("Hannah", 1600, 40, "2026-01-01", "", ""),
	}
	tests := []struct {
		search string
		want   []string
		ranks  []int
	}{
		{search: "ANN", want: []string{"Annika", "ann", "Hannah"}, ranks: []int{1, 2, 4}},
		{search: "de", want: []string{"Bob"}},
		{search: "bob, hann ,", want: []string{"Bob", "Hannah"}},
		{search: "zzz"},
	}
	for _, tt := range tests {
		t.Run(tt.search, func(t *testing.T) {
			q := defaults
			q.Search = tt.search
			got := Select(rows, q)
			if !slices.Equal(names(got), tt.want) {
				t.Errorf("Select(search %q) = %q, want %q", tt.search, names(got), tt.want)
			}
			for i, want := range tt.ranks {
				if got[i].DisplayRank != want {
					t.Errorf("%s's rank = %d, want %d", got[i].Name, got[i].DisplayRank, want)
				}
			}
		})
	}
}

func TestSelectSortsEitherWay(t *testing.T) {
	rows := []store.LeaderboardRow{
		row("b", 1800, 60, "2026-01-01", "", ""),
		row("a", 1900, 40, "2026-01-01", "", ""),
		row("c", 1700, 50, "2026-02-01", "", ""),
	}
	tests := []struct {
		sort, order string
		want        []string
	}{
		{"rank", "asc", []string{"a", "b", "c"}},
		{"rank", "desc", []string{"c", "b", "a"}},
		{"name", "desc", []string{"c", "b", "a"}},
		{"opps", "desc", []string{"b", "c", "a"}},
		{"last_played", "desc", []string{"c", "a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.sort+" "+tt.order, func(t *testing.T) {
			q := defaults
			q.Sort, q.Order = tt.sort, tt.order
			if got := names(Select(rows, q)); !slices.Equal(got, tt.want) {
				t.Errorf("Select(sort %s %s) = %q, want %q", tt.sort, tt.order, got, tt.want)
			}
		})
	}
}

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestSelectUsesWhoPlayedInAYearsArchive(t *testing.T) {
	rows := []store.LeaderboardRow{row("ann", 1600, 0, "", "", ""), row("bob", 1700, 3, "", "", "")}
	played := map[string]bool{"bob": true}
	if got := names(Select(rows, Query{Status: "active", Played: played})); !slices.Equal(got, []string{"bob"}) {
		t.Errorf("active = %q, want bob, who played that year", got)
	}
	if got := names(Select(rows, Query{Status: "inactive", Played: played})); !slices.Equal(got, []string{"ann"}) {
		t.Errorf("inactive = %q, want ann", got)
	}
}

func TestFromYearTakesTheSeasonOrCareerRecord(t *testing.T) {
	last := time.Date(2024, 12, 20, 0, 0, 0, 0, time.UTC)
	board := store.YearBoard{Rows: []store.YearRow{
		{Name: "ann", Rating: 1690, RD: 30, CRating: 1600, LastPlayed: &last,
			Season: store.Record{Opponents: 3, Losses: 2, Draws: 1}, Career: store.Record{Opponents: 6, Wins: 3, Losses: 2, Draws: 1}},
		{Name: "bob", Rating: 1740, RD: 30, CRating: 1650, Career: store.Record{Opponents: 4, Wins: 1, Losses: 3}},
	}}
	season, played := FromYear(board, "season")
	if !played["ann"] || played["bob"] || len(played) != 1 {
		t.Errorf("played = %v, want ann only", played)
	}
	if a := season[0]; a.Opponents != 3 || a.Wins != 0 || a.Losses != 2 || a.Draws != 1 || a.WinRate != 16.7 || a.LastPlayed != &last {
		t.Errorf("ann's season row = %+v", a)
	}
	career, _ := FromYear(board, "career")
	if a := career[0]; a.Opponents != 6 || a.Wins != 3 || a.WinRate != 58.3 {
		t.Errorf("ann's career row = %+v", a)
	}
}

func TestInactiveCutoffIsTwelveMonthsBeforeTheRunsLastGame(t *testing.T) {
	last := day("2026-08-31")
	if got := InactiveCutoff(&last); !got.Equal(day("2025-08-31")) {
		t.Errorf("InactiveCutoff(2026-08-31) = %s, want 2025-08-31", got.Format(time.DateOnly))
	}
	if got := InactiveCutoff(nil); !got.Equal(day("2025-05-31")) {
		t.Errorf("InactiveCutoff(none) = %s, want upstream's 2025-05-31 for a run that recorded no last game", got.Format(time.DateOnly))
	}
}

func TestSelectUsesTheQuerysCutoff(t *testing.T) {
	rows := []store.LeaderboardRow{row("summer", 1500, 40, "2025-07-01", "", "")}
	early := Select(rows, Query{Status: "active", Sort: "rank", Order: "asc", InactiveOnOrBefore: day("2025-05-31")})
	late := Select(rows, Query{Status: "active", Sort: "rank", Order: "asc", InactiveOnOrBefore: day("2025-08-31")})
	if len(early) != 1 || len(late) != 0 {
		t.Errorf("a player last seen 2025-07-01: active by 2025-05-31's cutoff = %d rows, by 2025-08-31's = %d; want 1, 0", len(early), len(late))
	}
}

// listed is r with its figures in the run's list.
func listed(r store.LeaderboardRow, cRating float64) store.LeaderboardRow {
	r.List = &store.ListFigures{Rating: cRating + 100, RD: 40, CRating: cRating, Rank: 1}
	return r
}

func TestSelectRanksByTheListUnlessAskedForLive(t *testing.T) {
	rows := []store.LeaderboardRow{
		listed(row("fell this month", 1700, 40, "2026-01-01", "", ""), 1800),
		listed(row("rose this month", 1790, 40, "2026-01-01", "", ""), 1750),
		row("first rated this month", 1900, 40, "2026-01-01", "", ""),
	}
	live := defaults
	live.Live = true
	for _, tt := range []struct {
		name  string
		q     Query
		want  []string
		first float64
	}{
		{"the list ranks by its own figures and leaves out who is not on it", defaults, []string{"fell this month", "rose this month"}, 1800},
		{"Live ranks everyone by the figures so far", live, []string{"first rated this month", "rose this month", "fell this month"}, 1900},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Select(rows, tt.q)
			if !slices.Equal(names(got), tt.want) {
				t.Fatalf("Select = %v, want %v", names(got), tt.want)
			}
			if got[0].CRating != tt.first {
				t.Errorf("the first row's conservative rating = %v, want %v", got[0].CRating, tt.first)
			}
		})
	}
}

func TestSelectShowsARunWithNoListByItsOnlyFigures(t *testing.T) {
	rows := []store.LeaderboardRow{row("a", 1800, 40, "2026-01-01", "", ""), row("b", 1700, 40, "2026-01-01", "", "")}

	if got := names(Select(rows, defaults)); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("Select of a run with no list = %v, want [a b]", got)
	}
}

func TestListMonthIsTheMonthAfterTheListsLastDay(t *testing.T) {
	for _, tt := range []struct{ through, want string }{
		{"2026-11-30", "2026-12"},
		{"2026-12-31", "2027-01"},
		{"2028-02-29", "2028-03"},
	} {
		if got := ListMonth(day(tt.through)); got != tt.want {
			t.Errorf("ListMonth(%s) = %s, want %s", tt.through, got, tt.want)
		}
	}
}

func TestActiveFromCountsAYearBackFromTheBoardsLastDay(t *testing.T) {
	listDay, lastGame := day("2026-11-30"), day("2026-12-14")
	for _, tt := range []struct {
		name    string
		listDay *time.Time
		live    bool
		want    string
	}{
		{"the list counts from its last day", &listDay, false, "2025-11-30"},
		{"Live counts from the last game", &listDay, true, "2025-12-14"},
		{"a run that kept no list counts from its last game", nil, false, "2025-12-14"},
	} {
		if got := ActiveFrom(tt.listDay, &lastGame, tt.live).Format(time.DateOnly); got != tt.want {
			t.Errorf("%s: ActiveFrom = %s, want %s", tt.name, got, tt.want)
		}
	}
}
