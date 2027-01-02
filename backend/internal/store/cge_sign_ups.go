package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
)

// CGESignUps is what one read of CGE's API gave of a tournament: its name, CGE's state for it and its stages.
type CGESignUps struct {
	Tournament int
	Name       string
	State      string
	Stages     []CGESignUpStage
}

// CGESignUpStage is a stage CGE lists, with its state and when CGE says it started and finished (nil until it
// has). Read says its players were read: Players, in CGE's order, and Places, how many it takes (nil for no limit).
type CGESignUpStage struct {
	Number                int
	State                 string
	StartedAt, FinishedAt *time.Time
	Read                  bool
	Places                *int
	Players               []cge.StagePlayer
}

// CGESignUpsRead is what we hold of a tournament's sign-ups: when its stages were listed, and each stage held, by
// its number.
type CGESignUpsRead struct {
	ReadAt time.Time
	Stages map[int]CGESignUpStageHeld
}

// CGESignUpStageHeld is a stage as held: CGE's state for it when it was listed, and whether its players were read.
type CGESignUpStageHeld struct {
	State       string
	PlayersRead bool
}

// WriteCGESignUps records each tournament of read as read at now, with its stages' states and dates, and replaces
// the players held of each stage whose players were read. A stage listed without its players keeps those held. A
// first stage read moves the confirmed players of the blitz editions linked to it as CGE has them.
// CGE was asked of each of them at now, and of the tournaments unchanged, which it listed as not changed.
func WriteCGESignUps(ctx context.Context, pool *pgxpool.Pool, read []CGESignUps, unchanged []int, now time.Time) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("starting to write the sign-ups: %w", err)
	}
	defer tx.Rollback(ctx)
	for _, t := range read {
		if _, err := tx.Exec(ctx, `INSERT INTO cge_sign_up_tournaments (cge_tournament, name, cge_state, read_at, asked_at) VALUES ($1, $2, $3, $4, $4)
			ON CONFLICT (cge_tournament) DO UPDATE SET name = excluded.name, cge_state = excluded.cge_state, read_at = excluded.read_at,
				asked_at = excluded.asked_at`,
			t.Tournament, t.Name, t.State, now); err != nil {
			return fmt.Errorf("recording the read of CGE tournament %d's sign-ups: %w", t.Tournament, err)
		}
		for _, st := range t.Stages {
			if err := writeSignUpStage(ctx, tx, t.Tournament, st, now); err != nil {
				return fmt.Errorf("writing CGE tournament %d's stage %d: %w", t.Tournament, st.Number, err)
			}
			if st.Number == 1 && st.Read {
				if _, err := tx.Exec(ctx, "SELECT blitz_follow_cge($1, $2)", t.Tournament, now); err != nil {
					return fmt.Errorf("moving the blitz players of CGE tournament %d as CGE has them: %w", t.Tournament, err)
				}
			}
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE cge_sign_up_tournaments SET asked_at = $2 WHERE cge_tournament = ANY($1)", unchanged, now); err != nil {
		return fmt.Errorf("recording that CGE was asked of the unchanged tournaments: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing the sign-ups: %w", err)
	}
	return nil
}

// writeSignUpStage records st's state and dates and, when its players were read, replaces those held with them, in
// their order, as read at now.
func writeSignUpStage(ctx context.Context, tx pgx.Tx, tournament int, st CGESignUpStage, now time.Time) error {
	if _, err := tx.Exec(ctx, `INSERT INTO cge_sign_up_stages (cge_tournament, stage_number, cge_state, started_at, finished_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (cge_tournament, stage_number) DO UPDATE SET cge_state = excluded.cge_state, started_at = excluded.started_at,
			finished_at = excluded.finished_at`, tournament, st.Number, st.State, st.StartedAt, st.FinishedAt); err != nil {
		return err
	}
	if !st.Read {
		return nil
	}
	if _, err := tx.Exec(ctx, "UPDATE cge_sign_up_stages SET players_read_at = $3, places = $4 WHERE cge_tournament = $1 AND stage_number = $2",
		tournament, st.Number, now, st.Places); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM cge_sign_ups WHERE cge_tournament = $1 AND stage_number = $2", tournament, st.Number); err != nil {
		return err
	}
	ids, logins, statuses := make([]string, len(st.Players)), make([]string, len(st.Players)), make([]string, len(st.Players))
	changed := make([]time.Time, len(st.Players))
	for i, p := range st.Players {
		ids[i], logins[i], statuses[i], changed[i] = p.Player.ID, p.Player.Login, p.Status, p.ChangedAt
	}
	_, err := tx.Exec(ctx, `INSERT INTO cge_sign_ups (cge_tournament, stage_number, place, cge_id, login, status, changed_at)
		SELECT $1, $2, place, cge_id, login, status, changed_at
		FROM unnest($3::text[], $4::text[], $5::text[], $6::timestamptz[]) WITH ORDINALITY AS p (cge_id, login, status, changed_at, place)`,
		tournament, st.Number, ids, logins, statuses, changed)
	return err
}

