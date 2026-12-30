// Changes to a tournament's seasons in admin: adding and removing one, and its podium, notes, time-out penalty and
// what it counts in, each alone or all in one transaction.

package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrBadPodium means a podium has nobody, a place outside 1-3, a player twice, a blank name, or a place taken
// that players sharing a place above leave empty (two share first: there is no second).
var ErrBadPodium = errors.New("a podium is 1st to 3rd, each player once; players sharing a place leave the next ones empty")

// SetPodium replaces a season's podium with the one given, which the site and the next run show over a recorded or
// derived one, with the note on its first place. Players may share a place. It returns ErrNoTournament, ErrBadPodium,
// or ErrNoPlayer for a name that is no player's.
func (a *AdminStore) SetPodium(ctx context.Context, slug, season string, podium []PodiumEntry, note string) error {
	if err := checkPodium(podium); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if err := clearPodium(ctx, tx, slug, season); err != nil {
			return err
		}
		for _, e := range podium {
			n := ""
			if e.Place == podium[0].Place {
				n = note
			}
			tag, err := tx.Exec(ctx, `INSERT INTO tournament_podium_overrides (tournament, season, place, player_id, note)
				SELECT $1, $2, $3, player_id, $5 FROM players WHERE name = $4`, slug, season, e.Place, strings.TrimSpace(e.Name), n)
			if err != nil {
				return fmt.Errorf("setting the podium of %s %s: %w", slug, season, err)
			}
			if tag.RowsAffected() == 0 {
				return ErrNoPlayer
			}
		}
		return nil
	})
}

// ClearPodium removes the podium admin set for a season, so the recorded or derived one shows again.
// It returns ErrNoTournament for a season that does not exist.
func (a *AdminStore) ClearPodium(ctx context.Context, slug, season string) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		return clearPodium(ctx, tx, slug, season)
	})
}

// clearPodium removes the podium set for a season in tx, or returns ErrNoTournament for a season that does not exist.
func clearPodium(ctx context.Context, tx pgx.Tx, slug, season string) error {
	if err := seasonExists(ctx, tx, slug, season); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM tournament_podium_overrides WHERE tournament = $1 AND season = $2", slug, season); err != nil {
		return fmt.Errorf("clearing the podium of %s %s: %w", slug, season, err)
	}
	return nil
}

// seasonExists returns ErrNoTournament unless the tournament has that season.
func seasonExists(ctx context.Context, tx pgx.Tx, slug, season string) error {
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM series t JOIN tournaments se USING (series_id)
		WHERE t.slug = $1 AND se.label = $2)`, slug, season).Scan(&exists)
	if err != nil {
		return fmt.Errorf("finding %s %s: %w", slug, season, err)
	}
	if !exists {
		return ErrNoTournament
	}
	return nil
}

// SetNote saves the note shown beside a season (stage "") or one of its stages; an empty note removes it.
// It returns ErrNoTournament when the tournament has no such season or stage.
func (a *AdminStore) SetNote(ctx context.Context, slug, season, stage, note string) error {
	var exists bool
	if err := a.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM series t JOIN tournaments se USING (series_id)
		               LEFT JOIN stages st USING (tournament_id)
		               WHERE t.slug = $1 AND se.label = $2 AND ($3 = '' OR st.label = $3))`, slug, season, stage).Scan(&exists); err != nil {
		return fmt.Errorf("noting %s %s: %w", slug, season, err)
	}
	if !exists {
		return ErrNoTournament
	}
	if note == "" {
		_, err := a.pool.Exec(ctx, "DELETE FROM tournament_season_notes WHERE tournament = $1 AND season = $2 AND stage = $3", slug, season, stage)
		return err
	}
	_, err := a.pool.Exec(ctx, `
		INSERT INTO tournament_season_notes (tournament, season, stage, note, source) VALUES ($1, $2, $3, $4, 'admin')
		ON CONFLICT (tournament, season, stage) DO UPDATE SET note = excluded.note, source = excluded.source`, slug, season, stage, note)
	if err != nil {
		return fmt.Errorf("noting %s %s: %w", slug, season, err)
	}
	return nil
}

