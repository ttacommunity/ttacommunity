//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMoveSeasonRefusesAMoveThatChangesWhichGamesCount(t *testing.T) {
	tests := []struct {
		name, prepare string
		want          error
	}{
		{"into a tournament in the same rankings", "", nil},
		{"into a tournament in no ranking",
			"DELETE FROM ranking_series WHERE series_id = (SELECT series_id FROM series WHERE slug = $2)", ErrMoveChangesRatings},
		{"into a tournament in one more ranking", `INSERT INTO ranking_series (ranking_id, series_id)
			SELECT r.ranking_id, s.series_id FROM rankings r, series s WHERE r.slug = 'community_superblitz' AND s.slug = $2`, ErrMoveChangesRatings},
		{"out of a tournament in no ranking into a ranked one",
			"DELETE FROM ranking_series WHERE series_id = (SELECT series_id FROM series WHERE slug = $1)", ErrMoveChangesRatings},
		{"into a tournament not rating its games' player count",
			"UPDATE series SET rated_player_counts = '{3,4}' WHERE slug = $2", ErrMoveChangesRatings},
		{"into a tournament rating fewer player counts, its games' among them",
			"UPDATE series SET rated_player_counts = '{2}' WHERE slug = $2", nil},
		{"an unrated season into a tournament in no ranking", `UPDATE tournaments SET rated = false
			WHERE series_id = (SELECT series_id FROM series WHERE slug = $1);
			DELETE FROM ranking_series WHERE series_id = (SELECT series_id FROM series WHERE slug = $2)`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			ctx := context.Background()
			from, to := b.n("duel_curve"), b.n("survivors_cup")
			addSampleGames(t, pool,
				game{b.n("Duel Curve S1 game 1"), from, "1", "", "", 1, day("2023-03-01")},
				game{b.n("Survivors Cup 2026 game 1"), to, "2026", "", "", 1, day("2026-03-01")},
			)
			prepare(t, pool, tt.prepare, from, to)

			err := NewAdminStore(asAdminLogin(t, pool)).MoveSeason(ctx, from, "1", to, "2023")
			if !errors.Is(err, tt.want) {
				t.Fatalf("MoveSeason = %v, want %v", err, tt.want)
			}
			var in string
			if err := pool.QueryRow(ctx, `SELECT s.slug FROM tournaments se JOIN series s USING (series_id)
				WHERE s.slug IN ($1, $2) AND se.label IN ('1', '2023') AND se.original_name = '1'`, from, to).Scan(&in); err != nil {
				t.Fatalf("finding the season: %v", err)
			}
			if want := map[bool]string{true: to, false: from}[tt.want == nil]; in != want {
				t.Errorf("the season is in %s, want %s", in, want)
			}
		})
	}
}

func TestMoveSeasonTakesACGETournamentWhoseGamesAllFollow(t *testing.T) {
	pool, b := catalogue(t)
	ctx := context.Background()
	from, to := b.n("survivors_cup"), b.n("duel_curve")
	addSampleGames(t, pool,
		game{b.n("Duel Curve S1 game 1"), from, "1", "", "group 1", 1, day("2023-03-01")},
		game{b.n("Duel Curve S2 game 1"), to, "2", "", "group 1", 1, day("2023-09-01")},
		game{b.n("Survivors Cup 2026 game 1"), b.n("wimbledon"), "2026", "", "group 1", 1, day("2026-03-01")},
	)
	running, split := b.num(4280), b.num(4281)
	exec(t, pool, "linking CGE tournaments", `
		WITH g AS (SELECT gr.group_id, s.slug FROM groups gr JOIN stages st USING (stage_id)
		           JOIN tournaments se USING (tournament_id) JOIN series s USING (series_id) WHERE s.slug IN ($1, $2, $3))
		UPDATE groups gr SET cge_tournament = CASE WHEN g.slug = $3 THEN $5::int ELSE $4::int END,
		       cge_stage_number = CASE WHEN g.slug = $1 THEN 1 ELSE 2 END
		FROM g WHERE g.group_id = gr.group_id`, from, to, b.n("wimbledon"), running, split)
	exec(t, pool, "adding the CGE tournaments", `INSERT INTO cge_tournaments (cge_tournament, name, status, series_id)
		SELECT x.id, 'Duel Curve', 'running', s.series_id FROM series s, unnest($2::int[]) AS x(id) WHERE s.slug = $1`,
		from, []int{running, split})
	exec(t, pool, "a stage of the split one in the moved season", `UPDATE stages st SET cge_tournament = $2, cge_stage_number = 1
		FROM tournaments se JOIN series s USING (series_id) WHERE se.tournament_id = st.tournament_id AND s.slug = $1`, from, split)

	if err := NewAdminStore(asAdminLogin(t, pool)).MoveSeason(ctx, from, "1", to, ""); err != nil {
		t.Fatalf("MoveSeason: %v", err)
	}

	rows, err := pool.Query(ctx, `SELECT c.cge_tournament, s.slug FROM cge_tournaments c JOIN series s USING (series_id)
		WHERE c.cge_tournament = ANY($1)`, []int{running, split})
	if err != nil {
		t.Fatalf("reading the links: %v", err)
	}
	got := map[int]string{}
	for rows.Next() {
		var id int
		var slug string
		if err := rows.Scan(&id, &slug); err != nil {
			t.Fatalf("reading the links: %v", err)
		}
		got[id] = slug
	}
	if got[running] != to || got[split] != from {
		t.Errorf("links = %v; want %d (all its games now in %s) moved there, %d (games in %s too) left in %s",
			got, running, to, split, b.n("wimbledon"), from)
	}
}

