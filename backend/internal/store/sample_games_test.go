//go:build integration

package store

// Sample games for tests: each placed in a series, season, stage and group made as needed, with plain SQL.

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// game is one sample game: its name, where it sits, its number in its group (0 for none) and the day it was played.
type game struct {
	name                         string
	series, season, stage, group string
	number                       int
	date                         time.Time
}

// ownSuffix finds the suffix a test's own slug carries (see build), which the samples are found without and their
// players are seated with.
var ownSuffix = regexp.MustCompile(`_\d{5}$`)

// sampleSeries is a series a sample game can sit in, with the rules it starts with.
type sampleSeries struct {
	name, kind             string
	topDivisions           []string
	scoring, code, results string
	points                 map[int][]float64
	seasonNoun, stageNoun  string
	divisions              []string
	tiers                  []int
	superGM                bool
	recordMinGames         int
}

var championshipDivisions = []string{"Grandmaster", "Diamond", "Master", "Platinum", "Gold", "Silver", "Bronze", "Wood"}

// samples are the series sample games sit in, by slug.
var samples = map[string]sampleSeries{
	"international": {name: "International", kind: "league", topDivisions: []string{"Grandmaster", "Diamond"},
		scoring: "league", code: "ic_{}", results: "international", points: map[int][]float64{3: {5, 2, 0}, 4: {6, 3, 1, 0}},
		divisions: championshipDivisions, tiers: []int{1, 1, 2, 3, 4, 5, 6, 7}, superGM: true, recordMinGames: 6},
	"intermezzo": {name: "Intermezzo", kind: "league", topDivisions: []string{"Grandmaster", "Diamond"},
		scoring: "league", code: "im_{}", results: "intermezzo", points: map[int][]float64{3: {5, 2, 0}},
		divisions: championshipDivisions, tiers: []int{1, 1, 2, 3, 4, 5, 6, 7}, superGM: true, recordMinGames: 6},
	"royal_league": {name: "Royal League", kind: "league", topDivisions: []string{"Emperor"},
		code: "rl_{:02d}", results: "royal_league", points: map[int][]float64{2: {2, 0}},
		divisions: []string{"Emperor", "King", "Prince", "Duke", "Marquess", "Count", "Viscount", "Baron", "Knight"},
		tiers:     []int{1, 2, 3, 4, 5, 6, 7, 7, 7}, superGM: true, recordMinGames: 5},
	"worlds": {name: "World Championship", kind: "cup", topDivisions: []string{"Final"}, scoring: "worlds", code: "wrld",
		results: "worlds", points: map[int][]float64{2: {4, 0}, 3: {5, 2, 0}, 4: {6, 3, 1, 0}}},
	"wimbledon":        {name: "Wimbledon", kind: "cup", scoring: "knockout", code: "wmbl"},
	"survivors_cup":    {name: "Survivors Cup", kind: "cup"},
	"slow_burn":        {name: "Slow Burn", kind: "cup", seasonNoun: "Edition", stageNoun: "Season"},
	"mercurial_ladder": {name: "Mercurial Ladder", kind: "ladder", code: "ml"},
	"nations_league":   {name: "Nations League", kind: "league", topDivisions: []string{"Apple"}},
	"duel_curve":       {name: "Duel Curve", kind: "league"},
}

