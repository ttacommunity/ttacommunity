// A player's page: their details and ratings in a run, their rating history, and their games a page at a time.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrPlayerNotFound is a name no player has, or one only a case-insensitive
// match would find and more than one player does.
var ErrPlayerNotFound = errors.New("no player has this name")

// PlayerPageModels are the models the player page shows: the ones the engine computes, Glicko-D continuous and
// with a season reset, and standard Glicko-2.
var PlayerPageModels = []string{"glicko2_daneo", "glicko2_daneo_softer", "glicko2_std"}

// gamesPerPage is how many games one page of a player's games holds.
const gamesPerPage = 30

// Player is one player's details and ratings in a run.
type Player struct {
	ID         int64
	Name       string
	Country    *string
	Title      *Title
	Peak       *Peak
	Badges     []ExtraBadge
	HasVideos  bool
	LastPlayed *time.Time
	NewestGame *time.Time
	Games      map[int]int
	Ratings    []PlayerRating
	// ListDay is the last day of the run's monthly list, nil for a run that kept none.
	ListDay *time.Time
}

// PlayerListFigures are a player's figures in the run's monthly list, with their rank on it among the
// players the default leaderboard shows (nil when they are not one of them).
type PlayerListFigures struct {
	Rating, RD, CRating float64
	Rank                *int
}

// PlayerRating is a player's rating in one model and format.
type PlayerRating struct {
	Model     string
	Format    int
	Rank      *int
	Rating    float64
	RD        float64
	CRating   float64
	Opponents int
	WinRate   float64
	// List is nil for a player first rated since the list closed, and in a run that kept none.
	List *PlayerListFigures
}

// HistoryPoint is a player's rating at the end of one period in one model.
type HistoryPoint struct {
	Model   string
	Date    time.Time
	Rating  float64
	CRating float64
}

// Seat is one player's culture in a game.
type Seat struct {
	Name  string
	Score float64
}

// PlayerMatch is one game, its seats in the order they were recorded.
type PlayerMatch struct {
	ID          int64
	Tournament  string
	Date        time.Time
	PlayerCount int
	ReplayCode  *string
	Seats       []Seat
	Rated       bool
	CardsLogged bool
	Place       GamePlace
}

// MatchPage is one page of a player's games.
type MatchPage struct {
	Page, Pages, Total int
	Matches            []PlayerMatch
}

// Rated is a rating and its deviation.
type Rated struct {
	Rating, RD float64
}

// PlayerAt is a player's name and month (in "YYYY-MM" format).
type PlayerAt struct {
	Name  string
	Month string
}

// playerRunGames selects each game run $1 rated for the player with id $2, once, with its date and format as the
// run took them. A run's own rows are read, not the games: they are few pages, and one game edited after the run
// keeps what the run rated until the next.
const playerRunGames = `
	SELECT match_id, date, player_count FROM pairwise_matches WHERE run_id = $1 AND player_a = $2
	UNION
	SELECT match_id, date, player_count FROM pairwise_matches WHERE run_id = $1 AND player_b = $2`

// notRatedGames selects, from game ids in a CTE named mine, the finished games run $1 did not rate,
// with their date, format and false for rated.
const notRatedGames = `
	SELECT g.game_id, g.date, (SELECT count(*) FROM seats o WHERE o.game_id = g.game_id)::smallint, false
	FROM mine JOIN games g ON g.game_id = mine.game_id AND g.state = 'played'
	WHERE NOT EXISTS (SELECT 1 FROM pairwise_matches p WHERE p.run_id = $1 AND p.match_id = g.game_id)`

// namedPlayer is a player a page asks for: their id, and their name now.
type namedPlayer struct {
	ID   int64
	Name string
}