func TestCreateTournament(t *testing.T) {
	tests := []struct {
		name, given, kind string
		want              error
	}{
		{"a cup", " Premier League First Edition ", "cup", nil},
		{"a group's kind", "World Championship", "group", ErrBadKind},
		{"no letter in its name", " 2023 ", "cup", ErrBadGroup},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			ctx := context.Background()
			name := b.n(tt.given)
			if tt.want == ErrBadGroup {
				name = tt.given
			}
			slug, err := NewAdminStore(asAdminLogin(t, pool)).CreateTournament(ctx, name, tt.kind, "The first edition.")
			if !errors.Is(err, tt.want) {
				t.Fatalf("CreateTournament(%q, %q) = %v, want %v", name, tt.kind, err, tt.want)
			}
			if err != nil {
				return
			}
			var isGroup, visible bool
			var kind string
			if err := pool.QueryRow(ctx, "SELECT is_group, visible, kind FROM series WHERE slug = $1", slug).Scan(&isGroup, &visible, &kind); err != nil {
				t.Fatalf("reading %s: %v", slug, err)
			}
			if isGroup || visible || kind != tt.kind {
				t.Errorf("%s: group %v, visible %v, kind %q; want a hidden %s that holds seasons", slug, isGroup, visible, kind, tt.kind)
			}
		})
	}
}

func TestRemoveTournament(t *testing.T) {
	tests := []struct {
		name, prepare string
		want          error
	}{
		{"an empty one, with its settings and card", `INSERT INTO settings (series_id, timer, source) SELECT series_id, 'fast', 'admin' FROM series WHERE slug = $1;
			INSERT INTO tournament_cards (tournament, icon, tagline, summary, subtitle, cadence) VALUES ($1, '', 'A cup.', '', '', '')`, nil},
		{"one with a season", `INSERT INTO tournaments (series_id, label, original_name) SELECT series_id, '2023', '2023' FROM series WHERE slug = $1`,
			ErrTournamentNotEmpty},
		{"a group holding a tournament", `UPDATE series SET is_group = true, kind = 'group' WHERE slug = $1;
			UPDATE series SET parent_id = (SELECT series_id FROM series WHERE slug = $1) WHERE slug = $2`, ErrTournamentNotEmpty},
		{"one a CGE tournament is linked to", `INSERT INTO cge_tournaments (cge_tournament, name, status, series_id)
			SELECT $3, 'Duel Curve', 'running', series_id FROM series WHERE slug = $1`, ErrCGELinked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, b := catalogue(t)
			ctx := context.Background()
			a := NewAdminStore(asAdminLogin(t, pool))
			addSeries(t, pool, b.n("wimbledon"))
			slug, err := a.CreateTournament(ctx, b.n("Grand Prix"), "cup", "")
			if err != nil {
				t.Fatalf("CreateTournament: %v", err)
			}
			prepare(t, pool, tt.prepare, slug, b.n("wimbledon"), b.num(4280))

			err = a.RemoveTournament(ctx, slug)
			if !errors.Is(err, tt.want) {
				t.Fatalf("RemoveTournament = %v, want %v", err, tt.want)
			}
			var left int
			if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM series WHERE slug = $1)
				+ (SELECT count(*) FROM tournament_cards WHERE tournament = $1)`, slug).Scan(&left); err != nil {
				t.Fatalf("counting what is left: %v", err)
			}
			if (tt.want == nil) != (left == 0) {
				t.Errorf("%d rows left of %s; want none once removed, and it kept when refused", left, slug)
			}
		})
	}
	pool, _ := catalogue(t)
	if err := NewAdminStore(asAdminLogin(t, pool)).RemoveTournament(context.Background(), "no_such_tournament"); !errors.Is(err, ErrNoTournament) {
		t.Errorf("RemoveTournament(no_such_tournament) = %v, want ErrNoTournament", err)
	}
}

// prepare runs statements, several separated by ";", with $1, $2… standing for args written in as quoted values,
// so a statement may leave some out. The args are the test's own slugs and ids.
func prepare(t *testing.T, pool *pgxpool.Pool, statements string, args ...any) {
	t.Helper()
	for i := len(args); i > 0; i-- {
		quoted := "'" + strings.ReplaceAll(fmt.Sprint(args[i-1]), "'", "''") + "'"
		statements = strings.ReplaceAll(statements, "$"+strconv.Itoa(i), quoted)
	}
	if strings.TrimSpace(statements) != "" {
		exec(t, pool, "preparing", statements)
	}
}
