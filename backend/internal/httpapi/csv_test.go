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
