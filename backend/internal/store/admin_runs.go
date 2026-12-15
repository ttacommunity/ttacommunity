// Rating runs in admin: list them with their progress, publish or roll back, and compare one with another.

package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrRunNotComplete means the run is still running or failed, so it cannot be published.
var ErrRunNotComplete = errors.New("only a complete run can be published")

// AdminRun is one rating run as admin sees it.
type AdminRun struct {
	ID                      int64
	Ranking                 string
	Status                  string
	StartedAt               time.Time
	FinishedAt, PublishedAt *time.Time
	Current                 bool
	Games, Players          int
	EngineVersion           string
	Progress                string
	ProgressAt              *time.Time
	Protected, Deleting     bool
	Bytes, DiskBytes        int64 // of the rows it wrote, and with its share of their indexes; recorded as it ended, 0 while going
}

// Runs returns all rankings' runs, newest first, each with its latest progress line.
func (a *AdminStore) Runs(ctx context.Context) ([]AdminRun, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT r.run_id, k.slug, r.status, r.started_at, r.finished_at, r.published_at,
		       EXISTS (SELECT 1 FROM current_run c WHERE c.run_id = r.run_id),
		       coalesce(r.games, 0), coalesce(r.players, 0), r.engine_version,
		       coalesce(p.line, ''), p.updated_at, r.protected, r.deleting, r.result_bytes, r.disk_bytes
		FROM rating_runs r JOIN rankings k USING (ranking_id) LEFT JOIN run_progress p USING (run_id)
		ORDER BY r.run_id DESC`)
	if err != nil {
		return nil, fmt.Errorf("reading runs for admin: %w", err)
	}
	runs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (AdminRun, error) {
		var r AdminRun
		err := row.Scan(&r.ID, &r.Ranking, &r.Status, &r.StartedAt, &r.FinishedAt, &r.PublishedAt, &r.Current,
			&r.Games, &r.Players, &r.EngineVersion, &r.Progress, &r.ProgressAt, &r.Protected, &r.Deleting, &r.Bytes, &r.DiskBytes)
		return r, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading runs for admin: %w", err)
	}
	return runs, nil
}

// Publish makes a complete run its ranking's current one, which also rolls back to an older run. A community run
// published for the first time queues its news, compared with the run current before it: ratings_run, and
// ratings_top10 when there was one. A run whose monthly list is the month's first also queues ratings_list. It returns ErrRunNotFound or ErrRunNotComplete.
func (a *AdminStore) Publish(ctx context.Context, run int64) error {
	return a.publish(ctx, run, false)
}

// PublishQuietly publishes a run as Publish does, but queues no news of it.
func (a *AdminStore) PublishQuietly(ctx context.Context, run int64) error {
	return a.publish(ctx, run, true)
}

// publish makes a complete run its ranking's current one, queueing its news unless quiet.
func (a *AdminStore) publish(ctx context.Context, run int64, quiet bool) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var status string
		var community bool
		var before *int64
		err := tx.QueryRow(ctx, `SELECT r.status, k.slug = 'community', c.run_id
			FROM rating_runs r JOIN rankings k USING (ranking_id) LEFT JOIN current_run c ON c.ranking_id = r.ranking_id
			WHERE r.run_id = $1`, run).Scan(&status, &community, &before)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRunNotFound
		}
		if err != nil {
			return fmt.Errorf("publishing run %d: %w", run, err)
		}
		if status != "complete" {
			return ErrRunNotComplete
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO current_run (ranking_id, run_id)
			SELECT ranking_id, run_id FROM rating_runs WHERE run_id = $1
			ON CONFLICT (ranking_id) DO UPDATE SET run_id = excluded.run_id`, run); err != nil {
			return fmt.Errorf("publishing run %d: %w", run, err)
		}
		tag, err := tx.Exec(ctx, "UPDATE rating_runs SET published_at = now() WHERE run_id = $1 AND published_at IS NULL", run)
		if err != nil {
			return fmt.Errorf("publishing run %d: %w", run, err)
		}
		var firstList bool
		if err := tx.QueryRow(ctx, "SELECT note_rating_list($1, now())", run).Scan(&firstList); err != nil {
			return fmt.Errorf("recording run %d's list: %w", run, err)
		}
		kinds := publishNotices(tag.RowsAffected() > 0 && !quiet, community, before)
		// A month's first list is news however quietly its run was published: once a month, for those who take it.
		if firstList && community {
			kinds = append(kinds, "ratings_list")
		}
		for _, kind := range kinds {
			if _, err := tx.Exec(ctx, `INSERT INTO notification_outbox (kind, published_run_id, before_run_id, created_at, next_at)
				VALUES ($1, $2, $3, now(), now())`, kind, run, before); err != nil {
				return fmt.Errorf("queueing run %d's news: %w", run, err)
			}
		}
		return nil
	})
}