// SetStageChampion records a stage's champion by name, which the next run names over the one its games give, or
// removes it for an empty name. It returns ErrNoTournament for a stage that does not exist, or ErrNoPlayer for a
// name that is no player's.
func (a *AdminStore) SetStageChampion(ctx context.Context, slug, season, stage, name string) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var player *int64
		if name != "" {
			err := tx.QueryRow(ctx, "SELECT player_id FROM players WHERE name = $1", name).Scan(&player)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNoPlayer
			}
			if err != nil {
				return fmt.Errorf("finding the champion of %s %s %s: %w", slug, season, stage, err)
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE stages st SET champion_id = $4, champion_date = CASE WHEN $4::bigint IS NOT NULL THEN champion_date END
			FROM series t JOIN tournaments se USING (series_id)
			WHERE st.tournament_id = se.tournament_id AND t.slug = $1 AND se.label = $2 AND st.label = $3`, slug, season, stage, player)
		if err != nil {
			return fmt.Errorf("recording the champion of %s %s %s: %w", slug, season, stage, err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNoTournament
		}
		return nil
	})
}

// ErrSeasonExists means the tournament already has a season with that label.
var ErrSeasonExists = errors.New("the tournament already has that season")

// ErrSeasonHasGames means the season has stages (and so games), and cannot be removed in admin.
var ErrSeasonHasGames = errors.New("the season has games")

// seasonPrefix is a leading "Season", which the site adds to a label itself.
var seasonPrefix = regexp.MustCompile(`(?i)^season\s+`)

// AddSeason adds a season with no games yet to a tournament, so a note can be shown for it. A leading
// "Season" is dropped from the label ("Season 1" is season "1"), as the site adds it.
func (a *AdminStore) AddSeason(ctx context.Context, slug, label string) error {
	typed := strings.TrimSpace(label)
	label = seasonLabel(typed)
	tag, err := a.pool.Exec(ctx, `
		INSERT INTO tournaments (series_id, label, original_name)
		SELECT series_id, $2, $3 FROM series WHERE slug = $1
		ON CONFLICT (series_id, label) DO NOTHING`, slug, label, typed)
	if err != nil {
		return fmt.Errorf("adding season %s of %s: %w", label, slug, err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var exists bool
	if err := a.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM series WHERE slug = $1)", slug).Scan(&exists); err != nil {
		return fmt.Errorf("adding season %s of %s: %w", label, slug, err)
	}
	if !exists {
		return ErrNoTournament
	}
	return ErrSeasonExists
}

// RemoveSeason removes a season that has no stages (no games), and its notes. It returns ErrNoTournament for a
// season that does not exist and ErrSeasonHasGames for one with stages.
func (a *AdminStore) RemoveSeason(ctx context.Context, slug, label string) error {
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var id int64
		var stages bool
		err := tx.QueryRow(ctx, `
			SELECT se.tournament_id, EXISTS (SELECT 1 FROM stages st WHERE st.tournament_id = se.tournament_id)
			FROM series t JOIN tournaments se USING (series_id) WHERE t.slug = $1 AND se.label = $2`,
			slug, label).Scan(&id, &stages)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoTournament
		}
		if err != nil {
			return fmt.Errorf("removing season %s of %s: %w", label, slug, err)
		}
		if stages {
			return ErrSeasonHasGames
		}
		if _, err := tx.Exec(ctx, "DELETE FROM tournament_season_notes WHERE tournament = $1 AND season = $2", slug, label); err != nil {
			return fmt.Errorf("removing season %s of %s: %w", label, slug, err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM tournaments WHERE tournament_id = $1", id); err != nil {
			return fmt.Errorf("removing season %s of %s: %w", label, slug, err)
		}
		return nil
	})
}

// SeasonChange is a change to one season: each part that is not nil, true or empty is set.
type SeasonChange struct {
	Podium        *[]PodiumEntry
	PodiumNote    string
	ClearPodium   bool
	Rated         *bool
	InChampions   *bool
	InCommunity   *bool
	RunHere       *bool
	Organiser     *string
	SortDate      *time.Time
	ClearSortDate bool
	// Ruleset is the id of its own ruleset, 0 for the tournament's.
	Ruleset        *int64
	TimeoutPenalty *float64
	// MissedRoundPoints is the points a player who joins late is given for each stage before their first game.
	MissedRoundPoints *float64
	Note              *string
	StageNotes        map[string]string
	// StageChampions are players' names by stage label, "" to remove a stage's.
	StageChampions   map[string]string
	StageLabels      map[string]string
	MoveToTournament *string
	NewSeason        *string
}

// ChangeSeason sets every part of c on a tournament's season in one transaction, so a refused part changes
// nothing: its settings and notes, then its stages' names, then its label or tournament (NewSeason alone renames it
// in place). It returns what the refused part's method would.
func (a *AdminStore) ChangeSeason(ctx context.Context, slug, season string, c SeasonChange) error {
	return a.InTx(ctx, func(tx *AdminStore) error {
		steps := []struct {
			asked bool
			do    func() error
		}{
			{c.Podium != nil, func() error { return tx.SetPodium(ctx, slug, season, *c.Podium, c.PodiumNote) }},
			{c.ClearPodium, func() error { return tx.ClearPodium(ctx, slug, season) }},
			{c.Rated != nil, func() error { return tx.SetSeasonRated(ctx, slug, season, *c.Rated) }},
			{c.InChampions != nil, func() error { return tx.SetSeasonInChampions(ctx, slug, season, *c.InChampions) }},
			{c.InCommunity != nil, func() error { return tx.SetSeasonInCommunity(ctx, slug, season, *c.InCommunity) }},
			{c.RunHere != nil, func() error { return tx.SetSeasonRunHere(ctx, slug, season, *c.RunHere) }},
			{c.Organiser != nil, func() error { return tx.SetSeasonOrganiser(ctx, slug, season, *c.Organiser) }},
			{c.SortDate != nil, func() error { return tx.SetSeasonSortDate(ctx, slug, season, c.SortDate) }},
			{c.ClearSortDate, func() error { return tx.SetSeasonSortDate(ctx, slug, season, nil) }},
			{c.Ruleset != nil, func() error { return tx.SetSeasonRuleset(ctx, slug, season, *c.Ruleset) }},
			{c.TimeoutPenalty != nil, func() error { return tx.SetSeasonPenalty(ctx, slug, season, *c.TimeoutPenalty) }},
			{c.MissedRoundPoints != nil, func() error { return tx.SetSeasonMissedRoundPoints(ctx, slug, season, *c.MissedRoundPoints) }},
			{c.Note != nil, func() error { return tx.SetNote(ctx, slug, season, "", *c.Note) }},
		}
		for _, st := range steps {
			if st.asked {
				if err := st.do(); err != nil {
					return err
				}
			}
		}
		for stage, note := range c.StageNotes {
			if err := tx.SetNote(ctx, slug, season, stage, note); err != nil {
				return err
			}
		}
		for stage, name := range c.StageChampions {
			if err := tx.SetStageChampion(ctx, slug, season, stage, name); err != nil {
				return err
			}
		}
		for _, stage := range slices.Sorted(maps.Keys(c.StageLabels)) {
			if err := tx.RenameStage(ctx, slug, season, stage, c.StageLabels[stage]); err != nil {
				return err
			}
		}
		if c.MoveToTournament == nil && c.NewSeason == nil {
			return nil
		}
		to, label := slug, ""
		if c.MoveToTournament != nil {
			to = *c.MoveToTournament
		}
		if c.NewSeason != nil {
			label = *c.NewSeason
		}
		return tx.MoveSeason(ctx, slug, season, to, label)
	})
}

// SetSeasonInChampions sets whether a season's winner is listed among the tournament's champions, or returns
// ErrNoTournament for a season that does not exist.
func (a *AdminStore) SetSeasonInChampions(ctx context.Context, slug, season string, in bool) error {
	tag, err := a.pool.Exec(ctx, `UPDATE tournaments se SET in_champions = $3 FROM series t
		WHERE t.series_id = se.series_id AND t.slug = $1 AND se.label = $2`, slug, season, in)
	if err != nil {
		return fmt.Errorf("setting whether %s %s is among the champions: %w", slug, season, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoTournament
	}
	return nil
}

// SetSeasonSortDate sets the date a season is placed by among its tournament's seasons, nil for its first game's,
// or returns ErrNoTournament for a season that does not exist.
func (a *AdminStore) SetSeasonSortDate(ctx context.Context, slug, season string, day *time.Time) error {
	tag, err := a.pool.Exec(ctx, `UPDATE tournaments se SET sort_date = $3 FROM series t
		WHERE t.series_id = se.series_id AND t.slug = $1 AND se.label = $2`, slug, season, day)
	if err != nil {
		return fmt.Errorf("setting %s %s's sort date: %w", slug, season, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoTournament
	}
	return nil
}

// SetSeasonInCommunity sets whether a season counts in the community leaderboard, from the next run, or
// returns ErrNoTournament for a season that does not exist.
func (a *AdminStore) SetSeasonInCommunity(ctx context.Context, slug, season string, in bool) error {
	tag, err := a.pool.Exec(ctx, `UPDATE tournaments se SET in_community = $3 FROM series t
		WHERE t.series_id = se.series_id AND t.slug = $1 AND se.label = $2`, slug, season, in)
	if err != nil {
		return fmt.Errorf("setting whether %s %s counts in the community leaderboard: %w", slug, season, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoTournament
	}
	return nil
}

// SetSeasonRunHere sets whether a season is run on this site, so CGE's loads take its CGE tournament's page and
// never its stages or games, or returns ErrNoTournament for a season that does not exist.
func (a *AdminStore) SetSeasonRunHere(ctx context.Context, slug, season string, here bool) error {
	tag, err := a.pool.Exec(ctx, `UPDATE tournaments se SET run_here = $3 FROM series t
		WHERE t.series_id = se.series_id AND t.slug = $1 AND se.label = $2`, slug, season, here)
	if err != nil {
		return fmt.Errorf("setting whether %s %s is run on this site: %w", slug, season, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoTournament
	}
	return nil
}

// SetSeasonOrganiser sets who organised a season, empty for none, or returns ErrNoTournament for a season that
// does not exist.
func (a *AdminStore) SetSeasonOrganiser(ctx context.Context, slug, season, name string) error {
	tag, err := a.pool.Exec(ctx, `UPDATE tournaments se SET organiser = $3 FROM series t
		WHERE t.series_id = se.series_id AND t.slug = $1 AND se.label = $2`, slug, season, name)
	if err != nil {
		return fmt.Errorf("setting who organised %s %s: %w", slug, season, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoTournament
	}
	return nil
}

// ErrBadPenalty means a time-out penalty above 0, or for a season not numbered.
var ErrBadPenalty = errors.New("a time-out penalty is 0 or below, for a numbered season")

// SetSeasonPenalty sets the points a player loses in a season's standings for each game they time out of.
func (a *AdminStore) SetSeasonPenalty(ctx context.Context, slug, season string, penalty float64) error {
	number, err := checkPenalty(season, penalty)
	if err != nil {
		return err
	}
	tag, err := a.pool.Exec(ctx, `
		INSERT INTO settings (tournament_id, timeout_penalty, source)
		SELECT se.tournament_id, $3, 'admin' FROM series t JOIN tournaments se USING (series_id)
		WHERE t.slug = $1 AND se.label = $2::int::text
		ON CONFLICT (tournament_id) DO UPDATE SET timeout_penalty = excluded.timeout_penalty, source = excluded.source`,
		slug, number, penalty)
	if err != nil {
		return fmt.Errorf("setting %s %s's time-out penalty: %w", slug, season, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoTournament
	}
	return nil
}

// ErrBadMissedRoundPoints means points for a missed round below 0.
var ErrBadMissedRoundPoints = errors.New("the points for a missed round are 0 or more")

// SetSeasonMissedRoundPoints sets the points a player who joins a season late is given in its standings for each
// stage before their first game, from the next run. It returns ErrBadMissedRoundPoints for points below 0, or
// ErrNoTournament for a season that does not exist.
func (a *AdminStore) SetSeasonMissedRoundPoints(ctx context.Context, slug, season string, points float64) error {
	tag, err := a.pool.Exec(ctx, `
		INSERT INTO settings (tournament_id, missed_round_points, source)
		SELECT se.tournament_id, $3, 'admin' FROM series t JOIN tournaments se USING (series_id)
		WHERE t.slug = $1 AND se.label = $2
		ON CONFLICT (tournament_id) DO UPDATE SET missed_round_points = excluded.missed_round_points, source = excluded.source`,
		slug, season, points)
	if pg := (*pgconn.PgError)(nil); errors.As(err, &pg) && pg.ConstraintName == "settings_missed_round_points_check" {
		return ErrBadMissedRoundPoints
	}
	if err != nil {
		return fmt.Errorf("setting %s %s's points for a missed round: %w", slug, season, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoTournament
	}
	return nil
}

// SetSeasonRated sets whether a season's games count towards ratings, from the next run, or returns
// ErrNoTournament for a season that does not exist.
func (a *AdminStore) SetSeasonRated(ctx context.Context, slug, season string, rated bool) error {
	tag, err := a.pool.Exec(ctx, `UPDATE tournaments se SET rated = $3 FROM series t
		WHERE t.series_id = se.series_id AND t.slug = $1 AND se.label = $2`, slug, season, rated)
	if err != nil {
		return fmt.Errorf("setting whether %s %s is rated: %w", slug, season, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNoTournament
	}
	return nil
}

// MoveSeason moves a season from one tournament to another, optionally renaming its label, with what its label keeps
// and its CGE links. It returns ErrNoTournament when the source season or destination tournament does not exist,
// ErrMoveChangesRatings when its games would count in other rankings there, or ErrSeasonExists when the destination
// tournament already has that season label.
func (a *AdminStore) MoveSeason(ctx context.Context, fromTournament, season, toTournament, newLabel string) error {
	newLabel, err := moveLabel(season, newLabel)
	if err != nil {
		return err
	}

	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var tournamentID, sourceSeriesID int64
		err := tx.QueryRow(ctx, `SELECT se.tournament_id, se.series_id FROM series t JOIN tournaments se USING (series_id)
			WHERE t.slug = $1 AND se.label = $2`, fromTournament, season).Scan(&tournamentID, &sourceSeriesID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoTournament
		} else if err != nil {
			return fmt.Errorf("finding %s season %s: %w", fromTournament, season, err)
		}

		var destSeriesID int64
		err = tx.QueryRow(ctx, `SELECT series_id FROM series WHERE slug = $1`, toTournament).Scan(&destSeriesID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoTournament
		} else if err != nil {
			return fmt.Errorf("finding destination tournament %s: %w", toTournament, err)
		}

		// A game counts in its tournament's rankings when its season is rated and its player count is one rated there.
		var countsElsewhere bool
		err = tx.QueryRow(ctx, `
			WITH counts AS (
				SELECT DISTINCT (SELECT count(*) FROM seats p WHERE p.game_id = g.game_id) AS n
				FROM games g JOIN groups gr USING (group_id) JOIN stages st USING (stage_id) JOIN tournaments se USING (tournament_id)
				WHERE se.tournament_id = $1 AND se.rated AND coalesce(g.state, 'played') = 'played'),
			counted AS (
				SELECT c.n, s.series_id, ARRAY(SELECT rs.ranking_id FROM ranking_series rs
					WHERE rs.series_id = s.series_id AND c.n = ANY(s.rated_player_counts) ORDER BY rs.ranking_id) AS rankings
				FROM counts c CROSS JOIN series s
				WHERE s.series_id IN ((SELECT series_id FROM tournaments WHERE tournament_id = $1), $2))
			SELECT EXISTS (SELECT 1 FROM counted a JOIN counted b USING (n) WHERE a.series_id <> b.series_id AND a.rankings <> b.rankings)`,
			tournamentID, destSeriesID).Scan(&countsElsewhere)
		if err != nil {
			return fmt.Errorf("checking where %s season %s's games count: %w", fromTournament, season, err)
		}
		if countsElsewhere {
			return ErrMoveChangesRatings
		}

		var exists bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tournaments WHERE series_id = $1 AND label = $2)`,
			destSeriesID, newLabel).Scan(&exists)
		if err != nil {
			return fmt.Errorf("checking destination season %s %s: %w", toTournament, newLabel, err)
		}
		if exists {
			return ErrSeasonExists
		}

		if _, err := tx.Exec(ctx, `UPDATE tournaments SET series_id = $1, label = $2 WHERE tournament_id = $3`,
			destSeriesID, newLabel, tournamentID); err != nil {
			return fmt.Errorf("moving tournament season: %w", err)
		}

		if _, err := tx.Exec(ctx, `UPDATE cge_tournaments SET series_id = $1 WHERE tournament_id = $2`,
			destSeriesID, tournamentID); err != nil {
			return fmt.Errorf("moving cge_tournaments: %w", err)
		}
		// A CGE tournament linked to no one season follows its stages when they all now sit in the destination,
		// so CGE's next load places its new stages there.
		if _, err := tx.Exec(ctx, `
			WITH placed AS (
				SELECT st.cge_tournament, se.series_id FROM stages st JOIN tournaments se USING (tournament_id) WHERE st.cge_tournament IS NOT NULL
				UNION SELECT gr.cge_tournament, se.series_id FROM groups gr JOIN stages st USING (stage_id) JOIN tournaments se USING (tournament_id)
				WHERE gr.cge_tournament IS NOT NULL)
			UPDATE cge_tournaments c SET series_id = $1
			WHERE c.series_id = $2 AND c.tournament_id IS NULL
			  AND EXISTS (SELECT 1 FROM placed p WHERE p.cge_tournament = c.cge_tournament)
			  AND NOT EXISTS (SELECT 1 FROM placed p WHERE p.cge_tournament = c.cge_tournament AND p.series_id <> $1)`,
			destSeriesID, sourceSeriesID); err != nil {
			return fmt.Errorf("moving cge_tournaments that follow their games: %w", err)
		}

		if _, err := tx.Exec(ctx, `UPDATE tournament_season_notes SET tournament = $1, season = $2
			WHERE tournament = $3 AND season = $4`, toTournament, newLabel, fromTournament, season); err != nil {
			return fmt.Errorf("moving tournament_season_notes: %w", err)
		}

		for _, q := range []string{
			"UPDATE tournament_podium_overrides SET tournament = $1, season = $2 WHERE tournament = $3 AND season = $4",
			"UPDATE tournament_cup_podiums SET cup = $1, season = $2 WHERE cup = $3 AND season = $4",
			"UPDATE community_quarters SET tournament = $1, season = $2 WHERE tournament = $3 AND season = $4",
		} {
			if _, err := tx.Exec(ctx, q, toTournament, newLabel, fromTournament, season); err != nil {
				return fmt.Errorf("moving what %s %s's label keeps: %w", fromTournament, season, err)
			}
		}

		return nil
	})
}

