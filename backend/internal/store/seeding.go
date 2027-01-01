// What admin's seeding tool reads of the players an organiser names, or of those who joined a stage on CGE: who each is, their official rank and their timeouts.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// SeedingPlayer is a player named: their name now and the one given, whether they are a player here, their rank in the
// official ratings (nil for none) and their timeouts.
type SeedingPlayer struct {
	Name, Given string
	Known       bool
	Rank        *int
	PlayerTimeouts
}

// PlayerTimeouts are the games a player timed out of in the last 12 months out of those they played, the same in
// every season of the tournament asked for, and the seasons they timed out in, newest first: those of the last 12
// months and every one of that tournament.
type PlayerTimeouts struct {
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

// givenNames finds the players named in $1: each the one so named now, else the one who last went by the name. Its
// key tells apart the names that are nobody's.
var givenNames = `
		SELECT g.name, lower(g.name) AS key, g.n, coalesce(
			(SELECT p.player_id FROM players p WHERE lower(p.name) = lower(g.name) AND ` + notHiddenPlayer + `
			 ORDER BY p.name = g.name DESC, p.player_id LIMIT 1),
			(SELECT p.player_id FROM player_names n JOIN players p USING (player_id) WHERE lower(n.name) = lower(g.name) AND ` + notHiddenPlayer + `
			 ORDER BY n.last_seen DESC, p.player_id LIMIT 1)) AS player_id
		FROM unnest($1::text[]) WITH ORDINALITY g(name, n)`

// givenSignUps finds those who joined stage $5 of CGE's tournament $1, in CGE's order: each by their CGE login, our
// player of that CGE account where we hold one. A deleted account has no login.
var givenSignUps = `
		SELECT coalesce(nullif(u.login, ''), '` + DeletedPlayer + `') AS name, u.cge_id AS key, u.place AS n,
			(SELECT p.player_id FROM cge_ids i JOIN players p USING (player_id) WHERE i.cge_id = u.cge_id AND ` + notHiddenPlayer + `
			 ORDER BY p.player_id LIMIT 1) AS player_id
		FROM cge_sign_ups u WHERE u.cge_tournament = $1::int AND u.stage_number = $5::int AND u.status = 'joined'`

// seedingPlayers reads the players a given query finds, each once.
func seedingPlayers(given string) string {
	return `
	WITH given AS MATERIALIZED (` + given + `),
	counted AS (
		SELECT *, row_number() OVER (PARTITION BY player_id, CASE WHEN player_id IS NULL THEN key END ORDER BY n) > 1 AS again
		FROM given),` + seedingFacts
}

// timeoutFacts are the CTEs that count the timeouts of the players of the CTE given (its player_id): year in the 12
// months before $4, there in every season of the tournament $3, and timeouts, the seasons they were in.
const timeoutFacts = `
	-- Materialized, so Postgres joins the year's games at once rather than looking up each seat's game.
	recent AS MATERIALIZED (
		SELECT game_id FROM games g
		WHERE g.state = 'played' AND g.date > ($4::timestamptz AT TIME ZONE 'UTC')::date - interval '1 year'),
	year AS (
		SELECT s.player_id, count(*) FILTER (WHERE s.outcome = 'timed_out') AS timed_out, count(*) AS games
		FROM recent JOIN seats s USING (game_id)
		WHERE s.player_id IN (SELECT player_id FROM given) GROUP BY 1),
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
		GROUP BY 1)`

// timeoutColumns are a player's PlayerTimeouts, in its fields' order, and timeoutJoins the joins of timeoutFacts they
// are read from, for the player c of a query.
const (
	timeoutColumns = `coalesce(y.timed_out, 0), coalesce(y.games, 0), coalesce(h.timed_out, 0), coalesce(h.games, 0), coalesce(o.seasons, '[]')`
	timeoutJoins   = `
	LEFT JOIN year y ON y.player_id = c.player_id
	LEFT JOIN there h ON h.player_id = c.player_id
	LEFT JOIN timeouts o ON o.player_id = c.player_id`
)

// seedingFacts is the rest of seedingPlayers: run $2's ranks, and the timeouts at $4 and in the tournament $3.
var seedingFacts = timeoutFacts + `
	SELECT c.again, coalesce(p.name, c.name), c.name, c.player_id IS NOT NULL, w.rank, ` + timeoutColumns + `
	FROM counted c
	LEFT JOIN players p USING (player_id)
	LEFT JOIN rating_windows w ON w.run_id = $2 AND w.model_type = 'glicko2_daneo' AND w.player_count = 0
		AND w.delta_window = 'list' AND w.player_id = c.player_id` + timeoutJoins + `
	ORDER BY c.n`

// SeedingPlayers reads the players named, at now, with their timeouts in the last 12 months and in every season of
// tournament (its slug, or empty for none). It returns ErrNoTournament for an unknown one.
func (a *AdminStore) SeedingPlayers(ctx context.Context, names []string, tournament string, now time.Time) (SeedingPlayers, error) {
	out, _, err := a.seeding(ctx, tournament, func(pgx.Tx) (bool, error) { return true, nil }, func(run int64) (string, []any) {
		return seedingPlayers(givenNames), []any{names, run, tournament, now}
	})
	return out, err
}

// SeedingSignUps reads those who joined the stage of CGE's tournament cgeTournament, in CGE's order, as SeedingPlayers
// reads the players named: a player is ours by CGE's id for them, and one we do not hold goes by their CGE login.
// It returns false for a stage whose players were never read.
func (a *AdminStore) SeedingSignUps(ctx context.Context, cgeTournament, stage int, tournament string, now time.Time) (SeedingPlayers, bool, error) {
	read := func(tx pgx.Tx) (bool, error) {
		var read bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cge_sign_up_stages
			WHERE cge_tournament = $1 AND stage_number = $2 AND players_read_at IS NOT NULL)`, cgeTournament, stage).Scan(&read)
		if err != nil {
			return false, fmt.Errorf("finding the stage's sign-ups: %w", err)
		}
		return read, nil
	}
	return a.seeding(ctx, tournament, read, func(run int64) (string, []any) {
		return seedingPlayers(givenSignUps), []any{cgeTournament, run, tournament, now, stage}
	})
}

// seeding reads the players the query of asks finds, which it is told the official run for, with their timeouts in
// tournament. It returns false, reading nothing, when there says there are none to read.
func (a *AdminStore) seeding(ctx context.Context, tournament string, there func(pgx.Tx) (bool, error), asks func(run int64) (string, []any)) (SeedingPlayers, bool, error) {
	var out SeedingPlayers
	found := false
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var err error
		if found, err = there(tx); err != nil || !found {
			return err
		}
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
		query, args := asks(run)
		rows, err := tx.Query(ctx, query, args...)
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
	return out, found, err
}
