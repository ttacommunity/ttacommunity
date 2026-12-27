package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/pulse"
	"ttacommunity/backend/internal/store"
)

type fakeSummary struct {
	fakePlayers
	months      map[int][]store.MonthEnd
	monthsAsked []string
	boards      map[string]store.PulseLeaderboard
	models      []string
}

func (f *fakeSummary) PlayerIn(ctx context.Context, run int64, name string, models []string) (store.Player, error) {
	f.models = models
	return f.Player(ctx, run, name)
}

func (f *fakeSummary) MonthEnds(_ context.Context, run, player int64, model string, format int, through time.Time) ([]store.MonthEnd, error) {
	f.monthsAsked = append(f.monthsAsked, fmt.Sprintf("%d %d %s %d %s", run, player, model, format, through.Format(time.DateOnly)))
	return f.months[format], nil
}

func (f *fakeSummary) PulseLeaderboard(_ context.Context, season, mode string, _ time.Time) (store.PulseLeaderboard, error) {
	b, ok := f.boards[mode]
	if !ok || season != "" {
		return store.PulseLeaderboard{}, store.ErrPulseSeasonNotFound
	}
	return b, nil
}

// summaryOf serves the summary route for name with sign-in set up, so the site's origin is known.
func summaryOf(t *testing.T, ratings Ratings, name string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	NewMux(ratings, nil, &fakeSignIns{}, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond)).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/players/"+name+"/summary", nil))
	return rec
}

func decodeSummary(t *testing.T, rec *httptest.ResponseRecorder) PlayerSummary {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("GET summary: %d %s, want 200", rec.Code, rec.Body.String())
	}
	var s PlayerSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatalf("decoding the summary: %v", err)
	}
	return s
}

func summaryPlayer() *fakeSummary {
	f := &fakeSummary{}
	f.run = store.PublishedRun{ID: 7, PublishedAt: time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)}
	f.player = store.Player{ID: 41, Name: "Ann", Games: map[int]int{0: 9, 2: 6, 3: 3}}
	return f
}

func TestPlayerSummaryGivesTheMonthlyRatingWithLiveBesideItInTheDefaultModel(t *testing.T) {
	f := summaryPlayer()
	f.player.Ratings = []store.PlayerRating{
		{Model: "glicko2_daneo", Format: 0, Rank: intp(3), Rating: 1820, RD: 45, WinRate: 61,
			List: &store.PlayerListFigures{Rating: 1800, RD: 47, Rank: intp(4)}},
		{Model: "glicko2_daneo", Format: 2, Rank: intp(9), Rating: 1700, RD: 60, WinRate: 50,
			List: &store.PlayerListFigures{Rating: 1690, RD: 61}},
		{Model: "glicko2_daneo", Format: 3, Rating: 1550, RD: 120, WinRate: 33.3},
	}
	s := decodeSummary(t, summaryOf(t, f, "ann"))

	want := `[{"format":0,"games":9,"history":[],"live":{"rank":3,"rating":1820,"rd":45},"rating":{"rank":4,"rating":1800,"rd":47},"win_rate":61},` +
		`{"format":2,"games":6,"history":[],"live":{"rank":9,"rating":1700,"rd":60},"rating":{"rank":null,"rating":1690,"rd":61},"win_rate":50},` +
		`{"format":3,"games":3,"history":[],"live":{"rank":null,"rating":1550,"rd":120},"rating":null,"win_rate":33.3}]`
	if got, _ := json.Marshal(s.Ratings); string(got) != want {
		t.Errorf("ratings = %s\nwant %s", got, want)
	}
	if !slices.Equal(f.models, []string{"glicko2_daneo"}) {
		t.Errorf("ratings asked in %v, want the default model alone", f.models)
	}
}

