//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCurrentRun(t *testing.T) {
	pool := migrated(t) // one run is current in the database
	r := NewRatingsReader(asReader(t, pool))
	ctx := context.Background()

	if _, err := r.CurrentRun(ctx); !errors.Is(err, ErrNoPublishedRun) {
		t.Fatalf("CurrentRun with nothing published: err = %v, want ErrNoPublishedRun", err)
	}
	if _, err := r.CurrentRun(ctx, "no_such_ranking"); !errors.Is(err, ErrRankingNotFound) {
		t.Errorf("CurrentRun of an unknown ranking: err = %v, want ErrRankingNotFound", err)
	}

	at := time.Date(2026, 9, 27, 4, 0, 0, 0, time.UTC)
	old := addRun(t, pool, "complete", at.Add(-time.Hour))
	now := addRun(t, pool, "complete", at)
	makeCurrent(t, pool, old)
	makeCurrent(t, pool, now)
	_, err := pool.Exec(ctx, `UPDATE rating_runs SET engine_version = 'abc1234', finished_at = $2, games = 135393,
		players = 3526, pairs = 388431, first_game = '2017-03-04', last_game = '2026-08-31' WHERE run_id = $1`, now, at.Add(-time.Minute))
	if err != nil {
		t.Fatalf("recording run stats: %v", err)
	}

	got, err := r.CurrentRun(ctx)
	if err != nil {
		t.Fatalf("CurrentRun: %v", err)
	}
	if got.ID != now || !got.PublishedAt.Equal(at) {
		t.Errorf("CurrentRun = %+v, want run %d published %s", got, now, at)
	}
	if got.FirstGame == nil || got.LastGame == nil ||
		got.FirstGame.Format(time.DateOnly) != "2017-03-04" || got.LastGame.Format(time.DateOnly) != "2026-08-31" {
		t.Errorf("CurrentRun games = %v to %v, want this run's: 2017-03-04 to 2026-08-31", got.FirstGame, got.LastGame)
	}
	if got.Games == nil || *got.Games != 135393 || got.Players == nil || *got.Players != 3526 ||
		got.EngineVersion != "abc1234" || got.FinishedAt == nil || !got.FinishedAt.Equal(at.Add(-time.Minute)) {
		t.Errorf("CurrentRun = %+v, want the run's recorded stats: 135393 games, 3526 players, engine abc1234, finished a minute before", got)
	}

	addRanking(t, pool, "blitz")
	var blitz int64
	if err := pool.QueryRow(ctx, `INSERT INTO rating_runs (engine_version, input_fingerprint, status, published_at, ranking_id)
		VALUES ('v1', 'f1', 'complete', now(), (SELECT ranking_id FROM rankings WHERE slug = 'blitz')) RETURNING run_id`).Scan(&blitz); err != nil {
		t.Fatalf("adding a blitz run: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO current_run (ranking_id, run_id) VALUES ((SELECT ranking_id FROM rankings WHERE slug = 'blitz'), $1)`, blitz); err != nil {
		t.Fatalf("making the blitz run current: %v", err)
	}
	if got, err := r.CurrentRun(ctx); err != nil || got.ID != now {
		t.Errorf("CurrentRun with a blitz run current = %+v, %v; want the community ranking's run %d", got, err, now)
	}
	if _, err := pool.Exec(ctx, `UPDATE current_run SET run_id = $1 WHERE ranking_id = (SELECT ranking_id FROM rankings WHERE slug = 'blitz')`, now); err == nil {
		t.Errorf("a community run was made the blitz ranking's current run")
	}

	if got, err := r.RunLastGame(ctx, now); err != nil || got == nil || got.Format(time.DateOnly) != "2026-08-31" {
		t.Errorf("RunLastGame(recorded) = %v, %v; want 2026-08-31", got, err)
	}
	if got, err := r.RunLastGame(ctx, old); err != nil || got != nil {
		t.Errorf("RunLastGame(unrecorded) = %v, %v; want nil, nil", got, err)
	}
}

func addHistory(t *testing.T, pool *pgxpool.Pool, run int64, model string, format int, name, period string, cRating float64) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO rating_history (run_id, model_type, player_count, player_id, period_date, rating, rd, c_rating)
		VALUES ($1, $2, $3, $4, $5, $6::float8 + 90, 30, $6::float8)`, run, model, format, playerID(t, pool, name), period, cRating)
	if err != nil {
		t.Fatalf("adding %s's history at %s: %v", name, period, err)
	}
}

func addWindow(t *testing.T, pool *pgxpool.Pool, run int64, model string, format int, window, name, period string, rank int, cRating float64) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO rating_windows (run_id, model_type, player_count, delta_window, period_date, player_id, rating, rd, c_rating, rank)
		VALUES ($1, $2, $3, $4, $5, $6, $7::float8 + 90, 30, $7::float8, $8)`,
		run, model, format, window, period, playerID(t, pool, name), cRating, rank)
	if err != nil {
		t.Fatalf("adding %s's %s board in run %d: %v", name, window, run, err)
	}
}

