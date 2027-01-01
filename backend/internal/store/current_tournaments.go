// What the site reads of CGE's tournaments that are not over: those taking players and those under way, and who
// plays in each, with their figures in the monthly ratings.
package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// CurrentTournament is a tournament CGE lists as not finished: CGE's id, name and state for it, the slug of ours it
// belongs to (nil for none the site shows), the stage it is at (stageAt; nil for none), our season of it, how many joined that
// stage and wait for a place in it (nil when its players were never read), how many it takes (nil for no limit),
// when it started and when the last stage to finish did, and when CGE was last asked of the tournament.
type CurrentTournament struct {
	CGETournament             int
	Name, State               string
	Slug                      *string
	Stage                     *int
	Season                    *CurrentSeason
	Joined, Waiting, Places   *int
	StartedAt, LastFinishedAt *time.Time
	AskedAt                   time.Time
}

// stageAt is the stage the tournament t of a query is at: its latest past planning, but one CGE lists as preparing
// with nobody in it, not open yet, only when it has no other.
const stageAt = `(SELECT x.* FROM cge_sign_up_stages x WHERE x.cge_tournament = t.cge_tournament AND x.cge_state <> 'planned'
	ORDER BY x.cge_state = 'preparing' AND x.players_read_at IS NOT NULL AND NOT EXISTS (
		SELECT 1 FROM cge_sign_ups u WHERE u.cge_tournament = x.cge_tournament AND u.stage_number = x.stage_number),
	x.stage_number DESC LIMIT 1)`

// CurrentSeason is our season a stage of CGE's is, or is part of: its label, what its series calls a season (empty
// for the default), the stage's label in it, whether the series has had no other, whether the tournament's
// other stages on CGE are seasons of their own, and whether a current run counted its chips.
type CurrentSeason struct {
	Label, SeasonName, Stage string
	Only, StagesAreSeasons   bool
	Chips                    bool
}

// seasonAt is the CurrentSeason, as JSON, of the stage s of a query; null when we hold none or its series is not shown.
const seasonAt = `(SELECT jsonb_build_object('Label', n.label, 'SeasonName', t.tournament_noun, 'Stage', l.label,
		'Only', NOT EXISTS (SELECT 1 FROM tournaments o WHERE o.series_id = n.series_id AND o.tournament_id <> n.tournament_id),
		'StagesAreSeasons', EXISTS (SELECT 1 FROM stages o WHERE o.cge_tournament = s.cge_tournament AND o.tournament_id <> n.tournament_id)
			OR EXISTS (SELECT 1 FROM groups g JOIN stages o USING (stage_id) WHERE g.cge_tournament = s.cge_tournament AND o.tournament_id <> n.tournament_id),
		'Chips', EXISTS (SELECT 1 FROM chip_counts c JOIN current_run USING (run_id) WHERE c.tournament_id = n.tournament_id))
	FROM (SELECT x.tournament_id, x.label FROM stages x WHERE x.cge_tournament = s.cge_tournament AND x.cge_stage_number = s.stage_number
		UNION SELECT x.tournament_id, x.label FROM groups g JOIN stages x USING (stage_id) WHERE g.cge_tournament = s.cge_tournament AND g.cge_stage_number = s.stage_number) l
	JOIN tournaments n USING (tournament_id) JOIN series t USING (series_id)
	WHERE ` + shownSeries + ` ORDER BY n.tournament_id, l.label LIMIT 1)`

