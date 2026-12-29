// Rulesets in admin: how the engine works out a podium, made once and picked for a tournament, or for a season whose
// rules differ.

package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Ruleset is how a podium is worked out. Podium is where it comes from; a final's or a top group's players rank by
// RankBy (points or matches), then by the tiebreakers, by CGE's names: nil for those of CGE's settings for the
// stage, empty for none. LevelPlaces is shared or open. UsedBy names the tournaments that use it, and the seasons
// that use it instead of their tournament's.
type Ruleset struct {
	ID                         int64
	Name, Description          string
	Podium, RankBy             string
	Tiebreak2p, Tiebreak3pPlus *string
	// TeamTiebreaks split teams level on points, nil unless the podium comes from them.
	TeamTiebreaks *string
	LevelPlaces   string
	UsedBy        []string
}

var (
	// ErrNoRuleset means no ruleset has that id.
	ErrNoRuleset = errors.New("no such ruleset")
	// ErrRulesetExists means another ruleset has that name.
	ErrRulesetExists = errors.New("another ruleset has that name")
	// ErrRulesetUsed means a tournament or season still uses the ruleset.
	ErrRulesetUsed = errors.New("a tournament or season still uses that ruleset")
	// ErrBadRuleset means a ruleset the database's checks refuse.
	ErrBadRuleset = errors.New("a ruleset has a name of up to 60 characters and a description of up to 600; only one for a final or a top group ranks by matches or names tiebreakers, and only one for teams' points splits teams")
	// ErrLeagueRuleset means a season of a league with results rules, whose seasons all go by the league's ruleset.
	ErrLeagueRuleset = errors.New("this league's seasons all use the league's own ruleset")
)

// Rulesets returns every ruleset with what uses it, by name.
func (a *AdminStore) Rulesets(ctx context.Context) ([]Ruleset, error) {
	rows, err := a.pool.Query(ctx, `
		WITH used AS (
			SELECT ruleset_id, name AS by FROM series WHERE ruleset_id IS NOT NULL
			UNION ALL SELECT t.ruleset_id, s.name || ' ' || t.label FROM tournaments t JOIN series s USING (series_id)
			          WHERE t.ruleset_id IS NOT NULL)
		SELECT r.ruleset_id, r.name, r.description, r.podium, r.rank_by, r.tiebreak_2p, r.tiebreak_3p_plus, r.team_tiebreaks, r.level_places,
		       coalesce(array_agg(u.by ORDER BY lower(u.by)) FILTER (WHERE u.by IS NOT NULL), '{}')
		FROM rulesets r LEFT JOIN used u USING (ruleset_id) GROUP BY r.ruleset_id ORDER BY lower(r.name)`)
	if err != nil {
		return nil, fmt.Errorf("reading rulesets: %w", err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Ruleset])
	if err != nil {
		return nil, fmt.Errorf("reading rulesets: %w", err)
	}
	return got, nil
}

// rulesetRefused turns a constraint's refusal into the error that says which.
func rulesetRefused(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return err
	}
	switch pg.Code {
	case "23505":
		return ErrRulesetExists
	case "23503":
		return ErrRulesetUsed
	case "23514":
		return ErrBadRuleset
	}
	return err
}

// AddRuleset makes a ruleset and returns its id, or ErrBadRuleset or ErrRulesetExists.
func (a *AdminStore) AddRuleset(ctx context.Context, r Ruleset) (int64, error) {
	var id int64
	err := a.pool.QueryRow(ctx, `
		INSERT INTO rulesets (name, description, podium, rank_by, tiebreak_2p, tiebreak_3p_plus, team_tiebreaks, level_places)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING ruleset_id`,
		strings.TrimSpace(r.Name), strings.TrimSpace(r.Description), r.Podium, r.RankBy, r.Tiebreak2p, r.Tiebreak3pPlus, r.TeamTiebreaks, r.LevelPlaces).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("adding a ruleset: %w", rulesetRefused(err))
	}
	return id, nil
}

// SetRuleset changes a ruleset for everything that uses it, or returns ErrNoRuleset, ErrBadRuleset or
// ErrRulesetExists.
func (a *AdminStore) SetRuleset(ctx context.Context, r Ruleset) error {
	tag, err := a.pool.Exec(ctx, `
		UPDATE rulesets SET name = $2, description = $3, podium = $4, rank_by = $5, tiebreak_2p = $6, tiebreak_3p_plus = $7,
		       team_tiebreaks = $8, level_places = $9 WHERE ruleset_id = $1`,
		r.ID, strings.TrimSpace(r.Name), strings.TrimSpace(r.Description), r.Podium, r.RankBy, r.Tiebreak2p, r.Tiebreak3pPlus, r.TeamTiebreaks, r.LevelPlaces)
	if err != nil {
		return fmt.Errorf("changing a ruleset: %w", rulesetRefused(err))
	}
	if tag.RowsAffected() == 0 {
		return ErrNoRuleset
	}
	return nil
}

// RemoveRuleset removes a ruleset nothing uses, or returns ErrNoRuleset or ErrRulesetUsed.
func (a *AdminStore) RemoveRuleset(ctx context.Context, id int64) error {
	tag, err := a.pool.Exec(ctx, "DELETE FROM rulesets WHERE ruleset_id = $1", id)
	if err != nil {
		return fmt.Errorf("removing a ruleset: %w", rulesetRefused(err))
	}
	if tag.RowsAffected() == 0 {
		return ErrNoRuleset
	}
	return nil
}

// rulesetGiven turns a tournament's or season's refused ruleset into ErrNoRuleset.
func rulesetGiven(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23503" {
		return ErrNoRuleset
	}
	return err
}

// SetSeasonRuleset gives a season its own ruleset, 0 for the tournament's, or returns ErrNoTournament for a season
// that does not exist, ErrNoRuleset, or ErrLeagueRuleset.
func (a *AdminStore) SetSeasonRuleset(ctx context.Context, slug, season string, ruleset int64) error {
	var id int64
	var league bool
	err := a.pool.QueryRow(ctx, `SELECT t.tournament_id, s.results_rules IS NOT NULL FROM tournaments t JOIN series s USING (series_id)
		WHERE s.slug = $1 AND t.label = $2`, slug, season).Scan(&id, &league)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNoTournament
	case err != nil:
		return fmt.Errorf("setting %s %s's ruleset: %w", slug, season, err)
	case league && ruleset != 0:
		return ErrLeagueRuleset
	}
	if _, err := a.pool.Exec(ctx, "UPDATE tournaments SET ruleset_id = nullif($2::bigint, 0) WHERE tournament_id = $1", id, ruleset); err != nil {
		return fmt.Errorf("setting %s %s's ruleset: %w", slug, season, rulesetGiven(err))
	}
	return nil
}
