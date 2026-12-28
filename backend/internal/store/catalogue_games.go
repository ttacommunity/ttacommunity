package store

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// catalogueGamesPage is how many games one page of a tournament's games holds.
const catalogueGamesPage = 50

// CatalogueGamesFilter narrows a tournament's games. Empty fields do not
// narrow; Player keeps games with that player (any case), Coded games with a
// replay code, State games in that state. Page counts from 1; Game, when
// the filter keeps that game, picks the page holding it instead.
type CatalogueGamesFilter struct {
	Season, Stage, Group string
	Player               string
	Coded                bool
	State                string
	Page                 int
	Game                 int64
}

// GameSeat is one player of a game. Outcome is CGE's (finished, resigned,
// timed_out), or "" where the game's seats are not known.
type GameSeat struct {
	Name    string
	Score   float64
	Outcome string
}

// CatalogueGame is one game of a tournament, where it sits and how it went.
// Game is 0 and Group "" when the game's name does not say.
type CatalogueGame struct {
	ID                   int64
	Date                 time.Time
	Season, Stage, Group string
	Game                 int
	// CGEName is CGE's name for the game where the group's numbers are not CGE's (see cgeNames), else "".
	CGEName string
	State   string
	Code    string
	Seats   []GameSeat
	// Rated is whether the game counts towards ratings: played, in a rated tournament, season and player count.
	Rated bool
	// Videos counts the Movies videos that show the game.
	Videos int
	// Ruling is the organisers' ruling on the game, or nil.
	Ruling *GameRuling
}

// GameRuling is why the organisers ruled on a game, and the tournament points of each of its seats, in their order.
type GameRuling struct {
	Reason string
	Points []float64
}

// CatalogueGames is one page of a tournament's games. Total counts every game
// the filter keeps, and Coded those of them with a replay code, the Coded
// filter aside. Groups lists the groups of the chosen season (and stage), or
// is nil when no season is chosen.
type CatalogueGames struct {
	Total, Coded, Page, Pages int
	Groups                    []string
	Games                     []CatalogueGame
}

// shownGames is every placed game of a shown tournament (rated or made
// visible), never-played ones included, with its season and stage. It reads
// no seats' arrays, so that only a page's own games pay for game_lines.
const shownGames = `
	SELECT g.game_id AS match_id, g.date, s.label AS season, st.label AS stage, gr.name AS group_label,
	       coalesce(g.game_number, 0) AS game, g.state, coalesce(g.share_code, '') AS code,
	       g.state = 'played' AND s.rated
	         AND EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = t.series_id) AS rateable,
	       t.rated_player_counts
	FROM series t
	JOIN tournaments s ON s.series_id = t.series_id
	JOIN stages st ON st.tournament_id = s.tournament_id
	JOIN groups gr ON gr.stage_id = st.stage_id
	JOIN games g ON g.group_id = gr.group_id
	WHERE t.slug = $1
	  AND (t.visible OR EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = t.series_id))
	  AND ($2 = '' OR s.label = $2) AND ($3 = '' OR st.label = $3)
	  AND ($4 = '' OR EXISTS (SELECT 1 FROM seats x JOIN players p ON p.player_id = x.player_id
	                          WHERE x.game_id = g.game_id AND lower(p.name) = lower($4)))`

// gamesOrder is the order a tournament's games are listed in, newest first, over shownGames' columns as g.
const gamesOrder = "g.date DESC, g.season, g.stage, g.group_label, g.game DESC, g.match_id DESC"

