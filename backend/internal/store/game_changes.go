// Games changed in admin: a game added to a group, removed, replaced by a new one or ruled on, each kept in
// game_changes with its reason and undone from there.
package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrNoGame means we hold no such game.
var ErrNoGame = errors.New("no such game")

// ErrGameChanged means a change already names the game: removed, replaced or ruled on.
var ErrGameChanged = errors.New("that game is already changed: edit or delete that change instead")

// ErrBadRuling means a ruling does not give each player of a played game their points once, from -100 to 100.
var ErrBadRuling = errors.New("a ruling gives every player of a played game their points, from -100 to 100")

// ErrNoGroup means the group does not exist.
var ErrNoGroup = errors.New("no such group")

// ErrCodeHeld means a game we hold already has the new game's share code.
var ErrCodeHeld = errors.New("a game we hold already has that code")

// ErrNumberHeld means a game of the group still in play has that game number.
var ErrNumberHeld = errors.New("a game of that group has that number")

// ErrUnknownPlayer means a seat names a player we do not hold.
var ErrUnknownPlayer = errors.New("a seat names a player we do not hold")

// ErrBadGameEntry means a new game or a reason does not fit: a code and a date, 2 to 4 different players, each with
// a place from 1 to 4 and an outcome (finished, resigned or timed_out), culture only when finished and never below
// 0, and a reason of at most 1,000 characters.
var ErrBadGameEntry = errors.New("a game needs a code, a date and 2 to 4 different players, each with a place from 1 to 4, " +
	"an outcome (finished, resigned or timed out) and culture of 0 or more (0 unless finished); a change needs a reason")

// ErrNoGameChange means no change has that id.
var ErrNoGameChange = errors.New("no such game change")

// ErrAddedGameLoaded means a CGE extract has since matched the game the change added: undone, the next load would add it back.
var ErrAddedGameLoaded = errors.New("a CGE extract has matched the game it added since, so the next load would add it back")

// ErrChangedSince means the game a change added has since been changed: that change is undone first.
var ErrChangedSince = errors.New("the game it added has been changed since: undo that change first")

// GameEntry is a game typed in admin: its share code, date, game number (0 for the group's next) and seats.
type GameEntry struct {
	Code   string
	Date   time.Time
	Number int
	Seats  []GameSeatEntry
}

// GameSeatEntry is one seat of a GameEntry: a player we hold, by name, with their place, outcome and culture.
type GameSeatEntry struct {
	Player  string
	Place   int
	Outcome string
	Score   float64
}

// RulingPoints is the tournament points a ruling gives a player, by name, for the game.
type RulingPoints struct {
	Player string
	Points float64
}

// GameChange is one change made in admin: add, remove, replace or ruling, the game it names (nil for add), the game
// added (nil for remove and ruling), a ruling's points (most first), its reason, when it was made and by whom (as
// admin names them, "" when unknown).
type GameChange struct {
	ID     int64
	Action string
	Game   *ChangedGame
	Added  *ChangedGame
	Points []RulingPoints
	Reason string
	At     time.Time
	By     string
}

// ChangedGame is a game a change names, as it is now.
type ChangedGame struct {
	ID    int64
	Name  string
	Code  string
	State string
	Date  time.Time
}