// PrewarmPlayerPages loads what the player pages read for a run into the database's memory, and returns the
// blocks loaded: 0 where the server cannot prewarm.
func (a *AdminStore) PrewarmPlayerPages(ctx context.Context, run int64) (int64, error) {
	var blocks int64
	if err := a.pool.QueryRow(ctx, "SELECT prewarm_player_pages($1)", run).Scan(&blocks); err != nil {
		return 0, fmt.Errorf("prewarming run %d's player pages: %w", run, err)
	}
	return blocks, nil
}

// RunMove is one player's rating change between two runs.
type RunMove struct {
	Name          string
	Before, After float64
	Change        float64
}

// RunChanges compares one run with another: its ratings, in the main model and all formats, and each section
// of what else the site shows.
type RunChanges struct {
	Ratings, RatingsBefore             int
	New, Gone                          int
	Moved1, Moved10, Moved50, Moved100 int
	Biggest                            []RunMove
	Sections                           []RunSection
}

// RunSection is one kind of value the site shows: how many of them two runs differ in, and the first few.
type RunSection struct {
	Section string
	Total   int
	Rows    []RunChange
}

// RunChange is one value two runs differ in. Player is empty for a value that is no player's; Before or After
// is nil where that run has none.
type RunChange struct {
	Player, Where, What string
	Before, After       *string
}

// changesModel is the model whose conservative rating the comparison uses: the leaderboard's default.
const changesModel = "glicko2_daneo"

// RunChanges compares run with before: how many ratings moved by more than 1, 10, 50 and 100 points, who is new
// or gone, the 20 biggest moves, of players who moved at all, and each section's changes. A run compared with
// itself changes nothing. It returns ErrRunNotFound when either run does not exist.
func (a *AdminStore) RunChanges(ctx context.Context, run, before int64) (RunChanges, error) {
	var found int
	if err := a.pool.QueryRow(ctx, "SELECT count(*) FROM rating_runs WHERE run_id IN ($1, $2)", run, before).Scan(&found); err != nil {
		return RunChanges{}, fmt.Errorf("comparing runs %d and %d: %w", run, before, err)
	}
	want := 2
	if run == before {
		want = 1
	}
	if found != want {
		return RunChanges{}, ErrRunNotFound
	}
	// The sections read at once, each on its own connection, while the ratings are compared below.
	sections := make([]RunSection, len(runSections))
	sectionErrs := make([]error, len(runSections))
	var wg sync.WaitGroup
	for i, s := range runSections {
		wg.Go(func() { sections[i], sectionErrs[i] = a.runSection(ctx, s.section, s.query, s.name, run, before) })
	}
	c, err := a.ratingChanges(ctx, run, before)
	wg.Wait()
	if err != nil {
		return RunChanges{}, err
	}
	if err := errors.Join(sectionErrs...); err != nil {
		return RunChanges{}, err
	}
	c.Sections = sections
	return c, nil
}

