package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/runcache"
)

// Errors a public read can end in. Their text is safe to show a visitor.
var (
	ErrNoPublishedRun  = errors.New("no rating run has been published yet")
	ErrRankingNotFound = errors.New("no ranking has that name")
	ErrRunNotFound     = errors.New("no published rating run has this id")
	ErrCanWrite        = errors.New("the ratings reader's database role can write")
	ErrNoHistory       = errors.New("this run has no rating history for this model and format")
	ErrNoPastBoard     = errors.New("this run has no past board to compare with for this window, model and format")
	ErrUnknownTier     = errors.New("no skill tier has that name")
)

// PublishedRun is a run visitors can read.
type PublishedRun struct {
	ID            int64
	PublishedAt   time.Time
	EngineVersion string
	FinishedAt    *time.Time
	// What the engine recorded about the run's input; nil for a run completed before it did.
	Games, Players      *int
	FirstGame, LastGame *time.Time
}

// ListFigures are a player's figures in a run's monthly list: the board when the last whole month before the
// run closed, with their place among everyone on it.
type ListFigures struct {
	Rating, RD, CRating float64
	Rank                int
}

// LeaderboardRow is one player's rating in one model and format: their figures after every game the run rated,
// and those in its monthly list.
type LeaderboardRow struct {
	Rank      *int
	RankDelta int
	Name      string
	Rating    float64
	RD        float64
	CRating   float64
	// List is nil for a player first rated since the list closed, and for every player of a run that kept none.
	List       *ListFigures
	Games      int
	Opponents  int
	Wins       int
	Losses     int
	Draws      int
	WinRate    float64
	LastPlayed *time.Time
	Country    *string
	Title      *Title
	Peak       *Peak
	Badges     []ExtraBadge
	HasVideos  bool
}

// ExtraBadge is a badge admin gave a player, shown beside their title.
type ExtraBadge struct {
	Label       string
	Description string
}