// resolve returns the player asked names in a published run: the exact
// name, else the only one equal to it ignoring case; with neither, the player
// who went by it most recently (player_names), ignoring case. Players with deleted or
// banned CGE accounts are not resolved.
func (r *RatingsReader) resolve(ctx context.Context, run int64, asked string) (namedPlayer, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return namedPlayer{}, err
	}
	rows, err := r.pool.Query(ctx, "SELECT p.player_id, p.name FROM players p WHERE lower(p.name) = lower($1) AND "+notHiddenPlayer, asked)
	if err != nil {
		return namedPlayer{}, fmt.Errorf("looking up a player: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[namedPlayer])
	if err != nil {
		return namedPlayer{}, fmt.Errorf("looking up a player: %w", err)
	}
	if p, ok, err := pickByCase(found, asked); ok || err != nil {
		return p, err
	}
	var p namedPlayer
	err = r.pool.QueryRow(ctx, `
		SELECT p.player_id, p.name FROM player_names n JOIN players p USING (player_id)
		WHERE lower(n.name) = lower($1) AND `+notHiddenPlayer+`
		ORDER BY n.last_seen DESC, p.player_id LIMIT 1`, asked).Scan(&p.ID, &p.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return namedPlayer{}, ErrPlayerNotFound
	}
	if err != nil {
		return namedPlayer{}, fmt.Errorf("looking up a player's old name: %w", err)
	}
	return p, nil
}

// Player returns a player's details, games per format (0 is all) and ratings
// in PlayerPageModels, in a published run.
func (r *RatingsReader) Player(ctx context.Context, run int64, asked string) (Player, error) {
	return r.PlayerIn(ctx, run, asked, PlayerPageModels)
}

// PlayerIn is Player with ratings in models alone.
func (r *RatingsReader) PlayerIn(ctx context.Context, run int64, asked string, models []string) (Player, error) {
	who, err := r.resolve(ctx, run, asked)
	if err != nil {
		return Player{}, err
	}
	name := who.Name
	p := Player{ID: who.ID, Name: name}

	var title, reason, peak *string
	var count, peakYear *int
	err = r.pool.QueryRow(ctx, `
		SELECT m.country_code, t.title, t.title_count, t.badge_reason, k.peak_title, k.peak_year,
			(SELECT max(date) FROM pairwise_matches WHERE run_id = $1), `+hasVideos+`
		FROM players p
		LEFT JOIN members m ON m.player_id = p.player_id
		LEFT JOIN player_titles t ON t.run_id = $1 AND t.player_id = p.player_id
		LEFT JOIN player_peak_titles k ON k.run_id = $1 AND k.player_id = p.player_id
		WHERE p.player_id = $2`, run, who.ID).Scan(&p.Country, &title, &count, &reason, &peak, &peakYear, &p.NewestGame, &p.HasVideos)
	if err != nil {
		return Player{}, fmt.Errorf("reading a player in run %d: %w", run, err)
	}
	p.Title, p.Peak = titleAndPeak(title, count, reason, peak, peakYear)
	badges, err := r.badgesByPlayer(ctx, []string{name})
	if err != nil {
		return Player{}, err
	}
	p.Badges = badges[name]

	rows, err := r.pool.Query(ctx, `
		SELECT player_count, count(*), max(date) FROM (`+playerRunGames+`) mine
		GROUP BY player_count`, run, who.ID)
	if err != nil {
		return Player{}, fmt.Errorf("counting a player's games in run %d: %w", run, err)
	}
	counts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (formatGames, error) {
		var c formatGames
		return c, row.Scan(&c.format, &c.games, &c.last)
	})
	if err != nil {
		return Player{}, fmt.Errorf("counting a player's games in run %d: %w", run, err)
	}
	p.Games, p.LastPlayed = gameTotals(counts)

	rows, err = r.pool.Query(ctx, `
WITH run_info AS (
			SELECT coalesce(
				(SELECT last_game FROM rating_runs WHERE run_id = $1),
				(SELECT max(date) FROM pairwise_matches WHERE run_id = $1),
				'2025-05-31'::date
			) - interval '1 year' AS cutoff
		), list_info AS (
			SELECT (date_trunc('month', started_at AT TIME ZONE 'UTC'))::date - 1 - interval '1 year' AS cutoff
			FROM rating_runs WHERE run_id = $1
		)
		SELECT
			r.model_type,
			r.player_count,
			CASE
				WHEN r.opponents_count >= 30 AND r.last_played > info.cutoff
				THEN ((
					SELECT count(*) + 1
					FROM player_ratings o
					JOIN players p ON p.player_id = o.player_id
					WHERE o.run_id = r.run_id
					  AND o.model_type = r.model_type
					  AND o.player_count = r.player_count
					  AND o.opponents_count >= 30
					  AND o.last_played > info.cutoff
					  AND `+notHiddenPlayer+`
					  AND (o.c_rating > r.c_rating OR (o.c_rating = r.c_rating AND p.name < p_self.name))
				))::int
				ELSE NULL
			END AS rank,
			r.rating, r.rd, r.c_rating, r.opponents_count, r.win_rate,
			w.rating, w.rd, w.c_rating,
			CASE
				WHEN w.player_id IS NOT NULL AND r.opponents_count >= 30 AND r.last_played > li.cutoff
				THEN ((
					SELECT count(*) + 1
					FROM rating_windows ow
					JOIN player_ratings o ON o.run_id = ow.run_id AND o.model_type = ow.model_type
						AND o.player_count = ow.player_count AND o.player_id = ow.player_id
					JOIN players p ON p.player_id = o.player_id
					WHERE ow.run_id = r.run_id
					  AND ow.model_type = r.model_type
					  AND ow.player_count = r.player_count
					  AND ow.delta_window = 'list'
					  AND o.opponents_count >= 30
					  AND o.last_played > li.cutoff
					  AND `+notHiddenPlayer+`
					  AND (ow.c_rating > w.c_rating OR (ow.c_rating = w.c_rating AND p.name < p_self.name))
				))::int
				ELSE NULL
			END AS list_rank
		FROM player_ratings r
		JOIN players p_self ON p_self.player_id = r.player_id
		LEFT JOIN rating_windows w ON w.run_id = r.run_id AND w.model_type = r.model_type
			AND w.player_count = r.player_count AND w.delta_window = 'list' AND w.player_id = r.player_id,
			run_info info, list_info li
		WHERE r.run_id = $1 AND r.player_id = $2 AND r.model_type = ANY($3)
		ORDER BY r.model_type, r.player_count`, run, who.ID, models)
	if err != nil {
		return Player{}, fmt.Errorf("reading a player's ratings in run %d: %w", run, err)
	}
	p.Ratings, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (PlayerRating, error) {
		var pr PlayerRating
		var rating, rd, c *float64
		var rank *int
		err := row.Scan(&pr.Model, &pr.Format, &pr.Rank, &pr.Rating, &pr.RD, &pr.CRating, &pr.Opponents, &pr.WinRate, &rating, &rd, &c, &rank)
		if rating != nil {
			pr.List = &PlayerListFigures{Rating: *rating, RD: *rd, CRating: *c, Rank: rank}
		}
		return pr, err
	})
	if err != nil {
		return Player{}, fmt.Errorf("reading a player's ratings in run %d: %w", run, err)
	}
	if p.ListDay, err = r.RunListDay(ctx, run); err != nil {
		return Player{}, err
	}
	return p, nil
}