// ratingChanges compares run's ratings with before's, in the main model: how many moved, by how much, who is new
// or gone, and the biggest moves.
func (a *AdminStore) ratingChanges(ctx context.Context, run, before int64) (RunChanges, error) {
	var c RunChanges
	err := a.pool.QueryRow(ctx, `
		WITH a AS (SELECT player_count, player_id, c_rating FROM player_ratings WHERE run_id = $1 AND model_type = $3),
		     b AS (SELECT player_count, player_id, c_rating FROM player_ratings WHERE run_id = $2 AND model_type = $3),
		     d AS (SELECT abs(a.c_rating - b.c_rating) AS m FROM a JOIN b USING (player_count, player_id))
		SELECT (SELECT count(*) FROM a), (SELECT count(*) FROM b),
		       (SELECT count(*) FROM a WHERE NOT EXISTS (SELECT 1 FROM b WHERE b.player_count = a.player_count AND b.player_id = a.player_id)),
		       (SELECT count(*) FROM b WHERE NOT EXISTS (SELECT 1 FROM a WHERE a.player_count = b.player_count AND a.player_id = b.player_id)),
		       count(*) FILTER (WHERE m > 1), count(*) FILTER (WHERE m > 10),
		       count(*) FILTER (WHERE m > 50), count(*) FILTER (WHERE m > 100)
		FROM d`, run, before, changesModel).Scan(&c.Ratings, &c.RatingsBefore, &c.New, &c.Gone, &c.Moved1, &c.Moved10, &c.Moved50, &c.Moved100)
	if err != nil {
		return RunChanges{}, fmt.Errorf("comparing runs %d and %d: %w", run, before, err)
	}
	rows, err := a.pool.Query(ctx, `
		SELECT p.name, b.c_rating, a.c_rating, a.c_rating - b.c_rating
		FROM player_ratings a JOIN player_ratings b USING (model_type, player_count, player_id) JOIN players p USING (player_id)
		WHERE a.run_id = $1 AND b.run_id = $2 AND a.model_type = $3 AND a.player_count = 0 AND a.c_rating <> b.c_rating
		ORDER BY abs(a.c_rating - b.c_rating) DESC, p.name LIMIT 20`, run, before, changesModel)
	if err != nil {
		return RunChanges{}, fmt.Errorf("comparing runs %d and %d: %w", run, before, err)
	}
	c.Biggest, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (RunMove, error) {
		var m RunMove
		err := row.Scan(&m.Name, &m.Before, &m.After, &m.Change)
		return m, err
	})
	if err != nil {
		return RunChanges{}, fmt.Errorf("comparing runs %d and %d: %w", run, before, err)
	}
	return c, nil
}

// sectionRows is how many of a section's changes a comparison returns.
const sectionRows = 20

// runSections are the sections a comparison shows, in order. Each query takes @run, @against, @rows and @model,
// and returns the total, then player (or NULL), where, what, before and after of each value the runs differ in;
// name, when set, names in Go what the query gives by code.
var runSections = []struct {
	section, query string
	name           func(*RunChange)
}{
	{"counts", countsChanged, nil},
	{"results", resultsChanged, nil},
	{"titles", titlesChanged, nil},
	{"community_leaderboard", communityChanged, nameCommunityEvent},
	{"records", recordsChanged, nil},
}

// nameCommunityEvent names the event at the end of an event's place, "Community 2024, ic_26", as the leaderboard
// does: "Community 2024, International Season 26". A place with no event is left as it is.
func nameCommunityEvent(c *RunChange) {
	if i := strings.LastIndex(c.Where, ", "); i >= 0 {
		c.Where = c.Where[:i+2] + communityEventName(c.Where[i+2:])
	}
}

