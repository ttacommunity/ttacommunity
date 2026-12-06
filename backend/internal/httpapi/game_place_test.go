package httpapi

import (
	"net/http"
	"testing"

	"ttacommunity/backend/internal/store"
)

func TestGameListsSendEachGamesPlaceAndName(t *testing.T) {
	league := store.GamePlace{Tournament: "royal_league", TournamentName: "Royal League", Season: "9", Group: "Duke 3", Number: 12}
	leagueJSON := `{"tournament":"royal_league","tournament_name":"Royal League","season":"9","stage":"","group":"Duke 3",` +
		`"game":12,"name":"Royal League Season 9 · Duke 3 · game 12"}`
	final := store.GamePlace{Tournament: "worlds", TournamentName: "World Championship", Season: "2026", Stage: "Stage 8"}
	finalJSON := `{"tournament":"worlds","tournament_name":"World Championship","season":"2026","stage":"Stage 8","group":"",` +
		`"game":null,"name":"World Championship 2026 · Stage 8"}`
	seats := []store.Seat{{Name: "Ann", Score: 90}, {Name: "Bob", Score: 70}}
	tests := []struct {
		name, path, at string
		ratings        Ratings
		want           string
	}{
		{"a player's games", "/v1/runs/7/players/ann/matches", "matches.0.place",
			&fakePlayers{page: store.MatchPage{Page: 1, Pages: 1, Total: 1, Matches: []store.PlayerMatch{
				{ID: 9, PlayerCount: 2, Seats: seats, Place: league}}}}, leagueJSON},
		{"two players' games together", "/v1/runs/7/players/ann/versus/bob", "matches.0.place",
			&fakeCareer{shared: []store.PlayerMatch{{ID: 9, PlayerCount: 2, Seats: seats, Place: final}}}, finalJSON},
		{"a tournament's best scores", "/v1/runs/7/tournaments/royal_league", "game_records.0.place",
			&fakeTournaments{series: store.TournamentSeries{GameRecords: []store.GameRecord{
				{Name: "Ann", Score: 90, Opponents: seats[1:], Place: league}}}}, leagueJSON},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, _ := serve(t, tt.ratings, tt.path)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: %d %s, want 200", tt.path, rec.Code, rec.Body)
			}
			wantJSON(t, rec.Body.Bytes(), tt.at, tt.want)
		})
	}
}
