// What admin's seeding tool reads of the players an organiser names: who each is, their official rank and their timeouts.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// SeedingPlayer is a player named: their name now and the one given, whether they are a player here, their rank in the
// official ratings (nil for none), the games they timed out of in the last 12 months out of those they played, the
// same in every season of the tournament asked for, and the seasons they timed out in, newest first: those of the last 12
// months and every one of that tournament.
type SeedingPlayer struct {
	Name, Given                         string
	Known                               bool
	Rank                                *int
	TimedOut, Games                     int
	TournamentTimedOut, TournamentGames int
	Timeouts                            []SeededTimeouts
}

// SeededTimeouts are the games a player timed out of in a season of a tournament, and whether it is among the last two
// played of the tournament asked for.
type SeededTimeouts struct {
	Tournament, Season string
	Games              int
	Last               bool
}

// SeedingPlayers is the players named, once each in the order given, the names left out for naming one of them again,
// and the month of the official ratings the ranks come from, nil when there are none.
type SeedingPlayers struct {
	RatingsMonth *time.Time
	Players      []SeedingPlayer
	Repeated     []string
}

// officialRun returns the community ranking's current run and the month of the official ratings it keeps, or nil for
// a run that keeps none and for no run.
func officialRun(ctx context.Context, tx pgx.Tx) (run int64, month *time.Time, err error) {
	err = tx.QueryRow(ctx, `
		SELECT r.run_id, date_trunc('month', r.started_at AT TIME ZONE 'UTC')::date
		FROM current_run c JOIN rankings k USING (ranking_id) JOIN rating_runs r USING (run_id)
		WHERE k.slug = $1 AND EXISTS (SELECT 1 FROM rating_windows w WHERE w.run_id = r.run_id AND w.model_type = 'glicko2_daneo'
		                              AND w.player_count = 0 AND w.delta_window = 'list')`, rankingOrDefault(nil)).Scan(&run, &month)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, fmt.Errorf("finding the official ratings: %w", err)
	}
	return run, month, nil
}

// seedingPlayers finds the players named in $1: each the one so named now, else the one who last went by the name.
var seedingPlayers = `
	WITH given AS MATERIALIZED (
		SELECT g.name, g.n, coalesce(
			(SELECT p.player_id FROM players p WHERE lower(p.name) = lower(g.name) AND ` + notHiddenPlayer + `
			 ORDER BY p.name = g.name DESC, p.player_id LIMIT 1),
			(SELECT p.player_id FROM player_names n JOIN players p USING (player_id) WHERE lower(n.name) = lower(g.name) AND ` + notHiddenPlayer + `
			 ORDER BY n.last_seen DESC, p.player_id LIMIT 1)) AS player_id
		FROM unnest($1::text[]) WITH ORDINALITY g(name, n)),
	counted AS (
		SELECT *, row_number() OVER (PARTITION BY player_id, CASE WHEN player_id IS NULL THEN lower(name) END ORDER BY n) > 1 AS again
		FROM given),
	year AS (
		SELECT s.player_id, count(*) FILTER (WHERE s.outcome = 'timed_out') AS timed_out, count(*) AS games
		FROM games g JOIN seats s USING (game_id)
		WHERE g.state = 'played' AND g.date > ($4::timestamptz AT TIME ZONE 'UTC')::date - interval '1 year'
			AND s.player_id IN (SELECT player_id FROM given) GROUP BY 1),
	there AS (
		SELECT s.player_id, count(*) FILTER (WHERE s.outcome = 'timed_out') AS timed_out, count(*) AS games
		FROM series se JOIN tournaments t USING (series_id) JOIN stages st USING (tournament_id) JOIN groups gr USING (stage_id)
			JOIN games g USING (group_id) JOIN seats s USING (game_id)
		WHERE se.slug = $3 AND g.state = 'played' AND s.player_id IN (SELECT player_id FROM given) GROUP BY 1),
	last AS (
		SELECT t.tournament_id
		FROM series se JOIN tournaments t USING (series_id) JOIN stages st USING (tournament_id) JOIN groups gr USING (stage_id) JOIN games g USING (group_id)
		WHERE se.slug = $3 AND g.state = 'played' GROUP BY 1 ORDER BY max(g.date) DESC, 1 DESC LIMIT 2),
	timeouts AS (
		SELECT x.player_id, json_agg(json_build_object('Tournament', se.name, 'Season', t.label, 'Games', x.games, 'Last', x.last) ORDER BY x.at DESC, t.tournament_id) AS seasons
		FROM (SELECT s.player_id, st.tournament_id, count(*) AS games, max(g.date) AS at, st.tournament_id IN (SELECT tournament_id FROM last) AS last
		      FROM seats s JOIN games g USING (game_id) JOIN groups gr USING (group_id) JOIN stages st USING (stage_id)
		      WHERE g.state = 'played' AND s.outcome = 'timed_out' AND s.player_id IN (SELECT player_id FROM given)
		      	AND (g.date > ($4::timestamptz AT TIME ZONE 'UTC')::date - interval '1 year' OR st.tournament_id IN (SELECT tournament_id FROM tournaments JOIN series USING (series_id) WHERE slug = $3))
		      GROUP BY 1, 2) x
		JOIN tournaments t USING (tournament_id) JOIN series se USING (series_id)
		GROUP BY 1)
	SELECT c.again, coalesce(p.name, c.name), c.name, c.player_id IS NOT NULL, w.rank, coalesce(y.timed_out, 0), coalesce(y.games, 0),
		coalesce(h.timed_out, 0), coalesce(h.games, 0), coalesce(o.seasons, '[]')
	FROM counted c
	LEFT JOIN players p USING (player_id)
	LEFT JOIN rating_windows w ON w.run_id = $2 AND w.model_type = 'glicko2_daneo' AND w.player_count = 0
		AND w.delta_window = 'list' AND w.player_id = c.player_id
	LEFT JOIN year y ON y.player_id = c.player_id
	LEFT JOIN there h ON h.player_id = c.player_id
	LEFT JOIN timeouts o ON o.player_id = c.player_id
	ORDER BY c.n`

// SeedingPlayers reads the players named, at now, with their timeouts in the last 12 months and in every season of
// tournament (its slug, or empty for none). It returns ErrNoTournament for an unknown one.
func (a *AdminStore) SeedingPlayers(ctx context.Context, names []string, tournament string, now time.Time) (SeedingPlayers, error) {
	var out SeedingPlayers
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if tournament != "" {
			var known bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM series WHERE slug = $1)", tournament).Scan(&known); err != nil {
				return fmt.Errorf("finding %s: %w", tournament, err)
			}
			if !known {
				return ErrNoTournament
			}
		}
		run, month, err := officialRun(ctx, tx)
		if err != nil {
			return err
		}
		out.RatingsMonth = month
		rows, err := tx.Query(ctx, seedingPlayers, names, run, tournament, now)
		if err != nil {
			return fmt.Errorf("reading the players to seed: %w", err)
		}
		var again bool
		var p SeedingPlayer
		_, err = pgx.ForEachRow(rows, []any{&again, &p.Name, &p.Given, &p.Known, &p.Rank, &p.TimedOut, &p.Games, &p.TournamentTimedOut, &p.TournamentGames, &p.Timeouts}, func() error {
			if again {
				out.Repeated = append(out.Repeated, p.Given)
			} else {
				out.Players = append(out.Players, p)
			}
			p = SeedingPlayer{}
			return nil
		})
		if err != nil {
			return fmt.Errorf("reading the players to seed: %w", err)
		}
		return nil
	})
	return out, err
}