// GameChanges returns every change made in admin, newest first.
func (a *AdminStore) GameChanges(ctx context.Context) ([]GameChange, error) {
	rows, err := a.pool.Query(ctx, `
		SELECT c.change_id, c.action, c.reason, c.at, coalesce(w.name, ''), r.players, r.points,
		       g.game_id, g.name, coalesce(g.share_code, ''), g.state, g.date,
		       n.game_id, n.name, coalesce(n.share_code, ''), n.state, n.date
		FROM game_changes c LEFT JOIN games g ON g.game_id = c.game_id LEFT JOIN games n ON n.game_id = c.added_game_id
		LEFT JOIN (SELECT game_id, array_agg(p.name ORDER BY points DESC, p.name) AS players, array_agg(points ORDER BY points DESC, p.name) AS points
		           FROM game_ruling_points JOIN players p USING (player_id) GROUP BY game_id) r ON r.game_id = c.game_id
		LEFT JOIN (SELECT DISTINCT ON (u.target) u.target, ad.name
		           FROM admin_audit u JOIN admins ad ON ad.discord_id = u.discord_id
		           WHERE u.action IN ('game.add', 'game.remove', 'game.replace', 'game.ruling', 'game.edit')
		           ORDER BY u.target, u.at DESC) w ON w.target = c.change_id::text
		ORDER BY c.at DESC, c.change_id DESC`)
	if err != nil {
		return nil, fmt.Errorf("reading game changes: %w", err)
	}
	var got []GameChange
	for rows.Next() {
		var c GameChange
		var gID, nID *int64
		var gName, gCode, gState, nName, nCode, nState *string
		var gDate, nDate *time.Time
		var players []string
		var points []float64
		if err := rows.Scan(&c.ID, &c.Action, &c.Reason, &c.At, &c.By, &players, &points, &gID, &gName, &gCode, &gState, &gDate,
			&nID, &nName, &nCode, &nState, &nDate); err != nil {
			return nil, fmt.Errorf("reading game changes: %w", err)
		}
		if gID != nil {
			c.Game = &ChangedGame{ID: *gID, Name: *gName, Code: *gCode, State: *gState, Date: *gDate}
		}
		if nID != nil {
			c.Added = &ChangedGame{ID: *nID, Name: *nName, Code: *nCode, State: *nState, Date: *nDate}
		}
		for i, p := range players {
			c.Points = append(c.Points, RulingPoints{Player: p, Points: points[i]})
		}
		got = append(got, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading game changes: %w", err)
	}
	var games []*ChangedGame
	var ids []int64
	for _, c := range got {
		for _, g := range []*ChangedGame{c.Game, c.Added} {
			if g != nil {
				games, ids = append(games, g), append(ids, g.ID)
			}
		}
	}
	names, err := cgeNames(ctx, a.pool, ids)
	if err != nil {
		return nil, err
	}
	for _, g := range games {
		g.Name = cmp.Or(names[g.ID], g.Name)
	}
	return got, nil
}

// NewGameChange is a change to make, or to remake an existing one as: its action (add, remove, replace or ruling), the
// game it names, the group it adds to, the new game for add and replace, a ruling's points, and its reason.
type NewGameChange struct {
	Action string
	Game   int64
	Group  int64
	Entry  GameEntry
	Points []RulingPoints
	Reason string
}

// AddGame adds the game to the group, named and numbered as its next game unless the entry gives a number, and
// returns the change's id.
func (a *AdminStore) AddGame(ctx context.Context, group int64, g GameEntry, reason string) (int64, error) {
	return a.changeGames(ctx, func(tx pgx.Tx) (int64, error) {
		return makeChange(ctx, tx, nil, NewGameChange{Action: "add", Group: group, Entry: g, Reason: reason})
	})
}

// RemoveGame takes the game out of play, kept as removed, and returns the change's id.
func (a *AdminStore) RemoveGame(ctx context.Context, game int64, reason string) (int64, error) {
	return a.changeGames(ctx, func(tx pgx.Tx) (int64, error) {
		return makeChange(ctx, tx, nil, NewGameChange{Action: "remove", Game: game, Reason: reason})
	})
}

// ReplaceGame keeps the game as replaced and adds the new one in its group, with its name and game number (the
// entry's number is not used), and returns the change's id.
func (a *AdminStore) ReplaceGame(ctx context.Context, game int64, g GameEntry, reason string) (int64, error) {
	return a.changeGames(ctx, func(tx pgx.Tx) (int64, error) {
		return makeChange(ctx, tx, nil, NewGameChange{Action: "replace", Game: game, Entry: g, Reason: reason})
	})
}

// RuleOnGame gives the game's players the points of the organisers' ruling, the game itself unchanged, and returns
// the change's id.
func (a *AdminStore) RuleOnGame(ctx context.Context, game int64, points []RulingPoints, reason string) (int64, error) {
	return a.changeGames(ctx, func(tx pgx.Tx) (int64, error) {
		return makeChange(ctx, tx, nil, NewGameChange{Action: "ruling", Game: game, Points: points, Reason: reason})
	})
}

// EditGameChange undoes the change and makes c in its place, keeping its id, all or nothing. It refuses as
// UndoGameChange does, and as making c would.
func (a *AdminStore) EditGameChange(ctx context.Context, id int64, c NewGameChange) error {
	_, err := a.changeGames(ctx, func(tx pgx.Tx) (int64, error) {
		if _, err := tx.Exec(ctx, "SELECT undo_game_change($1)", id); err != nil {
			return 0, err
		}
		return makeChange(ctx, tx, &id, c)
	})
	return err
}

// UndoGameChange undoes the change: the game it added is deleted, and the game it removed or replaced gets back its
// earlier state. It returns ErrNoGameChange, ErrAddedGameLoaded, ErrChangedSince, or ErrNumberHeld when the game's
// number has been used again.
func (a *AdminStore) UndoGameChange(ctx context.Context, id int64) error {
	_, err := a.changeGames(ctx, func(tx pgx.Tx) (int64, error) {
		_, err := tx.Exec(ctx, "SELECT undo_game_change($1)", id)
		return id, err
	})
	return err
}

// makeChange makes c, with the change id given (nil for the next), and returns its id.
func makeChange(ctx context.Context, tx pgx.Tx, id *int64, c NewGameChange) (int64, error) {
	switch c.Action {
	case "add":
		return addToGroup(ctx, tx, id, c)
	case "remove", "replace":
		return changeGame(ctx, tx, id, c)
	case "ruling":
		return ruleOnGame(ctx, tx, id, c)
	}
	return 0, ErrBadGameEntry
}

// addToGroup adds c's game to its group, named and numbered as the group's next unless the entry gives a number.
func addToGroup(ctx context.Context, tx pgx.Tx, id *int64, c NewGameChange) (int64, error) {
	group := c.Group
	if err := tx.QueryRow(ctx, "SELECT group_id FROM groups WHERE group_id = $1", group).Scan(&group); errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoGroup
	} else if err != nil {
		return 0, err
	}
	number := c.Entry.Number
	if number == 0 {
		if err := tx.QueryRow(ctx, "SELECT coalesce(max(game_number), 0) + 1 FROM games WHERE group_id = $1", group).Scan(&number); err != nil {
			return 0, err
		}
	}
	prefix, err := addedPrefix(ctx, tx, group)
	if err != nil {
		return 0, err
	}
	added, err := insertGame(ctx, tx, c.Entry, fmt.Sprintf("%s game %d", prefix, number), &group, &number)
	if err != nil {
		return 0, err
	}
	return insertChange(ctx, tx, id, "add", nil, nil, &added, c.Reason)
}

