// Unit tests of the decisions the player readers make after reading: no database.
package store

import (
	"errors"
	"maps"
	"reflect"
	"testing"
	"time"
)

func TestPickByCase(t *testing.T) {
	ann, annLower, nim, nimLower := namedPlayer{1, "Ann"}, namedPlayer{2, "ann"}, namedPlayer{3, "Nimbusnim"}, namedPlayer{4, "nimbusnim"}
	tests := []struct {
		name   string
		found  []namedPlayer
		asked  string
		want   namedPlayer
		wantOK bool
		err    error
	}{
		{name: "the exact name", found: []namedPlayer{ann}, asked: "Ann", want: ann, wantOK: true},
		{name: "another case, one match", found: []namedPlayer{ann}, asked: "aNN", want: ann, wantOK: true},
		{name: "the exact name among two cases", found: []namedPlayer{nim, nimLower}, asked: "nimbusnim", want: nimLower, wantOK: true},
		{name: "another case, two matches", found: []namedPlayer{nim, nimLower}, asked: "NIMBUSNIM", err: ErrPlayerNotFound},
		{name: "another case of one of two", found: []namedPlayer{ann, annLower}, asked: "ANN", err: ErrPlayerNotFound},
		{name: "nobody", asked: "zed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := pickByCase(tt.found, tt.asked)
			if got != tt.want || ok != tt.wantOK || !errors.Is(err, tt.err) {
				t.Errorf("pickByCase(%v, %q) = %v, %v, %v; want %v, %v, %v", tt.found, tt.asked, got, ok, err, tt.want, tt.wantOK, tt.err)
			}
		})
	}
}

func TestGameTotals(t *testing.T) {
	jan, mar := day("2025-01-05"), day("2025-03-01")
	tests := []struct {
		name     string
		counts   []formatGames
		want     map[int]int
		wantLast *time.Time
	}{
		{name: "no games", want: map[int]int{0: 0}},
		{name: "one format", counts: []formatGames{{format: 2, games: 3, last: jan}}, want: map[int]int{0: 3, 2: 3}, wantLast: &jan},
		{name: "every format, the latest game of any", counts: []formatGames{{2, 3, mar}, {4, 1, jan}},
			want: map[int]int{0: 4, 2: 3, 4: 1}, wantLast: &mar},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, last := gameTotals(tt.counts)
			if !maps.Equal(got, tt.want) || !reflect.DeepEqual(last, tt.wantLast) {
				t.Errorf("gameTotals(%v) = %v, %v; want %v, %v", tt.counts, got, last, tt.want, tt.wantLast)
			}
		})
	}
}

func TestPageOf(t *testing.T) {
	tests := []struct {
		name                string
		total, asked        int
		wantPage, wantPages int
	}{
		{name: "no games is one empty page", total: 0, asked: 1, wantPage: 1, wantPages: 1},
		{name: "a full page", total: gamesPerPage, asked: 1, wantPage: 1, wantPages: 1},
		{name: "one more starts a page", total: gamesPerPage + 1, asked: 2, wantPage: 2, wantPages: 2},
		{name: "a page past the last gives the last", total: gamesPerPage + 1, asked: 9, wantPage: 2, wantPages: 2},
		{name: "a page before the first gives the first", total: gamesPerPage + 1, asked: 0, wantPage: 1, wantPages: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if page, pages := pageOf(tt.total, tt.asked); page != tt.wantPage || pages != tt.wantPages {
				t.Errorf("pageOf(%d, %d) = %d, %d; want %d, %d", tt.total, tt.asked, page, pages, tt.wantPage, tt.wantPages)
			}
		})
	}
}

