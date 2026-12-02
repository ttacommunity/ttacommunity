package store

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cgeextract"
)

// CGEPlan is how CGE's extract meets our games, before anything is written: its games, how they match ours,
// the accounts each name has played under, and our series for each linked CGE tournament. RunHere counts the
// games it leaves out, of CGE tournaments linked to seasons run on this site. Removed are our games a changes
// file removes, RemovedPlayed how many of them were played; Missing, our games of a tournament a full extract holds
// that it lacks, which are only listed.
type CGEPlan struct {
	Games         []cgeextract.Game
	Ours          []cgeextract.OurGame
	Matching      cgeextract.Matching
	Names         map[string][]int
	Series        map[int]int64
	RunHere       int
	Removed       []int64
	RemovedPlayed int
	Missing       []int64
	Partial       int
	// SeatsGone are the seats a changes file removes from a game it still holds, by CGE session and account.
	SeatsGone [][2]int
	// TournamentsEmptied are the CGE tournaments every game of which we hold the changes file removes.
	TournamentsEmptied []int
}

// cgeFirstDay is the first day CGE's data holds a game of, which it never reaches before: a game of ours from
// earlier, of no CGE session, is none of CGE's, so the extract load leaves it out.
const cgeFirstDay = "2020-04-15"

// PlanCGEExtract reads our games and matches the extract's to them, confirmed pairs first, writing nothing.
// The games of a CGE tournament linked to a season run on this site are left out.
func PlanCGEExtract(ctx context.Context, pool *pgxpool.Pool, x cgeextract.Extract, confirmed map[string]int64) (CGEPlan, error) {
	plan := CGEPlan{Names: map[string][]int{}, Series: map[int]int64{}}
	rows, err := pool.Query(ctx, `SELECT c.cge_tournament FROM cge_tournaments c JOIN tournaments t USING (tournament_id) WHERE t.run_here`)
	if err != nil {
		return CGEPlan{}, fmt.Errorf("reading the CGE tournaments run on this site: %w", err)
	}
	here, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		return CGEPlan{}, fmt.Errorf("reading the CGE tournaments run on this site: %w", err)
	}
	plan.Games, plan.RunHere = splitRunHere(cgeextract.Games(x.Seats), here)
	if err := completeGames(ctx, pool, x, &plan); err != nil {
		return CGEPlan{}, fmt.Errorf("completing the games the delivery holds some seats of: %w", err)
	}
	for _, s := range x.Seats {
		if s.PlayerID != 0 {
			addName(plan.Names, s.PlayerName, s.PlayerID)
		}
	}
	rows, err = pool.Query(ctx, `
		SELECT p.name, s.cge_user FROM seats s JOIN players p USING (player_id) WHERE s.cge_user IS NOT NULL
		UNION SELECT name, cge_user FROM player_accounts`)
	if err != nil {
		return CGEPlan{}, fmt.Errorf("reading the names accounts played under: %w", err)
	}
	var name string
	var account int
	for rows.Next() {
		if err := rows.Scan(&name, &account); err != nil {
			return CGEPlan{}, fmt.Errorf("reading the names accounts played under: %w", err)
		}
		addName(plan.Names, name, account)
	}
	if err := rows.Err(); err != nil {
		return CGEPlan{}, fmt.Errorf("reading the names accounts played under: %w", err)
	}

	// A CGE tournament is linked through the catalogue, or through the stages and groups its games sit in.
	rows, err = pool.Query(ctx, `
		SELECT cge_tournament, series_id FROM cge_tournaments WHERE series_id IS NOT NULL
		UNION SELECT st.cge_tournament, t.series_id FROM stages st JOIN tournaments t USING (tournament_id)
		      WHERE st.cge_tournament IS NOT NULL
		UNION SELECT gr.cge_tournament, t.series_id FROM groups gr JOIN stages st USING (stage_id)
		      JOIN tournaments t USING (tournament_id) WHERE gr.cge_tournament IS NOT NULL`)
	if err != nil {
		return CGEPlan{}, fmt.Errorf("reading the CGE tournaments we link: %w", err)
	}
	var cgeTournament int
	var series int64
	for rows.Next() {
		if err := rows.Scan(&cgeTournament, &series); err != nil {
			return CGEPlan{}, fmt.Errorf("reading the CGE tournaments we link: %w", err)
		}
		plan.Series[cgeTournament] = series
	}
	if err := rows.Err(); err != nil {
		return CGEPlan{}, fmt.Errorf("reading the CGE tournaments we link: %w", err)
	}

	rows, err = pool.Query(ctx, `
		SELECT g.game_id, coalesce(g.cge_session, 0), coalesce(t.series_id, 0), coalesce(g.share_code, ''), s.seat, p.name,
		       coalesce(s.cge_user, 0), coalesce(s.recorded_score, s.culture)
		FROM games g LEFT JOIN groups gr USING (group_id) LEFT JOIN stages st USING (stage_id)
		LEFT JOIN tournaments t USING (tournament_id) JOIN seats s USING (game_id) JOIN players p USING (player_id)
		WHERE g.cge_session IS NOT NULL OR g.date >= $1 ORDER BY g.game_id, s.seat`, cgeFirstDay)
	if err != nil {
		return CGEPlan{}, fmt.Errorf("reading our games: %w", err)
	}
	var seats []ourSeatRow
	for rows.Next() {
		var r ourSeatRow
		if err := rows.Scan(&r.game.ID, &r.game.Session, &r.game.Series, &r.game.ShareCode, &r.seat.Seat, &r.seat.Name, &r.seat.Account, &r.seat.Score); err != nil {
			return CGEPlan{}, fmt.Errorf("reading our games: %w", err)
		}
		seats = append(seats, r)
	}
	if err := rows.Err(); err != nil {
		return CGEPlan{}, fmt.Errorf("reading our games: %w", err)
	}
	plan.Ours = groupOurs(seats)
	plan.Matching = cgeextract.Match(plan.Games, plan.Ours, plan.Names, plan.Series, confirmed)
	if err := planRemoved(ctx, pool, x, here, &plan); err != nil {
		return CGEPlan{}, fmt.Errorf("reading the games CGE removed: %w", err)
	}
	return plan, nil
}