// PlayerHistory returns the stored name and a player's rating after each
// period in PlayerPageModels for one format, by model, oldest first.
func (r *RatingsReader) PlayerHistory(ctx context.Context, run int64, asked string, format int) (string, []HistoryPoint, error) {
	who, err := r.resolve(ctx, run, asked)
	if err != nil {
		return "", nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT model_type, period_date, rating, c_rating
		FROM rating_history
		WHERE run_id = $1 AND player_id = $2 AND player_count = $3 AND model_type = ANY($4)
		ORDER BY model_type, period_date`, run, who.ID, format, PlayerPageModels)
	if err != nil {
		return "", nil, fmt.Errorf("reading a player's history in run %d: %w", run, err)
	}
	points, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (HistoryPoint, error) {
		var h HistoryPoint
		err := row.Scan(&h.Model, &h.Date, &h.Rating, &h.CRating)
		return h, err
	})
	if err != nil {
		return "", nil, fmt.Errorf("reading a player's history in run %d: %w", run, err)
	}
	return who.Name, points, nil
}

// MonthEnd is a player's rating at the end of a month (in "YYYY-MM" format).
type MonthEnd struct {
	Month  string
	Rating float64
}

// summaryMonths is how many months' ends MonthEnds returns.
const summaryMonths = 12

// MonthEnds returns a player's rating in a run's model and format at the end of each of the twelve months to the
// one through falls in, oldest first, from the latest period on or before each month's last day; months before
// they were first rated are left out.
func (r *RatingsReader) MonthEnds(ctx context.Context, run, player int64, model string, format int, through time.Time) ([]MonthEnd, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT to_char(m.start, 'YYYY-MM'), h.rating
		FROM generate_series(date_trunc('month', $5::date) - make_interval(months => $6 - 1), date_trunc('month', $5::date),
			interval '1 month') AS m(start)
		JOIN LATERAL (
			SELECT rating FROM rating_history
			WHERE run_id = $1 AND player_id = $2 AND player_count = $4 AND model_type = $3
			  AND period_date < m.start + interval '1 month'
			ORDER BY period_date DESC LIMIT 1
		) h ON true
		ORDER BY m.start`, run, player, model, format, through, summaryMonths)
	if err != nil {
		return nil, fmt.Errorf("reading a player's months in run %d: %w", run, err)
	}
	months, err := pgx.CollectRows(rows, pgx.RowToStructByPos[MonthEnd])
	if err != nil {
		return nil, fmt.Errorf("reading a player's months in run %d: %w", run, err)
	}
	return months, nil
}

