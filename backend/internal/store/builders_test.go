//go:build integration

package store

// Test data builders: each sets up one fact, so a schema change is fixed here and not in every test.

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// setTournament changes a series' settings as admin does.
func setTournament(t *testing.T, pool *pgxpool.Pool, slug string, s TournamentSettings) {
	t.Helper()
	if err := NewAdminStore(pool).SetTournament(context.Background(), slug, s); err != nil {
		t.Fatalf("SetTournament(%s): %v", slug, err)
	}
}

// placement is one organisers' placement: a player's place in a league season's division.
type placement struct {
	Series         string
	Season         int
	Division       string
	Player         string
	Place          int
	Points         *float64
	Reason, Source string
}

// addPlacements records organisers' placements, adding their players.
func addPlacements(t *testing.T, pool *pgxpool.Pool, places ...placement) {
	t.Helper()
	var series, divisions, players, reasons, sources []string
	var seasons, placeNos []int
	var points []*float64
	for _, p := range places {
		series, seasons, divisions = append(series, p.Series), append(seasons, p.Season), append(divisions, p.Division)
		players, placeNos, points = append(players, p.Player), append(placeNos, p.Place), append(points, p.Points)
		reasons, sources = append(reasons, p.Reason), append(sources, p.Source)
	}
	ensurePlayers(t, pool, players...)
	exec(t, pool, "adding placements", `
		INSERT INTO tournament_official_placements (series, season, division, player_id, place, points, reason, source)
		SELECT o.series, o.season, o.division, p.player_id, o.place, o.points, o.reason, o.source
		FROM unnest($1::text[], $2::int[], $3::text[], $4::text[], $5::int[], $6::float8[], $7::text[], $8::text[])
		     AS o(series, season, division, player, place, points, reason, source)
		JOIN players p ON p.name = o.player`,
		series, seasons, divisions, players, placeNos, points, reasons, sources)
}

// ensurePlayers adds each named player that is not one yet.
func ensurePlayers(t *testing.T, pool *pgxpool.Pool, names ...string) {
	t.Helper()
	exec(t, pool, "adding players", "INSERT INTO players (name) SELECT unnest($1::text[]) ON CONFLICT (name) DO NOTHING", names)
}

// cgeTournament is one tournament in CGE's catalogue, with the series and season it is ours as, if any.
type cgeTournament struct {
	ID                                 int
	Name, Status, Organiser            string
	Created, Started, Finished         *time.Time
	Description, MentionsGlicko, Links string
	Tournament, Season                 string
}

// addCGETournaments adds CGE tournaments, and the sample series and seasons they name.
func addCGETournaments(t *testing.T, pool *pgxpool.Pool, rows ...cgeTournament) {
	t.Helper()
	var ids []int
	var names, statuses, organisers, descriptions, glicko, links, slugs, seasons, series, others, otherNames []string
	var created, started, finished []*time.Time
	for _, c := range rows {
		ids, names, statuses, organisers = append(ids, c.ID), append(names, c.Name), append(statuses, c.Status), append(organisers, c.Organiser)
		created, started, finished = append(created, c.Created), append(started, c.Started), append(finished, c.Finished)
		descriptions, glicko, links = append(descriptions, c.Description), append(glicko, c.MentionsGlicko), append(links, c.Links)
		slugs, seasons = append(slugs, c.Tournament), append(seasons, c.Season)
		if _, ok := samples[c.Tournament]; ok {
			series = append(series, c.Tournament)
		} else if c.Tournament != "" {
			others, otherNames = append(others, c.Tournament), append(otherNames, c.Name)
		}
	}
	addSeries(t, pool, series...)
	exec(t, pool, "adding series in no ranking", `
		INSERT INTO series (slug, name, original_name) SELECT slug, name, name FROM unnest($1::text[], $2::text[]) AS x(slug, name)
		ON CONFLICT (slug) DO NOTHING`, others, otherNames)
	exec(t, pool, "adding seasons", `
		INSERT INTO tournaments (series_id, label)
		SELECT DISTINCT se.series_id, x.season FROM unnest($1::text[], $2::text[]) AS x(slug, season)
		JOIN series se USING (slug) WHERE x.season <> ''
		ON CONFLICT (series_id, label) DO NOTHING`, slugs, seasons)
	exec(t, pool, "adding CGE tournaments", `
		INSERT INTO cge_tournaments (cge_tournament, name, status, organiser, created, started, finished,
		                             description, mentions_glicko, links, series_id, tournament_id)
		SELECT x.id, x.name, x.status, x.organiser, x.created::timestamp AT TIME ZONE 'UTC',
		       x.started::timestamp AT TIME ZONE 'UTC', x.finished::timestamp AT TIME ZONE 'UTC',
		       x.description, x.glicko, x.links, se.series_id, t.tournament_id
		FROM unnest($1::int[], $2::text[], $3::text[], $4::text[], $5::date[], $6::date[], $7::date[],
		            $8::text[], $9::text[], $10::text[], $11::text[], $12::text[])
		     AS x(id, name, status, organiser, created, started, finished, description, glicko, links, slug, season)
		LEFT JOIN series se ON se.slug = x.slug
		LEFT JOIN tournaments t ON t.series_id = se.series_id AND t.label = x.season AND x.season <> ''`,
		ids, names, statuses, organisers, created, started, finished, descriptions, glicko, links, slugs, seasons)
}

