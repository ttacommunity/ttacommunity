//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSeasonResultsOrdersAWholeSeasonsPlayedGames(t *testing.T) {
	pool, b := catalogue(t)
	slug := b.n("royal_league")
	addSampleGames(t, pool,
		// Finals sorts before Round by name but is played last; one Round 2 game carries a day before Round 1.
		game{b.n("final"), slug, "10", "Finals", "Emperor", 1, day("2026-03-01")},
		game{b.n("stray"), slug, "10", "Round 2", "Duke 1", 1, day("2025-12-01")},
		game{b.n("r2 b"), slug, "10", "Round 2", "Duke 1", 2, day("2026-02-01")},
		game{b.n("r2 c"), slug, "10", "Round 2", "Duke 1", 3, day("2026-02-02")},
		game{b.n("knight"), slug, "10", "Round 1", "Knight 1", 1, day("2026-01-01")},
		game{b.n("unnumbered"), slug, "10", "Round 1", "Duke 2", 0, day("2026-01-01")},
		game{b.n("duke 10"), slug, "10", "Round 1", "Duke 10", 1, day("2026-01-01")},
		game{b.n("ten"), slug, "10", "Round 1", "Duke 2", 10, day("2026-01-01")},
		game{b.n("nine"), slug, "10", "Round 1", "Duke 2", 9, day("2026-01-02")},
		game{b.n("running"), slug, "10", "Round 1", "Duke 2", 11, day("2026-01-02")},
		game{b.n("other season"), slug, "9", "Round 1", "Duke 2", 1, day("2025-01-02")})
	setGameState(t, pool, b.n("running"), "running")
	exec(t, pool, "naming its seasons", "UPDATE series SET tournament_noun = 'Edition' WHERE slug = $1", slug)

	got, err := NewAdminStore(asAdminLogin(t, pool)).SeasonResults(context.Background(), slug, "10")
	if err != nil {
		t.Fatalf("SeasonResults: %v", err)
	}
	if got.SeasonWord != "Edition" {
		t.Errorf("SeasonWord = %q, want %q", got.SeasonWord, "Edition")
	}
	type place struct {
		Stage, Group string
		Number       int
	}
	var order []place
	for _, g := range got.Games {
		order = append(order, place{g.Stage, g.Group, g.Number})
	}
	want := []place{
		{"Round 1", "Duke 2", 9}, {"Round 1", "Duke 2", 10}, {"Round 1", "Duke 2", 0}, {"Round 1", "Duke 10", 1}, {"Round 1", "Knight 1", 1},
		{"Round 2", "Duke 1", 1}, {"Round 2", "Duke 1", 2}, {"Round 2", "Duke 1", 3}, {"Finals", "Emperor", 1},
	}
	if !slices.Equal(order, want) {
		t.Errorf("games = %v, want %v", order, want)
	}
}

func TestSeasonResultsGivesEachPlayerInFinishingOrder(t *testing.T) {
	pool, b := catalogue(t)
	slug := b.n("wimbledon")
	addSampleGames(t, pool, game{b.n("g"), slug, "2026", "Stage 1", "g1", 1, day("2026-01-01")})
	setOutcome(t, pool, b.n("g"), b.n("ann"), "timed_out")
	exec(t, pool, "seating ann first", `UPDATE seats SET starting_position = 0 WHERE player_id = (SELECT player_id FROM players WHERE name = $1)`, b.n("ann"))
	hideAccount(t, pool, b.n("bob2"), "deleted")

	got, err := NewAdminStore(asAdminLogin(t, pool)).SeasonResults(context.Background(), slug, "2026")
	if err != nil || len(got.Games) != 1 {
		t.Fatalf("SeasonResults = %+v, %v; want one game", got, err)
	}
	want := []SeasonSeat{{Player: DeletedPlayer, Culture: 2}, {Player: b.n("ann"), Position: 1, Outcome: "timed_out"}}
	if diff := cmp.Diff(want, got.Games[0].Seats); diff != "" {
		t.Errorf("seats (-want +got):\n%s", diff)
	}
}

func TestSeasonResultsRefusesASeasonWithNoPlayedGame(t *testing.T) {
	pool, b := catalogue(t)
	slug := b.n("wimbledon")
	addSampleGames(t, pool, game{b.n("g"), slug, "2026", "Stage 1", "g1", 1, day("2026-01-01")})
	setGameState(t, pool, b.n("g"), "never_played")
	a := NewAdminStore(asAdminLogin(t, pool))
	for _, season := range []string{"2026", "1999"} {
		if _, err := a.SeasonResults(context.Background(), slug, season); !errors.Is(err, ErrNoTournament) {
			t.Errorf("SeasonResults(%s) = %v, want ErrNoTournament", season, err)
		}
	}
}
