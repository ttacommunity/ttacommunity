package store

import (
	"math"
	"slices"
	"testing"
	"time"
)

func TestMyGameFiguresCountEachFormatAndEveryFormatTogether(t *testing.T) {
	seats := []PlayedSeat{
		{Date: day("2024-03-01"), Tournament: "Duel A", Players: 2, Place: 1, Outcome: "finished", Culture: 150},
		{Date: day("2025-06-01"), Tournament: "Duel B", Players: 2, Place: 2, Outcome: "resigned", Culture: 0},
		{Date: day("2024-01-01"), Tournament: "Four A", Players: 4, Place: 4, Outcome: "timed_out", Culture: 0},
		{Date: day("2026-02-01"), Tournament: "Four B", Players: 4, Place: 3, Outcome: "finished", Culture: 90},
	}
	for _, tt := range []struct {
		name                                    string
		format                                  int
		games, won, second, third, fourth       int
		resigned, timedOut                      int
		first, last, lastResigned, lastTimedOut *time.Time
	}{
		{"every format", 0, 4, 1, 1, 1, 1, 1, 1, ptr(day("2024-01-01")), ptr(day("2026-02-01")), ptr(day("2025-06-01")), ptr(day("2024-01-01"))},
		{"2 players", 2, 2, 1, 1, 0, 0, 1, 0, ptr(day("2024-03-01")), ptr(day("2025-06-01")), ptr(day("2025-06-01")), nil},
		{"3 players, none played", 3, 0, 0, 0, 0, 0, 0, 0, nil, nil, nil, nil},
		{"4 players", 4, 2, 0, 0, 1, 1, 0, 1, ptr(day("2024-01-01")), ptr(day("2026-02-01")), nil, ptr(day("2024-01-01"))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := figuresIn(t, MyGameFigures(seats), tt.format)
			counts := [][2]int{{got.Games, tt.games}, {got.Won, tt.won}, {got.Second, tt.second}, {got.Third, tt.third},
				{got.Fourth, tt.fourth}, {got.Resigned, tt.resigned}, {got.TimedOut, tt.timedOut}}
			for i, c := range counts {
				if c[0] != c[1] {
					t.Errorf("count %d (games, won, 2nd, 3rd, 4th, resigned, timed out) = %d, want %d", i, c[0], c[1])
				}
			}
			days := [][2]*time.Time{{got.First, tt.first}, {got.Last, tt.last}, {got.LastResigned, tt.lastResigned}, {got.LastTimedOut, tt.lastTimedOut}}
			for i, d := range days {
				if !sameDay(d[0], d[1]) {
					t.Errorf("day %d (first, last, last resigned, last timed out) = %v, want %v", i, d[0], d[1])
				}
			}
		})
	}
}