// addSeries adds each sample series not yet held, rated in the community ranking, with its points per place; ""
// and a slug given twice are passed over.
func addSeries(t *testing.T, pool *pgxpool.Pool, given ...string) {
	t.Helper()
	var slugs []string
	for _, s := range given {
		if s != "" && !slices.Contains(slugs, s) {
			slugs = append(slugs, s)
		}
	}
	var names, kinds, tops, seasonNouns, stageNouns, scorings, codes, results, rules, divisions, tiers, p2, p3, p4 []string
	var superGMs []bool
	var recordGames []int
	for _, slug := range slugs {
		s, ok := samples[ownSuffix.ReplaceAllString(slug, "")]
		if !ok {
			t.Fatalf("no sample series %q", slug)
		}
		names, kinds, tops = append(names, s.name), append(kinds, s.kind), append(tops, strings.Join(s.topDivisions, "|"))
		seasonNouns, stageNouns = append(seasonNouns, s.seasonNoun), append(stageNouns, s.stageNoun)
		scorings, codes, results = append(scorings, s.scoring), append(codes, s.code), append(results, s.results)
		// Rule sets are unique to a series; nothing in Go reads them, so a test's own series goes without.
		if ownSuffix.MatchString(slug) {
			rules = append(rules, "")
		} else {
			rules = append(rules, s.results)
		}
		divisions, tiers = append(divisions, strings.Join(s.divisions, "|")), append(tiers, joined(s.tiers, strconv.Itoa))
		superGMs, recordGames = append(superGMs, s.superGM), append(recordGames, s.recordMinGames)
		point := func(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }
		p2, p3, p4 = append(p2, joined(s.points[2], point)), append(p3, joined(s.points[3], point)), append(p4, joined(s.points[4], point))
	}
	_, err := pool.Exec(context.Background(), `
		WITH added AS (
			INSERT INTO series (slug, name, original_name, kind, top_divisions, tournament_noun, stage_noun,
			                    community_scoring, community_code, results_rules, divisions, division_tiers, super_gm,
			                    record_min_games, ruleset_id)
			SELECT slug, name, name, kind, coalesce(string_to_array(nullif(tops, ''), '|'), '{}'), season_noun, stage_noun,
			       nullif(scoring, ''), nullif(code, ''), nullif(rules, ''),
			       coalesce(string_to_array(nullif(divisions, ''), '|'), '{}'),
			       coalesce(string_to_array(nullif(tiers, ''), ',')::smallint[], '{}'), super_gm, record_games,
			       (SELECT min(r.ruleset_id) FROM rulesets r WHERE r.podium =
			           CASE WHEN results = 'worlds' THEN 'recorded'
			                WHEN kind = 'league' OR results IN ('international', 'intermezzo', 'royal_league') THEN 'top_divisions'
			                WHEN kind = 'cup' THEN 'final_stage' WHEN kind = 'ladder' THEN 'none' END)
			FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[], $6::text[], $7::text[], $8::text[],
			            $9::text[], $10::text[], $11::text[], $12::bool[], $13::int[], $17::text[])
			     AS x(slug, name, kind, tops, season_noun, stage_noun, scoring, code, results, divisions, tiers, super_gm,
			          record_games, rules)
			ON CONFLICT (slug) DO NOTHING
			RETURNING series_id, slug
		), ranked AS (
			INSERT INTO ranking_series (ranking_id, series_id)
			SELECT r.ranking_id, a.series_id FROM rankings r CROSS JOIN added a WHERE r.slug = 'community'
		)
		INSERT INTO settings (series_id, points_2p, points_3p, points_4p, source)
		SELECT a.series_id, string_to_array(nullif(x.p2, ''), ',')::float8[], string_to_array(nullif(x.p3, ''), ',')::float8[],
		       string_to_array(nullif(x.p4, ''), ',')::float8[], 'catalogue'
		FROM added a JOIN unnest($1::text[], $14::text[], $15::text[], $16::text[]) AS x(slug, p2, p3, p4) USING (slug)
		WHERE x.p2 <> '' OR x.p3 <> '' OR x.p4 <> ''`,
		slugs, names, kinds, tops, seasonNouns, stageNouns, scorings, codes, results, divisions, tiers, superGMs,
		recordGames, p2, p3, p4, rules)
	if err != nil {
		t.Fatalf("adding series %q: %v", slugs, err)
	}
}

// catalogue returns the database a test builds its sample games in, and the names of its own: a sample series slug
// given as b.n("wimbledon") builds that sample under the test's own slug, with players of its own.
func catalogue(t *testing.T) (*pgxpool.Pool, built) {
	t.Helper()
	pool := db(t)
	return pool, build(pool, "catalogue")
}