// podium is one place on a cup year's recorded podium.
type podium struct {
	Cup, Season, Final string
	Place              int
	Player, Source     string
	Finished           time.Time
}

// addPodiums records cup podiums.
func addPodiums(t *testing.T, pool *pgxpool.Pool, podiums ...podium) {
	t.Helper()
	var cups, seasons, finals, players, sources []string
	var places []int
	var finished []time.Time
	for _, p := range podiums {
		cups, seasons, finals, places = append(cups, p.Cup), append(seasons, p.Season), append(finals, p.Final), append(places, p.Place)
		players, sources, finished = append(players, p.Player), append(sources, p.Source), append(finished, p.Finished)
	}
	exec(t, pool, "adding podiums", `
		INSERT INTO tournament_cup_podiums (cup, season, final, place, player_id, source, finished)
		SELECT x.cup, x.season, x.final, x.place, p.player_id, x.source, x.finished
		FROM unnest($1::text[], $2::text[], $3::text[], $4::int[], $5::text[], $6::text[], $7::date[])
		     AS x(cup, season, final, place, player, source, finished)
		JOIN players p ON p.name = x.player`,
		cups, seasons, finals, places, players, sources, finished)
}

// ladderWin is a player's count of top-tier wins in a ladder.
type ladderWin struct {
	Ladder, Player string
	Wins           float64
	Source         string
}

// addLadderWins records ladders' top-tier wins.
func addLadderWins(t *testing.T, pool *pgxpool.Pool, wins ...ladderWin) {
	t.Helper()
	var ladders, players, sources []string
	var counts []float64
	for _, w := range wins {
		ladders, players, counts, sources = append(ladders, w.Ladder), append(players, w.Player), append(counts, w.Wins), append(sources, w.Source)
	}
	exec(t, pool, "adding ladder wins", `
		INSERT INTO tournament_ladder_wins (ladder, player_id, wins, source)
		SELECT x.ladder, p.player_id, x.wins, x.source
		FROM unnest($1::text[], $2::text[], $3::numeric[], $4::text[]) AS x(ladder, player, wins, source)
		JOIN players p ON p.name = x.player`,
		ladders, players, counts, sources)
}

// seasonNote is a note on a season, or on one of its stages.
type seasonNote struct {
	Tournament, Season, Stage, Note, Source string
}

// addSeasonNotes records notes on seasons and stages.
func addSeasonNotes(t *testing.T, pool *pgxpool.Pool, notes ...seasonNote) {
	t.Helper()
	var slugs, seasons, stages, texts, sources []string
	for _, n := range notes {
		slugs, seasons, stages = append(slugs, n.Tournament), append(seasons, n.Season), append(stages, n.Stage)
		texts, sources = append(texts, n.Note), append(sources, n.Source)
	}
	exec(t, pool, "adding season notes", `
		INSERT INTO tournament_season_notes (tournament, season, stage, note, source)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::text[])`,
		slugs, seasons, stages, texts, sources)
}

// communityStanding is a player's row in a community leaderboard edition.
type communityStanding struct {
	Edition  string
	SheetRow int
	Rank     int
	Player   string
	Points   float64
	Events   int
	Source   string
}