// completeGames gives each game the delivery holds fewer seats of than it has the others from ours, as an earlier
// load recorded them, but a seat the delivery removes. A game we do not hold is left out, counted in Partial.
func completeGames(ctx context.Context, pool *pgxpool.Pool, x cgeextract.Extract, plan *CGEPlan) error {
	var partial []int
	for _, g := range plan.Games {
		if len(g.Seats) < g.PlayersInGame {
			partial = append(partial, g.SessionID)
		}
	}
	if len(partial) == 0 {
		return nil
	}
	removed := map[[2]int]bool{}
	for _, s := range x.Removed {
		removed[[2]int{s.SessionID, s.PlayerID}] = true
	}
	rows, err := pool.Query(ctx, `
		SELECT g.cge_session, s.cge_user, coalesce(a.name, ''), coalesce(s.starting_position, 0), coalesce(s.outcome, ''),
		       s.cge_standing, s.cge_score
		FROM games g JOIN seats s USING (game_id) LEFT JOIN player_accounts a USING (cge_user)
		WHERE g.cge_session = ANY($1) AND s.cge_user IS NOT NULL ORDER BY g.cge_session, s.seat`, partial)
	if err != nil {
		return err
	}
	held := map[int][]cgeextract.Seat{}
	var session int
	var s cgeextract.Seat
	if _, err := pgx.ForEachRow(rows, []any{&session, &s.PlayerID, &s.PlayerName, &s.StartingPosition, &s.FinishStatus,
		&s.Standing, &s.Score}, func() error {
		h := s
		if s.Standing != nil {
			standing := *s.Standing
			h.Standing = &standing
		}
		if s.Score != nil {
			score := *s.Score
			h.Score = &score
		}
		held[session] = append(held[session], h)
		return nil
	}); err != nil {
		return err
	}
	plan.Games, plan.Partial = completeFromHeld(plan.Games, held, removed)
	return nil
}

// planRemoved finds our games the changes file removes: of a session it removes and has no row of, not of a season
// run on this site (here), matched to none of the extract's games, and not changed in admin. With a full extract it
// lists in Missing our games of a tournament it holds that it lacks, which are kept.
func planRemoved(ctx context.Context, pool *pgxpool.Pool, x cgeextract.Extract, here []int, plan *CGEPlan) error {
	present, removed, gone := removedSessions(x)
	plan.SeatsGone = append(plan.SeatsGone, gone...)
	tournaments := slices.Collect(maps.Keys(x.Tournaments))
	if !x.Full {
		tournaments = []int{}
	}
	rows, err := pool.Query(ctx, `
		SELECT g.game_id, g.state = 'played', g.cge_session = ANY($2), `+changedInAdmin("g.game_id")+` FROM games g
		JOIN groups gr USING (group_id) JOIN stages st USING (stage_id) JOIN tournaments t USING (tournament_id)
		WHERE g.cge_session IS NOT NULL AND NOT t.run_here AND NOT coalesce(gr.cge_tournament, st.cge_tournament) = ANY($4)
		  AND (g.cge_session = ANY($2) OR coalesce(gr.cge_tournament, st.cge_tournament) = ANY($3))
		  AND NOT EXISTS (SELECT FROM unnest($1::int[]) AS s(id) WHERE s.id = g.cge_session)
		ORDER BY g.game_id`, slices.Collect(maps.Keys(present)), append([]int{}, slices.Collect(maps.Keys(removed))...),
		tournaments, here)
	if err != nil {
		return err
	}
	states, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ourGameState, error) {
		var g ourGameState
		return g, row.Scan(&g.id, &g.played, &g.gone, &g.changed)
	})
	if err != nil {
		return err
	}
	plan.Removed, plan.RemovedPlayed, plan.Missing = classifyOurs(states, plan.Matching.Matched)
	if len(plan.Removed) == 0 {
		return nil
	}
	rows, err = pool.Query(ctx, `
		SELECT coalesce(gr.cge_tournament, st.cge_tournament) FROM games g
		JOIN groups gr USING (group_id) JOIN stages st USING (stage_id)
		WHERE coalesce(gr.cge_tournament, st.cge_tournament) IN (
			SELECT coalesce(gr2.cge_tournament, st2.cge_tournament) FROM games g2
			JOIN groups gr2 USING (group_id) JOIN stages st2 USING (stage_id) WHERE g2.game_id = ANY($1))
		GROUP BY 1 HAVING bool_and(g.game_id = ANY($1)) ORDER BY 1`, plan.Removed)
	if err != nil {
		return err
	}
	plan.TournamentsEmptied, err = pgx.CollectRows(rows, pgx.RowTo[int])
	return err
}

