//go:build integration

package store

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// gameNamedByCGE is a sample game with CGE's name for it ("" for none) and its state.
type gameNamedByCGE struct {
	name    string
	number  int
	cgeName string
	state   string
}

// addGroupNamedByCGE adds games to one group of the test's own World Championship and returns their ids by name.
func addGroupNamedByCGE(t *testing.T, pool *pgxpool.Pool, b built, games []gameNamedByCGE) map[string]int64 {
	t.Helper()
	samples := make([]game, len(games))
	for i, g := range games {
		samples[i] = game{b.n(g.name), b.n("worlds"), "2027", "Stage 1", "Pool", g.number, day("2026-12-01")}
	}
	addSampleGames(t, pool, samples...)
	ids := map[string]int64{}
	for _, g := range games {
		var id int64
		if err := pool.QueryRow(context.Background(), `UPDATE games SET cge_name = nullif($2, ''), state = $3, share_code = upper(replace(name, '_', ''))
			WHERE name = $1 RETURNING game_id`, b.n(g.name), g.cgeName, g.state).Scan(&id); err != nil {
			t.Fatalf("naming %s as CGE does: %v", g.name, err)
		}
		ids[g.name] = id
	}
	return ids
}

func TestAGroupWhoseNumbersDifferFromCGEsUsesCGEsNames(t *testing.T) {
	tests := []struct {
		name  string
		games []gameNamedByCGE
		want  map[string]string
	}{
		{"two of CGE's pools in one group, the first numbered alike",
			[]gameNamedByCGE{{"one", 1, "Stage 1A Game 1", "played"}, {"two", 2, "Stage 1A 2p Game 1", "played"}},
			map[string]string{"one": "Stage 1A Game 1", "two": "Stage 1A 2p Game 1"}},
		{"a game CGE does not name",
			[]gameNamedByCGE{{"one", 1, "", "played"}, {"two", 2, "Stage 1A 2p Game 1", "played"}},
			map[string]string{"two": "Stage 1A 2p Game 1"}},
		{"numbers that agree",
			[]gameNamedByCGE{{"one", 1, "Pool game 1", "played"}, {"two", 2, "Pool Game 02", "played"}}, nil},
		{"a differing number only on a removed game",
			[]gameNamedByCGE{{"one", 1, "Pool game 1", "played"}, {"two", 2, "Pool game 9", "removed"}}, nil},
		{"CGE names that end in no game number",
			[]gameNamedByCGE{{"one", 1, "Round 7", "played"}, {"two", 2, "Final", "played"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			ids := addGroupNamedByCGE(t, pool, b, tt.games)
			var asked []int64
			for _, id := range ids {
				asked = append(asked, id)
			}
			got, err := cgeNames(context.Background(), asReader(t, pool), asked)
			if err != nil {
				t.Fatalf("cgeNames: %v", err)
			}
			for name, id := range ids {
				if got[id] != tt.want[name] {
					t.Errorf("cgeNames()[%s] = %q, want %q", name, got[id], tt.want[name])
				}
			}
		})
	}
}

func TestEveryListOfGamesUsesCGEsNames(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	run := publishedRun(t, pool)
	ids := addGroupNamedByCGE(t, pool, b, []gameNamedByCGE{{"g", 2, "Stage 1A 2p Game 1", "played"}})
	id, slug := ids["g"], b.n("worlds")
	r, a := NewRatingsReader(asReader(t, pool)), NewAdminStore(asAdminLogin(t, pool))
	exec(t, pool, "a change that names the game", `INSERT INTO game_changes (action, game_id, earlier_state, reason) VALUES ('remove', $1, 'played', 'a test')`, id)

	readers := map[string]func() (string, error){
		"a game's place": func() (string, error) {
			got, err := r.gamePlaces(ctx, []int64{id})
			return got[id].Name(), err
		},
		"a tournament's games": func() (string, error) {
			got, err := r.CatalogueGames(ctx, run, slug, CatalogueGamesFilter{Page: 1})
			if err != nil || len(got.Games) != 1 {
				return "", err
			}
			return got.Games[0].CGEName, nil
		},
		"a season's results": func() (string, error) {
			got, err := a.SeasonResults(ctx, slug, "2027")
			if err != nil || len(got.Games) != 1 {
				return "", err
			}
			return got.Games[0].CGEName, nil
		},
		"admin's game search": func() (string, error) {
			got, err := a.GameByCode(ctx, rowsOf(t, pool, "SELECT share_code FROM games WHERE name = '"+b.n("g")+"'")[0])
			return got.Name, err
		},
		"admin's game changes": func() (string, error) {
			changes, err := a.GameChanges(ctx)
			for _, c := range changes {
				if c.Game != nil && c.Game.ID == id {
					return c.Game.Name, err
				}
			}
			return "", err
		},
	}
	for name, read := range readers {
		t.Run(name, func(t *testing.T) {
			if got, err := read(); err != nil || got != "Stage 1A 2p Game 1" {
				t.Errorf("name = %q, %v; want %q", got, err, "Stage 1A 2p Game 1")
			}
		})
	}
}
