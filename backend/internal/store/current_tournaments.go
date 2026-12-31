// What the site reads of CGE's tournaments that are not over: those taking players and those under way, and who
// plays in each, with their figures in the monthly ratings.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// CurrentTournament is a tournament CGE lists as not finished: CGE's id, name and state for it, the slug of ours it
// belongs to (nil for none the site shows), its latest stage past planning (nil for none), how many joined that
// stage and wait for a place in it (nil when its players were never read), how many it takes (nil for no limit),
// when it started and when the last stage to finish did, and when CGE was last asked of the tournament.
type CurrentTournament struct {
	CGETournament             int
	Name, State               string
	Slug                      *string
	Stage                     *int
	Joined, Waiting, Places   *int
	StartedAt, LastFinishedAt *time.Time
	AskedAt                   time.Time
}

// currentTournaments selects a CurrentTournament's fields, in their order, of each tournament not finished.
const currentTournaments = `
	SELECT t.cge_tournament, t.name, t.cge_state,
	       (SELECT t.slug FROM cge_tournaments c JOIN series t USING (series_id) WHERE c.cge_tournament = s.cge_tournament AND ` + shownSeries + `),
	       s.stage_number,
	       CASE WHEN s.players_read_at IS NOT NULL THEN (SELECT count(*) FROM cge_sign_ups u WHERE u.cge_tournament = s.cge_tournament AND u.stage_number = s.stage_number AND u.status = 'joined') END,
	       CASE WHEN s.players_read_at IS NOT NULL THEN (SELECT count(*) FROM cge_sign_ups u WHERE u.cge_tournament = s.cge_tournament AND u.stage_number = s.stage_number AND u.status = 'waiting') END,
	       s.places, s.started_at, ` + lastFinished + `, t.asked_at
	FROM cge_sign_up_tournaments t
	LEFT JOIN LATERAL (SELECT * FROM cge_sign_up_stages x WHERE x.cge_tournament = t.cge_tournament AND x.cge_state <> 'planned'
	                   ORDER BY x.stage_number DESC LIMIT 1) s ON true
	WHERE t.cge_state <> 'finished'`

