//go:build integration

package store

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// addGame stores one game and, if run is not zero, the run's 1v1 pairs for it.
func addGame(t *testing.T, pool *pgxpool.Pool, run int64, date, tournament string, seats ...Seat) int64 {
	t.Helper()
	ctx := context.Background()
	var batch int64
	if err := pool.QueryRow(ctx, "INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id").Scan(&batch); err != nil {
		t.Fatalf("adding a batch: %v", err)
	}
	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO games (batch_id, source_file, source_line, name, date)
		VALUES ($1, 'f.csv', 1, $2, $3) RETURNING game_id`, batch, tournament, date).Scan(&id)
	if err != nil {
		t.Fatalf("adding a game on %s: %v", date, err)
	}
	var names []string
	var scores []float64
	for _, s := range seats {
		names, scores = append(names, s.Name), append(scores, s.Score)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO players (name) SELECT unnest($1::text[]) ON CONFLICT (name) DO NOTHING", names); err != nil {
		t.Fatalf("adding game %d's players: %v", id, err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO seats (game_id, seat, player_id, culture, recorded_score, place)
		SELECT $1, s.seat, p.player_id, greatest(s.score, 0), s.score, rank() OVER (ORDER BY s.score DESC)
		FROM unnest($2::text[], $3::float8[]) WITH ORDINALITY AS s(name, score, seat) JOIN players p USING (name)`,
		id, names, scores)
	if err != nil {
		t.Fatalf("adding game %d's seats: %v", id, err)
	}
	if run == 0 {
		return id
	}
	for i, a := range seats {
		for _, b := range seats[i+1:] {
			outcome := 0.5
			if a.Score > b.Score {
				outcome = 1
			} else if a.Score < b.Score {
				outcome = 0
			}
			_, err := pool.Exec(ctx, `
				INSERT INTO pairwise_matches (run_id, match_id, date, tournament, player_count, player_a, player_b,
					score_a, score_b, outcome_a, weight, glicko_eligible)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 1, true)`,
				run, id, date, tournament, len(seats), playerID(t, pool, a.Name), playerID(t, pool, b.Name), a.Score, b.Score, outcome)
			if err != nil {
				t.Fatalf("adding a pair for game %d: %v", id, err)
			}
		}
	}
	return id
}

func TestPlayerFindsANameExactlyOrByAUniqueCase(t *testing.T) {
	pool := shared(t)
	b := build(pool, "players")
	r := NewRatingsReader(asReader(t, pool))
	ctx := context.Background()
	run := publishedRun(t, pool)
	addPlayers(t, pool, b.n("Ann"), b.n("Nimbusnim"), b.n("nimbusnim"), b.n("oona"), b.n("pip"), b.n("quin"), b.n("rue"))
	oldName(t, pool, b.n("oona"), b.n("Annie"), "2023-05-01")
	oldName(t, pool, b.n("pip"), b.n("Robert"), "2022-01-01")
	oldName(t, pool, b.n("quin"), b.n("Robert"), "2024-03-01")
	oldName(t, pool, b.n("quin"), b.n("pip"), "2020-01-01")
	oldName(t, pool, b.n("rue"), b.n("Dora"), "2025-01-01")
	hideAccount(t, pool, b.n("rue"), "deleted")

	tests := []struct {
		name, asked, want string
		err               error
	}{
		{name: "exact name", asked: b.n("Ann"), want: b.n("Ann")},
		{name: "another case, one match", asked: b.n("aNN"), want: b.n("Ann")},
		{name: "exact name among two cases", asked: b.n("nimbusnim"), want: b.n("nimbusnim")},
		{name: "another case, two matches", asked: b.n("NIMBUSNIM"), err: ErrPlayerNotFound},
		{name: "an old name", asked: b.n("Annie"), want: b.n("oona")},
		{name: "an old name in another case", asked: b.n("annie"), want: b.n("oona")},
		{name: "two players' old name: the more recent", asked: b.n("Robert"), want: b.n("quin")},
		{name: "a current name before an old one", asked: b.n("pip"), want: b.n("pip")},
		{name: "a hidden player's old name", asked: b.n("Dora"), err: ErrPlayerNotFound},
		{name: "unknown name", asked: b.n("zed"), err: ErrPlayerNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.Player(ctx, run, tt.asked)
			if !errors.Is(err, tt.err) || (tt.err == nil && got.Name != tt.want) {
				t.Errorf("Player(%q) = %q, %v; want %q, %v", tt.asked, got.Name, err, tt.want, tt.err)
			}
		})
	}
	one, two, _, err := r.Versus(ctx, run, b.n("Annie"), b.n("Robert"), true, false)
	if err != nil || one != b.n("oona") || two != b.n("quin") {
		t.Errorf("Versus(Annie, Robert) = %q, %q, %v; want oona, quin", one, two, err)
	}
}

