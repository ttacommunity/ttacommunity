package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

// PlaceMyFigures places every game the figures name in the tournament "survivors_cup".
func (f *fakeRatings) PlaceMyFigures(_ context.Context, figures ...[]store.GameFigures) error {
	for _, fs := range figures {
		for _, g := range fs {
			if g.Highest != nil {
				g.Highest.Place = &store.GamePlace{Tournament: "survivors_cup", TournamentName: "Survivors Cup", Season: "1"}
			}
		}
	}
	return nil
}

func (f *fakeRatings) PlayedSeats(_ context.Context, run, player int64) ([]store.PlayedSeat, error) {
	f.seatsOf, f.seatsRun = append(f.seatsOf, player), run
	return f.playedSeats, nil
}

func (f *fakeRatings) RatingYears(_ context.Context, run, player int64, model string, through *time.Time) ([]store.RatingYear, error) {
	asked := fmt.Sprintf("%d %d %s", run, player, model)
	if through != nil {
		asked += " " + through.Format(time.DateOnly)
	}
	f.ratingYearsAsked = append(f.ratingYearsAsked, asked)
	return f.ratingYears, nil
}

func TestASignedInPlayerReadsTheirOwnFiguresInEveryFormat(t *testing.T) {
	f := &fakeRatings{run: store.PublishedRun{ID: 5}, playedSeats: []store.PlayedSeat{
		{GameID: 41, Date: newsAt, Tournament: "Survivors Cup 1", Players: 2, Place: 1, Outcome: "finished", Culture: 150, OtherBest: 120, AllFinished: true, CultureCounts: true, Rated: true},
		{GameID: 42, Date: newsAt, Tournament: "Slow Burn 4", Players: 3, Place: 3, Outcome: "resigned", Culture: 0},
	}}
	signIns := newFakeSignIns()
	cookie := sessionFor(signIns, "session-token", store.Account{ID: 7, Member: &store.LinkedMember{ID: 3, Name: "ann", Player: "Ann", PlayerID: 11}})
	rec := playerDoWith(t, f, signIns, http.MethodGet, "/v1/me/stats", "", "", cookie)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != cacheNone {
		t.Fatalf("GET /v1/me/stats = %d %q %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
	}
	if !slices.Equal(f.seatsOf, []int64{11}) || f.seatsRun != 5 {
		t.Errorf("PlayedSeats asked for %v in run %d, want the linked player, [11], in the current run, 5", f.seatsOf, f.seatsRun)
	}
	wantJSON(t, rec.Body.Bytes(), "", `{"player": "Ann"}`)
	wantJSON(t, rec.Body.Bytes(), "formats.0", `{"format": 0, "games": 2, "won": 1, "third": 1, "resigned": 1, "last_resigned": "2026-12-01",
		"highest": {"culture": 150, "tournament": "Survivors Cup 1", "date": "2026-12-01", "match_id": 41}, "average_finished": 150,
		"biggest_win": {"by": 30, "tournament": "Survivors Cup 1", "date": "2026-12-01"}, "closest_loss": null,
		"longest_wins": 1, "longest_winless": 1, "current_run": 1, "current_run_won": false}`)
	wantJSON(t, rec.Body.Bytes(), "formats.0.highest.place", `{"tournament": "survivors_cup", "season": "1"}`)
	wantJSON(t, rec.Body.Bytes(), "formats.0.biggest_win", `{"match_id": 41, "place": null}`)
	wantJSON(t, rec.Body.Bytes(), "rated.0", `{"format": 0, "games": 1, "won": 1, "resigned": 0}`)
	wantJSON(t, rec.Body.Bytes(), "formats.1", `{"format": 2, "games": 1, "resigned": 0, "last_resigned": null}`)
	wantJSON(t, rec.Body.Bytes(), "formats.3", `{"format": 4, "games": 0, "first_played": null, "highest": null, "lowest_finished": null, "average_finished": null}`)
}

func TestWithNoRunPublishedNoGameIsRated(t *testing.T) {
	f := &fakeRatings{runErr: store.ErrNoPublishedRun, playedSeats: []store.PlayedSeat{{Date: newsAt, Players: 2, Place: 1, Outcome: "finished"}}}
	signIns := newFakeSignIns()
	cookie := sessionFor(signIns, "session-token", store.Account{ID: 7, Member: &store.LinkedMember{ID: 3, Name: "ann", Player: "Ann", PlayerID: 11}})
	rec := playerDoWith(t, f, signIns, http.MethodGet, "/v1/me/stats", "", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/me/stats = %d %s, want 200", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "formats.0", `{"games": 1}`)
	wantJSON(t, rec.Body.Bytes(), "rated.0", `{"games": 0}`)
}

func TestFiguresAreRefusedWithoutAPlayerWithGames(t *testing.T) {
	for _, tt := range []struct {
		name    string
		account store.Account
		signed  bool
		want    int
	}{
		{"signed out", store.Account{}, false, http.StatusUnauthorized},
		{"not linked", store.Account{ID: 7}, true, http.StatusNotFound},
		{"linked to a member with no games", store.Account{ID: 7, Member: &store.LinkedMember{ID: 3, Name: "ann"}}, true, http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeRatings{}
			signIns := newFakeSignIns()
			var cookies []*http.Cookie
			if tt.signed {
				cookies = append(cookies, sessionFor(signIns, "session-token", tt.account))
			}
			rec := playerDoWith(t, f, signIns, http.MethodGet, "/v1/me/stats", "", "", cookies...)
			if rec.Code != tt.want {
				t.Errorf("GET /v1/me/stats = %d %s, want %d", rec.Code, rec.Body, tt.want)
			}
			if len(f.seatsOf) != 0 {
				t.Errorf("PlayedSeats asked for %v, want never asked", f.seatsOf)
			}
		})
	}
}

func TestAYearsFiguresComeFromThatYearsGamesOnly(t *testing.T) {
	f := &fakeRatings{run: store.PublishedRun{ID: 5}, playedSeats: []store.PlayedSeat{
		{GameID: 41, Date: time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC), Players: 2, Place: 1, Outcome: "finished", Rated: true},
		{GameID: 42, Date: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), Players: 2, Place: 2, Outcome: "finished"},
		{GameID: 43, Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Players: 3, Place: 1, Outcome: "finished", Rated: true},
	}}
	signIns := newFakeSignIns()
	cookie := sessionFor(signIns, "session-token", store.Account{ID: 7, Member: &store.LinkedMember{ID: 3, Name: "ann", Player: "Ann", PlayerID: 11}})
	for _, tt := range []struct {
		name, query  string
		games, rated int
		first, last  string
	}{
		{"all time", "", 3, 2, "2025-06-01", "2026-01-01"},
		{"one year, its rated games too", "?year=2025", 2, 1, "2025-06-01", "2025-12-31"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := playerDoWith(t, f, signIns, http.MethodGet, "/v1/me/stats"+tt.query, "", "", cookie)
			if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != cacheNone {
				t.Fatalf("GET /v1/me/stats%s = %d %q %s", tt.query, rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
			}
			wantJSON(t, rec.Body.Bytes(), "years", `[2026, 2025]`)
			wantJSON(t, rec.Body.Bytes(), "formats.0", fmt.Sprintf(`{"games": %d, "first_played": %q, "last_played": %q}`, tt.games, tt.first, tt.last))
			wantJSON(t, rec.Body.Bytes(), "rated.0", fmt.Sprintf(`{"games": %d}`, tt.rated))
		})
	}
}

