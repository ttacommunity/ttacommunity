// A season's played games with their players, for admin's results download.
package store

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// SeasonResults is a season's played games, with its tournament's name.
type SeasonResults struct {
	// Tournament is its name, and SeasonWord what it calls a season, "" for the default.
	Tournament, SeasonWord string
	Games                  []SeasonGame
}

// SeasonGame is one played game: its stage and group ("" for none), its number in the group (0 when not known),
// CGE's name for it where the group's numbers are not CGE's (see cgeNames), and its players, best place first.
type SeasonGame struct {
	Stage, Group string
	Number       int
	CGEName      string
	Seats        []SeasonSeat
}

// SeasonSeat is one player of a game: where they sat in turn order from 1 (0 when not known), their culture, and
// CGE's outcome (finished, resigned, timed_out), "placing_only" when only the place is known, or "" when not recorded.
type SeasonSeat struct {
	Player   string
	Position int
	Culture  float64
	Outcome  string
}

// SeasonResults returns a season's played games, a deleted or banned player as DeletedPlayer: stages by when they
// were played, groups by division and number, then games by number. It is ErrNoTournament when the season has no
// played game or there is no such season.
func (a *AdminStore) SeasonResults(ctx context.Context, slug, season string) (SeasonResults, error) {
	// A stage is placed by its middle game's day, so that one game with a stray date does not move it.
	rows, err := a.pool.Query(ctx, `
		WITH g AS MATERIALIZED (
		    SELECT t.name AS tournament, t.tournament_noun, st.stage_id, st.label AS stage, gr.group_id, gr.name AS group_name,
		           g.game_id, g.game_number, g.date
		    FROM series t JOIN tournaments se USING (series_id) JOIN stages st USING (tournament_id)
		    JOIN groups gr USING (stage_id) JOIN games g USING (group_id)
		    WHERE t.slug = $1 AND se.label = $2 AND g.state = 'played'),
		stage_day AS (SELECT stage_id, percentile_disc(0.5) WITHIN GROUP (ORDER BY date) AS day FROM g GROUP BY stage_id),
		x AS (
		    SELECT s.game_id,
		           array_agg(`+shownPlayer("p")+` ORDER BY s.place, s.seat) AS players,
		           array_agg(coalesce(s.starting_position + 1, 0) ORDER BY s.place, s.seat) AS positions,
		           array_agg(s.culture ORDER BY s.place, s.seat) AS cultures,
		           array_agg(coalesce(s.outcome, '') ORDER BY s.place, s.seat) AS outcomes
		    FROM g JOIN seats s USING (game_id) JOIN players p USING (player_id) GROUP BY s.game_id)
		SELECT g.game_id, g.tournament, g.tournament_noun, d.day, g.stage, g.group_name, coalesce(g.game_number, 0), x.players, x.positions, x.cultures, x.outcomes
		FROM g JOIN stage_day d USING (stage_id) JOIN x USING (game_id)
		ORDER BY g.stage_id, g.group_id, g.game_number NULLS LAST, g.date, g.game_id`, slug, season)
	if err != nil {
		return SeasonResults{}, fmt.Errorf("reading %s %s's results: %w", slug, season, err)
	}
	var out SeasonResults
	read, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (seasonGameRow, error) {
		var r seasonGameRow
		var players, outcomes []string
		var positions []int
		var cultures []float64
		err := row.Scan(&r.id, &out.Tournament, &out.SeasonWord, &r.day, &r.game.Stage, &r.game.Group, &r.game.Number, &players, &positions, &cultures, &outcomes)
		for i := range players {
			r.game.Seats = append(r.game.Seats, SeasonSeat{Player: players[i], Position: positions[i], Culture: cultures[i], Outcome: outcomes[i]})
		}
		return r, err
	})
	if err != nil {
		return SeasonResults{}, fmt.Errorf("reading %s %s's results: %w", slug, season, err)
	}
	if len(read) == 0 {
		return SeasonResults{}, ErrNoTournament
	}
	ids := make([]int64, len(read))
	for i, r := range read {
		ids[i] = r.id
	}
	names, err := cgeNames(ctx, a.pool, ids)
	if err != nil {
		return SeasonResults{}, err
	}
	for i := range read {
		read[i].game.CGEName = names[read[i].id]
	}
	out.Games = inSeasonOrder(read)
	return out, nil
}

// seasonGameRow is one game and the day its stage is placed by.
type seasonGameRow struct {
	id   int64
	day  time.Time
	game SeasonGame
}

// inSeasonOrder returns the games by stage day, then stage and group name; games equal on all three stay as given.
func inSeasonOrder(rows []seasonGameRow) []SeasonGame {
	slices.SortStableFunc(rows, func(a, b seasonGameRow) int {
		return cmp.Or(a.day.Compare(b.day), naturally(a.game.Stage, b.game.Stage), groupOrder(a.game.Group, b.game.Group))
	})
	games := make([]SeasonGame, len(rows))
	for i, r := range rows {
		games[i] = r.game
	}
	return games
}