// oldName records that player went by name until last, as the data does.
func oldName(t *testing.T, pool *pgxpool.Pool, player, name, last string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO player_names (player_id, name, first_seen, last_seen, source)
		VALUES ($1, $2, $3, $3, 'match_file')`, playerID(t, pool, player), name, last); err != nil {
		t.Fatalf("recording %s's old name %s: %v", player, name, err)
	}
}

func TestHiddenNamesFindsDeletedAndBannedAccountsIgnoringCase(t *testing.T) {
	pool := shared(t)
	n := names()
	addPlayers(t, pool, n("ann"), n("bob"), n("cy"))
	hideAccount(t, pool, n("bob"), "deleted")
	hideAccount(t, pool, n("cy"), "banned")

	got, err := NewRatingsReader(asReader(t, pool)).HiddenNames(context.Background(), []string{n("ann"), n("BOB"), n("cy"), n("nobody")})
	if err != nil {
		t.Fatalf("HiddenNames: %v", err)
	}
	if want := map[string]bool{n("BOB"): true, n("cy"): true}; !maps.Equal(got, want) {
		t.Errorf("HiddenNames = %v, want %v", got, want)
	}
}

func addHistoryWithRD(t *testing.T, pool *pgxpool.Pool, run int64, model string, format int, name string, periodDate string, rating, rd float64) {
	t.Helper()
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO rating_history (run_id, model_type, player_count, player_id, period_date, rating, rd, c_rating)
		VALUES ($1, $2, $3, $4, $5, $6::float8, $7::float8, $6::float8 - 3 * $7::float8)
		ON CONFLICT (run_id, model_type, player_count, player_id, period_date) DO UPDATE
		SET rating = EXCLUDED.rating, rd = EXCLUDED.rd, c_rating = EXCLUDED.c_rating`,
		run, model, format, playerID(t, pool, name), periodDate, rating, rd)
	if err != nil {
		t.Fatalf("inserting rating_history: %v", err)
	}
}

func addYearlyTitle(t *testing.T, pool *pgxpool.Pool, run int64, name string, year int, title string) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		"INSERT INTO player_yearly_titles (run_id, player_id, year, title) VALUES ($1, $2, $3, $4)", run, playerID(t, pool, name), year, title)
	if err != nil {
		t.Fatalf("adding %s's %d title: %v", name, year, err)
	}
}