// changeGame removes c's game, or replaces it with c's new game in its group, with its name and number.
func changeGame(ctx context.Context, tx pgx.Tx, id *int64, c NewGameChange) (int64, error) {
	game := c.Game
	state, err := gameToChange(ctx, tx, game)
	if err != nil {
		return 0, err
	}
	if c.Action == "remove" {
		if _, err := tx.Exec(ctx, "UPDATE games SET state = 'removed' WHERE game_id = $1", game); err != nil {
			return 0, err
		}
		return insertChange(ctx, tx, id, "remove", &game, &state, nil, c.Reason)
	}
	var name string
	var group *int64
	var number *int
	if err := tx.QueryRow(ctx, "UPDATE games SET state = 'replaced' WHERE game_id = $1 RETURNING name, group_id, game_number", game).
		Scan(&name, &group, &number); err != nil {
		return 0, err
	}
	added, err := insertGame(ctx, tx, c.Entry, name, group, number)
	if err != nil {
		return 0, err
	}
	return insertChange(ctx, tx, id, "replace", &game, &state, &added, c.Reason)
}

// ruleOnGame records c's points for its game: every player of a played game, each once.
func ruleOnGame(ctx context.Context, tx pgx.Tx, id *int64, c NewGameChange) (int64, error) {
	state, err := gameToChange(ctx, tx, c.Game)
	if err != nil {
		return 0, err
	}
	if state != "played" {
		return 0, ErrBadRuling
	}
	change, err := insertChange(ctx, tx, id, "ruling", &c.Game, &state, nil, c.Reason)
	if err != nil {
		return 0, err
	}
	names, points := make([]string, len(c.Points)), make([]float64, len(c.Points))
	for i, p := range c.Points {
		names[i], points[i] = strings.TrimSpace(p.Player), p.Points
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO game_ruling_points (game_id, player_id, points)
		SELECT $1, s.player_id, r.points FROM unnest($2::text[], $3::float8[]) AS r (name, points)
		JOIN players p ON lower(p.name) = lower(r.name) JOIN seats s ON s.game_id = $1 AND s.player_id = p.player_id`,
		c.Game, names, points); err != nil {
		return 0, err
	}
	var ruled, seats int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM game_ruling_points WHERE game_id = $1), (SELECT count(*) FROM seats WHERE game_id = $1)`,
		c.Game).Scan(&ruled, &seats); err != nil {
		return 0, err
	}
	if ruled != seats || len(c.Points) != seats {
		return 0, ErrBadRuling
	}
	return change, nil
}

