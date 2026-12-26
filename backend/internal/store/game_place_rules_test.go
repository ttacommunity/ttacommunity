// Unit tests of a game's name built from where it sits in the catalogue: no database.
package store

import "testing"

func TestGamePlaceName(t *testing.T) {
	tests := []struct {
		name  string
		place GamePlace
		want  string
	}{
		{"a league's numbered season and group",
			GamePlace{TournamentName: "Royal League", Season: "9", Group: "Duke 3", Number: 12},
			"Royal League Season 9 · Duke 3 · game 12"},
		{"a tournament's own season word",
			GamePlace{TournamentName: "Transcontinental Ladder", SeasonWord: "Round", Season: "141", Group: "Rung 19", Number: 1},
			"Transcontinental Ladder Round 141 · Rung 19 · game 1"},
		{"a year reads alone",
			GamePlace{TournamentName: "Wimbledon", Season: "2026", Stage: "Round 4", Group: "group 20", Number: 1},
			"Wimbledon 2026 · Round 4 · group 20 · game 1"},
		{"a label starting with a year reads alone",
			GamePlace{TournamentName: "World Championship", Season: "2023 Play Off", Stage: "Stage 1", Group: "group 1", Number: 1},
			"World Championship 2023 Play Off · Stage 1 · group 1 · game 1"},
		{"a number with its year keeps the word",
			GamePlace{TournamentName: "Eiffel Tower", Season: "4 (2026)", Group: "The Top", Number: 268},
			"Eiffel Tower Season 4 (2026) · The Top · game 268"},
		{"a label of words reads alone",
			GamePlace{TournamentName: "Duel Curve", Season: "Grand Prix 2023", Group: "Grand Prix", Number: 3},
			"Duel Curve Grand Prix 2023 · Grand Prix · game 3"},
		{"a lone season 1 is left out",
			GamePlace{TournamentName: "Poker Cup", Season: "1", OnlySeason: true, Group: "table 2", Number: 3},
			"Poker Cup · table 2 · game 3"},
		{"a lone season of another label stays",
			GamePlace{TournamentName: "Premier League First Edition", Season: "2023", OnlySeason: true, Group: "League", Number: 5},
			"Premier League First Edition 2023 · League · game 5"},
		{"season 1 of several stays",
			GamePlace{TournamentName: "Royal League", Season: "1", Group: "Emperor", Number: 1},
			"Royal League Season 1 · Emperor · game 1"},
		{"a group named as its stage is shown once",
			GamePlace{TournamentName: "Australian Open", Season: "2020", Stage: "Grand Final", Group: "Grand Final", Number: 1},
			"Australian Open 2020 · Grand Final · game 1"},
		{"no group and no number",
			GamePlace{TournamentName: "World Championship", Season: "2026", Stage: "Stage 8"},
			"World Championship 2026 · Stage 8"},
		{"CGE's name where the numbers are not CGE's",
			GamePlace{TournamentName: "World Championship", Season: "2027", Stage: "Stage 1", Group: "Pool", Number: 1181, CGEName: "WC 2027 Stage 1A 2p Game 1"},
			"WC 2027 Stage 1A 2p Game 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.place.Name(); got != tt.want {
				t.Errorf("%+v.Name() = %q, want %q", tt.place, got, tt.want)
			}
		})
	}
}