// CatalogueGames returns one page of a shown tournament's games, newest
// first, for a published run. A page past the last gives the last. A
// tournament without placed games, or hidden, is ErrTournamentNotFound.
func (r *RatingsReader) CatalogueGames(ctx context.Context, run int64, slug string, f CatalogueGamesFilter) (CatalogueGames, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return CatalogueGames{}, err
	}
	fail := func(what string, err error) (CatalogueGames, error) {
		return CatalogueGames{}, fmt.Errorf("reading %s's %s: %w", slug, what, err)
	}
	var shown bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (`+shownGames+`)`, slug, "", "", "").Scan(&shown); err != nil {
		return fail("games", err)
	}
	if !shown {
		return CatalogueGames{}, ErrTournamentNotFound
	}

	got := CatalogueGames{Games: []CatalogueGame{}}
	if f.Season != "" {
		rows, err := r.pool.Query(ctx, `SELECT DISTINCT group_label FROM (`+shownGames+`) g WHERE group_label <> ''`, slug, f.Season, f.Stage, f.Player)
		if err != nil {
			return fail("groups", err)
		}
		if got.Groups, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return fail("groups", err)
		}
		slices.SortFunc(got.Groups, groupOrder)
	}

	if err := r.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE NOT $6 OR code <> ''), count(*) FILTER (WHERE code <> '')
		FROM (`+shownGames+`) g WHERE ($5 = '' OR group_label = $5) AND ($7 = '' OR state = $7)`,
		slug, f.Season, f.Stage, f.Player, f.Group, f.Coded, f.State).Scan(&got.Total, &got.Coded); err != nil {
		return fail("game count", err)
	}
	got.Page, got.Pages = pageOfSize(got.Total, f.Page, catalogueGamesPage)
	if f.Game != 0 {
		err := r.pool.QueryRow(ctx, `
			SELECT (n - 1) / $9 + 1 FROM (
			    SELECT g.match_id, row_number() OVER (ORDER BY `+gamesOrder+`) AS n
			    FROM (`+shownGames+`) g
			    WHERE ($5 = '' OR g.group_label = $5) AND (NOT $6 OR g.code <> '') AND ($7 = '' OR g.state = $7)) o
			WHERE match_id = $8`,
			slug, f.Season, f.Stage, f.Player, f.Group, f.Coded, f.State, f.Game, catalogueGamesPage).Scan(&got.Page)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fail("game's page", err)
		}
	}

	// The id array lets Postgres read game_lines by key for the page's games, instead of scanning every game.
	rows, err := r.pool.Query(ctx, `
		WITH page AS (
		    SELECT * FROM (`+shownGames+`) g
		    WHERE ($5 = '' OR g.group_label = $5) AND (NOT $6 OR g.code <> '') AND ($9 = '' OR g.state = $9)
		    ORDER BY `+gamesOrder+`
		    LIMIT $7 OFFSET $8)
		SELECT g.match_id, g.date, g.season, g.stage, g.group_label, g.game, g.state, g.code,
		       g.rateable AND m.player_count = ANY(g.rated_player_counts) AS rated,
		       m.players, m.cultures, m.places, m.outcomes, m.game_points, r.reason,
		       (SELECT count(*) FROM video_tagging vt JOIN videos v ON v.video_id = vt.video_id
		        WHERE vt.game_id = g.match_id AND coalesce(v.tta_override, v.is_tta))::int AS videos
		FROM page g
		JOIN game_lines m ON m.game_id = g.match_id
		LEFT JOIN game_rulings r ON r.game_id = g.match_id
		WHERE m.game_id = ANY(ARRAY(SELECT match_id FROM page))
		ORDER BY `+gamesOrder,
		slug, f.Season, f.Stage, f.Player, f.Group, f.Coded, catalogueGamesPage, (got.Page-1)*catalogueGamesPage, f.State)
	if err != nil {
		return fail("games", err)
	}
	got.Games, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (CatalogueGame, error) {
		var g CatalogueGame
		var names []string
		var cultures []float64
		var places []int16
		var outcomes []*string
		var points []*float64
		var ruling *string
		err := row.Scan(&g.ID, &g.Date, &g.Season, &g.Stage, &g.Group, &g.Game, &g.State, &g.Code, &g.Rated,
			&names, &cultures, &places, &outcomes, &points, &ruling, &g.Videos)
		g.Seats = byPlace(names, cultures, places, outcomes)
		if ruling != nil {
			g.Ruling = &GameRuling{Reason: *ruling, Points: pointsByPlace(points, places)}
		}
		return g, err
	})
	if err != nil {
		return fail("games", err)
	}
	ids := make([]int64, len(got.Games))
	for i, g := range got.Games {
		ids[i] = g.ID
	}
	names, err := cgeNames(ctx, r.pool, ids)
	if err != nil {
		return fail("games' names", err)
	}
	for i := range got.Games {
		got.Games[i].CGEName = names[got.Games[i].ID]
	}
	if err := r.maskNames(ctx, seatNamesOf(got.Games)); err != nil {
		return fail("hidden players", err)
	}
	return got, nil
}