// PlayerMatches returns the stored name and one page of the games for a
// player in a format (0 is all), newest first; rated and unrated choose which
// games count. If cardID is non-empty, only games where this player held that
// leader or wonder are returned. A page past the last gives the last. Seats
// keep their stored names, for rating estimates: the caller masks the
// HiddenNames before answering.
func (r *RatingsReader) PlayerMatches(ctx context.Context, run int64, asked string, format, page int, rated, unrated bool, cardID string) (string, MatchPage, error) {
	who, err := r.resolve(ctx, run, asked)
	if err != nil {
		return "", MatchPage{}, err
	}
	if !rated && !unrated {
		return who.Name, MatchPage{Page: 1, Pages: 1}, nil
	}
	ratedSQL := `SELECT match_id, date, player_count, true FROM (` + playerRunGames + `) rated`
	var games string
	switch {
	case rated && !unrated:
		games = ratedSQL
	case rated && unrated:
		games = `WITH mine AS (SELECT game_id FROM seats WHERE player_id = $2) ` + ratedSQL + ` UNION ALL ` + notRatedGames
	case !rated && unrated:
		games = `WITH mine AS (SELECT game_id FROM seats WHERE player_id = $2) ` + notRatedGames
	}
	mine := `(` + games + `) all_games (match_id, date, player_count, rated) WHERE ($3 = 0 OR player_count = $3)`
	countArgs := []any{run, who.ID, format}
	pageArgs := []any{run, who.ID, format, gamesPerPage}
	if cardID != "" {
		mine += ` AND EXISTS (SELECT 1 FROM seats ms JOIN game_seat_cards gsc ON gsc.game_id = ms.game_id AND gsc.seat = ms.seat WHERE ms.game_id = all_games.match_id AND ms.player_id = $2 AND ($4 = ANY(gsc.leaders) OR $4 = ANY(gsc.wonders)))`
		countArgs = append(countArgs, cardID)
		// Rewrite placeholder for paged query where $4 is LIMIT and $5 is OFFSET.
	}
	var mp MatchPage
	err = r.pool.QueryRow(ctx, `SELECT count(*) FROM `+mine, countArgs...).Scan(&mp.Total)
	if err != nil {
		return "", MatchPage{}, fmt.Errorf("counting a player's games in run %d: %w", run, err)
	}
	mp.Page, mp.Pages = pageOf(mp.Total, page)

	pageMine := `(` + games + `) all_games (match_id, date, player_count, rated) WHERE ($3 = 0 OR player_count = $3)`
	pageArgs = append(pageArgs, (mp.Page-1)*gamesPerPage)
	if cardID != "" {
		pageMine += ` AND EXISTS (SELECT 1 FROM seats ms JOIN game_seat_cards gsc ON gsc.game_id = ms.game_id AND gsc.seat = ms.seat WHERE ms.game_id = all_games.match_id AND ms.player_id = $2 AND ($6 = ANY(gsc.leaders) OR $6 = ANY(gsc.wonders)))`
		pageArgs = append(pageArgs, cardID)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT match_id, date, player_count, rated FROM `+pageMine+`
		ORDER BY date DESC, match_id DESC
		LIMIT $4 OFFSET $5`, pageArgs...)
	if err != nil {
		return "", MatchPage{}, fmt.Errorf("paging a player's games in run %d: %w", run, err)
	}
	mp.Matches, err = r.gamesAsListed(ctx, rows)
	if err != nil {
		return "", MatchPage{}, fmt.Errorf("reading a player's games in run %d: %w", run, err)
	}
	return who.Name, mp, nil
}

// gamesAsListed reads rows of games (id, date, format, rated) and returns those games in their order, with
// their tournament, replay code and seats, and the rows' date, format and rated.
func (r *RatingsReader) gamesAsListed(ctx context.Context, rows pgx.Rows) ([]PlayerMatch, error) {
	rated, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (PlayerMatch, error) {
		var m PlayerMatch
		return m, row.Scan(&m.ID, &m.Date, &m.PlayerCount, &m.Rated)
	})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(rated))
	for i, m := range rated {
		ids[i] = m.ID
	}
	lines, err := r.pool.Query(ctx, `
		SELECT m.game_id, m.name, m.date, m.player_count, m.share_code, m.players, m.cultures,
		       EXISTS (SELECT 1 FROM game_seat_cards gsc WHERE gsc.game_id = m.game_id)
		FROM game_lines m WHERE m.game_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	games, err := pgx.CollectRows(lines, scanMatch)
	if err != nil {
		return nil, err
	}
	places, err := r.gamePlaces(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range games {
		games[i].Place = places[games[i].ID]
	}
	return inListedOrder(rated, games), nil
}

// scanMatch reads a game and its seats, in the order they were recorded.
func scanMatch(row pgx.CollectableRow) (PlayerMatch, error) {
	var m PlayerMatch
	var names []string
	var cultures []float64
	err := row.Scan(&m.ID, &m.Tournament, &m.Date, &m.PlayerCount, &m.ReplayCode, &names, &cultures, &m.CardsLogged)
	for i := range names {
		m.Seats = append(m.Seats, Seat{Name: names[i], Score: cultures[i]})
	}
	return m, err
}

// RatingsOf returns the ratings of the named players who have one in a published run's
// model and format. An unknown or unpublished run is ErrRunNotFound.
func (r *RatingsReader) RatingsOf(ctx context.Context, run int64, model string, format int, names []string) (map[string]Rated, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT p.name, r.rating, r.rd FROM player_ratings r JOIN players p USING (player_id)
		WHERE r.run_id = $1 AND r.model_type = $2 AND r.player_count = $3 AND p.name = ANY($4)`,
		run, model, format, names)
	if err != nil {
		return nil, fmt.Errorf("reading ratings in run %d: %w", run, err)
	}
	got := map[string]Rated{}
	for rows.Next() {
		var n string
		var p Rated
		if err := rows.Scan(&n, &p.Rating, &p.RD); err != nil {
			return nil, fmt.Errorf("reading ratings in run %d: %w", run, err)
		}
		got[n] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading ratings in run %d: %w", run, err)
	}
	return got, nil
}

// HistoricalRatingsOf returns the ratings of the named players at the start of each
// requested month (strictly before period_date in that month) in a published run's
// model and format. If a player had no rating before that month, they are absent from the map.
func (r *RatingsReader) HistoricalRatingsOf(ctx context.Context, run int64, model string, format int, at []PlayerAt) (map[PlayerAt]Rated, error) {
	if len(at) == 0 {
		return map[PlayerAt]Rated{}, nil
	}
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	names, monthStarts := distinctAsked(at)
	if len(names) == 0 {
		return map[PlayerAt]Rated{}, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT u.name, to_char(u.month_start, 'YYYY-MM'), h.rating, h.rd
		FROM (
			SELECT DISTINCT unnest($4::text[]) AS name, unnest($5::date[]) AS month_start
		) u
		JOIN players p ON p.name = u.name
		JOIN LATERAL (
			SELECT rating, rd
			FROM rating_history
			WHERE run_id = $1 AND model_type = $2 AND player_count = $3
			  AND player_id = p.player_id AND period_date < u.month_start
			ORDER BY period_date DESC
			LIMIT 1
		) h ON true`, run, model, format, names, monthStarts)
	if err != nil {
		return nil, fmt.Errorf("reading historical ratings in run %d: %w", run, err)
	}
	got := make(map[PlayerAt]Rated, len(names))
	for rows.Next() {
		var name, month string
		var p Rated
		if err := rows.Scan(&name, &month, &p.Rating, &p.RD); err != nil {
			return nil, fmt.Errorf("reading historical ratings in run %d: %w", run, err)
		}
		got[PlayerAt{Name: name, Month: month}] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading historical ratings in run %d: %w", run, err)
	}
	return got, nil
}

// pickByCase picks, from the players whose names equal asked ignoring case, the one named exactly asked, else the
// only one. ok is false when there is none; two or more that differ from asked only in case are ErrPlayerNotFound.
func pickByCase(found []namedPlayer, asked string) (p namedPlayer, ok bool, err error) {
	for _, p := range found {
		if p.Name == asked {
			return p, true, nil
		}
	}
	switch len(found) {
	case 0:
		return namedPlayer{}, false, nil
	case 1:
		return found[0], true, nil
	}
	return namedPlayer{}, false, ErrPlayerNotFound
}

// formatGames is how many games of one format a player played in a run, and the latest.
type formatGames struct {
	format, games int
	last          time.Time
}

// gameTotals returns the games per format with their sum under 0, and the latest game of any format (nil for none).
func gameTotals(counts []formatGames) (map[int]int, *time.Time) {
	games := map[int]int{0: 0}
	var last *time.Time
	for _, c := range counts {
		games[c.format] = c.games
		games[0] += c.games
		if last == nil || c.last.After(*last) {
			last = &c.last
		}
	}
	return games, last
}

// pageOf returns the page to show for the page asked, between the first and the last, and how many pages total
// games fill (at least one).
func pageOf(total, asked int) (page, pages int) {
	return pageOfSize(total, asked, gamesPerPage)
}

// pageOfSize returns the page to show for the page asked, between the first and the last, and how many pages of
// size total things fill (at least one).
func pageOfSize(total, asked, size int) (page, pages int) {
	pages = max(1, (total+size-1)/size)
	return min(max(asked, 1), pages), pages
}

// inListedOrder returns games in the order listed holds them, each with listed's date, format and rated, which are
// the run's and so may differ from the game's own.
func inListedOrder(listed, games []PlayerMatch) []PlayerMatch {
	byID := make(map[int64]PlayerMatch, len(games))
	for _, g := range games {
		byID[g.ID] = g
	}
	out := make([]PlayerMatch, 0, len(listed))
	for _, m := range listed {
		g := byID[m.ID]
		g.ID, g.Date, g.PlayerCount, g.Rated = m.ID, m.Date, m.PlayerCount, m.Rated
		out = append(out, g)
	}
	return out
}

// distinctAsked returns the names and month starts (YYYY-MM-01) to look up for at, each pair once, leaving out any
// with no name or month.
func distinctAsked(at []PlayerAt) (names, monthStarts []string) {
	seen := make(map[PlayerAt]bool, len(at))
	for _, p := range at {
		if seen[p] || p.Name == "" || p.Month == "" {
			continue
		}
		seen[p] = true
		names = append(names, p.Name)
		monthStarts = append(monthStarts, p.Month+"-01")
	}
	return names, monthStarts
}