// badgesByPlayer returns every player's badges, by label: they show at once, whatever the run.
func (r *RatingsReader) badgesByPlayer(ctx context.Context, names []string) (map[string][]ExtraBadge, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.name, b.label, b.description FROM player_badges pb JOIN badges b USING (badge_id)
		JOIN players p USING (player_id)
		WHERE p.name = ANY($1) ORDER BY lower(b.label)`, names)
	if err != nil {
		return nil, fmt.Errorf("reading badges: %w", err)
	}
	got := map[string][]ExtraBadge{}
	var name string
	var b ExtraBadge
	_, err = pgx.ForEachRow(rows, []any{&name, &b.Label, &b.Description}, func() error {
		got[name] = append(got[name], b)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading badges: %w", err)
	}
	return got, nil
}

// Peak is a player's best title over their career, and the year they held it.
type Peak struct {
	Code string
	Year *int
}

// Title is the tournament title the engine derived for a player in a run.
type Title struct {
	Code   string
	Count  int
	Reason string
}

// HistoryRow is one player's rating and rank on a past board.
type HistoryRow struct {
	Name    string
	Rating  float64
	RD      float64
	CRating float64
	Rank    int
}

// RatingsReader reads published ratings through a read-only pool.
type RatingsReader struct {
	pool            *pgxpool.Pool
	tournamentGames *runcache.Cache[string, tournamentGames]
	// pulseBoards keeps each Pulse season's boards by mode; pulseRated counts the times one was rated.
	pulseBoards *runcache.Cache[string, pulseBoard]
	pulseAch    *runcache.Cache[string, pulseAchievementsSnap]
	pulseRated  atomic.Int64
}

// NewRatingsReader returns a reader over pool, which should act as ratings_read.
func NewRatingsReader(pool *pgxpool.Pool) *RatingsReader {
	return &RatingsReader{
		pool:            pool,
		tournamentGames: runcache.New[string, tournamentGames](),
		pulseBoards:     runcache.New[string, pulseBoard](),
		pulseAch:        runcache.New[string, pulseAchievementsSnap](),
	}
}

// Ping returns an error if the database does not answer.
func (r *RatingsReader) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}

// CheckReadOnly returns ErrCanWrite if the pool's role is a superuser, can
// create tables, or can change any table. It works before the schema exists.
// The API calls it at start, so a misconfigured role refuses to serve.
func (r *RatingsReader) CheckReadOnly(ctx context.Context) error {
	var canWrite bool
	err := r.pool.QueryRow(ctx, `
		SELECT (SELECT rolsuper FROM pg_roles WHERE rolname = current_user)
			OR has_schema_privilege('public', 'CREATE')
			OR EXISTS (SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
				WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
				AND has_table_privilege(c.oid, 'INSERT, UPDATE, DELETE, TRUNCATE'))`).Scan(&canWrite)
	if err != nil {
		return fmt.Errorf("checking the ratings reader's privileges: %w", err)
	}
	if canWrite {
		return ErrCanWrite
	}
	return nil
}

// CurrentRun returns the run the site shows now, for the given ranking (defaulting to community),
// with what the engine recorded about it: ErrRankingNotFound for a ranking that is not known, ErrNoPublishedRun
// for one with no run published yet.
func (r *RatingsReader) CurrentRun(ctx context.Context, ranking ...string) (PublishedRun, error) {
	rank := rankingOrDefault(ranking)
	var run PublishedRun
	var id *int64
	var publishedAt *time.Time
	var version *string
	err := r.pool.QueryRow(ctx, `
		SELECT c.run_id, r.published_at, r.engine_version, r.finished_at, r.games, r.players, r.first_game, r.last_game
		FROM rankings k LEFT JOIN current_run c USING (ranking_id) LEFT JOIN rating_runs r USING (run_id)
		WHERE k.slug = $1`, rank).Scan(&id, &publishedAt, &version, &run.FinishedAt,
		&run.Games, &run.Players, &run.FirstGame, &run.LastGame)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublishedRun{}, ErrRankingNotFound
	}
	if err != nil {
		return PublishedRun{}, fmt.Errorf("reading the current run: %w", err)
	}
	if id == nil || publishedAt == nil || version == nil {
		return PublishedRun{}, ErrNoPublishedRun
	}
	run.ID, run.PublishedAt, run.EngineVersion = *id, *publishedAt, *version
	return run, nil
}

// RunLastGame returns the date of a published run's last game, or nil for a run that
// recorded none. An unknown or unpublished run is ErrRunNotFound.
func (r *RatingsReader) RunLastGame(ctx context.Context, run int64) (*time.Time, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	var last *time.Time
	err := r.pool.QueryRow(ctx, "SELECT last_game FROM rating_runs WHERE run_id = $1", run).Scan(&last)
	if err != nil {
		return nil, fmt.Errorf("reading run %d's last game: %w", run, err)
	}
	return last, nil
}

// RunListDay returns the last day of a published run's monthly list, the day before the UTC month it started
// in, or nil for a run that kept no list. An unknown or unpublished run is ErrRunNotFound.
func (r *RatingsReader) RunListDay(ctx context.Context, run int64) (*time.Time, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	var started time.Time
	var kept bool
	err := r.pool.QueryRow(ctx, `
		SELECT started_at, EXISTS (SELECT 1 FROM rating_windows WHERE run_id = $1 AND delta_window = 'list')
		FROM rating_runs WHERE run_id = $1`, run).Scan(&started, &kept)
	if err != nil {
		return nil, fmt.Errorf("reading run %d's list: %w", run, err)
	}
	if !kept {
		return nil, nil
	}
	y, m, _ := started.UTC().Date()
	day := time.Date(y, m, 0, 0, 0, 0, 0, time.UTC)
	return &day, nil
}

// MonthPlayed returns how many games a published run rated with a date from first to last, and how many players
// played them.
func (r *RatingsReader) MonthPlayed(ctx context.Context, run int64, first, last time.Time) (games, players int, err error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return 0, 0, err
	}
	err = r.pool.QueryRow(ctx, `
		WITH played AS (
			SELECT match_id, player_a, player_b FROM pairwise_matches
			WHERE run_id = $1 AND glicko_eligible AND date BETWEEN $2 AND $3)
		SELECT (SELECT count(DISTINCT match_id) FROM played),
		       (SELECT count(*) FROM (SELECT player_a FROM played UNION SELECT player_b FROM played) p)`,
		run, first, last).Scan(&games, &players)
	if err != nil {
		return 0, 0, fmt.Errorf("counting run %d's games of a month: %w", run, err)
	}
	return games, players, nil
}

// ListDates returns when the monthly list a published run holds was first published and last corrected: nil
// for a list never recorded (a run that kept none), and for one never corrected.
func (r *RatingsReader) ListDates(ctx context.Context, run int64) (published, corrected *time.Time, err error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, nil, err
	}
	err = r.pool.QueryRow(ctx, `
		SELECT l.published_at, l.corrected_at
		FROM rating_runs r
		JOIN rating_lists l ON l.ranking_id = r.ranking_id
			AND l.month = date_trunc('month', r.started_at AT TIME ZONE 'UTC')::date
		WHERE r.run_id = $1`, run).Scan(&published, &corrected)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("reading run %d's list dates: %w", run, err)
	}
	return published, corrected, nil
}

// Leaderboard returns a published run's ratings for one model and format in
// rank order, unranked players last, each with their figures in the run's list, the
// player's country now and the run's title and career peak. An unknown run is ErrRunNotFound.
func (r *RatingsReader) Leaderboard(ctx context.Context, run int64, model string, format int) ([]LeaderboardRow, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT r.rank, r.rank_delta, p.name, r.rating, r.rd, r.c_rating, r.games_played, r.opponents_count,
			r.wins, r.losses, r.draws, r.win_rate, r.last_played, m.country_code, t.title, t.title_count, t.badge_reason,
			k.peak_title, k.peak_year, `+hasVideos+`, w.rating, w.rd, w.c_rating, w.rank
		FROM player_ratings r
		JOIN players p USING (player_id)
		LEFT JOIN rating_windows w ON w.run_id = r.run_id AND w.model_type = r.model_type
			AND w.player_count = r.player_count AND w.delta_window = 'list' AND w.player_id = r.player_id
		LEFT JOIN members m ON m.player_id = p.player_id
		LEFT JOIN player_titles t ON t.run_id = r.run_id AND t.player_id = r.player_id
		LEFT JOIN player_peak_titles k ON k.run_id = r.run_id AND k.player_id = r.player_id
		WHERE r.run_id = $1 AND r.model_type = $2 AND r.player_count = $3
		  AND `+notHiddenPlayer+`
		ORDER BY r.rank NULLS LAST, p.name`, run, model, format)
	if err != nil {
		return nil, fmt.Errorf("reading run %d's %s leaderboard: %w", run, model, err)
	}
	board, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (LeaderboardRow, error) {
		var p LeaderboardRow
		var title, reason, peak *string
		var count, peakYear, listRank *int
		var listRating, listRD, listC *float64
		err := row.Scan(&p.Rank, &p.RankDelta, &p.Name, &p.Rating, &p.RD, &p.CRating, &p.Games, &p.Opponents,
			&p.Wins, &p.Losses, &p.Draws, &p.WinRate, &p.LastPlayed, &p.Country, &title, &count, &reason, &peak, &peakYear, &p.HasVideos,
			&listRating, &listRD, &listC, &listRank)
		p.Title, p.Peak = titleAndPeak(title, count, reason, peak, peakYear)
		if listRank != nil {
			p.List = &ListFigures{Rating: *listRating, RD: *listRD, CRating: *listC, Rank: *listRank}
		}
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading run %d's %s leaderboard: %w", run, model, err)
	}
	names := make([]string, len(board))
	for i, p := range board {
		names[i] = p.Name
	}
	badges, err := r.badgesByPlayer(ctx, names)
	if err != nil {
		return nil, err
	}
	for i := range board {
		board[i].Badges = badges[board[i].Name]
	}
	return board, nil
}