// recordsChanged compares each player's records: of each tournament season and career, matched by what they are
// rather than their position in the list, which one new record shifts; of each season of a series; of each year
// in a format; and their row of the legends.
const recordsChanged = `
	WITH ta AS (SELECT player_id, tournament, season, division, placement, points, medal, details, finish_date FROM tournament_records WHERE run_id = @run),
	     tb AS (SELECT player_id, tournament, season, division, placement, points, medal, details, finish_date FROM tournament_records WHERE run_id = @against),
	     sa AS (SELECT * FROM tournament_season_records WHERE run_id = @run),
	     sb AS (SELECT * FROM tournament_season_records WHERE run_id = @against),
	     ya AS (SELECT * FROM player_year_records WHERE run_id = @run),
	     yb AS (SELECT * FROM player_year_records WHERE run_id = @against),
	     la AS (SELECT * FROM tournament_legends WHERE run_id = @run),
	     lb AS (SELECT * FROM tournament_legends WHERE run_id = @against),
	changed AS (
		SELECT player_id, 1 AS kind, tournament AS s1, coalesce(substring(season FROM '[0-9]+')::int, 0) AS s2, v.*,
		       tournament || ' ' || season || ', ' || division AS place_in
		FROM ta FULL JOIN tb USING (player_id, tournament, season, division)
		CROSS JOIN LATERAL (VALUES (1, 'placement', tb.placement, ta.placement), (2, 'points', tb.points, ta.points),
			(3, 'medal', tb.medal, ta.medal), (4, 'details', tb.details, ta.details),
			(5, 'finish date', tb.finish_date, ta.finish_date)) v(n, what, before, after)
		WHERE (ta.placement, ta.points, ta.medal, ta.details, ta.finish_date) IS DISTINCT FROM (tb.placement, tb.points, tb.medal, tb.details, tb.finish_date)
		  AND v.before IS DISTINCT FROM v.after
		UNION ALL
		SELECT player_id, 2, series, season, v.*, initcap(replace(series, '_', ' ')) || ' season ' || season || ' record'
		FROM sa FULL JOIN sb USING (player_id, series, season)
		CROSS JOIN LATERAL (VALUES (1, 'division', sb.division, sa.division), (2, 'points', sb.points::text, sa.points::text),
			(3, 'games', sb.games::text, sa.games::text),
			(4, 'placings', array_to_string(sb.placings, ', '), array_to_string(sa.placings, ', ')),
			(5, 'last date', sb.last_date::text, sa.last_date::text)) v(n, what, before, after)
		WHERE (sa.division, sa.points, sa.games, sa.placings, sa.last_date) IS DISTINCT FROM (sb.division, sb.points, sb.games, sb.placings, sb.last_date)
		  AND v.before IS DISTINCT FROM v.after
		UNION ALL
		SELECT player_id, 3, '', player_count * 10000 + year, v.*,
		       CASE player_count WHEN 0 THEN 'All Formats' WHEN 2 THEN '2-Player (Duel)' ELSE player_count || '-Player' END || ', ' || year
		FROM ya FULL JOIN yb USING (player_id, player_count, year)
		CROSS JOIN LATERAL (VALUES (1, 'opponents', yb.opponents::text, ya.opponents::text), (2, 'wins', yb.wins::text, ya.wins::text),
			(3, 'losses', yb.losses::text, ya.losses::text), (4, 'draws', yb.draws::text, ya.draws::text),
			(5, 'last played', yb.last_played::text, ya.last_played::text)) v(n, what, before, after)
		WHERE (ya.opponents, ya.wins, ya.losses, ya.draws, ya.last_played) IS DISTINCT FROM (yb.opponents, yb.wins, yb.losses, yb.draws, yb.last_played)
		  AND v.before IS DISTINCT FROM v.after
		UNION ALL
		SELECT player_id, 4, '', coalesce(la.position, lb.position), v.*, 'Legends'
		FROM la FULL JOIN lb USING (player_id)
		CROSS JOIN LATERAL (VALUES (1, 'position', lb.position::text, la.position::text),
			(2, 'world titles', lb.world_titles::text, la.world_titles::text),
			(3, 'international titles', lb.international_titles::text, la.international_titles::text),
			(4, 'intermezzo titles', lb.intermezzo_titles::text, la.intermezzo_titles::text),
			(5, 'royal league titles', lb.royal_league_titles::text, la.royal_league_titles::text),
			(6, 'gold', lb.gold::text, la.gold::text), (7, 'silver', lb.silver::text, la.silver::text),
			(8, 'bronze', lb.bronze::text, la.bronze::text)) v(n, what, before, after)
		WHERE v.before IS DISTINCT FROM v.after
	)
	SELECT count(*) OVER (), p.name, c.place_in, c.what, c.before, c.after
	FROM changed c JOIN players p USING (player_id)
	ORDER BY c.kind, c.s1, c.s2, c.place_in, p.name, c.n LIMIT @rows`

// communityChanged compares the community leaderboard: each player's rank, points and events counted in each
// edition, then the points each event gave them there, whether it counted, and where they came from.
const communityChanged = `
	WITH ra AS (SELECT edition, player_id, rank, points, events FROM community_rankings WHERE run_id = @run),
	     rb AS (SELECT edition, player_id, rank, points, events FROM community_rankings WHERE run_id = @against),
	     ea AS (SELECT edition, player_id, event, points, counted, source FROM community_edition_points WHERE run_id = @run),
	     eb AS (SELECT edition, player_id, event, points, counted, source FROM community_edition_points WHERE run_id = @against),
	changed AS (
		SELECT player_id, 1 AS kind, edition, '' AS event, v.*, 'Community ' || edition AS place_in
		FROM ra FULL JOIN rb USING (edition, player_id)
		CROSS JOIN LATERAL (VALUES (1, 'rank', rb.rank::text, ra.rank::text), (2, 'points', rb.points::text, ra.points::text),
			(3, 'events', rb.events::text, ra.events::text)) v(n, what, before, after)
		WHERE (ra.rank, ra.points, ra.events) IS DISTINCT FROM (rb.rank, rb.points, rb.events) AND v.before IS DISTINCT FROM v.after
		UNION ALL
		SELECT player_id, 2, edition, event, v.*, 'Community ' || edition || ', ' || event
		FROM ea FULL JOIN eb USING (edition, player_id, event)
		CROSS JOIN LATERAL (VALUES (1, 'points', eb.points::text, ea.points::text),
			(2, 'counted', CASE eb.counted WHEN true THEN 'yes' WHEN false THEN 'no' END, CASE ea.counted WHEN true THEN 'yes' WHEN false THEN 'no' END),
			(3, 'source', eb.source, ea.source)) v(n, what, before, after)
		WHERE (ea.points, ea.counted, ea.source) IS DISTINCT FROM (eb.points, eb.counted, eb.source) AND v.before IS DISTINCT FROM v.after
	)
	SELECT count(*) OVER (), p.name, c.place_in, c.what, c.before, c.after
	FROM changed c JOIN players p USING (player_id)
	ORDER BY c.kind, c.edition, p.name, c.event, c.n LIMIT @rows`