func TestMyGameFiguresNameTheFirstGameOfTheHighestAndLowestFinishedCulture(t *testing.T) {
	for _, tt := range []struct {
		name         string
		seats        []PlayedSeat
		highest      *CultureGame
		lowestFinish *CultureGame
	}{
		{"none played", nil, nil, nil},
		{"the earliest of equal cultures", []PlayedSeat{
			{Date: day("2025-01-01"), Tournament: "Later", Players: 2, Place: 1, Outcome: "finished", CultureCounts: true, Culture: 200},
			{Date: day("2024-01-01"), Tournament: "Earlier", Players: 2, Place: 1, Outcome: "finished", CultureCounts: true, Culture: 200},
			{Date: day("2023-01-01"), Tournament: "Low", Players: 2, Place: 2, Outcome: "finished", CultureCounts: true, Culture: 40},
		}, &CultureGame{Culture: 200, Tournament: "Earlier", Date: day("2024-01-01")}, &CultureGame{Culture: 40, Tournament: "Low", Date: day("2023-01-01")}},
		{"a resigned, timed-out or unrecorded game does not count", []PlayedSeat{
			{Date: day("2024-01-01"), Tournament: "Played", Players: 2, Place: 1, Outcome: "finished", CultureCounts: true, Culture: 120},
			{Date: day("2024-02-01"), Tournament: "Resigned", Players: 2, Place: 2, Outcome: "resigned", Culture: 0},
			{Date: day("2024-03-01"), Tournament: "Timed out", Players: 2, Place: 2, Outcome: "timed_out", Culture: 0},
			{Date: day("2024-04-01"), Tournament: "Unknown", Players: 2, Place: 2, Outcome: "", Culture: 0},
		}, &CultureGame{Culture: 120, Tournament: "Played", Date: day("2024-01-01")}, &CultureGame{Culture: 120, Tournament: "Played", Date: day("2024-01-01")}},
		{"none finished", []PlayedSeat{
			{Date: day("2024-02-01"), Tournament: "Resigned", Players: 2, Place: 2, Outcome: "resigned", Culture: 0},
		}, nil, nil},
		{"a win when everyone else quit: the game ended early", []PlayedSeat{
			{Date: day("2024-02-01"), Tournament: "Early", Players: 2, Place: 1, Outcome: "finished", Culture: 30},
		}, nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := figuresIn(t, MyGameFigures(tt.seats), 0)
			if !sameCulture(got.Highest, tt.highest) {
				t.Errorf("highest = %+v, want %+v", got.Highest, tt.highest)
			}
			if !sameCulture(got.LowestFinished, tt.lowestFinish) {
				t.Errorf("lowest finished = %+v, want %+v", got.LowestFinished, tt.lowestFinish)
			}
		})
	}
}

func TestMyGameFiguresAverageTheCultureOfFinishedGamesOnly(t *testing.T) {
	for _, tt := range []struct {
		name  string
		seats []PlayedSeat
		want  *float64
	}{
		{"none played", nil, nil},
		{"finished games", []PlayedSeat{
			{Date: day("2024-01-01"), Players: 2, Place: 1, Outcome: "finished", CultureCounts: true, Culture: 100},
			{Date: day("2024-02-01"), Players: 2, Place: 2, Outcome: "finished", CultureCounts: true, Culture: 150},
		}, ptr(125.0)},
		{"resigned, timed out and unrecorded games left out", []PlayedSeat{
			{Date: day("2024-01-01"), Players: 2, Place: 1, Outcome: "finished", CultureCounts: true, Culture: 90},
			{Date: day("2024-02-01"), Players: 2, Place: 2, Outcome: "resigned", Culture: 0},
			{Date: day("2024-03-01"), Players: 2, Place: 2, Outcome: "timed_out", Culture: 0},
			{Date: day("2024-04-01"), Players: 2, Place: 2, Outcome: "", Culture: 0},
		}, ptr(90.0)},
		{"none finished", []PlayedSeat{{Date: day("2024-02-01"), Players: 2, Place: 2, Outcome: "resigned", Culture: 0}}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := figuresIn(t, MyGameFigures(tt.seats), 0).AverageFinished
			if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
				t.Errorf("average finished = %v, want %v", deref(got), deref(tt.want))
			}
		})
	}
}

func deref(f *float64) any {
	if f == nil {
		return nil
	}
	return *f
}

func TestMyGameFiguresListEveryFormatInOrder(t *testing.T) {
	got := MyGameFigures(nil)
	want := []int{0, 2, 3, 4}
	if len(got) != len(want) {
		t.Fatalf("formats = %d, want %d", len(got), len(want))
	}
	for i, f := range got {
		if f.Format != want[i] {
			t.Errorf("format %d = %d, want %d", i, f.Format, want[i])
		}
	}
}

// figuresIn returns the figures for format.
func figuresIn(t *testing.T, all []GameFigures, format int) GameFigures {
	t.Helper()
	for _, f := range all {
		if f.Format == format {
			return f
		}
	}
	t.Fatalf("no figures for format %d", format)
	return GameFigures{}
}

