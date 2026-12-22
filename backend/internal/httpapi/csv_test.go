package httpapi

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

// csvPlayers returns the players a leaderboard CSV lists, in its order.
func csvPlayers(body string) []string {
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(body, "\xef\xbb\xbf")), "\r\n")
	var names []string
	for _, line := range lines[1:] {
		names = append(names, strings.Split(line, ",")[1])
	}
	return names
}

func TestLeaderboardCSVShowsWhatTheSitesTableFirstShows(t *testing.T) {
	recent, old := time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC), time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	live := &fakeRatings{board: []store.LeaderboardRow{
		{Name: "ann", CRating: 1900, Opponents: 30, LastPlayed: &recent, Title: &store.Title{Code: "GM"}},
		{Name: "bob", CRating: 1800, Opponents: 29, LastPlayed: &recent},
		{Name: "cy", CRating: 1700, Opponents: 30, LastPlayed: &old, Title: &store.Title{Code: "M"}},
	}}
	inYear := time.Date(2024, 12, 20, 0, 0, 0, 0, time.UTC)
	year := &fakeYears{board: store.YearBoard{Year: 2024, Snapshot: time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC), Rows: []store.YearRow{
		{Name: "dee", CRating: 1600, LastPlayed: &inYear, Season: store.Record{Opponents: 3}, Career: store.Record{Opponents: 3}},
		{Name: "eli", CRating: 1500, Career: store.Record{Opponents: 40}},
	}}}
	tests := []struct {
		name, query string
		want        []string
	}{
		{"active players with 30 opponents or more", "", []string{"ann"}},
		{"every status when asked", "?status=all", []string{"ann", "cy"}},
		{"fewer opponents when asked", "?min_opps=29", []string{"ann", "bob"}},
		{"every title until one is asked for", "?status=all&title=M", []string{"cy"}},
		{"a year has no fewest opponents", "?year=2024", []string{"dee"}},
		{"a year takes the fewest opponents asked", "?year=2024&min_opps=4", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, _ := serve(t, readsOnly{RunReads: live, BoardReads: live, YearReads: year}, "/v1/runs/7/leaderboard.csv"+tt.query)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET leaderboard.csv%s = %d %s, want 200", tt.query, rec.Code, rec.Body)
			}
			if got := csvPlayers(rec.Body.String()); !slices.Equal(got, tt.want) {
				t.Errorf("GET leaderboard.csv%s lists %v, want %v", tt.query, got, tt.want)
			}
		})
	}
}

func TestLeaderboardGivesTheRunsListAndEachPlayersFiguresInIt(t *testing.T) {
	closed := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	published := time.Date(2027, 1, 1, 1, 20, 0, 0, time.UTC)
	ratings := &fakeRatings{
		listDay: &closed, listPublished: &published,
		board: []store.LeaderboardRow{
			{Name: "ann", Rating: 2010, RD: 30, CRating: 1920, List: &store.ListFigures{Rating: 2000, RD: 31, CRating: 1907, Rank: 4}},
			{Name: "new", Rating: 1500, RD: 300, CRating: 600},
		},
	}

	rec, _ := serve(t, readsOnly{RunReads: ratings, BoardReads: ratings}, "/v1/runs/7/leaderboard")

	if rec.Code != http.StatusOK {
		t.Fatalf("GET leaderboard = %d %s, want 200", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "list", `{"month": "2027-01", "through": "2026-12-31", "published_at": "2027-01-01T01:20:00Z", "corrected_at": null}`)
	wantJSON(t, rec.Body.Bytes(), "players.0.list", `{"rating": 2000, "rd": 31, "c_rating": 1907, "rank": 4}`)
	wantJSON(t, rec.Body.Bytes(), "players.0.rating", `2010`)
	wantJSON(t, rec.Body.Bytes(), "players.1.list", `null`)
}

func TestLeaderboardOfARunWithNoListSaysSo(t *testing.T) {
	ratings := &fakeRatings{board: []store.LeaderboardRow{{Name: "ann", CRating: 1920}}}

	rec, _ := serve(t, readsOnly{RunReads: ratings, BoardReads: ratings}, "/v1/runs/7/leaderboard")

	wantJSON(t, rec.Body.Bytes(), "list", `null`)
}

func TestLeaderboardCSVIsTheListUnlessAskedForLive(t *testing.T) {
	recent := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	ratings := &fakeRatings{lastGame: &recent, board: []store.LeaderboardRow{
		{Name: "fell", CRating: 1700, Opponents: 30, LastPlayed: &recent, List: &store.ListFigures{CRating: 1800, Rank: 1}},
		{Name: "rose", CRating: 1790, Opponents: 30, LastPlayed: &recent, List: &store.ListFigures{CRating: 1750, Rank: 2}},
		{Name: "new", CRating: 1900, Opponents: 30, LastPlayed: &recent},
	}}
	for _, tt := range []struct {
		name, query string
		want        []string
	}{
		{"the list by default", "", []string{"fell", "rose"}},
		{"Live when asked", "?live=true", []string{"new", "rose", "fell"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec, _ := serve(t, readsOnly{RunReads: ratings, BoardReads: ratings}, "/v1/runs/7/leaderboard.csv"+tt.query)
			if got := csvPlayers(rec.Body.String()); !slices.Equal(got, tt.want) {
				t.Errorf("GET leaderboard.csv%s lists %v, want %v", tt.query, got, tt.want)
			}
		})
	}
}

func TestPlayerGivesTheirFiguresInTheRunsList(t *testing.T) {
	closed := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	rank := 4
	players := &fakePlayers{player: store.Player{Name: "ann", ListDay: &closed, Ratings: []store.PlayerRating{
		{Model: "glicko2_daneo", Rating: 2010, List: &store.PlayerListFigures{Rating: 2000, RD: 31, CRating: 1907, Rank: &rank}},
		{Model: "glicko2_daneo", Format: 2, Rating: 1500},
	}}}

	rec, _ := serve(t, readsOnly{RunReads: &fakeRatings{}, PlayerReads: players}, "/v1/runs/7/players/ann")

	if rec.Code != http.StatusOK {
		t.Fatalf("GET player = %d %s, want 200", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "list", `{"month": "2027-01", "through": "2026-12-31"}`)
	wantJSON(t, rec.Body.Bytes(), "ratings.0.list", `{"rating": 2000, "rd": 31, "c_rating": 1907, "rank": 4}`)
	wantJSON(t, rec.Body.Bytes(), "ratings.1.list", `null`)
}

func TestHistoryComparesLiveFiguresWithTheBoardAMonthOn(t *testing.T) {
	for _, tt := range []struct{ query, want string }{
		{"?window=month", "month"},
		{"?window=month&live=true", "list"},
		{"?window=quarter&live=true", "back2"},
		{"?window=year&live=true", "back11"},
		{"?window=last_update&live=true", "last_update"},
	} {
		ratings := &fakeRatings{}
		serve(t, readsOnly{RunReads: ratings, BoardReads: ratings}, "/v1/runs/7/history"+tt.query)
		if ratings.gotWindow != tt.want {
			t.Errorf("GET history%s read the %q board, want %q", tt.query, ratings.gotWindow, tt.want)
		}
	}
}
