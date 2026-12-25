//go:build integration

package store

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// hallLines gives each of the Hall of Fame's tournaments b built as "slug rated|unrated seasons season-word", then
// its podiums as "season: names by place" and its champions as "season: names", with b's suffixes taken out.
func hallLines(b built, tournaments []HallTournament) []string {
	var got []string
	for _, t := range tournaments {
		if b.plain(t.Slug) == t.Slug {
			continue
		}
		rated := "unrated"
		if t.Rated {
			rated = "rated"
		}
		got = append(got, fmt.Sprintf("%s %s %d %s", t.Slug, rated, t.Seasons, t.SeasonName))
		for _, p := range t.Podiums {
			var places []string
			for _, place := range p.Places {
				places = append(places, strings.TrimSpace(place.Team+" "+strings.Join(place.Players, "+")))
			}
			got = append(got, fmt.Sprintf("  %s: %s", p.Season, strings.Join(places, ", ")))
		}
		for _, c := range t.Champions {
			got = append(got, fmt.Sprintf("  %s: %s", c.Season, strings.Join(c.Players, "+")))
		}
	}
	for i := range got {
		got[i] = b.plain(got[i])
	}
	return got
}

func TestHallOfFameListsEachShownTournamentWithItsPodiums(t *testing.T) {
	pool := shared(t)
	b := build(pool, "catalogue")
	ctx := context.Background()
	run := publishedRun(t, pool)
	n := b.n
	addSampleGames(t, pool,
		game{n("recorded"), n("wimbledon"), "2024", "Final", "", 0, day("2024-07-01")},
		game{n("worked out"), n("survivors_cup"), "2025", "Final", "", 0, day("2025-03-01")},
		game{n("unrated"), n("slow_burn"), "1", "Final", "", 0, day("2025-04-01")},
		game{n("hidden"), n("nations_league"), "1", "Final", "", 0, day("2025-05-01")},
		game{n("ladder"), n("mercurial_ladder"), "7", "", "", 0, day("2025-06-01")},
		game{n("editions"), n("duel_curve"), "1", "Round 1", "", 0, day("2025-07-01")},
		game{n("teams"), n("intermezzo"), "1", "Final", "", 0, day("2025-08-01")},
	)
	addPlayers(t, pool, n("cat"), n("dan"), n("eve"))
	hideAccount(t, pool, n("dan"), "deleted")
	setShown(t, pool, n("slow_burn"), false)
	setShown(t, pool, n("nations_league"), false)
	setShown(t, pool, n("duel_curve"), false)
	exec(t, pool, "arranging the series", `
		WITH made AS (
			INSERT INTO series (slug, name, kind, is_group, teams, stage_editions)
			VALUES ($1, 'Pairs', 'group', true, true, false), ($2, 'Quick', 'group', true, false, true)
			RETURNING series_id, slug)
		UPDATE series t SET visible = t.slug <> $3, season_champions = t.slug = $4,
		       parent_id = CASE t.slug WHEN $5 THEN (SELECT series_id FROM made WHERE slug = $1)
		                               WHEN $6 THEN (SELECT series_id FROM made WHERE slug = $2) END
		WHERE t.slug = ANY($7)`,
		n("pairs"), n("quick"), n("nations_league"), n("mercurial_ladder"), n("intermezzo"), n("duel_curve"),
		[]string{n("slow_burn"), n("nations_league"), n("mercurial_ladder"), n("intermezzo"), n("duel_curve")})
	addPodiums(t, pool,
		podium{Cup: n("wimbledon"), Season: "2024", Place: 1, Player: n("ann"), Source: "CGE", Finished: day("2024-07-20")},
		podium{Cup: n("wimbledon"), Season: "2024", Place: 2, Player: n("dan"), Source: "CGE", Finished: day("2024-07-20")},
	)
	exec(t, pool, "adding what the run worked out", `
		WITH p AS (SELECT name, player_id FROM players WHERE name = ANY($2)),
		podiums AS (
			INSERT INTO tournament_derived_podiums (run_id, series, season, place, player_id, finished, source)
			SELECT $1, x.series, x.season, x.place, p.player_id, '2025-09-01', x.source
			FROM (VALUES ($3, '2025', 1, $7, 'final'), ($4, '2024', 1, $7, 'final'), ($5, '2', 1, $8, 'edition'),
			             ($5, '1', 1, $7, 'edition'), ($5, '1', 2, $8, 'edition'), ($5, '9', 1, $7, 'final'))
			     AS x(series, season, place, name, source)
			JOIN p USING (name)),
		champions AS (
			INSERT INTO tournament_season_champions (run_id, stage_id, player_id, series, shared, match_points, points, decided)
			SELECT $1, st.stage_id, p.player_id, $6, true, 1, 1, '2025-06-02'
			FROM series t JOIN tournaments se USING (series_id) JOIN stages st USING (tournament_id) CROSS JOIN p
			WHERE t.slug = $6 AND p.name IN ($7, $8)),
		names AS (
			INSERT INTO tournament_team_names (series, player_a, player_b, name, source)
			SELECT x.series, least(a.player_id, b.player_id), greatest(a.player_id, b.player_id), x.name, 'sheet'
			FROM (VALUES ($9, 'Owls'), ($3, 'Larks')) AS x(series, name), p a, p b WHERE a.name = $7 AND b.name = $8),
		recorded AS (
			INSERT INTO tournament_podium_overrides (tournament, season, place, player_id, note)
			SELECT $9, x.season, x.place, p.player_id, '' FROM (VALUES ('1', 3, $7), ('1', 3, $2[3]), ('2', 1, $7)) AS x(season, place, name)
			JOIN p USING (name))
		INSERT INTO tournament_teams (run_id, series, player_a, player_b, played, won, drawn, lost, place, finished)
		SELECT $1, $9, a.player_id, b.player_id, 1, 1, 0, 0, x.place, CASE WHEN x.place IS NOT NULL THEN date '2025-08-02' END
		FROM (VALUES ($8, $7, 1), ($8, $2[3], 2), ($7, $2[3], NULL)) AS x(a, b, place) JOIN p a ON a.name = x.a JOIN p b ON b.name = x.b`,
		run, []string{n("ann"), n("cat"), n("eve")}, n("survivors_cup"), n("wimbledon"), n("duel_curve"), n("mercurial_ladder"),
		n("ann"), n("cat"), n("intermezzo"))
	withSpans(t, pool, run)

	got, err := NewRatingsReader(asReader(t, pool)).HallOfFame(ctx, run)
	if err != nil {
		t.Fatalf("HallOfFame: %v", err)
	}

	want := []string{
		"survivors_cup rated 1 Season",
		"  2025: ann",
		"wimbledon rated 1 Season",
		"  2024: ann, Deleted player",
		"mercurial_ladder rated 1 Season",
		"  7: ann+cat",
		"pairs rated 1 Edition",
		"  Intermezzo: Owls cat+ann, cat+eve, ann+eve",
		"duel_curve unrated 2 Edition",
		"  1: ann, cat",
		"  2: cat",
		"slow_burn unrated 1 Edition",
	}
	if diff := cmp.Diff(want, hallLines(b, got.Tournaments)); diff != "" {
		t.Errorf("the shown tournaments, rated first with the ladders and then those played by teams last: a recorded podium over the one worked out, "+
			"a hidden tournament left out, a team group as one entry with each team's name in that edition and a team at the place admin recorded both its players at, only edition podiums by number where stages run in editions (-want +got):\n%s", diff)
	}
}