// changeGames runs change in a transaction, turning the database's refusals into the store's errors.
func (a *AdminStore) changeGames(ctx context.Context, change func(pgx.Tx) (int64, error)) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) (err error) {
		id, err = change(tx)
		return err
	})
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return id, err // nil, or one of the store's errors
	}
	return 0, gameChangeRefusal(err)
}

// gameToChange returns the game's state, locking it, and refuses one already removed or replaced.
func gameToChange(ctx context.Context, tx pgx.Tx, game int64) (string, error) {
	var state string
	err := tx.QueryRow(ctx, "SELECT state FROM games WHERE game_id = $1 FOR UPDATE", game).Scan(&state)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", ErrNoGame
	case err != nil:
		return "", err
	}
	if err := changeableState(state); err != nil {
		return "", err
	}
	return state, nil
}

// addedPrefix returns how a game added to the group is named before " game N": as the load names one, else from
// its place in the catalogue.
func addedPrefix(ctx context.Context, tx pgx.Tx, group int64) (string, error) {
	var groupName, fallback string
	if err := tx.QueryRow(ctx, `
		SELECT gr.name, concat_ws(' ', t.name, s.label, st.label)
		FROM groups gr JOIN stages st USING (stage_id) JOIN tournaments s USING (tournament_id) JOIN series t USING (series_id)
		WHERE gr.group_id = $1`, group).Scan(&groupName, &fallback); err != nil {
		return "", err
	}
	prefix, ok, err := heldPrefix(ctx, tx, group, groupName, map[int64]*string{})
	if err != nil || ok {
		return prefix, err
	}
	if groupName != "" {
		fallback += " - " + groupName
	}
	return fallback, nil
}