func TestPlayerSummaryGivesEachFormatItsOwnMonthsToTheMonthlyRatings(t *testing.T) {
	listDay := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		listDay   *time.Time
		wantAsked string
		want      string
	}{
		{name: "a run with monthly ratings", listDay: &listDay,
			wantAsked: "7 41 glicko2_daneo 0 2026-11-30,7 41 glicko2_daneo 3 2026-11-30",
			want:      `[[{"month":"2026-10","rating":1780},{"month":"2026-11","rating":1800}],[{"month":"2026-11","rating":1550}]]`},
		{name: "a run that kept none", want: `[[],[]]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := summaryPlayer()
			f.player.ListDay = tt.listDay
			f.player.Ratings = []store.PlayerRating{{Model: "glicko2_daneo", Format: 0}, {Model: "glicko2_daneo", Format: 3}}
			f.months = map[int][]store.MonthEnd{
				0: {{Month: "2026-10", Rating: 1780}, {Month: "2026-11", Rating: 1800}},
				3: {{Month: "2026-11", Rating: 1550}},
			}
			s := decodeSummary(t, summaryOf(t, f, "ann"))
			if got := strings.Join(f.monthsAsked, ","); got != tt.wantAsked {
				t.Errorf("MonthEnds asked for %q, want %q", got, tt.wantAsked)
			}
			var histories [][]SummaryMonth
			for _, r := range s.Ratings {
				histories = append(histories, r.History)
			}
			if got, _ := json.Marshal(histories); string(got) != tt.want {
				t.Errorf("histories by format = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestPlayerSummaryFindsThePlayersPulseStandingInEveryMode(t *testing.T) {
	f := summaryPlayer()
	board := func(mode string, rows ...pulse.StandingRow) store.PulseLeaderboard {
		return store.PulseLeaderboard{SeasonSlug: "s1", SeasonName: "Season 1", Mode: mode, Individual: rows}
	}
	f.boards = map[string]store.PulseLeaderboard{
		"overall": board("overall", pulse.StandingRow{Rank: 1, PlayerID: 8, Name: "Bob"},
			pulse.StandingRow{Rank: 2, PlayerID: 41, Name: "Ann", ConservativeRating: 1610.5, Rating: 1700, Games: 7, Wins: 4, Losses: 2, Draws: 1}),
		"1v1": board("1v1", pulse.StandingRow{Rank: 1, PlayerID: 41, Name: "Ann", ConservativeRating: 1590, Provisional: true, Games: 3, Wins: 3}),
		"3p":  board("3p", pulse.StandingRow{Rank: 1, PlayerID: 8, Name: "Bob"}),
		"4p":  board("4p"),
		"2v2": board("2v2"),
	}
	s := decodeSummary(t, summaryOf(t, f, "ann"))

	want := `{"modes":[{"mode":"overall","standing":{"draws":1,"losses":2,"provisional":false,"rank":2,"rating":1610.5,"wins":4}},` +
		`{"mode":"1v1","standing":{"draws":0,"losses":0,"provisional":true,"rank":1,"rating":1590,"wins":3}},` +
		`{"mode":"3p","standing":null},{"mode":"4p","standing":null},{"mode":"2v2","standing":null}],"season":"s1","season_name":"Season 1"}`
	if got, _ := json.Marshal(s.Pulse); string(got) != want {
		t.Errorf("pulse = %s\nwant %s", got, want)
	}
}

func TestPlayerSummaryHasNoPulseWithNoSeason(t *testing.T) {
	s := decodeSummary(t, summaryOf(t, summaryPlayer(), "ann"))
	if s.Pulse != nil {
		t.Errorf("pulse = %+v, want null with no season", s.Pulse)
	}
}

func TestPlayerSummaryLinksThePlayersPageAndIsCachedFiveMinutes(t *testing.T) {
	f := summaryPlayer()
	f.player.Name = "Ann Lee"
	rec := summaryOf(t, f, "ann%20lee")
	s := decodeSummary(t, rec)
	if want := siteOrigin + "/ratings/player/?name=Ann+Lee"; s.ProfileUrl != want {
		t.Errorf("profile_url = %q, want %q", s.ProfileUrl, want)
	}
	if got := rec.Header().Get("Cache-Control"); got != cacheRun {
		t.Errorf("Cache-Control = %q, want %q", got, cacheRun)
	}
	if f.gotRun != 7 || f.asked != "ann lee" || s.RunId != 7 || !s.PublishedAt.Equal(f.run.PublishedAt) {
		t.Errorf("asked run %d for %q, answered run %d published %v; want run 7 for \"ann lee\"", f.gotRun, f.asked, s.RunId, s.PublishedAt)
	}
}

func TestPlayerSummaryRefuses(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		runErr  error
		err     error
		signIns bool
		code    int
	}{
		{name: "a name too long", path: strings.Repeat("a", 201), signIns: true, code: http.StatusBadRequest},
		{name: "an unknown player", path: "zed", err: store.ErrPlayerNotFound, signIns: true, code: http.StatusNotFound},
		{name: "no published run", path: "ann", runErr: store.ErrNoPublishedRun, signIns: true, code: http.StatusNotFound},
		{name: "no site origin", path: "ann", code: http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := summaryPlayer()
			f.err, f.runErr = tt.err, tt.runErr
			var signIns SignIns
			if tt.signIns {
				signIns = &fakeSignIns{}
			}
			rec := httptest.NewRecorder()
			NewMux(f, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond)).
				ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/players/"+tt.path+"/summary", nil))
			if rec.Code != tt.code || rec.Header().Get("Cache-Control") != cacheNone {
				t.Errorf("GET summary of %s: %d, %q; want %d, no-store", tt.path, rec.Code, rec.Header().Get("Cache-Control"), tt.code)
			}
			if tt.code == http.StatusBadRequest && f.calls != 0 {
				t.Errorf("GET summary of %s reached the store", tt.path)
			}
		})
	}
}
