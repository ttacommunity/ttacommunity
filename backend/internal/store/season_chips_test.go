//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// chipLine is a player's line of a stage, as the engine counts it; out "" is still in, and inPlay 0 a game over.
type chipLine struct {
	stage         int
	player        string
	place         int
	chips, inPlay int
	out           string
}

// addChips gives a cup's season 1 the stages of lines, the last still being played, and their chips in run.
func addChips(t *testing.T, pool *pgxpool.Pool, run int64, slug string, lines ...chipLine) {
	t.Helper()
	exec(t, pool, "adding a cup", `WITH se AS (INSERT INTO series (slug, name, original_name, kind, visible) VALUES ($1, $1, $1, 'cup', true) RETURNING series_id)
		INSERT INTO tournaments (series_id, label) SELECT series_id, '1' FROM se`, slug)
	last := lines[len(lines)-1].stage
	for n := 1; n <= last; n++ {
		exec(t, pool, "adding a stage", `INSERT INTO stages (tournament_id, label, cge_tournament, cge_stage_number)
			SELECT tournament_id, 'Stage ' || $2::int, 1000000 + tournament_id, $2 FROM tournaments JOIN series USING (series_id) WHERE slug = $1`, slug, n)
	}
	for _, l := range lines {
		ensurePlayers(t, pool, l.player)
		exec(t, pool, "counting chips", `
			INSERT INTO chip_counts (run_id, tournament_id, stage_id, player_id, place, chips, cashback, in_play, pot, out, finished)
			SELECT $1, tournament_id, stage_id, player_id, $5, $6, 50.25, nullif($7::int, 0), nullif($7::int * 2, 0), nullif($8, ''), $3::int < $9::int
			FROM stages JOIN tournaments USING (tournament_id) JOIN series USING (series_id), players p
			WHERE slug = $2 AND cge_stage_number = $3::int AND p.name = $4`, run, slug, l.stage, l.player, l.place, l.chips, l.inPlay, l.out, last)
	}
}

func TestASeasonsChipsAreEachPlayersLatest(t *testing.T) {
	pool := shared(t)
	b := build(pool, "chips")
	run := publishedRun(t, pool)
	cup, ann, bob, cat, dan, eve := b.n("chip_cup"), b.n("ann"), b.n("bob"), b.n("cat"), b.n("dan"), b.n("eve")
	addChips(t, pool, run, cup,
		chipLine{1, ann, 1, 3900, 0, ""}, chipLine{1, bob, 2, 2700, 0, ""}, chipLine{1, cat, 3, 800, 0, "too_few_chips"}, chipLine{1, dan, 4, 1500, 0, "timed_out"},
		chipLine{2, bob, 1, 2700, 1100, ""}, chipLine{2, eve, 2, 2500, 0, ""}, chipLine{2, ann, 3, 2400, 0, "timed_out"})
	hideAccount(t, pool, dan, "deleted")

	got, err := NewRatingsReader(asReader(t, pool)).SeasonChips(context.Background(), run, cup, "1")
	if err != nil {
		t.Fatal(err)
	}
	if want := "[{1 Stage 1 true} {2 Stage 2 false}]"; fmt.Sprint(got.Stages) != want {
		t.Errorf("stages = %v, want %s", got.Stages, want)
	}
	shown := func(v *float64) string {
		if v == nil {
			return "-"
		}
		return fmt.Sprint(*v)
	}
	number := func(v *int) int {
		if v == nil {
			return 0
		}
		return *v
	}
	var lines []string
	for _, p := range got.Players {
		out := "in"
		if p.Out != nil {
			out = *p.Out
		}
		lines = append(lines, fmt.Sprintf("%s %d #%d %s play %d of %d cash %v %s after %s %s", p.Name, p.Stage, number(p.Place), shown(p.Chips), number(p.InPlay), number(p.Pot), p.Cashback, out, shown(p.After[0]), shown(p.After[1])))
	}
	want := []string{
		bob + " 2 #1 2700 play 1100 of 2200 cash 50.25 in after 2700 -",
		eve + " 2 #2 2500 play 0 of 0 cash 50.25 in after - -",
		ann + " 2 #3 2400 play 0 of 0 cash 50.25 timed_out after 3900 -",
		cat + " 1 #0 800 play 0 of 0 cash 50.25 too_few_chips after 800 -",
	}
	if g, w := strings.Join(lines, "\n"), strings.Join(want, "\n"); g != w {
		t.Errorf("players =\n%s\nwant\n%s", g, w)
	}
}

func TestOnlyASeasonPlayedForChipsHasThem(t *testing.T) {
	pool := shared(t)
	b := build(pool, "no chips")
	run := publishedRun(t, pool)
	cup, hidden := b.n("chip_cup"), b.n("hidden_cup")
	addChips(t, pool, run, cup, chipLine{1, b.n("ann"), 1, 2500, 1000, ""})
	addChips(t, pool, run, hidden, chipLine{1, b.n("ann"), 1, 2500, 1000, ""})
	exec(t, pool, "hiding a cup", "UPDATE series SET visible = false WHERE slug = $1", hidden)
	reader := NewRatingsReader(asReader(t, pool))

	for _, tt := range []struct{ name, slug, season string }{{"another season", cup, "2"}, {"a hidden tournament", hidden, "1"}} {
		if _, err := reader.SeasonChips(context.Background(), run, tt.slug, tt.season); !errors.Is(err, ErrTournamentNotFound) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, ErrTournamentNotFound)
		}
	}
}

func TestACatalogueSeasonSaysWhetherItIsPlayedForChips(t *testing.T) {
	pool := shared(t)
	b := build(pool, "chip seasons")
	run := publishedRun(t, pool)
	cup := b.n("duel_curve")
	addSampleGames(t, pool, game{b.n("g1"), cup, "1", "", "A", 1, day("2024-01-05")}, game{b.n("g2"), cup, "2", "", "A", 1, day("2024-03-05")})
	exec(t, pool, "counting chips", `INSERT INTO chip_counts (run_id, tournament_id, stage_id, player_id, place, chips, cashback, finished)
		SELECT $1, tournament_id, stage_id, $3, 1, 2500, 0, true FROM stages JOIN tournaments USING (tournament_id) JOIN series USING (series_id)
		WHERE slug = $2 AND tournaments.label = '2'`, run, cup, playerID(t, pool, b.n("ann")))
	withSpans(t, pool, run)

	got, err := NewRatingsReader(asReader(t, pool)).CatalogueTournament(context.Background(), run, cup)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range got.Seasons {
		if want := s.Label == "2"; s.Chips != want {
			t.Errorf("season %s is played for chips = %v, want %v", s.Label, s.Chips, want)
		}
	}
}