// checkPodium refuses an empty podium, a place outside 1 to 3, a blank name or one twice, or a place no higher than
// the number of places above it (after two firsts, the next is third).
func checkPodium(podium []PodiumEntry) error {
	if len(podium) == 0 {
		return ErrBadPodium
	}
	names := map[string]bool{}
	for _, e := range podium {
		name := strings.TrimSpace(e.Name)
		if e.Place < 1 || e.Place > 3 || name == "" || names[name] {
			return ErrBadPodium
		}
		names[name] = true
		above := 0
		for _, o := range podium {
			if o.Place < e.Place {
				above++
			}
		}
		if e.Place <= above {
			return ErrBadPodium
		}
	}
	return nil
}

// seasonLabel is the label a season typed as typed is kept by: trimmed, without a leading "Season ".
func seasonLabel(typed string) string {
	return seasonPrefix.ReplaceAllString(strings.TrimSpace(typed), "")
}

// checkPenalty returns season's number for a timeout penalty, or ErrBadPenalty for a penalty above 0 or a season
// that is not a number from 1.
func checkPenalty(season string, penalty float64) (int, error) {
	number, err := strconv.Atoi(season)
	if penalty > 0 || err != nil || number < 1 {
		return 0, ErrBadPenalty
	}
	return number, nil
}