func TestAYearWithoutTheirGamesIsRefused(t *testing.T) {
	f := &fakeRatings{run: store.PublishedRun{ID: 5}, playedSeats: []store.PlayedSeat{{GameID: 41, Date: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), Players: 2, Place: 1}}}
	signIns := newFakeSignIns()
	cookie := sessionFor(signIns, "session-token", store.Account{ID: 7, Member: &store.LinkedMember{ID: 3, Name: "ann", Player: "Ann", PlayerID: 11}})
	for _, tt := range []struct{ name, year string }{
		{"a year with no games", "2024"},
		{"not a year", "last"},
		{"not a whole number", "2025.5"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := playerDoWith(t, f, signIns, http.MethodGet, "/v1/me/stats?year="+tt.year, "", "", cookie)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("GET /v1/me/stats?year=%s = %d %s, want 400", tt.year, rec.Code, rec.Body)
			}
		})
	}
}

func TestTheFiguresCarryEveryYearsRatingInTheDefaultModel(t *testing.T) {
	f := &fakeRatings{run: store.PublishedRun{ID: 5},
		playedSeats: []store.PlayedSeat{{GameID: 41, Date: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), Players: 2, Place: 1}},
		listDay:     new(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)),
		ratingYears: []store.RatingYear{
			{Format: 0, Year: 2024, Rating: 1728.5, RD: 60, Highest: 1730, HighestOn: time.Date(2024, 11, 30, 0, 0, 0, 0, time.UTC)},
			{Format: 0, Year: 2025, Rating: 1700.25, RD: 50, Highest: 1735, HighestOn: time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC), Began: new(1728.5), Rank: new(93), RankChange: new(-18)},
		}}
	signIns := newFakeSignIns()
	cookie := sessionFor(signIns, "session-token", store.Account{ID: 7, Member: &store.LinkedMember{ID: 3, Name: "ann", Player: "Ann", PlayerID: 11}})
	for _, query := range []string{"", "?year=2025"} {
		t.Run("asked with "+query, func(t *testing.T) {
			f.ratingYearsAsked = nil
			rec := playerDoWith(t, f, signIns, http.MethodGet, "/v1/me/stats"+query, "", "", cookie)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /v1/me/stats%s = %d %s", query, rec.Code, rec.Body)
			}
			if want := []string{"5 11 glicko2_daneo 2026-11-30"}; !slices.Equal(f.ratingYearsAsked, want) {
				t.Errorf("RatingYears asked for %v, want %v: the current run, the linked player, the default model, to the month's last day", f.ratingYearsAsked, want)
			}
			wantJSON(t, rec.Body.Bytes(), "rating_years", `[
				{"format": 0, "year": 2024, "rating": 1728.5, "rd": 60, "change": 228.5, "first": true, "highest": 1730, "highest_on": "2024-11-30", "rank": null, "rank_change": null},
				{"format": 0, "year": 2025, "rating": 1700.25, "change": -28.25, "first": false, "highest_on": "2025-02-28", "rank": 93, "rank_change": -18}]`)
		})
	}
}