// DeltaWindows are the windows History compares a run's board over.
var DeltaWindows = []string{"last_update", "month", "quarter", "year"}

// LiveBoards are the boards a run keeps that its Live figures compare with over each window: a month on from
// the ones its list does.
var LiveBoards = map[string]string{"month": "list", "quarter": "back2", "year": "back11"}

// History returns the board a published run's delta window compares with, for a model and format, and its date,
// less players with a deleted or banned CGE account: for "month", "quarter" and "year" (and LiveBoards' boards),
// the run's own board at the window's start; for "last_update", the final board of the latest published run started between the two data
// loads before the run, dated by the earlier's last game. It returns ErrNoPastBoard when there is no such board.
func (r *RatingsReader) History(ctx context.Context, run int64, model string, format int, window string) (time.Time, []HistoryRow, error) {
	if err := checkWindow(window); err != nil {
		return time.Time{}, nil, err
	}
	if err := r.requirePublished(ctx, run); err != nil {
		return time.Time{}, nil, err
	}
	var on *time.Time
	var rows pgx.Rows
	var err error
	if window == "last_update" {
		var from *int64
		err = r.pool.QueryRow(ctx, `
			WITH loads AS (
				SELECT d.last_game, b.created_at FROM data_loads d JOIN import_batches b USING (batch_id)
				WHERE b.created_at < (SELECT started_at FROM rating_runs WHERE run_id = $1)
				ORDER BY b.created_at DESC LIMIT 2
			), span AS (SELECT min(created_at) AS after, max(created_at) AS before, min(last_game) AS on FROM loads
			            HAVING count(*) = 2)
			SELECT (SELECT o.run_id FROM rating_runs o, rating_runs me
			        WHERE me.run_id = $1 AND o.ranking_id = me.ranking_id AND o.status = 'complete'
			          AND o.published_at IS NOT NULL AND o.started_at > span.after AND o.started_at < span.before
			        ORDER BY o.published_at DESC LIMIT 1), span.on
			FROM span`, run).Scan(&from, &on)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && from == nil) {
			return time.Time{}, nil, ErrNoPastBoard
		}
		if err != nil {
			return time.Time{}, nil, fmt.Errorf("finding the run before run %d's data load: %w", run, err)
		}
		rows, err = r.pool.Query(ctx, `
			SELECT p.name, r.rating, r.rd, r.c_rating, r.rank
			FROM player_ratings r JOIN players p USING (player_id)
			WHERE r.run_id = $1 AND r.model_type = $2 AND r.player_count = $3 AND NOT `+hiddenName("p.name")+`
			ORDER BY p.name`, *from, model, format)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT p.name, w.rating, w.rd, w.c_rating, w.rank, w.period_date
			FROM rating_windows w JOIN players p USING (player_id)
			WHERE w.run_id = $1 AND w.model_type = $2 AND w.player_count = $3 AND w.delta_window = $4
			  AND NOT `+hiddenName("p.name")+`
			ORDER BY p.name`, run, model, format, window)
	}
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("reading run %d's %s board for %s: %w", run, model, window, err)
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (HistoryRow, error) {
		var h HistoryRow
		dest := []any{&h.Name, &h.Rating, &h.RD, &h.CRating, &h.Rank}
		if window != "last_update" {
			dest = append(dest, &on)
		}
		return h, row.Scan(dest...)
	})
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("reading run %d's %s board for %s: %w", run, model, window, err)
	}
	if on == nil {
		return time.Time{}, nil, ErrNoPastBoard
	}
	return *on, got, nil
}

// requirePublished returns ErrRunNotFound unless run is complete and published.
// CheckPublished returns ErrRunNotFound unless run is complete and published, for answers kept outside the store.
func (r *RatingsReader) CheckPublished(ctx context.Context, run int64) error {
	return r.requirePublished(ctx, run)
}

func (r *RatingsReader) requirePublished(ctx context.Context, run int64) error {
	var published bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM rating_runs
			WHERE run_id = $1 AND status = 'complete' AND published_at IS NOT NULL)`, run).Scan(&published)
	if err != nil {
		return fmt.Errorf("looking up run %d: %w", run, err)
	}
	if !published {
		return ErrRunNotFound
	}
	return nil
}

// titleAndPeak is a player's title and peak title from their nullable columns, nil where the player has none.
func titleAndPeak(title *string, count *int, reason, peak *string, peakYear *int) (*Title, *Peak) {
	var t *Title
	var k *Peak
	if title != nil {
		t = &Title{Code: *title, Count: *count, Reason: *reason}
	}
	if peak != nil {
		k = &Peak{Code: *peak, Year: peakYear}
	}
	return t, k
}

// ErrBadWindow is a history window not in DeltaWindows.
var ErrBadWindow = errors.New("unknown delta window")

// checkWindow refuses a history window not in DeltaWindows.
func checkWindow(window string) error {
	if !slices.Contains(DeltaWindows, window) && !slices.Contains([]string{"list", "back2", "back11"}, window) {
		return fmt.Errorf("%w %q", ErrBadWindow, window)
	}
	return nil
}

// rankingOrDefault is the ranking asked for, the community ranking when none is.
func rankingOrDefault(ranking []string) string {
	if len(ranking) > 0 && ranking[0] != "" {
		return ranking[0]
	}
	return "community"
}
