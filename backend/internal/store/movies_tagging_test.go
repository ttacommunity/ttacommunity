//go:build integration

package store

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// taggedGames places three games and returns their ids: worlds 2024 Stage 4 (ann, bob, cat; cat starts, then
// ann, then bob), worlds 2024 Stage 5 (ann, dan) and Intermezzo 24 (bob, cat).
func taggedGames(t *testing.T, pool *pgxpool.Pool) (s4, s5, im int64) {
	t.Helper()
	return taggedGamesFrom(t, pool, time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC))
}

// taggedGamesFrom is taggedGames with the first game played on day, the second 10 days later, the third 20.
func taggedGamesFrom(t *testing.T, pool *pgxpool.Pool, day time.Time) (s4, s5, im int64) {
	t.Helper()
	ctx := context.Background()
	games := []game{
		{"Worlds 2024 Stage 4 - Lower 12 game 3", "worlds", "2024", "Stage 4", "Lower 12", 3, day},
		{"Worlds 2024 Stage 5 - Upper 1 game 1", "worlds", "2024", "Stage 5", "Upper 1", 1, day.AddDate(0, 0, 10)},
		{"Intermezzo S24 - Bronze 1 game 3", "intermezzo", "24", "", "Bronze 1", 3, day.AddDate(0, 0, 20)},
	}
	addSampleGames(t, pool, games...)
	setSeats(t, pool, games[0].name, Seat{"ann", 3}, Seat{"bob", 2}, Seat{"cat", 1})
	setSeats(t, pool, games[1].name, Seat{"ann", 2}, Seat{"dan", 1})
	setSeats(t, pool, games[2].name, Seat{"bob", 2}, Seat{"cat", 1})
	id := func(name string) int64 {
		var id int64
		if err := pool.QueryRow(ctx, "SELECT game_id FROM games WHERE name = $1", name).Scan(&id); err != nil {
			t.Fatalf("finding game %q: %v", name, err)
		}
		return id
	}
	s4, s5, im = id(games[0].name), id(games[1].name), id(games[2].name)
	_, err := pool.Exec(ctx, `
		UPDATE seats s SET starting_position = x.pos
		FROM players p, (VALUES ('cat', 0), ('ann', 1), ('bob', 2)) AS x(name, pos)
		WHERE s.game_id = $1 AND p.player_id = s.player_id AND p.name = x.name`, s4)
	if err != nil {
		t.Fatalf("setting starting positions: %v", err)
	}
	return s4, s5, im
}

// tagMovies tags four of moviesFixture's videos with taggedGames' games, as the tagger.
func tagMovies(t *testing.T, pool *pgxpool.Pool) (s4, s5, im int64) {
	t.Helper()
	s4, s5, im = taggedGames(t, pool)
	a := NewAdminStore(asAdminLogin(t, pool))
	now := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	for _, v := range []struct {
		id   string
		game int64
		tags []string
	}{
		{"alice000030", s4, []string{"review", "tournament game", "3p"}},
		{"alice000029", s5, []string{"commentary", "tournament game", "2p"}},
		{"bob00000001", im, []string{"review", "tournament game", "2p", "live"}},
		{"bob00000002", 0, []string{"guide"}},
	} {
		var game *int64
		if v.game != 0 {
			game = &v.game
		}
		if err := a.SetVideoTagging(context.Background(), v.id, VideoTagging{Tags: v.tags, GameID: game, By: "tagger"}, now); err != nil {
			t.Fatalf("SetVideoTagging %s: %v", v.id, err)
		}
	}
	return s4, s5, im
}