func sameDay(a, b *time.Time) bool {
	return (a == nil) == (b == nil) && (a == nil || a.Equal(*b))
}

func sameCulture(a, b *CultureGame) bool {
	return (a == nil) == (b == nil) && (a == nil || a.Culture == b.Culture && a.Tournament == b.Tournament && a.Date.Equal(b.Date))
}

// wonOn, tieOn and lostOn are seats of a 2-player game, fully played unless changed, on day d with the culture gap
// to the other player (positive when ahead).
func wonOn(d string, by float64) PlayedSeat {
	return PlayedSeat{GameID: dayID(d), Date: day(d), Tournament: "T " + d, Players: 2, Place: 1, Outcome: "finished", CultureCounts: true, Culture: 100 + by, OtherBest: 100, WinnerCulture: 100 + by, AllFinished: true}
}

func tieOn(d string) PlayedSeat {
	s := wonOn(d, 0)
	s.Tied = true
	return s
}

func lostOn(d string, by float64) PlayedSeat {
	return PlayedSeat{GameID: dayID(d), Date: day(d), Tournament: "T " + d, Players: 2, Place: 2, Outcome: "finished", CultureCounts: true, Culture: 100, OtherBest: 100 + by, WinnerCulture: 100 + by, AllFinished: true}
}

// dayID numbers a game by its day, so games sort as their days do.
func dayID(d string) int64 { return day(d).Unix() }

func TestMyGameFiguresCountSoleWinsAndTiesApart(t *testing.T) {
	got := figuresIn(t, MyGameFigures([]PlayedSeat{wonOn("2024-01-01", 5), tieOn("2024-01-02"), lostOn("2024-01-03", 5)}), 0)
	if got.Won != 1 || got.Tied != 1 || got.Second != 1 {
		t.Errorf("won, tied, second = %d, %d, %d, want 1, 1, 1", got.Won, got.Tied, got.Second)
	}
}

func TestMyGameFiguresNameTheMarginsOfFullyPlayedGames(t *testing.T) {
	notPlayedOut := wonOn("2024-01-09", 200)
	notPlayedOut.AllFinished = false
	seats := []PlayedSeat{wonOn("2024-01-01", 30), wonOn("2024-01-02", 2), wonOn("2024-01-03", 2), tieOn("2024-01-04"),
		lostOn("2024-01-05", 1), lostOn("2024-01-06", 80), notPlayedOut}
	got := figuresIn(t, MyGameFigures(seats), 0)
	for _, tt := range []struct {
		name string
		got  *MarginGame
		by   float64
		on   string
	}{
		{"biggest win", got.BiggestWin, 30, "2024-01-01"},
		{"closest win, the earliest of equal ones, ties left out", got.ClosestWin, 2, "2024-01-02"},
		{"closest loss", got.ClosestLoss, 1, "2024-01-05"},
		{"heaviest defeat", got.HeaviestLoss, 80, "2024-01-06"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got == nil || tt.got.By != tt.by || !tt.got.Date.Equal(day(tt.on)) || tt.got.Tournament != "T "+tt.on || tt.got.GameID != dayID(tt.on) {
				t.Errorf("%s = %+v, want by %v on %s", tt.name, tt.got, tt.by, tt.on)
			}
		})
	}
}

func TestMyGameFiguresHaveNoMarginsWithoutFullyPlayedGames(t *testing.T) {
	s := wonOn("2024-01-01", 30)
	s.AllFinished = false
	got := figuresIn(t, MyGameFigures([]PlayedSeat{s}), 0)
	if got.BiggestWin != nil || got.ClosestWin != nil || got.ClosestLoss != nil || got.HeaviestLoss != nil {
		t.Errorf("margins = %+v %+v %+v %+v, want none", got.BiggestWin, got.ClosestWin, got.ClosestLoss, got.HeaviestLoss)
	}
}