// addCommunityStandings records community leaderboard standings; each player is the one whose name it is, in any case.
func addCommunityStandings(t *testing.T, pool *pgxpool.Pool, rows ...communityStanding) {
	t.Helper()
	var editions, players, sources []string
	var sheetRows, ranks, events []int
	var points []float64
	for _, r := range rows {
		editions, sheetRows, ranks = append(editions, r.Edition), append(sheetRows, r.SheetRow), append(ranks, r.Rank)
		players, points, events, sources = append(players, r.Player), append(points, r.Points), append(events, r.Events), append(sources, r.Source)
	}
	exec(t, pool, "adding community standings", `
		INSERT INTO community_standings (edition, sheet_row, rank, player_id, points, events, source)
		SELECT x.edition, x.sheet_row, x.rank, p.player_id, x.points, x.events, x.source
		FROM unnest($1::text[], $2::int[], $3::int[], $4::text[], $5::float8[], $6::int[], $7::text[])
		     AS x(edition, sheet_row, rank, player, points, events, source)
		JOIN players p ON lower(p.name) = lower(x.player)`,
		editions, sheetRows, ranks, players, points, events, sources)
}

// communityScore is a player's score in one event of a community leaderboard edition.
type communityScore struct {
	Edition, Player, Event string
	Score                  float64
	Source                 string
}

// addCommunityScores records community leaderboard event scores; each player is the one whose name it is, in any case.
func addCommunityScores(t *testing.T, pool *pgxpool.Pool, rows ...communityScore) {
	t.Helper()
	var editions, players, events, sources []string
	var scores []float64
	for _, r := range rows {
		editions, players, events = append(editions, r.Edition), append(players, r.Player), append(events, r.Event)
		scores, sources = append(scores, r.Score), append(sources, r.Source)
	}
	exec(t, pool, "adding community scores", `
		INSERT INTO community_scores (edition, player_id, event, score, source)
		SELECT x.edition, p.player_id, x.event, x.score, x.source
		FROM unnest($1::text[], $2::text[], $3::text[], $4::float8[], $5::text[]) AS x(edition, player, event, score, source)
		JOIN players p ON lower(p.name) = lower(x.player)`,
		editions, players, events, scores, sources)
}

// cgeStandingRow is one row of a CGE standings table: a CGE account's games, points and places in a group. Player
// is the name CGE's page shows, which the table does not keep.
type cgeStandingRow struct {
	CGETournament, CGESeason     int
	Group, Player                string
	Row, Place, CGEUser          int
	Banned                       bool
	Games                        int
	Points                       float64
	Places2p, Places3p, Places4p []int
	Source                       string
}

// addCGEStandings records rows of CGE's standings tables.
func addCGEStandings(t *testing.T, pool *pgxpool.Pool, rows ...cgeStandingRow) {
	t.Helper()
	var groups, p2, p3, p4, sources []string
	var cgeT, cgeS, rowNumbers, places, users, games []int
	var banned []bool
	var points []float64
	spaced := func(n int) string { return strconv.Itoa(n) }
	for _, r := range rows {
		cgeT, cgeS, groups = append(cgeT, r.CGETournament), append(cgeS, r.CGESeason), append(groups, r.Group)
		rowNumbers, places, users = append(rowNumbers, r.Row), append(places, r.Place), append(users, r.CGEUser)
		banned, games, points, sources = append(banned, r.Banned), append(games, r.Games), append(points, r.Points), append(sources, r.Source)
		p2, p3, p4 = append(p2, joined(r.Places2p, spaced)), append(p3, joined(r.Places3p, spaced)), append(p4, joined(r.Places4p, spaced))
	}
	exec(t, pool, "adding CGE standings", `
		INSERT INTO cge_standings (cge_tournament, cge_season, group_name, row_number, place, cge_user,
		                           banned, games, points, places_2p, places_3p, places_4p, source)
		SELECT t, s, g, r, nullif(p, 0), u, b, gm, pt,
		       string_to_array(nullif(p2, ''), ',')::int[], string_to_array(nullif(p3, ''), ',')::int[],
		       string_to_array(nullif(p4, ''), ',')::int[], src
		FROM unnest($1::int[], $2::int[], $3::text[], $4::int[], $5::int[], $6::int[], $7::bool[],
		            $8::int[], $9::float8[], $10::text[], $11::text[], $12::text[], $13::text[])
		     AS x(t, s, g, r, p, u, b, gm, pt, p2, p3, p4, src)`,
		cgeT, cgeS, groups, rowNumbers, places, users, banned, games, points, p2, p3, p4, sources)
}