// splitRunHere returns games without those of a CGE tournament in here (linked to a season run on this site), and
// how many it left out.
func splitRunHere(games []cgeextract.Game, here []int) ([]cgeextract.Game, int) {
	var kept []cgeextract.Game
	left := 0
	for _, g := range games {
		if slices.Contains(here, g.TournamentID) {
			left++
			continue
		}
		kept = append(kept, g)
	}
	return kept, left
}

// addName records that account went by name, under the name in lower case, once.
func addName(names map[string][]int, name string, account int) {
	k := strings.ToLower(name)
	if !slices.Contains(names[k], account) {
		names[k] = append(names[k], account)
	}
}

// ourSeatRow is one seat of one of our games, as read with its game.
type ourSeatRow struct {
	game cgeextract.OurGame
	seat cgeextract.OurSeat
}

// groupOurs returns our games from their seats, read game by game.
func groupOurs(rows []ourSeatRow) []cgeextract.OurGame {
	var ours []cgeextract.OurGame
	for _, r := range rows {
		if n := len(ours); n == 0 || ours[n-1].ID != r.game.ID {
			ours = append(ours, r.game)
		}
		ours[len(ours)-1].Seats = append(ours[len(ours)-1].Seats, r.seat)
	}
	return ours
}

// completeFromHeld gives each game the delivery holds fewer seats of than it has the seats held for its session, as
// an earlier load recorded them, but a seat removed (by session and account) or a player it already seats. A
// partial game with none held is left out and counted.
func completeFromHeld(games []cgeextract.Game, held map[int][]cgeextract.Seat, removed map[[2]int]bool) ([]cgeextract.Game, int) {
	var out []cgeextract.Game
	partial := 0
	for _, g := range games {
		if len(g.Seats) < g.PlayersInGame {
			if len(held[g.SessionID]) == 0 {
				partial++
				continue
			}
			for _, h := range held[g.SessionID] {
				if removed[[2]int{g.SessionID, h.PlayerID}] || slices.ContainsFunc(g.Seats, func(p cgeextract.Seat) bool { return p.PlayerID == h.PlayerID }) {
					continue
				}
				c := g.Seats[0]
				c.PlayerID, c.PlayerName, c.Banned, c.StartingPosition = h.PlayerID, h.PlayerName, false, h.StartingPosition
				c.Standing, c.Score, c.FinishStatus = h.Standing, h.Score, h.FinishStatus
				g.Seats = append(g.Seats, c)
			}
		}
		out = append(out, g)
	}
	return out, partial
}

// removedSessions returns the sessions the delivery holds seats of, those it removes and holds none of, and the
// seats it removes from a session it still holds, by session and account (none for a seat with no player).
func removedSessions(x cgeextract.Extract) (present, removed map[int]bool, gone [][2]int) {
	present, removed = map[int]bool{}, map[int]bool{}
	for _, s := range x.Seats {
		present[s.SessionID] = true
	}
	for _, s := range x.Removed {
		if !present[s.SessionID] {
			removed[s.SessionID] = true
		} else if s.PlayerID != 0 {
			gone = append(gone, [2]int{s.SessionID, s.PlayerID})
		}
	}
	return present, removed, gone
}

// ourGameState is one of our games a delivery may remove: whether it was played, whether the delivery removed its
// session (else lacks it), and whether admin changed it.
type ourGameState struct {
	id                    int64
	played, gone, changed bool
}

// classifyOurs sorts games: one matched to the extract or changed in admin is kept; one whose session was removed
// is removed (counting the played); the rest are missing from the extract, and kept.
func classifyOurs(games []ourGameState, matched map[int64]int) (removed []int64, removedPlayed int, missing []int64) {
	for _, g := range games {
		switch _, ok := matched[g.id]; {
		case ok, g.changed:
		case g.gone:
			removed = append(removed, g.id)
			if g.played {
				removedPlayed++
			}
		default:
			missing = append(missing, g.id)
		}
	}
	return removed, removedPlayed, missing
}