// CurrentTournaments lists every tournament CGE lists as not finished, by name.
func (r *RatingsReader) CurrentTournaments(ctx context.Context) ([]CurrentTournament, error) {
	rows, err := r.pool.Query(ctx, currentTournaments+` ORDER BY lower(t.name), t.cge_tournament`)
	if err != nil {
		return nil, fmt.Errorf("reading the current tournaments: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[CurrentTournament])
	if err != nil {
		return nil, fmt.Errorf("reading the current tournaments: %w", err)
	}
	return list, nil
}

// CurrentPlayer is a player of a tournament's latest stage: their name here, or their CGE login when we hold no
// player of that account (Known false), whether they wait for a place, and their figures in the monthly ratings
// (nil for none).
type CurrentPlayer struct {
	Name           string
	Known, Waiting bool
	List           *ListFigures
}

// CurrentPlayers is a tournament with its players: those who joined, the best in the monthly ratings first and
// those not in them last, then those waiting, in CGE's order. RatingsMonth is the month of those ratings (nil when
// there are none).
type CurrentPlayers struct {
	Tournament   CurrentTournament
	RatingsMonth *time.Time
	Players      []CurrentPlayer
}

// CurrentTournament returns the tournament with that CGE id with its players, and false for one CGE does not list
// or lists as finished. A hidden player and a deleted account are left out.
func (r *RatingsReader) CurrentTournament(ctx context.Context, cgeTournament int) (CurrentPlayers, bool, error) {
	var out CurrentPlayers
	found := false
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, currentTournaments+` AND t.cge_tournament = $1`, cgeTournament)
		if err != nil {
			return fmt.Errorf("reading the tournament: %w", err)
		}
		out.Tournament, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[CurrentTournament])
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading the tournament: %w", err)
		}
		found = true
		run, month, err := officialRun(ctx, tx)
		if err != nil {
			return err
		}
		out.RatingsMonth = month
		rows, err = tx.Query(ctx, `
			SELECT coalesce(p.name, u.login), p.player_id IS NOT NULL, u.status = 'waiting', w.rating, w.rd, w.c_rating, w.rank
			FROM cge_sign_ups u
			LEFT JOIN LATERAL (SELECT i.player_id FROM cge_ids i WHERE i.cge_id = u.cge_id ORDER BY i.player_id LIMIT 1) i ON true
			LEFT JOIN players p ON p.player_id = i.player_id
			LEFT JOIN rating_windows w ON w.run_id = $3 AND w.model_type = 'glicko2_daneo' AND w.player_count = 0
				AND w.delta_window = 'list' AND w.player_id = p.player_id
			WHERE u.cge_tournament = $1 AND u.stage_number = $2 AND u.status IN ('joined', 'waiting') AND u.login <> ''
			  AND `+notHiddenPlayer+` AND (p.player_id IS NOT NULL OR NOT `+hiddenName("u.login")+`)
			ORDER BY u.status = 'waiting', CASE WHEN u.status = 'waiting' THEN u.place END, w.rank NULLS LAST, lower(coalesce(p.name, u.login))`,
			cgeTournament, out.Tournament.Stage, run)
		if err != nil {
			return fmt.Errorf("reading the tournament's players: %w", err)
		}
		out.Players, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (CurrentPlayer, error) {
			var p CurrentPlayer
			var rating, rd, c *float64
			var rank *int
			err := row.Scan(&p.Name, &p.Known, &p.Waiting, &rating, &rd, &c, &rank)
			if rank != nil {
				p.List = &ListFigures{Rating: *rating, RD: *rd, CRating: *c, Rank: *rank}
			}
			return p, err
		})
		if err != nil {
			return fmt.Errorf("reading the tournament's players: %w", err)
		}
		return nil
	})
	return out, found, err
}

// OwnCurrentTournament is a current tournament a player is in, by CGE's id for it, and whether they wait for a place
// in its latest stage rather than having joined it.
type OwnCurrentTournament struct {
	CGETournament int
	Waiting       bool
}

// CurrentTournamentsOf lists the current tournaments whose latest stage a player joined or waits for: the one with
// that CGE id ("" for none known) or with an id of our player's (0 for none).
func (r *RatingsReader) CurrentTournamentsOf(ctx context.Context, player int64, cgeID string) ([]OwnCurrentTournament, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.cge_tournament, bool_and(u.status = 'waiting')
		FROM cge_sign_ups u JOIN cge_sign_up_tournaments t USING (cge_tournament)
		WHERE (u.cge_id = $2 OR u.cge_id IN (SELECT i.cge_id FROM cge_ids i WHERE i.player_id = $1))
		  AND u.status IN ('joined', 'waiting') AND t.cge_state <> 'finished'
		  AND u.stage_number = (SELECT max(x.stage_number) FROM cge_sign_up_stages x
		                        WHERE x.cge_tournament = u.cge_tournament AND x.cge_state <> 'planned')
		GROUP BY 1 ORDER BY 1`, player, cgeID)
	if err != nil {
		return nil, fmt.Errorf("reading a player's current tournaments: %w", err)
	}
	own, err := pgx.CollectRows(rows, pgx.RowToStructByPos[OwnCurrentTournament])
	if err != nil {
		return nil, fmt.Errorf("reading a player's current tournaments: %w", err)
	}
	return own, nil
}

// OwnCGEID returns CGE's id for the account a player signs in with there, or "" when they never did.
func (p *PlayerStore) OwnCGEID(ctx context.Context, account int64) (string, error) {
	var id string
	err := p.pool.QueryRow(ctx, "SELECT coalesce((SELECT subject FROM logins WHERE account_id = $1 AND provider = 'cge'), '')", account).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("reading a player's CGE sign-in: %w", err)
	}
	return id, nil
}