// moveLabel is the label a season moved takes: newLabel trimmed, else season's, without a leading "Season "; an
// error when that leaves nothing or over 64 characters.
func moveLabel(season, newLabel string) (string, error) {
	newLabel = strings.TrimSpace(newLabel)
	if newLabel == "" {
		newLabel = season
	}
	newLabel = seasonPrefix.ReplaceAllString(newLabel, "")
	if newLabel == "" || len(newLabel) > 64 {
		return "", errors.New("a season's label is 1 to 64 characters")
	}
	return newLabel, nil
}

// ErrStageExists means the season already has a stage with that label.
var ErrStageExists = errors.New("the season already has a stage of that name")

// ErrBadStageLabel means a stage's new label is empty or over 64 characters.
var ErrBadStageLabel = errors.New("a stage's name is 1 to 64 characters")

// RenameStage renames a season's stage ("" is its main stage) and moves its note with it.
// It returns ErrBadStageLabel, ErrStageExists, or ErrNoTournament for a stage that does not exist.
func (a *AdminStore) RenameStage(ctx context.Context, slug, season, stage, label string) error {
	label = strings.TrimSpace(label)
	if label == "" || len(label) > 64 {
		return ErrBadStageLabel
	}
	return pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		var taken bool
		err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM stages o WHERE o.tournament_id = st.tournament_id AND o.label = $4)
			FROM series t JOIN tournaments se USING (series_id) JOIN stages st USING (tournament_id)
			WHERE t.slug = $1 AND se.label = $2 AND st.label = $3`, slug, season, stage, label).Scan(&taken)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoTournament
		}
		if err != nil {
			return fmt.Errorf("finding stage %q of %s %s: %w", stage, slug, season, err)
		}
		if taken {
			return ErrStageExists
		}
		if _, err := tx.Exec(ctx, `UPDATE stages st SET label = $4 FROM series t JOIN tournaments se USING (series_id)
			WHERE se.tournament_id = st.tournament_id AND t.slug = $1 AND se.label = $2 AND st.label = $3`,
			slug, season, stage, label); err != nil {
			return fmt.Errorf("renaming stage %q of %s %s: %w", stage, slug, season, err)
		}
		// The main stage ("") has no note of its own: a note under "" is the season's.
		if _, err := tx.Exec(ctx, `UPDATE tournament_season_notes SET stage = $4
			WHERE tournament = $1 AND season = $2 AND stage = $3 AND $3 <> ''`, slug, season, stage, label); err != nil {
			return fmt.Errorf("moving the note of stage %q of %s %s: %w", stage, slug, season, err)
		}
		return nil
	})
}
