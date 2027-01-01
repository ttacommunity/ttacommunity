// Confirm place: a blitz edition linked to a CGE tournament takes its players from that tournament's first stage on
// CGE. The api reads the stage's players when a player confirms, and saves them as the sync does; the database
// then enters the player, or puts them on the waiting list, as CGE has them.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/cge"
)

// BlitzCGEStage is the first stage of the CGE tournament an edition is linked to: CGE's id for the tournament,
// whether a read of CGE listed the stage, and when its players were last read (nil for never).
type BlitzCGEStage struct {
	Tournament int
	Listed     bool
	ReadAt     *time.Time
}

// BlitzCGEStage returns the CGE stage the edition's players come from, and false for an edition linked to no CGE
// tournament (or no such edition).
func (a *AdminStore) BlitzCGEStage(ctx context.Context, slug, edition string) (BlitzCGEStage, bool, error) {
	var st BlitzCGEStage
	var tournament *int
	err := a.pool.QueryRow(ctx, `
		SELECT c.id, s.stage_number IS NOT NULL, s.players_read_at
		FROM tournaments t JOIN series se USING (series_id)
		CROSS JOIN LATERAL (SELECT blitz_cge_tournament(t.tournament_id) AS id) c
		LEFT JOIN cge_sign_up_stages s ON s.cge_tournament = c.id AND s.stage_number = 1
		WHERE se.slug = $1 AND t.label = $2 AND se.blitz`, slug, edition).Scan(&tournament, &st.Listed, &st.ReadAt)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && tournament == nil) {
		return BlitzCGEStage{}, false, nil
	}
	if err != nil {
		return BlitzCGEStage{}, false, fmt.Errorf("reading %s %s's CGE stage: %w", slug, edition, err)
	}
	st.Tournament = *tournament
	return st, true, nil
}

// SaveCGEStagePlayers replaces the players held of stage number of CGE's tournament with players, in CGE's order, as
// read at now. It saves nothing and returns false for a stage no read of CGE listed.
func (a *AdminStore) SaveCGEStagePlayers(ctx context.Context, tournament, number int, players []cge.StagePlayer, now time.Time) (bool, error) {
	ids, logins, statuses := make([]string, len(players)), make([]string, len(players)), make([]string, len(players))
	changed := make([]time.Time, len(players))
	for i, p := range players {
		ids[i], logins[i], statuses[i], changed[i] = p.Player.ID, p.Player.Login, p.Status, p.ChangedAt
	}
	var saved bool
	if err := a.pool.QueryRow(ctx, "SELECT save_cge_stage_players($1, $2, $3, $4, $5, $6, $7)",
		tournament, number, now, ids, logins, statuses, changed).Scan(&saved); err != nil {
		return false, fmt.Errorf("saving CGE tournament %d's stage %d: %w", tournament, number, err)
	}
	return saved, nil
}

// UnconfirmedPlayer is a player CGE has as joined in the first stage of an edition's CGE tournament who has not
// confirmed their place here: their TTA username on CGE, and whether they sign in here with that CGE account.
type UnconfirmedPlayer struct {
	Login   string
	SignsIn bool
}

// UnconfirmedOnCGE lists, in CGE's order, the players CGE has as joined in the first stage of the edition's CGE
// tournament, as last read, who are not entered in it; none for an edition not linked to CGE. ErrNoBlitzEdition
// for no such edition.
func (a *AdminStore) UnconfirmedOnCGE(ctx context.Context, slug, edition string) ([]UnconfirmedPlayer, error) {
	var out []UnconfirmedPlayer
	err := a.inBlitzEdition(ctx, slug, edition, func(tx pgx.Tx, edID int64) error {
		rows, err := tx.Query(ctx, `
			SELECT u.login, EXISTS (SELECT 1 FROM logins l WHERE l.provider = 'cge' AND l.subject = u.cge_id)
			FROM cge_sign_ups u
			WHERE u.cge_tournament = blitz_cge_tournament($1) AND u.stage_number = 1 AND u.status = 'joined'
			  AND NOT EXISTS (SELECT 1 FROM blitz_entries e JOIN accounts x USING (member_id) JOIN logins l USING (account_id)
			                  WHERE e.tournament_id = $1 AND l.provider = 'cge' AND l.subject = u.cge_id)
			ORDER BY u.place`, edID)
		if err != nil {
			return fmt.Errorf("listing who has not confirmed their place in %s %s: %w", slug, edition, err)
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (UnconfirmedPlayer, error) {
			var u UnconfirmedPlayer
			return u, row.Scan(&u.Login, &u.SignsIn)
		})
		if err != nil {
			return fmt.Errorf("listing who has not confirmed their place in %s %s: %w", slug, edition, err)
		}
		return nil
	})
	return out, err
}