// currentTournaments selects a CurrentTournament's fields, in their order, of each tournament not finished. CGE
// calls one preparing as soon as its next stage is listed: it is between stages until that one opens, and when the
// organiser moves players on to it, which CGE shows by listing those left behind as not participating.
const currentTournaments = `
	SELECT t.cge_tournament, t.name,
	       CASE WHEN t.cge_state IN ('preparing', 'ready') AND (s.cge_state = 'finished' OR EXISTS (
	           SELECT 1 FROM cge_sign_ups u WHERE u.cge_tournament = s.cge_tournament AND u.stage_number = s.stage_number AND u.status = 'not_participating'))
	           THEN 'between_stages' ELSE t.cge_state END,
	       (SELECT t.slug FROM cge_tournaments c JOIN series t USING (series_id) WHERE c.cge_tournament = s.cge_tournament AND ` + shownSeries + `),
	       s.stage_number, ` + seasonAt + `,
	       CASE WHEN s.players_read_at IS NOT NULL THEN (SELECT count(*) FROM cge_sign_ups u WHERE u.cge_tournament = s.cge_tournament AND u.stage_number = s.stage_number AND u.status = 'joined') END,
	       CASE WHEN s.players_read_at IS NOT NULL THEN (SELECT count(*) FROM cge_sign_ups u WHERE u.cge_tournament = s.cge_tournament AND u.stage_number = s.stage_number AND u.status = 'waiting') END,
	       s.places, s.started_at, ` + lastFinished + `, t.asked_at
	FROM cge_sign_up_tournaments t
	LEFT JOIN LATERAL ` + stageAt + ` s ON true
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

// CurrentPlayer is a player of the stage a tournament is at: their name here, or their CGE login when we hold no
// player of that account (Known false), whether they wait for a place, and their figures in the monthly ratings
// (nil for none). EliminatedIn is the stage of a knockout they went out in (eliminated), "" for one still in it.
type CurrentPlayer struct {
	Name           string
	EliminatedIn   string
	Known, Waiting bool
	List           *ListFigures
}

// CurrentPlayers is a tournament with its players: those who joined, the best in the monthly ratings first and
// those not in them last, then those waiting, in CGE's order, then those eliminated, the last to go out first. RatingsMonth is the month of those ratings (nil when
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
		gone, err := eliminated(ctx, tx, []int{cgeTournament})
		if err != nil {
			return err
		}
		var ids []int64
		var numbers []int
		var labels []string
		for id, o := range gone[cgeTournament] {
			ids, numbers, labels = append(ids, id), append(numbers, o.Number), append(labels, o.Label)
		}
		rows, err = tx.Query(ctx, `
			SELECT p.name, e.label, w.rating, w.rd, w.c_rating, w.rank
			FROM unnest($1::bigint[], $2::int[], $3::text[]) AS e (player_id, number, label) JOIN players p USING (player_id)
			LEFT JOIN rating_windows w ON w.run_id = $4 AND w.model_type = 'glicko2_daneo' AND w.player_count = 0
				AND w.delta_window = 'list' AND w.player_id = p.player_id
			WHERE `+notHiddenPlayer+`
			ORDER BY e.number DESC, w.rank NULLS LAST, lower(p.name)`, ids, numbers, labels, run)
		if err != nil {
			return fmt.Errorf("reading the tournament's eliminated players: %w", err)
		}
		lost, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CurrentPlayer, error) {
			p := CurrentPlayer{Known: true}
			var rating, rd, c *float64
			var rank *int
			err := row.Scan(&p.Name, &p.EliminatedIn, &rating, &rd, &c, &rank)
			if rank != nil {
				p.List = &ListFigures{Rating: *rating, RD: *rd, CRating: *c, Rank: *rank}
			}
			return p, err
		})
		if err != nil {
			return fmt.Errorf("reading the tournament's eliminated players: %w", err)
		}
		out.Players = append(out.Players, lost...)
		return nil
	})
	return out, found, err
}

// OwnCurrentTournament is a current tournament a player is in, by CGE's id for it, and whether they wait for a place
// in the stage it is at rather than having joined it; or the stage of a knockout they went out in (EliminatedIn).
type OwnCurrentTournament struct {
	CGETournament int
	Waiting       bool
	EliminatedIn  string
}

// CurrentTournamentsOf lists the current tournaments a player is in at the stage they are at, or was eliminated from, having joined or waits for: the one with
// that CGE id ("" for none known) or with an id of our player's (0 for none).
func (r *RatingsReader) CurrentTournamentsOf(ctx context.Context, player int64, cgeID string) ([]OwnCurrentTournament, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.cge_tournament, bool_and(u.status = 'waiting'), ''
		FROM cge_sign_ups u JOIN cge_sign_up_tournaments t USING (cge_tournament) JOIN LATERAL `+stageAt+` s USING (cge_tournament, stage_number)
		WHERE (u.cge_id = $2 OR u.cge_id IN (SELECT i.cge_id FROM cge_ids i WHERE i.player_id = $1))
		  AND u.status IN ('joined', 'waiting') AND t.cge_state <> 'finished'
		GROUP BY 1 ORDER BY 1`, player, cgeID)
	if err != nil {
		return nil, fmt.Errorf("reading a player's current tournaments: %w", err)
	}
	own, err := pgx.CollectRows(rows, pgx.RowToStructByPos[OwnCurrentTournament])
	if err != nil {
		return nil, fmt.Errorf("reading a player's current tournaments: %w", err)
	}
	rows, err = r.pool.Query(ctx, `
		SELECT DISTINCT gr.cge_tournament, s.player_id
		FROM seats s JOIN games g USING (game_id) JOIN groups gr USING (group_id) JOIN cge_sign_up_tournaments t ON t.cge_tournament = gr.cge_tournament
		WHERE t.cge_state <> 'finished' AND (s.player_id = $1 OR s.player_id IN (SELECT i.player_id FROM cge_ids i WHERE i.cge_id = $2))`, player, cgeID)
	if err != nil {
		return nil, fmt.Errorf("reading the current tournaments a player played in: %w", err)
	}
	type playedIn struct {
		Tournament int
		Player     int64
	}
	played, err := pgx.CollectRows(rows, pgx.RowToStructByPos[playedIn])
	if err != nil {
		return nil, fmt.Errorf("reading the current tournaments a player played in: %w", err)
	}
	var ids []int
	for _, p := range played {
		ids = append(ids, p.Tournament)
	}
	gone, err := eliminated(ctx, r.pool, ids)
	if err != nil {
		return nil, err
	}
	for _, p := range played {
		in := slices.ContainsFunc(own, func(o OwnCurrentTournament) bool { return o.CGETournament == p.Tournament })
		if o, out := gone[p.Tournament][p.Player]; out && !in {
			own = append(own, OwnCurrentTournament{CGETournament: p.Tournament, EliminatedIn: o.Label})
		}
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