// titlesChanged compares each player's titles: their current one, with its count and badge's reason, their title in
// each year, and their peak one and its year.
const titlesChanged = `
	WITH a AS (SELECT * FROM player_titles WHERE run_id = @run),
	     b AS (SELECT * FROM player_titles WHERE run_id = @against),
	     ya AS (SELECT * FROM player_yearly_titles WHERE run_id = @run),
	     yb AS (SELECT * FROM player_yearly_titles WHERE run_id = @against),
	     pa AS (SELECT * FROM player_peak_titles WHERE run_id = @run),
	     pb AS (SELECT * FROM player_peak_titles WHERE run_id = @against),
	changed AS (
		SELECT player_id, 1 AS kind, 0 AS year, v.*, 'Current title' AS place_in
		FROM a FULL JOIN b USING (player_id)
		CROSS JOIN LATERAL (VALUES (1, 'title', b.title, a.title), (2, 'count', b.title_count::text, a.title_count::text),
			(3, 'reason', b.badge_reason, a.badge_reason)) v(n, what, before, after)
		WHERE (a.title, a.title_count, a.badge_reason) IS DISTINCT FROM (b.title, b.title_count, b.badge_reason)
		  AND v.before IS DISTINCT FROM v.after
		UNION ALL
		SELECT player_id, 2, year, 1, 'title', yb.title, ya.title, 'Title in ' || year
		FROM ya FULL JOIN yb USING (player_id, year)
		WHERE ya.title IS DISTINCT FROM yb.title
		UNION ALL
		SELECT player_id, 3, 0, v.*, 'Peak title'
		FROM pa FULL JOIN pb USING (player_id)
		CROSS JOIN LATERAL (VALUES (1, 'title', pb.peak_title, pa.peak_title), (2, 'year', pb.peak_year::text, pa.peak_year::text)) v(n, what, before, after)
		WHERE (pa.peak_title, pa.peak_year) IS DISTINCT FROM (pb.peak_title, pb.peak_year) AND v.before IS DISTINCT FROM v.after
	)
	SELECT count(*) OVER (), p.name, c.place_in, c.what, c.before, c.after
	FROM changed c JOIN players p USING (player_id)
	ORDER BY c.kind, c.year, p.name, c.n LIMIT @rows`