// CGESignUpsHeld returns what we hold of each tournament's sign-ups, by CGE's id for the tournament.
func CGESignUpsHeld(ctx context.Context, pool *pgxpool.Pool) (map[int]CGESignUpsRead, error) {
	rows, err := pool.Query(ctx, `SELECT t.cge_tournament, t.read_at, s.stage_number, s.cge_state, s.players_read_at IS NOT NULL
		FROM cge_sign_up_tournaments t LEFT JOIN cge_sign_up_stages s USING (cge_tournament)`)
	if err != nil {
		return nil, fmt.Errorf("reading the sign-ups held: %w", err)
	}
	held := map[int]CGESignUpsRead{}
	var id int
	var at time.Time
	var stage *int
	var state *string
	var read *bool
	_, err = pgx.ForEachRow(rows, []any{&id, &at, &stage, &state, &read}, func() error {
		h, ok := held[id]
		if !ok {
			h = CGESignUpsRead{ReadAt: at, Stages: map[int]CGESignUpStageHeld{}}
		}
		if stage != nil {
			h.Stages[*stage] = CGESignUpStageHeld{State: *state, PlayersRead: *read}
		}
		held[id] = h
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the sign-ups held: %w", err)
	}
	return held, nil
}

// CGESignUpCounts is a stage as admin lists it: its number, CGE's state for it, when CGE says it started and
// finished (nil until it has), when its players were read (nil when they never were) and how many of them have
// each status (a status of none is left out).
type CGESignUpCounts struct {
	Stage                 int
	State                 string
	StartedAt, FinishedAt *time.Time
	PlayersReadAt         *time.Time
	Players               map[string]int
}

// CGESignUpTournament is a tournament whose stages were listed: CGE's id, name and state for it, when it was
// read and when CGE was last asked of it, when the last of its stages to finish did (nil when none has), how many
// of its stages are past planning, and the latest of those (nil when it has none).
type CGESignUpTournament struct {
	Tournament     int
	Name           string
	State          string
	ReadAt         time.Time
	AskedAt        time.Time
	LastFinishedAt *time.Time
	Stages         int
	Latest         *CGESignUpCounts
}

// lastFinished is, for the tournament t of a query, when the last of its stages to finish did.
const lastFinished = `(SELECT max(x.finished_at) FROM cge_sign_up_stages x WHERE x.cge_tournament = t.cge_tournament)`

// signUpCounts is, for the stage s of a query, its players by status as JSON.
const signUpCounts = `coalesce((SELECT jsonb_object_agg(status, n) FROM (
	SELECT status, count(*) AS n FROM cge_sign_ups p
	WHERE p.cge_tournament = s.cge_tournament AND p.stage_number = s.stage_number GROUP BY status) c), '{}')`

// CGESignUpTournaments lists every tournament whose stages were listed, the one read last first.
func (a *AdminStore) CGESignUpTournaments(ctx context.Context) ([]CGESignUpTournament, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT t.cge_tournament, t.name, t.cge_state, t.read_at, t.asked_at, `+lastFinished+`,
		       (SELECT count(*) FROM cge_sign_up_stages x WHERE x.cge_tournament = t.cge_tournament AND x.cge_state <> 'planned'),
		       s.stage_number, s.cge_state, s.started_at, s.finished_at, s.players_read_at, `+signUpCounts+`
		FROM cge_sign_up_tournaments t
		LEFT JOIN LATERAL (SELECT * FROM cge_sign_up_stages x WHERE x.cge_tournament = t.cge_tournament AND x.cge_state <> 'planned'
		                   ORDER BY x.stage_number DESC LIMIT 1) s ON true
		ORDER BY t.read_at DESC, t.cge_tournament DESC`)
	if err != nil {
		return nil, fmt.Errorf("reading the tournaments' sign-ups: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CGESignUpTournament, error) {
		var t CGESignUpTournament
		var stage *int
		var state *string
		var c CGESignUpCounts
		if err := row.Scan(&t.Tournament, &t.Name, &t.State, &t.ReadAt, &t.AskedAt, &t.LastFinishedAt, &t.Stages, &stage, &state,
			&c.StartedAt, &c.FinishedAt, &c.PlayersReadAt, &c.Players); err != nil {
			return t, err
		}
		if stage != nil {
			c.Stage, c.State = *stage, *state
			t.Latest = &c
		}
		return t, nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the tournaments' sign-ups: %w", err)
	}
	return list, nil
}

// CGESignUpStages returns the tournament and its stages, the latest first, and false when its stages were never
// listed.
func (a *AdminStore) CGESignUpStages(ctx context.Context, tournament int) (CGESignUpTournament, []CGESignUpCounts, bool, error) {
	t := CGESignUpTournament{Tournament: tournament}
	err := a.pool.QueryRow(ctx, "SELECT t.name, t.cge_state, t.read_at, t.asked_at, "+lastFinished+" FROM cge_sign_up_tournaments t WHERE t.cge_tournament = $1", tournament).
		Scan(&t.Name, &t.State, &t.ReadAt, &t.AskedAt, &t.LastFinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, nil, false, nil
	}
	if err != nil {
		return t, nil, false, fmt.Errorf("reading the tournament's sign-ups: %w", err)
	}
	rows, err := a.pool.Query(ctx, `SELECT s.stage_number, s.cge_state, s.started_at, s.finished_at, s.players_read_at, `+signUpCounts+`
		FROM cge_sign_up_stages s WHERE s.cge_tournament = $1 ORDER BY s.stage_number DESC`, tournament)
	if err != nil {
		return t, nil, false, fmt.Errorf("reading the tournament's stages: %w", err)
	}
	stages, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CGESignUpCounts, error) {
		var c CGESignUpCounts
		return c, row.Scan(&c.Stage, &c.State, &c.StartedAt, &c.FinishedAt, &c.PlayersReadAt, &c.Players)
	})
	if err != nil {
		return t, nil, false, fmt.Errorf("reading the tournament's stages: %w", err)
	}
	for _, st := range stages {
		if st.State != "planned" {
			t.Stages++
		}
	}
	return t, stages, true, nil
}

// CGESignUpPlayer is a stage's player as admin lists them: CGE's login (empty for a deleted account), our player
// of that CGE account's name (empty when we hold none), where they stand and since when, and their timeouts.
type CGESignUpPlayer struct {
	Login     string
	Player    string
	Status    string
	ChangedAt time.Time
	PlayerTimeouts
}

// CGESignUpPlayers is a stage's players, in CGE's order, and the name of our tournament that CGE's belongs to, whose
// seasons their timeouts count (empty when it belongs to none).
type CGESignUpPlayers struct {
	Series  string
	Players []CGESignUpPlayer
}

// CGESignUpPlayers returns the players of the tournament's stage with their timeouts at now, and false for a stage
// whose players were never read.
func (a *AdminStore) CGESignUpPlayers(ctx context.Context, tournament, stage int, now time.Time) (CGESignUpPlayers, bool, error) {
	var out CGESignUpPlayers
	var slug string
	err := a.pool.QueryRow(ctx, `SELECT coalesce(se.slug, ''), coalesce(se.name, '')
		FROM cge_sign_up_stages s LEFT JOIN cge_tournaments c USING (cge_tournament) LEFT JOIN series se USING (series_id)
		WHERE s.cge_tournament = $1 AND s.stage_number = $2 AND s.players_read_at IS NOT NULL`, tournament, stage).Scan(&slug, &out.Series)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, fmt.Errorf("reading the stage: %w", err)
	}
	rows, err := a.pool.Query(ctx, `
		WITH given AS MATERIALIZED (
			SELECT u.*, (SELECT i.player_id FROM cge_ids i WHERE i.cge_id = u.cge_id ORDER BY i.player_id LIMIT 1) AS player_id
			FROM cge_sign_ups u WHERE u.cge_tournament = $1 AND u.stage_number = $2),`+timeoutFacts+`
		SELECT c.login, coalesce(p.name, ''), c.status, c.changed_at, `+timeoutColumns+`
		FROM given c LEFT JOIN players p ON p.player_id = c.player_id`+timeoutJoins+`
		ORDER BY c.place`, tournament, stage, slug, now)
	if err != nil {
		return out, false, fmt.Errorf("reading the stage's players: %w", err)
	}
	if out.Players, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CGESignUpPlayer]); err != nil {
		return out, false, fmt.Errorf("reading the stage's players: %w", err)
	}
	return out, true, nil
}