// groupRanks orders divisions as CGE lists them: leagues' tiers, Royal
// League's ranks, then a bracket's upper half before its lower.
var groupRanks = []string{
	"Grandmaster", "Master", "Diamond", "Platinum", "Gold", "Silver", "Bronze", "Wood",
	"Emperor", "King", "Prince", "Duke", "Marquess", "Count", "Viscount", "Baron", "Knight",
	"Upper", "Lower",
}

var bestOf = regexp.MustCompile(`^Best (?:of )?`)

// groupOrder orders group labels by division rank, a rank's tiebreak group
// ("Best Duke") after its groups, then naturally; unranked labels come last.
func groupOrder(a, b string) int {
	key := func(s string) (rank, best int, rest string) {
		rest = bestOf.ReplaceAllString(s, "")
		best = len(s) - len(rest)
		first, _, _ := strings.Cut(rest, " ")
		rank = slices.Index(groupRanks, strings.TrimSuffix(first, ","))
		if rank < 0 {
			rank = len(groupRanks)
		}
		return rank, min(best, 1), rest
	}
	ra, ba, sa := key(a)
	rb, bb, sb := key(b)
	return cmp.Or(cmp.Compare(ra, rb), cmp.Compare(ba, bb), naturally(sa, sb))
}

var digits = regexp.MustCompile(`\d+|\D+`)

// naturally orders labels with their numbers as numbers: "Bronze 2" before "Bronze 10".
func naturally(a, b string) int {
	pa, pb := digits.FindAllString(a, -1), digits.FindAllString(b, -1)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, errA := strconv.Atoi(pa[i])
		nb, errB := strconv.Atoi(pb[i])
		if errA == nil && errB == nil {
			if c := cmp.Compare(na, nb); c != 0 {
				return c
			}
			continue
		}
		if c := cmp.Compare(pa[i], pb[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(pa), len(pb))
}

// byPlace returns a game's seats from its seat-ordered arrays, best place first, a tie in seat order.
// An outcome not recorded is "".
func byPlace(names []string, cultures []float64, places []int16, outcomes []*string) []GameSeat {
	seats := make([]GameSeat, 0, len(names))
	for _, i := range placeOrder(places) {
		seat := GameSeat{Name: names[i], Score: cultures[i]}
		if i < len(outcomes) && outcomes[i] != nil {
			seat.Outcome = *outcomes[i]
		}
		seats = append(seats, seat)
	}
	return seats
}

// placeOrder returns the seats' indexes, best place first, a tie in seat order.
func placeOrder(places []int16) []int {
	order := make([]int, len(places))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(places[a], places[b]) })
	return order
}

// pointsByPlace returns a ruled game's points in the order byPlace gives its seats.
func pointsByPlace(points []*float64, places []int16) []float64 {
	out := make([]float64, 0, len(points))
	for _, i := range placeOrder(places) {
		if points[i] != nil {
			out = append(out, *points[i])
		}
	}
	return out
}

// seatNamesOf points at each seat's name in games, so masking the names changes the seats.
func seatNamesOf(games []CatalogueGame) []*string {
	var names []*string
	for i := range games {
		for j := range games[i].Seats {
			names = append(names, &games[i].Seats[j].Name)
		}
	}
	return names
}