// startedAt records that run started at.
func startedAt(t *testing.T, pool *pgxpool.Pool, run int64, at time.Time) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "UPDATE rating_runs SET started_at = $2 WHERE run_id = $1", run, at); err != nil {
		t.Fatalf("starting run %d at %v: %v", run, at, err)
	}
}

// addDataLoad records a data load made at, whose last finished game was on lastGame.
func addDataLoad(t *testing.T, pool *pgxpool.Pool, at time.Time, lastGame string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		WITH b AS (INSERT INTO import_batches (source, created_at) VALUES ('load', $1) RETURNING batch_id)
		INSERT INTO data_loads (batch_id, last_game) SELECT batch_id, $2 FROM b`, at, lastGame)
	if err != nil {
		t.Fatalf("adding a data load at %v: %v", at, err)
	}
}

func addRanking(t *testing.T, pool *pgxpool.Pool, slug string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "INSERT INTO rankings (slug, name) VALUES ($1, $1)", slug); err != nil {
		t.Fatalf("adding ranking %s: %v", slug, err)
	}
}

func TestEveryReaderAnswersAPublishedRunAndRefusesAnUnpublishedOne(t *testing.T) {
	pool := shared(t)

	t.Run("every reader answers a published run and refuses an unpublished one", func(t *testing.T) {
		b := build(pool, "catalogue")
		ctx := context.Background()
		addPlayers(t, pool, b.n("Ann"), b.n("Bob"))
		published := addRun(t, pool, "complete", time.Date(2026, 9, 27, 4, 0, 0, 0, time.UTC))
		unpublished := map[string]int64{
			"complete, never published": addRun(t, pool, "complete", time.Time{}),
			"running":                   addRun(t, pool, "running", time.Time{}),
			"failed":                    addRun(t, pool, "failed", time.Time{}),
			"unknown":                   published + 1000,
		}
		r := NewRatingsReader(asReader(t, pool))
		if err := r.CheckPublished(ctx, published); err != nil {
			t.Errorf("CheckPublished of the published run = %v, want nil", err)
		}
		if got, err := r.Leaderboard(ctx, published, "glicko2_daneo", 0); err != nil || len(got) != 0 {
			t.Errorf("Leaderboard(published run, no rows) = %v, %v; want an empty list", got, err)
		}
		var run int64
		readers := map[string]func() error{
			"CheckPublished":  func() error { return r.CheckPublished(ctx, run) },
			"Calibration":     func() error { _, err := r.Calibration(ctx, run); return err },
			"AnalysisRatings": func() error { _, err := r.AnalysisRatings(ctx, run, 0); return err },
			"ActivePlayers":   func() error { _, err := r.ActivePlayers(ctx, run); return err },
			"Activity":        func() error { _, err := r.Activity(ctx, run, day("2026-01-01")); return err },
			"Catalogue":       func() error { _, err := r.Catalogue(ctx, run); return err },
			"CatalogueTournament": func() error {
				_, err := r.CatalogueTournament(ctx, run, b.n("wimbledon"))
				return err
			},
			"CatalogueGames": func() error {
				_, err := r.CatalogueGames(ctx, run, b.n("wimbledon"), CatalogueGamesFilter{})
				return err
			},
			"RecentPodiums":        func() error { _, err := r.RecentPodiums(ctx, run, 12, 8); return err },
			"RunLastGame":          func() error { _, err := r.RunLastGame(ctx, run); return err },
			"Leaderboard":          func() error { _, err := r.Leaderboard(ctx, run, "glicko2_daneo", 0); return err },
			"RunListDay":           func() error { _, err := r.RunListDay(ctx, run); return err },
			"MonthPlayed":          func() error { _, _, err := r.MonthPlayed(ctx, run, day("2026-01-01"), day("2026-01-31")); return err },
			"History":              func() error { _, _, err := r.History(ctx, run, "glicko2_daneo", 0, "month"); return err },
			"TournamentSeries":     func() error { _, err := r.TournamentSeries(ctx, run, b.n("international")); return err },
			"HallOfFame":           func() error { _, err := r.HallOfFame(ctx, run); return err },
			"PlayerAchievements":   func() error { _, _, _, err := r.PlayerAchievements(ctx, run, b.n("Ann")); return err },
			"PlayerResults":        func() error { _, _, err := r.PlayerResults(ctx, run, b.n("Ann")); return err },
			"CommunityLeaderboard": func() error { _, err := r.CommunityLeaderboard(ctx, run, "2024"); return err },
			"YearBoard":            func() error { _, err := r.YearBoard(ctx, run, 2025, "glicko2_daneo", 0); return err },
			"Years":                func() error { _, err := r.Years(ctx, run); return err },
			"Player":               func() error { _, err := r.Player(ctx, run, b.n("Ann")); return err },
			"PlayerHistory":        func() error { _, _, err := r.PlayerHistory(ctx, run, b.n("Ann"), 0); return err },
			"PlayerMatches":        func() error { _, _, err := r.PlayerMatches(ctx, run, b.n("Ann"), 0, 1, true, false, ""); return err },
			"RatingsOf": func() error {
				_, err := r.RatingsOf(ctx, run, "glicko2_daneo", 0, []string{b.n("Ann")})
				return err
			},
			"HistoricalRatingsOf": func() error {
				_, err := r.HistoricalRatingsOf(ctx, run, "glicko2_daneo", 0, []PlayerAt{{Name: b.n("Ann"), Month: "2024-05"}})
				return err
			},
			"PlayerRivals": func() error { _, _, err := r.PlayerRivals(ctx, run, b.n("Ann"), 0, true, false); return err },
			"HeadToHead": func() error {
				_, _, err := r.HeadToHead(ctx, run, []string{b.n("Ann"), b.n("Bob")}, 0)
				return err
			},
			"PlayerCareer": func() error { _, _, _, err := r.PlayerCareer(ctx, run, b.n("Ann"), 0, "glicko2_daneo"); return err },
			"Versus":       func() error { _, _, _, err := r.Versus(ctx, run, b.n("Ann"), b.n("Bob"), true, false); return err },
			"PlayerMatrix": func() error { _, _, err := r.PlayerMatrix(ctx, run, b.n("Ann"), 0, nil); return err },
			"PlayerSeats":  func() error { _, err := r.PlayerSeats(ctx, run, b.n("Ann"), true, false); return err },
			"SeatAnalysis": func() error { _, err := r.SeatAnalysis(ctx, run, 0, "all"); return err },
			"UpsetPairs":   func() error { _, _, _, err := r.UpsetPairs(ctx, run, 0); return err },
		}
		// A published run with a little of everything, so each page runs its query: a library or Postgres update, or a
		// migration, that breaks one shows here as an error. Only an answer of "nothing here" is accepted.
		addRating(t, pool, published, "glicko2_daneo", 0, b.n("Ann"), ptr(1), 1600)
		addHistory(t, pool, published, "glicko2_daneo", 0, b.n("Ann"), "2025-12-31", 1600)
		addWindow(t, pool, published, "glicko2_daneo", 0, "month", b.n("Ann"), "2025-12-31", 1, 1600)
		addGame(t, pool, published, "2025-06-01", b.n("Cup"), Seat{b.n("Ann"), 9}, Seat{b.n("Bob"), 5})
		addSampleGames(t, pool, game{b.n("Wimbledon 2025 Stage 1 - group 1 game 1"), b.n("wimbledon"), "2025", "Stage 1", "group 1", 1, day("2025-07-01")})
		withSpans(t, pool, published)
		run = published
		for name, read := range readers {
			if err := read(); err != nil && !errors.Is(err, ErrNoHistory) && !errors.Is(err, ErrNoPastBoard) &&
				!errors.Is(err, ErrTournamentNotFound) && !errors.Is(err, ErrPlayerNotFound) && !errors.Is(err, ErrNoCommunityEdition) {
				t.Errorf("%s of a published run: err = %v, want an answer", name, err)
			}
		}

		unpublished["read while published, then unpublished"] = addRun(t, pool, "complete", time.Date(2026, 9, 27, 4, 0, 0, 0, time.UTC))
		run = unpublished["read while published, then unpublished"]
		for _, read := range readers {
			_ = read()
		}
		if _, err := pool.Exec(ctx, "UPDATE rating_runs SET published_at = NULL WHERE run_id = $1", run); err != nil {
			t.Fatalf("unpublishing run %d: %v", run, err)
		}
		for state, id := range unpublished {
			run = id
			for name, read := range readers {
				if err := read(); !errors.Is(err, ErrRunNotFound) {
					t.Errorf("%s of a %s run: err = %v, want ErrRunNotFound", name, state, err)
				}
			}
		}
	})
}

func TestLeaderboardCarriesEachPlayersListFigures(t *testing.T) {
	pool := shared(t)
	b := build(pool, "listboard")
	ctx := context.Background()
	addPlayers(t, pool, b.n("Ann"), b.n("Bob"))
	run := addRun(t, pool, "complete", time.Date(2026, 12, 15, 1, 30, 0, 0, time.UTC))
	startedAt(t, pool, run, time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC))
	addRating(t, pool, run, "glicko2_daneo", 0, b.n("Ann"), ptr(1), 1800)
	addRating(t, pool, run, "glicko2_daneo", 0, b.n("Bob"), ptr(2), 1700)
	addWindow(t, pool, run, "glicko2_daneo", 0, "list", b.n("Ann"), "2026-11-28", 3, 1750)
	addWindow(t, pool, run, "glicko2_daneo", 0, "month", b.n("Bob"), "2026-10-30", 5, 1650)
	r := NewRatingsReader(asReader(t, pool))

	rows, err := r.Leaderboard(ctx, run, "glicko2_daneo", 0)
	if err != nil {
		t.Fatalf("Leaderboard: %v", err)
	}
	got := map[string]*ListFigures{}
	for _, p := range rows {
		got[p.Name] = p.List
	}
	if want := (ListFigures{Rating: 1840, RD: 30, CRating: 1750, Rank: 3}); got[b.n("Ann")] == nil || *got[b.n("Ann")] != want {
		t.Errorf("Ann's list figures = %+v, want %+v", got[b.n("Ann")], want)
	}
	if got[b.n("Bob")] != nil {
		t.Errorf("Bob, on an earlier board only, has list figures %+v; want none", got[b.n("Bob")])
	}

	if day, err := r.RunListDay(ctx, run); err != nil || day == nil || day.Format(time.DateOnly) != "2026-11-30" {
		t.Errorf("RunListDay of a run started on 15 December = %v, %v; want 2026-11-30", day, err)
	}
	before := addRun(t, pool, "complete", time.Date(2026, 12, 14, 1, 30, 0, 0, time.UTC))
	if day, err := r.RunListDay(ctx, before); err != nil || day != nil {
		t.Errorf("RunListDay of a run that kept no list = %v, %v; want nil", day, err)
	}
}

func TestPublishingARunRecordsItsListOnceAndACorrectionWhenItsFiguresDiffer(t *testing.T) {
	pool := alone(t) // rating_lists has one row a ranking and month, which other tests' runs of this month would share
	ctx := context.Background()
	addPlayers(t, pool, "Ann")
	admin := NewAdminStore(pool)
	r := NewRatingsReader(pool)
	listed := func(day int, cRating float64) int64 {
		t.Helper()
		run := addRun(t, pool, "complete", time.Time{})
		startedAt(t, pool, run, time.Date(2026, 12, day, 1, 0, 0, 0, time.UTC))
		addRating(t, pool, run, "glicko2_daneo", 0, "Ann", ptr(1), 1800)
		addWindow(t, pool, run, "glicko2_daneo", 0, "list", "Ann", "2026-11-28", 1, cRating)
		if err := admin.PublishQuietly(ctx, run); err != nil {
			t.Fatalf("publishing run %d: %v", run, err)
		}
		return run
	}
	dates := func(run int64) (bool, bool) {
		t.Helper()
		published, corrected, err := r.ListDates(ctx, run)
		if err != nil {
			t.Fatalf("ListDates(%d): %v", run, err)
		}
		return published != nil, corrected != nil
	}

	first := listed(1, 1750)
	if published, corrected := dates(first); !published || corrected {
		t.Errorf("the month's first list: published %v, corrected %v; want published only", published, corrected)
	}
	same := listed(2, 1750)
	if _, corrected := dates(same); corrected {
		t.Errorf("a later run with the same list figures is recorded as a correction")
	}
	changed := listed(9, 1740)
	if published, corrected := dates(changed); !published || !corrected {
		t.Errorf("a later run with different list figures: published %v, corrected %v; want both", published, corrected)
	}
	news := rowsOf(t, pool, "SELECT published_run_id::text FROM notification_outbox WHERE kind = 'ratings_list'")
	if !slices.Equal(news, []string{fmt.Sprint(first)}) {
		t.Errorf("list news is queued for runs %v, want only the month's first, run %d, though published quietly", news, first)
	}
}