// resultsChanged compares each player's tournament results: places and points in a season's standings, which also
// make its podium, their row of each series' medal board, and their achievements.
const resultsChanged = `
	WITH a AS (SELECT * FROM tournament_standings WHERE run_id = @run),
	     b AS (SELECT * FROM tournament_standings WHERE run_id = @against),
	     ab AS (SELECT * FROM tournament_boards WHERE run_id = @run),
	     bb AS (SELECT * FROM tournament_boards WHERE run_id = @against),
	     aa AS (SELECT * FROM tournament_achievements WHERE run_id = @run),
	     ba AS (SELECT * FROM tournament_achievements WHERE run_id = @against),
	changed AS (
		SELECT player_id, 1 AS kind, series, season, group_label AS grp, v.*,
		       initcap(replace(series, '_', ' ')) || ' season ' || season || ', ' || group_label AS place_in
		FROM a FULL JOIN b USING (series, season, group_label, player_id)
		CROSS JOIN LATERAL (VALUES (1, 'place', b.place::text, a.place::text), (2, 'points', b.points::text, a.points::text)) v(n, what, before, after)
		WHERE (a.place, a.points) IS DISTINCT FROM (b.place, b.points) AND v.before IS DISTINCT FROM v.after
		UNION ALL
		SELECT player_id, 2, series, 0, '', v.*, initcap(replace(series, '_', ' ')) || ' board'
		FROM ab FULL JOIN bb USING (series, player_id)
		CROSS JOIN LATERAL (VALUES (1, 'gold', bb.gold::text, ab.gold::text), (2, 'silver', bb.silver::text, ab.silver::text),
			(3, 'bronze', bb.bronze::text, ab.bronze::text), (4, 'points', bb.points::text, ab.points::text),
			(5, 'title', bb.title, ab.title), (6, 'position', bb.position::text, ab.position::text)) v(n, what, before, after)
		WHERE v.before IS DISTINCT FROM v.after
		UNION ALL
		SELECT player_id, 3, '', 0, '', v.*, 'Achievements'
		FROM aa FULL JOIN ba USING (player_id)
		CROSS JOIN LATERAL (VALUES (1, 'world titles', ba.world_titles::text, aa.world_titles::text),
			(2, 'international titles', ba.international_titles::text, aa.international_titles::text),
			(3, 'intermezzo titles', ba.intermezzo_titles::text, aa.intermezzo_titles::text),
			(4, 'royal league titles', ba.royal_league_titles::text, aa.royal_league_titles::text),
			(5, 'gold', ba.gold::text, aa.gold::text), (6, 'silver', ba.silver::text, aa.silver::text),
			(7, 'bronze', ba.bronze::text, aa.bronze::text),
			(8, 'accolades', array_to_string(ba.accolades, '; '), array_to_string(aa.accolades, '; '))) v(n, what, before, after)
		WHERE v.before IS DISTINCT FROM v.after
	)
	SELECT count(*) OVER (), p.name, c.place_in, c.what, c.before, c.after
	FROM changed c JOIN players p USING (player_id)
	ORDER BY c.kind, c.series, c.season, c.grp, p.name, c.n LIMIT @rows`

// countsChanged compares the games and players of each format, as the run's header and the analysis page show them.
const countsChanged = `
	WITH counts AS (
		SELECT run_id, 0 AS player_count, 'games' AS what, games::text AS value FROM rating_runs WHERE run_id IN (@run, @against)
		UNION ALL
		SELECT run_id, player_count, 'games', games::text FROM run_format_counts WHERE run_id IN (@run, @against)
		UNION ALL
		SELECT run_id, player_count, 'players', count(*)::text FROM player_ratings
		WHERE run_id IN (@run, @against) AND model_type = @model GROUP BY run_id, player_count
	), changed AS (
		SELECT player_count, what, b.value AS before, a.value AS after
		FROM (SELECT * FROM counts WHERE run_id = @run) a FULL JOIN (SELECT * FROM counts WHERE run_id = @against) b USING (player_count, what)
		WHERE a.value IS DISTINCT FROM b.value
	)
	SELECT count(*) OVER (), NULL,
	       CASE player_count WHEN 0 THEN 'All Formats' WHEN 2 THEN '2-Player (Duel)' ELSE player_count || '-Player' END,
	       what, before, after
	FROM changed ORDER BY player_count, what LIMIT @rows`

// runSection reads one section of a comparison of run with before, each row named by name when it is set.
func (a *AdminStore) runSection(ctx context.Context, section, query string, name func(*RunChange), run, before int64) (RunSection, error) {
	s := RunSection{Section: section, Rows: []RunChange{}}
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// Postgres would merge-join a big table's two runs, sorting both by text: several times slower than hashing.
		if _, err := tx.Exec(ctx, "SET LOCAL enable_mergejoin = off"); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, query, pgx.NamedArgs{"run": run, "against": before, "rows": sectionRows, "model": changesModel})
		if err != nil {
			return err
		}
		s.Rows, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (RunChange, error) {
			var c RunChange
			var player *string
			err := row.Scan(&s.Total, &player, &c.Where, &c.What, &c.Before, &c.After)
			if player != nil {
				c.Player = *player
			}
			return c, err
		})
		return err
	})
	if err != nil {
		return RunSection{}, fmt.Errorf("comparing runs %d and %d's %s: %w", run, before, section, err)
	}
	if name != nil {
		for i := range s.Rows {
			name(&s.Rows[i])
		}
	}
	return s, nil
}

// publishNotices is the news a run's publishing queues: none unless it is published for the first time and is a
// community run, and the top 10's only when a run was current before it.
func publishNotices(published, community bool, before *int64) []string {
	if !published || !community {
		return nil
	}
	if before == nil {
		return []string{"ratings_run"}
	}
	return []string{"ratings_run", "ratings_top10"}
}