func TestInListedOrder(t *testing.T) {
	listed := []PlayerMatch{
		{ID: 7, Date: day("2025-03-01"), PlayerCount: 3, Rated: true},
		{ID: 5, Date: day("2025-01-05"), PlayerCount: 2},
	}
	games := []PlayerMatch{
		{ID: 5, Tournament: "Cup", Date: day("2024-12-31"), PlayerCount: 2, Seats: []Seat{{"ann", 9}, {"bob", 5}}},
		{ID: 7, Tournament: "League", Date: day("2025-01-10"), PlayerCount: 4, Seats: []Seat{{"ann", 1}}},
	}
	got := inListedOrder(listed, games)
	want := []PlayerMatch{
		{ID: 7, Tournament: "League", Date: day("2025-03-01"), PlayerCount: 3, Rated: true, Seats: []Seat{{"ann", 1}}},
		{ID: 5, Tournament: "Cup", Date: day("2025-01-05"), PlayerCount: 2, Seats: []Seat{{"ann", 9}, {"bob", 5}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("inListedOrder = %+v, want the listed order with the list's date, format and rated: %+v", got, want)
	}
}

func TestDistinctAsked(t *testing.T) {
	at := []PlayerAt{{"ann", "2025-01"}, {"ann", "2025-01"}, {"", "2025-01"}, {"bob", ""}, {"bob", "2024-12"}}
	names, months := distinctAsked(at)
	if want := []string{"ann", "bob"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %q, want %q: once each, none empty", names, want)
	}
	if want := []string{"2025-01-01", "2024-12-01"}; !reflect.DeepEqual(months, want) {
		t.Errorf("months = %q, want each month's first day %q", months, want)
	}
}

func TestWithCareerTotals(t *testing.T) {
	years := []CareerYear{
		{Year: 2023, Opponents: 4, Wins: 2, Losses: 1, Draws: 1},
		{Year: 2024, Opponents: 3, Wins: 1, Losses: 2},
	}
	withCareerTotals(years, map[int]float64{2024: 1650}, map[int]float64{2023: 1600, 2024: 1640})
	if y := years[1]; y.CareerOpponents != 7 || y.CareerWins != 3 || y.CareerLosses != 3 || y.CareerDraws != 1 {
		t.Errorf("2024's career = %d opponents, %d-%d-%d; want 7, 3-3-1", y.CareerOpponents, y.CareerWins, y.CareerLosses, y.CareerDraws)
	}
	if y := years[0]; y.PeakRating != nil || y.YearEnd == nil || *y.YearEnd != 1600 {
		t.Errorf("2023's peak %v and year end %v; want none and 1600", y.PeakRating, y.YearEnd)
	}
	if y := years[1]; y.PeakRating == nil || *y.PeakRating != 1650 || *y.YearEnd != 1640 {
		t.Errorf("2024's peak %v and year end %v; want 1650 and 1640", y.PeakRating, y.YearEnd)
	}
}

func TestPeaksOf(t *testing.T) {
	points := []periodRating{
		{date: day("2023-06-30"), rating: 1600.04, c: 1500},
		{date: day("2023-12-31"), rating: 1650, c: 1560},
		{date: day("2024-06-30"), rating: 1650, c: 1590},
		{date: day("2024-12-31"), rating: 1620, c: 1550},
	}
	yearPeak, yearEnd, peak, peakC := peaksOf(points, nil)
	if want := map[int]float64{2023: 1650, 2024: 1650}; !maps.Equal(yearPeak, want) {
		t.Errorf("year peaks = %v, want %v", yearPeak, want)
	}
	if want := map[int]float64{2023: 1650, 2024: 1620}; !maps.Equal(yearEnd, want) {
		t.Errorf("year ends = %v, want %v", yearEnd, want)
	}
	if peak == nil || peak.Rating != 1650 || !peak.Date.Equal(day("2023-12-31")) || peakC != 1560 {
		t.Errorf("peak = %+v at c %v; want 1650 on its first period, 2023-12-31, at c 1560", peak, peakC)
	}
	if yearPeak, yearEnd, peak, _ := peaksOf(nil, nil); len(yearPeak) != 0 || len(yearEnd) != 0 || peak != nil {
		t.Errorf("peaksOf(no history) = %v, %v, %v; want nothing", yearPeak, yearEnd, peak)
	}
}

func TestPeaksOfTakesTheCareerPeakFromTheMonthsRatings(t *testing.T) {
	points := []periodRating{{date: day("2026-11-30"), rating: 1650}, {date: day("2026-12-01"), rating: 1700}}
	closed, before := day("2026-11-30"), day("2026-10-31")
	yearPeak, _, peak, _ := peaksOf(points, &closed)
	if peak == nil || peak.Rating != 1650 || yearPeak[2026] != 1700 {
		t.Errorf("peak = %+v, 2026's %v; want the career's 1650 of 30 November, and the year's 1700", peak, yearPeak[2026])
	}
	if _, _, peak, _ := peaksOf(points, &before); peak != nil {
		t.Errorf("peak of a player first rated since = %+v, want none", peak)
	}
}

func TestPeaksOfRoundsToATenth(t *testing.T) {
	_, _, peak, _ := peaksOf([]periodRating{{date: day("2024-01-31"), rating: 1600.04}, {date: day("2024-02-29"), rating: 1600.01}}, nil)
	if peak == nil || peak.Rating != 1600 || !peak.Date.Equal(day("2024-01-31")) {
		t.Errorf("peak = %+v; want 1600.0 on 2024-01-31, the first period at the rounded highest", peak)
	}
}