// addSampleGames adds each game, its series, season, stage and group as needed (none for a game with no series), and
// two seats: ann scoring 1, and bob2, bob3… (one per game, in order) scoring 2, each with the suffix of the test's own
// series slugs when they have one.
func addSampleGames(t *testing.T, pool *pgxpool.Pool, games ...game) {
	t.Helper()
	ctx := context.Background()
	var slugs, seasons, stages, groups, names []string
	var numbers []int
	var dates []time.Time
	for _, g := range games {
		slugs, seasons, stages, groups = append(slugs, g.series), append(seasons, g.season), append(stages, g.stage), append(groups, g.group)
		names, numbers, dates = append(names, g.name), append(numbers, g.number), append(dates, g.date)
	}
	addSeries(t, pool, slugs...)
	steps := []string{
		`INSERT INTO tournaments (series_id, label, original_name)
		 SELECT DISTINCT se.series_id, x.season, x.season FROM unnest($1::text[], $2::text[]) AS x(slug, season)
		 JOIN series se USING (slug) ON CONFLICT (series_id, label) DO NOTHING`,
		`INSERT INTO stages (tournament_id, label, original_name)
		 SELECT DISTINCT t.tournament_id, x.stage, x.stage FROM unnest($1::text[], $2::text[], $3::text[]) AS x(slug, season, stage)
		 JOIN series se USING (slug) JOIN tournaments t ON t.series_id = se.series_id AND t.label = x.season
		 ON CONFLICT (tournament_id, label) DO NOTHING`,
		`INSERT INTO groups (stage_id, name)
		 SELECT DISTINCT st.stage_id, x.grp FROM unnest($1::text[], $2::text[], $3::text[], $4::text[]) AS x(slug, season, stage, grp)
		 JOIN series se USING (slug) JOIN tournaments t ON t.series_id = se.series_id AND t.label = x.season
		 JOIN stages st ON st.tournament_id = t.tournament_id AND st.label = x.stage
		 ON CONFLICT DO NOTHING`,
		`INSERT INTO players (name) SELECT unnest(array['ann' || $2] || array(SELECT 'bob' || n || $2 FROM generate_series(2, cardinality($1::text[]) + 1) n))
		 ON CONFLICT (name) DO NOTHING`,
		`WITH batch AS (INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id),
		 added AS (
			INSERT INTO games (batch_id, source_file, source_line, name, date, group_id, game_number)
			SELECT b.batch_id, 'm.csv', x.n + 1, x.name, x.day, gr.group_id, nullif(x.number, 0)
			FROM batch b CROSS JOIN unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[], $6::int[], $7::date[])
			     WITH ORDINALITY AS x(slug, season, stage, grp, name, number, day, n)
			LEFT JOIN series se ON se.slug = x.slug LEFT JOIN tournaments t ON t.series_id = se.series_id AND t.label = x.season
			LEFT JOIN stages st ON st.tournament_id = t.tournament_id AND st.label = x.stage
			LEFT JOIN groups gr ON gr.stage_id = st.stage_id AND gr.name = x.grp AND gr.cge_tournament IS NULL
			RETURNING game_id, group_id, source_line
		 ), seated AS (
			INSERT INTO seats (game_id, seat, player_id, culture, recorded_score, place)
			SELECT a.game_id, s.seat, p.player_id, s.score, s.score, s.place
			FROM added a CROSS JOIN LATERAL (VALUES (1, 'ann' || $8, 1, 2), (2, 'bob' || a.source_line || $8, 2, 1)) AS s(seat, name, score, place)
			JOIN players p ON p.name = s.name
			RETURNING game_id, player_id
		 )
		 INSERT INTO group_members (group_id, player_id)
		 SELECT DISTINCT a.group_id, s.player_id FROM added a JOIN seated s USING (game_id) WHERE a.group_id IS NOT NULL
		 ON CONFLICT DO NOTHING`,
	}
	suffix := ""
	for _, slug := range slugs {
		if suffix = ownSuffix.FindString(slug); suffix != "" {
			break
		}
	}
	args := [][]any{
		{slugs, seasons},
		{slugs, seasons, stages},
		{slugs, seasons, stages, groups},
		{names, suffix},
		{slugs, seasons, stages, groups, names, numbers, dates, suffix},
	}
	for i, q := range steps {
		if _, err := pool.Exec(ctx, q, args[i]...); err != nil {
			t.Fatalf("adding sample games: %v\n%s", err, q)
		}
	}
	var placed int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM games WHERE name = ANY($1)", names).Scan(&placed); err != nil || placed < len(games) {
		t.Fatalf("adding sample games: %d of %d placed (%v)", placed, len(games), err)
	}
}

// joined writes values as a comma-separated list, for string_to_array.
func joined[T any](values []T, format func(T) string) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = format(v)
	}
	return strings.Join(parts, ",")
}