func TestPlayerHasTheirFiguresAndActiveRankInTheRunsList(t *testing.T) {
	pool := shared(t)
	b := build(pool, "playerlist")
	ctx := context.Background()
	ann, bob, cat, new := b.n("Ann"), b.n("Bob"), b.n("Cat"), b.n("New")
	addPlayers(t, pool, ann, bob, cat, new)
	run := addRun(t, pool, "complete", time.Date(2026, 12, 15, 1, 30, 0, 0, time.UTC))
	startedAt(t, pool, run, time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC))
	// On the list Bob leads Ann; since it closed Ann has passed him. Cat, above both, has too few opponents to rank.
	for i, p := range []struct {
		name       string
		live, list float64
	}{{ann, 1800, 1700}, {bob, 1750, 1760}, {cat, 1900, 1900}} {
		addRating(t, pool, run, "glicko2_daneo", 0, p.name, ptr(i+1), p.live)
		addWindow(t, pool, run, "glicko2_daneo", 0, "list", p.name, "2026-11-28", i+1, p.list)
	}
	addRating(t, pool, run, "glicko2_daneo", 0, new, ptr(4), 1500)
	exec(t, pool, "making the players active with enough opponents",
		"UPDATE player_ratings SET opponents_count = 40, last_played = '2026-12-01' WHERE run_id = $1", run)
	exec(t, pool, "leaving Cat short of opponents",
		"UPDATE player_ratings SET opponents_count = 5 WHERE run_id = $1 AND player_id = $2", run, playerID(t, pool, cat))
	r := NewRatingsReader(asReader(t, pool))

	listOf := func(name string) (*time.Time, *PlayerListFigures) {
		t.Helper()
		p, err := r.Player(ctx, run, name)
		if err != nil || len(p.Ratings) != 1 {
			t.Fatalf("Player(%s) = %+v, %v; want one rating", name, p, err)
		}
		return p.ListDay, p.Ratings[0].List
	}
	day, got := listOf(ann)
	if day == nil || day.Format(time.DateOnly) != "2026-11-30" {
		t.Errorf("the list's last day = %v, want 2026-11-30", day)
	}
	if got == nil || got.CRating != 1700 || got.Rating != 1790 || got.Rank == nil || *got.Rank != 2 {
		t.Errorf("Ann's list figures = %+v, want conservative 1700, rating 1790, rank 2 behind Bob", got)
	}
	if _, got := listOf(bob); got == nil || got.Rank == nil || *got.Rank != 1 {
		t.Errorf("Bob's list figures = %+v, want rank 1", got)
	}
	if _, got := listOf(cat); got == nil || got.Rank != nil {
		t.Errorf("Cat's list figures = %+v, want figures with no rank", got)
	}
	if _, got := listOf(new); got != nil {
		t.Errorf("New, first rated since the list closed, has list figures %+v; want none", got)
	}
}

func TestMonthEndsTakesEachMonthsLastRatingForTheTwelveMonthsToTheList(t *testing.T) {
	pool := shared(t)
	b := build(pool, "monthends")
	ann := b.n("Ann")
	addPlayers(t, pool, ann)
	run := publishedRun(t, pool)
	for _, h := range []struct {
		model  string
		format int
		day    string
		rating float64
	}{
		{"glicko2_daneo", 0, "2025-11-30", 1400}, // thirteen months before the list: left out
		{"glicko2_daneo", 0, "2025-12-02", 1500},
		{"glicko2_daneo", 0, "2026-02-05", 1510},
		{"glicko2_daneo", 0, "2026-02-26", 1520}, // February's last
		{"glicko2_daneo", 0, "2026-11-30", 1600},
		{"glicko2_daneo", 0, "2026-12-03", 1650}, // after the list: Live, not a month's end
		{"glicko2_std", 0, "2026-11-30", 1900},
		{"glicko2_daneo", 2, "2026-11-30", 1800},
	} {
		addHistoryWithRD(t, pool, run, h.model, h.format, ann, h.day, h.rating, 50)
	}

	got, err := NewRatingsReader(asReader(t, pool)).MonthEnds(context.Background(), run, playerID(t, pool, ann), "glicko2_daneo", 0, day("2026-11-30"))
	if err != nil {
		t.Fatalf("MonthEnds: %v", err)
	}
	want := []MonthEnd{{"2025-12", 1500}, {"2026-01", 1500}, {"2026-02", 1520}, {"2026-03", 1520}, {"2026-04", 1520},
		{"2026-05", 1520}, {"2026-06", 1520}, {"2026-07", 1520}, {"2026-08", 1520}, {"2026-09", 1520}, {"2026-10", 1520}, {"2026-11", 1600}}
	if !slices.Equal(got, want) {
		t.Errorf("MonthEnds = %v, want %v", got, want)
	}
}

func TestMonthEndsStartsAtThePlayersFirstRatedMonth(t *testing.T) {
	pool := shared(t)
	b := build(pool, "monthendsnew")
	ann := b.n("Ann")
	addPlayers(t, pool, ann)
	run := publishedRun(t, pool)
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, ann, "2026-10-12", 1550, 80)

	got, err := NewRatingsReader(asReader(t, pool)).MonthEnds(context.Background(), run, playerID(t, pool, ann), "glicko2_daneo", 0, day("2026-11-30"))
	if want := []MonthEnd{{"2026-10", 1550}, {"2026-11", 1550}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("MonthEnds = %v, %v; want %v", got, err, want)
	}
}