func TestTheFiguresCountTheMonthsRatedGamesWhicheverYearIsAskedFor(t *testing.T) {
	closed := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	seats := []store.PlayedSeat{
		{GameID: 41, Date: time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC), Players: 2, Place: 1, Rated: true},
		{GameID: 42, Date: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), Players: 2, Place: 1, Rated: true},
	}
	for _, tt := range []struct {
		name, query string
		listDay     *time.Time
		want        string
	}{
		{"all time", "", &closed, `[{"format": 0, "games": 1}, {"format": 2, "games": 1}, {"format": 3, "games": 0}, {"format": 4, "games": 0}]`},
		{"an earlier year", "?year=2025", &closed, `[{"format": 0, "games": 1}, {"format": 2, "games": 1}, {"format": 3, "games": 0}, {"format": 4, "games": 0}]`},
		{"a run with no monthly ratings", "", nil, `[]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeRatings{run: store.PublishedRun{ID: 5}, playedSeats: seats, listDay: tt.listDay}
			signIns := newFakeSignIns()
			cookie := sessionFor(signIns, "session-token", store.Account{ID: 7, Member: &store.LinkedMember{ID: 3, Name: "ann", Player: "Ann", PlayerID: 11}})
			rec := playerDoWith(t, f, signIns, http.MethodGet, "/v1/me/stats"+tt.query, "", "", cookie)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /v1/me/stats%s = %d %s", tt.query, rec.Code, rec.Body)
			}
			wantJSON(t, rec.Body.Bytes(), "month_games", tt.want)
		})
	}
}

func TestWithNoRunPublishedThereAreNoRatingYears(t *testing.T) {
	f := &fakeRatings{runErr: store.ErrNoPublishedRun, playedSeats: []store.PlayedSeat{{Date: newsAt, Players: 2, Place: 1}}}
	signIns := newFakeSignIns()
	cookie := sessionFor(signIns, "session-token", store.Account{ID: 7, Member: &store.LinkedMember{ID: 3, Name: "ann", Player: "Ann", PlayerID: 11}})
	rec := playerDoWith(t, f, signIns, http.MethodGet, "/v1/me/stats", "", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/me/stats = %d %s, want 200", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "rating_years", `[]`)
	if len(f.ratingYearsAsked) != 0 {
		t.Errorf("RatingYears asked for %v, want never asked without a run", f.ratingYearsAsked)
	}
}