// insertGame adds the entry as a played game, named name, in the group with the game number, its players members
// of the group, and returns its id.
func insertGame(ctx context.Context, tx pgx.Tx, g GameEntry, name string, group *int64, number *int) (int64, error) {
	code, err := checkGameEntry(g)
	if err != nil {
		return 0, err
	}
	players := make([]int64, len(g.Seats))
	for i, s := range g.Seats {
		err := tx.QueryRow(ctx, "SELECT player_id FROM players WHERE lower(name) = lower($1)", strings.TrimSpace(s.Player)).Scan(&players[i])
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrUnknownPlayer
		}
		if err != nil {
			return 0, err
		}
		if repeatsAPlayer(players[:i+1]) {
			return 0, ErrBadGameEntry
		}
	}
	var batch, game int64
	if err := tx.QueryRow(ctx, "INSERT INTO import_batches (source) VALUES ('admin') RETURNING batch_id").Scan(&batch); err != nil {
		return 0, err
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO games (batch_id, source_file, source_line, name, date, share_code, state, group_id, game_number)
		VALUES ($1, 'admin', 0, $2, $3, $4, 'played', $5, $6) RETURNING game_id`,
		batch, name, g.Date, code, group, number).Scan(&game); err != nil {
		return 0, err
	}
	for i, s := range g.Seats {
		if _, err := tx.Exec(ctx, "INSERT INTO seats (game_id, seat, player_id, outcome, culture, place) VALUES ($1, $2, $3, $4, $5, $6)",
			game, i+1, players[i], s.Outcome, s.Score, s.Place); err != nil {
			return 0, err
		}
	}
	if group != nil {
		if _, err := tx.Exec(ctx, "INSERT INTO group_members (group_id, player_id) SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING",
			*group, players); err != nil {
			return 0, err
		}
	}
	return game, nil
}

// insertChange records a change, with the id given (nil for the next, as an edit keeps its own), and returns its id.
func insertChange(ctx context.Context, tx pgx.Tx, id *int64, action string, game *int64, earlier *string, added *int64, reason string) (int64, error) {
	reason, err := checkChangeReason(reason)
	if err != nil {
		return 0, err
	}
	var out int64
	if id == nil {
		err := tx.QueryRow(ctx, `INSERT INTO game_changes (action, game_id, earlier_state, added_game_id, reason)
			VALUES ($1, $2, $3, $4, $5) RETURNING change_id`, action, game, earlier, added, reason).Scan(&out)
		return out, err
	}
	err = tx.QueryRow(ctx, `INSERT INTO game_changes (change_id, action, game_id, earlier_state, added_game_id, reason)
		OVERRIDING SYSTEM VALUE VALUES ($1, $2, $3, $4, $5, $6) RETURNING change_id`, *id, action, game, earlier, added, reason).Scan(&out)
	return out, err
}

// addedInAdmin is SQL true when the game named by column (such as "g.game_id") was added by a change in admin.
func addedInAdmin(column string) string {
	return "EXISTS (SELECT FROM game_changes c WHERE c.added_game_id = " + column + ")"
}

// changedInAdmin is SQL true when a change in admin names the game in column: added, removed, replaced or ruled on.
func changedInAdmin(column string) string {
	return "EXISTS (SELECT FROM game_changes c WHERE " + column + " IN (c.game_id, c.added_game_id))"
}

// gameChangeRefusal turns the database's refusal of a game change into the store's error for it; any other
// database error is wrapped, and an error that is not the database's is kept as it is.
func gameChangeRefusal(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return err
	}
	switch {
	case pg.Code == "P0002":
		return ErrNoGameChange
	case pg.Code == "55006":
		return ErrAddedGameLoaded
	case pg.ConstraintName == "game_changes_game_id_fkey":
		return ErrChangedSince
	case pg.ConstraintName == "games_share_code_key":
		return ErrCodeHeld
	case pg.ConstraintName == "games_group_number":
		return ErrNumberHeld
	case pg.ConstraintName == "game_changes_game_id_key":
		return ErrGameChanged
	case pg.ConstraintName == "game_ruling_points_points_check", pg.ConstraintName == "game_ruling_points_pkey":
		return ErrBadRuling
	case pg.Code == "23514":
		return ErrBadGameEntry
	}
	return fmt.Errorf("changing games: %w", err)
}

// changeableState refuses changing a game already removed or replaced.
func changeableState(state string) error {
	if state == "removed" || state == "replaced" {
		return ErrGameChanged
	}
	return nil
}

// checkGameEntry returns a game entry's code trimmed, or ErrBadGameEntry for one without a code, a date or two seats.
func checkGameEntry(g GameEntry) (string, error) {
	code := strings.TrimSpace(g.Code)
	if code == "" || g.Date.IsZero() || len(g.Seats) < 2 {
		return "", ErrBadGameEntry
	}
	return code, nil
}

// repeatsAPlayer reports whether the last of players is one before it.
func repeatsAPlayer(players []int64) bool {
	last := len(players) - 1
	for _, p := range players[:max(last, 0)] {
		if p == players[last] {
			return true
		}
	}
	return false
}

// checkChangeReason returns a change's reason trimmed, or ErrBadGameEntry for none or one over 1,000 characters.
func checkChangeReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 1000 {
		return "", ErrBadGameEntry
	}
	return reason, nil
}