func TestMyGameFiguresFindRunsInGameOrder(t *testing.T) {
	for _, tt := range []struct {
		name                        string
		seats                       []PlayedSeat
		longestWins, longestWinless int
		current                     int
		currentWon                  bool
	}{
		{"none played", nil, 0, 0, 0, false},
		{"runs counted in day order, whatever the order given", []PlayedSeat{
			lostOn("2024-01-06", 1), wonOn("2024-01-01", 1), wonOn("2024-01-02", 1), wonOn("2024-01-03", 1), lostOn("2024-01-04", 1),
			lostOn("2024-01-05", 1),
		}, 3, 3, 3, false},
		{"a tie breaks a winning run and starts a run without a win", []PlayedSeat{
			wonOn("2024-01-01", 1), wonOn("2024-01-02", 1), tieOn("2024-01-03"), wonOn("2024-01-04", 1),
		}, 2, 1, 1, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := figuresIn(t, MyGameFigures(tt.seats), 0)
			if got.LongestWins != tt.longestWins || got.LongestWinless != tt.longestWinless || got.CurrentRun != tt.current || got.CurrentRunWon != tt.currentWon {
				t.Errorf("runs = %d wins, %d without, current %d (won %v), want %d, %d, %d (won %v)", got.LongestWins, got.LongestWinless,
					got.CurrentRun, got.CurrentRunWon, tt.longestWins, tt.longestWinless, tt.current, tt.currentWon)
			}
		})
	}
}

func TestMyGameFiguresCountOpponentsWhoResignedOrTimedOut(t *testing.T) {
	a, b, c := wonOn("2024-01-01", 100), wonOn("2024-01-02", 100), lostOn("2024-01-03", 5)
	a.OpponentResigned, b.OpponentTimedOut, c.OpponentResigned = true, true, true
	got := figuresIn(t, MyGameFigures([]PlayedSeat{a, b, c}), 0)
	if got.OpponentResigned != 2 || got.OpponentTimedOut != 1 {
		t.Errorf("opponent resigned, timed out = %d, %d, want 2, 1", got.OpponentResigned, got.OpponentTimedOut)
	}
}

func TestMyGameFiguresNameTheGameOfTheHighestAndLowestCulture(t *testing.T) {
	high, low := wonOn("2024-01-01", 50), lostOn("2024-01-02", 50)
	got := figuresIn(t, MyGameFigures([]PlayedSeat{high, low}), 0)
	if got.Highest == nil || got.Highest.GameID != high.GameID || got.LowestFinished == nil || got.LowestFinished.GameID != low.GameID {
		t.Errorf("highest, lowest = %+v, %+v, want games %d and %d", got.Highest, got.LowestFinished, high.GameID, low.GameID)
	}
}

func TestMyGameFiguresCountAGameOfPlacingsOnlyButNoCultureFromIt(t *testing.T) {
	placed := func(d string, place int) PlayedSeat {
		return PlayedSeat{GameID: dayID(d), Date: day(d), Tournament: "T " + d, Players: 2, Place: place, Outcome: "placing_only"}
	}
	got := figuresIn(t, MyGameFigures([]PlayedSeat{placed("2018-01-01", 1), placed("2018-01-02", 2)}), 0)
	if got.Games != 2 || got.Won != 1 || got.Second != 1 {
		t.Errorf("games, won, second = %d, %d, %d, want 2, 1, 1", got.Games, got.Won, got.Second)
	}
	if got.Highest != nil || got.LowestFinished != nil || got.AverageFinished != nil {
		t.Errorf("highest, lowest, average = %v, %v, %v, want none", got.Highest, got.LowestFinished, got.AverageFinished)
	}
	if got.BiggestWin != nil || got.HeaviestLoss != nil {
		t.Errorf("biggest win, heaviest loss = %v, %v, want none", got.BiggestWin, got.HeaviestLoss)
	}
}