// linkStage links a season's stage to the CGE tournament and stage number it was played as.
func linkStage(t *testing.T, pool *pgxpool.Pool, slug, season, stage string, cgeTournament, cgeStage int) {
	t.Helper()
	exec(t, pool, "linking a stage to CGE", `
		UPDATE stages st SET cge_tournament = $4, cge_stage_number = $5
		FROM series se JOIN tournaments t USING (series_id)
		WHERE se.slug = $1 AND t.label = $2 AND st.tournament_id = t.tournament_id AND st.label = $3`,
		slug, season, stage, cgeTournament, cgeStage)
}

// exec runs one statement of a builder, failing the test with what it was doing.
func exec(t *testing.T, pool *pgxpool.Pool, doing, q string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatalf("%s: %v\n%s", doing, err, strings.TrimSpace(q))
	}
}

// showCGETournament lists a CGE tournament that is in no series.
func showCGETournament(t *testing.T, pool *pgxpool.Pool, id int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "UPDATE cge_tournaments SET visible = true WHERE cge_tournament = $1", id); err != nil {
		t.Fatalf("showing CGE tournament %d: %v", id, err)
	}
}

// setGameState sets the state of every game named like pattern (SQL LIKE).
func setGameState(t *testing.T, pool *pgxpool.Pool, pattern, state string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "UPDATE games SET state = $2 WHERE name LIKE $1", pattern, state); err != nil {
		t.Fatalf("setting %s %s: %v", pattern, state, err)
	}
}

// setOutcome records how a player's game ended (finished, resigned or timed_out) in every game named like pattern;
// a timed-out player has no culture.
func setOutcome(t *testing.T, pool *pgxpool.Pool, pattern, player, outcome string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		UPDATE seats s SET outcome = $3, culture = CASE WHEN $3 = 'timed_out' THEN 0 ELSE s.culture END
		FROM games g, players p WHERE g.game_id = s.game_id AND g.name LIKE $1 AND p.player_id = s.player_id AND p.name = $2`, pattern, player, outcome); err != nil {
		t.Fatalf("setting %s's outcome in %s: %v", player, pattern, err)
	}
}

// setShareCode gives the game named name CGE's share code.
func setShareCode(t *testing.T, pool *pgxpool.Pool, name, code string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "UPDATE games SET share_code = $2 WHERE name = $1", name, code); err != nil {
		t.Fatalf("coding %s: %v", name, err)
	}
}

// addPeakTitle records the engine's peak title for a player in a run.
func addPeakTitle(t *testing.T, pool *pgxpool.Pool, run int64, name, title string, year int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		"INSERT INTO player_peak_titles (run_id, player_id, peak_title, peak_year) VALUES ($1, $2, $3, $4)",
		run, playerID(t, pool, name), title, year); err != nil {
		t.Fatalf("adding %s's peak title: %v", name, err)
	}
}

// setCountries sets each named player's country on their member, adding the member when the player has none.
func setCountries(t *testing.T, pool *pgxpool.Pool, countries map[string]string) {
	t.Helper()
	var names, codes []string
	for n, c := range countries {
		names, codes = append(names, n), append(codes, c)
	}
	const named = "FROM players p JOIN unnest($1::text[], $2::text[]) AS c(name, code) ON p.name = c.name"
	exec(t, pool, "setting countries", "UPDATE members m SET country_code = c.code "+named+" WHERE m.player_id = p.player_id", names, codes)
	exec(t, pool, "adding members for countries", `
		INSERT INTO members (tta_name, player_id, country_code) SELECT p.name, p.player_id, c.code `+named+`
		WHERE NOT EXISTS (SELECT 1 FROM members m WHERE m.player_id = p.player_id)`, names, codes)
}

// date returns a pointer to the day s, for optional dates in test data.
func date(s string) *time.Time { return ptr(day(s)) }