func TestSeatsInYearAreTheGamesPlayedThatYear(t *testing.T) {
	seats := []PlayedSeat{wonOn("2024-01-01", 1), lostOn("2024-12-31", 1), wonOn("2025-01-01", 1), wonOn("2026-06-01", 1)}
	for _, tt := range []struct {
		name string
		year int
		want []string
	}{
		{"from its first day to its last", 2024, []string{"2024-01-01", "2024-12-31"}},
		{"New Year's Day starts the next", 2025, []string{"2025-01-01"}},
		{"a year without games", 2023, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, s := range SeatsInYear(seats, tt.year) {
				got = append(got, s.Date.Format("2006-01-02"))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("SeatsInYear(%d) = %v, want %v", tt.year, got, tt.want)
			}
		})
	}
}

func TestAYearsRunsOfWinsStopAtItsEdges(t *testing.T) {
	seats := []PlayedSeat{wonOn("2024-12-30", 1), wonOn("2024-12-31", 1), wonOn("2025-01-01", 1), wonOn("2025-01-02", 1), lostOn("2025-01-03", 1)}
	for _, tt := range []struct {
		name                 string
		year                 int
		longestWins, current int
		currentWon           bool
	}{
		{"a past year's current run is the one it ended on", 2024, 2, 2, true},
		{"a run carried in from the year before counts only this year's games", 2025, 2, 1, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := figuresIn(t, MyGameFigures(SeatsInYear(seats, tt.year)), 0)
			if got.LongestWins != tt.longestWins || got.CurrentRun != tt.current || got.CurrentRunWon != tt.currentWon {
				t.Errorf("%d's runs = %d wins, current %d (won %v), want %d, current %d (won %v)", tt.year, got.LongestWins, got.CurrentRun,
					got.CurrentRunWon, tt.longestWins, tt.current, tt.currentWon)
			}
		})
	}
}

func TestRatedGamesAfterCountsEachFormatsRatedGames(t *testing.T) {
	rated := func(day string, players int) PlayedSeat {
		s := wonOn(day, 1)
		s.Rated, s.Players = true, players
		return s
	}
	unrated := rated("2026-12-05", 2)
	unrated.Rated = false
	seats := []PlayedSeat{rated("2026-11-30", 2), rated("2026-12-01", 2), rated("2026-12-20", 2), rated("2026-12-20", 4), unrated}

	got := RatedGamesAfter(seats, time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	for format, want := range map[int]int{0: 3, 2: 2, 3: 0, 4: 1} {
		if got[format] != want {
			t.Errorf("RatedGamesAfter 30 November, format %d = %d, want %d: rated games from 1 December", format, got[format], want)
		}
	}
}

func TestPlayedYearsAreEachYearWithGamesNewestFirst(t *testing.T) {
	seats := []PlayedSeat{wonOn("2024-03-01", 1), lostOn("2026-01-01", 1), wonOn("2024-12-31", 1), wonOn("2022-06-01", 1)}
	if got, want := PlayedYears(seats), []int{2026, 2024, 2022}; !slices.Equal(got, want) {
		t.Errorf("PlayedYears = %v, want %v", got, want)
	}
	if got := PlayedYears(nil); len(got) != 0 {
		t.Errorf("PlayedYears(none) = %v, want none", got)
	}
}

func TestAYearsChangeIsFromTheRatingItBeganOn(t *testing.T) {
	for _, tt := range []struct {
		name  string
		year  RatingYear
		want  float64
		first bool
	}{
		{"from the rating it began on", RatingYear{Rating: 1744.4, Began: ptr(1723.5)}, 20.9, false},
		{"a fall", RatingYear{Rating: 1669.8, Began: ptr(1702.2)}, -32.4, false},
		{"a first year, from the starting rating", RatingYear{Rating: 1728.9}, 228.9, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.year.Change(); math.Abs(got-tt.want) > 1e-9 || tt.year.First() != tt.first {
				t.Errorf("Change, First = %v, %v; want %v, %v", got, tt.year.First(), tt.want, tt.first)
			}
		})
	}
}
