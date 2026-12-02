//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
	"ttacommunity/backend/internal/blitz"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ownSeries narrows a query to the games, stages and groups of the series slug.
const ownSeries = `SELECT st.stage_id, st.label, gr.group_id FROM stages st JOIN tournaments t USING (tournament_id)
	JOIN series se USING (series_id) LEFT JOIN groups gr USING (stage_id) WHERE se.slug = $1`

// gameBatches returns the import batches of the games recorded in the series slug, to check later that a reset removed
// them too.
func gameBatches(t *testing.T, a *AdminStore, slug string) []int64 {
	t.Helper()
	rows, err := a.pool.Query(context.Background(), `SELECT DISTINCT g.batch_id FROM games g WHERE g.group_id IN
		(SELECT group_id FROM (`+ownSeries+`) o)`, slug)
	if err != nil {
		t.Fatalf("finding the games' batches: %v", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(ids) == 0 {
		t.Fatalf("finding the games' batches = %v, %v; want the recorded games' batches", ids, err)
	}
	return ids
}

// playedRows counts what recording games in the series slug left: its games, the batches given, its "Round N" stages
// and their group members.
func playedRows(t *testing.T, a *AdminStore, slug string, batchIDs []int64) (games, batches, stages, members int) {
	t.Helper()
	if err := a.pool.QueryRow(context.Background(), `WITH o AS (`+ownSeries+`)
		SELECT (SELECT count(*) FROM games WHERE group_id IN (SELECT group_id FROM o)),
		       (SELECT count(*) FROM import_batches WHERE batch_id = ANY($2)),
		       (SELECT count(DISTINCT stage_id) FROM o WHERE label LIKE 'Round %'),
		       (SELECT count(*) FROM group_members WHERE group_id IN (SELECT group_id FROM o))`, slug, batchIDs).Scan(&games, &batches, &stages, &members); err != nil {
		t.Fatalf("counting what was played: %v", err)
	}
	return games, batches, stages, members
}

func TestAResultIsResetAsIfNeverPlayed(t *testing.T) {
	t.Parallel()
	t.Run("a result is reset as if never played", func(t *testing.T) {
		a, _, _, matches, b := blitzRoundOne(t)
		ctx := context.Background()
		annBob, cyDee := matches[0], matches[1]
		if err := a.RecordBlitzGame(ctx, b.slug, "2026", annBob, 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
			t.Fatalf("RecordBlitzGame: %v", err)
		}
		if err := a.RecordBlitzRuling(ctx, b.slug, "2026", cyDee, "a", "Dee did not show"); err != nil {
			t.Fatalf("RecordBlitzRuling: %v", err)
		}
		batches := gameBatches(t, a, b.slug)
		if err := a.ResetBlitzResult(ctx, b.slug, "2026", annBob); err != nil {
			t.Fatalf("ResetBlitzResult(Ann v Bob): %v", err)
		}
		ed, err := a.BlitzEdition(ctx, b.slug, "2026")
		if err != nil {
			t.Fatalf("BlitzEdition: %v", err)
		}
		if m := matchOf(t, ed, annBob); m.Result != "" || m.Game != nil || m.DecidedAt != nil {
			t.Errorf("Ann v Bob once reset = %q, want no result and no game", resultLine(m))
		}
		if m := matchOf(t, ed, cyDee); m.Result != "a" {
			t.Errorf("Cy v Dee = %q, want its ruling kept", resultLine(m))
		}
		if g, bt, s, gm := playedRows(t, a, b.slug, batches); g+bt+s+gm != 0 {
			t.Errorf("left after the reset: %d games, %d batches, %d stages, %d group members; want none", g, bt, s, gm)
		}
		for range 2 {
			if err := a.ResetBlitzResult(ctx, b.slug, "2026", cyDee); err != nil {
				t.Errorf("ResetBlitzResult(Cy v Dee), a ruling, then nothing to undo: %v", err)
			}
		}
		if err := a.RecordBlitzGame(ctx, b.slug, "2026", annBob, 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(180, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
			t.Errorf("recording Ann v Bob again with the code reset: %v", err)
		}
	})

	t.Run("resetting a match opens it to players again", func(t *testing.T) {
		a, p, reader, ids, matches, b := reportsFixture(t)
		ctx := context.Background()
		if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
			t.Fatalf("ReportBlitzGame: %v", err)
		}
		if err := p.FlagBlitzResult(ctx, tokenHash(b.n("bob")), b.slug, "2026", matches[0], 1, "wrong", reportsAt); err != nil {
			t.Fatalf("FlagBlitzResult: %v", err)
		}
		if err := a.KeepBlitzReport(ctx, b.slug, "2026", matches[0], 1); err != nil {
			t.Fatalf("KeepBlitzReport: %v", err)
		}
		if err := a.ResetBlitzResult(ctx, b.slug, "2026", matches[0]); err != nil {
			t.Fatalf("ResetBlitzResult: %v", err)
		}
		if got := reportLine(matchNow(t, b, reader, matches[0]), ids); got != "- by=- flag=" {
			t.Errorf("the report after a reset = %q, want none", got)
		}
		var games int
		if err := a.pool.QueryRow(ctx, "SELECT count(*) FROM games WHERE share_code = 'REP-1'").Scan(&games); err != nil || games != 0 {
			t.Errorf("games with the reset report's code = %d, %v; want 0", games, err)
		}
		if err := p.ReportBlitzGame(ctx, tokenHash(b.n("bob")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
			t.Errorf("reporting after a reset = %v, want nil", err)
		}
	})

	t.Run("a rounds results are reset together", func(t *testing.T) {
		a, _, _, matches, b := blitzRoundOne(t)
		ctx := context.Background()
		for i, m := range matches {
			if err := a.RecordBlitzGame(ctx, b.slug, "2026", m, 1, BlitzGame{ShareCode: []string{b.code("ABCD1234"), ""}[i], A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
				t.Fatalf("RecordBlitzGame: %v", err)
			}
		}
		round := roundID(t, b, a, 1)
		batches := gameBatches(t, a, b.slug)
		if err := a.ResetBlitzRound(ctx, b.slug, "2026", round); err != nil {
			t.Fatalf("ResetBlitzRound: %v", err)
		}
		ed, err := a.BlitzEdition(ctx, b.slug, "2026")
		if err != nil {
			t.Fatalf("BlitzEdition: %v", err)
		}
		if len(ed.Rounds) != 1 || ed.Rounds[0].PublishedAt == nil || len(ed.Rounds[0].Matches) != 2 {
			t.Fatalf("rounds once reset = %v, want round 1 published with its two matches", roundLines(ed.Rounds))
		}
		for _, m := range ed.Rounds[0].Matches {
			if m.Result != "" || m.Game != nil {
				t.Errorf("match %d once reset = %q, want no result", m.ID, resultLine(m))
			}
		}
		if g, bt, s, gm := playedRows(t, a, b.slug, batches); g+bt+s+gm != 0 {
			t.Errorf("left after the reset: %d games, %d batches, %d stages, %d group members; want none", g, bt, s, gm)
		}
		if err := a.DeleteBlitzRound(ctx, b.slug, "2026", round); err != nil {
			t.Errorf("deleting the round once reset: %v", err)
		}
	})

	t.Run("an edition is reset to its entrants", func(t *testing.T) {
		a, _, ids, matches, b := blitzRoundOne(t)
		ctx := context.Background()
		if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
			t.Fatalf("RecordBlitzGame: %v", err)
		}
		if err := a.RecordBlitzRuling(ctx, b.slug, "2026", matches[1], "a", "Dee did not show"); err != nil {
			t.Fatalf("RecordBlitzRuling: %v", err)
		}
		markDropped(t, a, ids[1])
		if _, err := a.SkipBlitzRound(ctx, b.slug, "2026", ids[3]); err != nil {
			t.Fatalf("SkipBlitzRound: %v", err)
		}
		points := blitz.Scoring{Win: 3, Draw: 1, ForfeitWin: 3, Bye: 3}
		if err := a.SetBlitzPoints(ctx, b.slug, "2026", points); err != nil {
			t.Fatalf("SetBlitzPoints: %v", err)
		}
		batches := gameBatches(t, a, b.slug)
		if err := a.ResetBlitzEdition(ctx, b.slug, "2026"); err != nil {
			t.Fatalf("ResetBlitzEdition: %v", err)
		}
		ed, err := a.BlitzEdition(ctx, b.slug, "2026")
		if err != nil {
			t.Fatalf("BlitzEdition: %v", err)
		}
		if len(ed.Rounds) != 0 {
			t.Errorf("rounds once reset = %v, want none", roundLines(ed.Rounds))
		}
		if len(ed.Entrants) != 4 {
			t.Errorf("entrants once reset = %d, want all 4 kept", len(ed.Entrants))
		}
		for _, e := range ed.Entrants {
			if e.Status != "active" || len(e.Skips) != 0 {
				t.Errorf("%s once reset = %s with skips %v, want in with none", e.Name, e.Status, e.Skips)
			}
		}
		if ed.Points != points {
			t.Errorf("points once reset = %+v, want the edition's %+v kept", ed.Points, points)
		}
		if g, bt, s, gm := playedRows(t, a, b.slug, batches); g+bt+s+gm != 0 {
			t.Errorf("left after the reset: %d games, %d batches, %d stages, %d group members; want none", g, bt, s, gm)
		}
	})

	t.Run("resetting a best of three deletes its games and keeps the agreement", func(t *testing.T) {
		a, p, reader, _, _, matches, b := bestOfThree(t, 3)
		agreed(t, b, p, matches[0])
		ctx := context.Background()
		for i, by := range []string{"a", "a"} {
			if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], i+1, won(b.code("RESET-")+digit(i+1), by)); err != nil {
				t.Fatalf("RecordBlitzGame(game %d): %v", i+1, err)
			}
		}
		if err := a.ResetBlitzResult(ctx, b.slug, "2026", matches[0]); err != nil {
			t.Fatalf("ResetBlitzResult: %v", err)
		}
		if m := matchNow(t, b, reader, matches[0]); m.Result != "" || len(m.Games) != 0 || m.BestOf != 3 {
			t.Errorf("after the reset: result %q, %d games, best of %d; want none, none, 3", m.Result, len(m.Games), m.BestOf)
		}
		if got := rowsOf(t, a.pool.(*pgxpool.Pool), "SELECT share_code FROM games WHERE share_code LIKE 'RESET-%'"); len(got) != 0 {
			t.Errorf("games left after the reset = %q, want none", got)
		}
	})
}

func TestOnlyTheLatestRoundIsReset(t *testing.T) {
	a, _, ids, matches, b := blitzRoundOne(t)
	ctx := context.Background()
	for _, m := range matches {
		if err := a.RecordBlitzRuling(ctx, b.slug, "2026", m, "a", "a forfeit"); err != nil {
			t.Fatalf("RecordBlitzRuling: %v", err)
		}
	}
	r2, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 2, Matches: []BlitzMatch{{A: ids[0], B: &ids[2]}, {A: ids[1]}}})
	if err != nil {
		t.Fatalf("AddBlitzRound: %v", err)
	}
	tests := []struct {
		name string
		do   func() error
		want error
	}{
		{"a result of an earlier round", func() error { return a.ResetBlitzResult(ctx, b.slug, "2026", matches[0]) }, ErrBlitzNotLatest},
		{"an earlier round", func() error { return a.ResetBlitzRound(ctx, b.slug, "2026", roundID(t, b, a, 1)) }, ErrBlitzNotLatest},
		{"a bye", func() error { return a.ResetBlitzResult(ctx, b.slug, "2026", r2.Matches[1].ID) }, ErrBlitzBye},
		{"an unknown match", func() error { return a.ResetBlitzResult(ctx, b.slug, "2026", 999) }, ErrNoBlitzMatch},
		{"an unknown round", func() error { return a.ResetBlitzRound(ctx, b.slug, "2026", 999) }, ErrNoBlitzRound},
		{"an unknown edition", func() error { return a.ResetBlitzEdition(ctx, b.slug, "2027") }, ErrNoBlitzEdition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.do(); !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAGameInARatingsRunIsResetToo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		reset func(a *AdminStore, match, round int64, b built) error
	}{
		{"the result", func(a *AdminStore, match, _ int64, b built) error {
			return a.ResetBlitzResult(context.Background(), b.slug, "2026", match)
		}},
		{"the round", func(a *AdminStore, _, round int64, b built) error {
			return a.ResetBlitzRound(context.Background(), b.slug, "2026", round)
		}},
		{"the edition", func(a *AdminStore, _, _ int64, b built) error {
			return a.ResetBlitzEdition(context.Background(), b.slug, "2026")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, a, b := blitzFixture(t)
			ctx := context.Background()
			ids, err := a.AddBlitzEntrants(ctx, b.slug, "2026", []BlitzEntrant{{Name: b.n("Ann"), Zone: "UTC"}, {Name: b.n("Bob"), Zone: "UTC"}})
			if err != nil {
				t.Fatalf("AddBlitzEntrants: %v", err)
			}
			r, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 1, Matches: []BlitzMatch{{A: ids[0], B: &ids[1]}}})
			if err != nil {
				t.Fatalf("AddBlitzRound: %v", err)
			}
			if err := a.RecordBlitzGame(ctx, b.slug, "2026", r.Matches[0].ID, 1, BlitzGame{ShareCode: b.code("ABCD1234"), A: finished(250, 1), B: finished(200, 2), Finished: finishedAt}); err != nil {
				t.Fatalf("RecordBlitzGame: %v", err)
			}
			ed, err := a.BlitzEdition(ctx, b.slug, "2026")
			if err != nil {
				t.Fatalf("BlitzEdition: %v", err)
			}
			game, run := *matchOf(t, ed, r.Matches[0].ID).GameID, publishedRun(t, pool)
			classifyGame(t, pool, run, game, "international", classified{season: 2026, nameSeason: 2026})
			if _, err := pool.Exec(ctx, `
				INSERT INTO pairwise_matches (run_id, match_id, date, tournament, player_count, player_a, player_b, score_a, score_b, outcome_a, weight, glicko_eligible)
				VALUES ($1, $2, '2026-10-15', 'US Open', 2, $3, $4, 250, 200, 1, 1, false)`, run, game, playerID(t, pool, b.n("Ann")), playerID(t, pool, b.n("Bob"))); err != nil {
				t.Fatalf("pairing the game in the run: %v", err)
			}
			if err := tt.reset(a, r.Matches[0].ID, r.ID, b); err != nil {
				t.Fatalf("resetting %s: %v", tt.name, err)
			}
			var left int
			if err := pool.QueryRow(ctx, `
				SELECT (SELECT count(*) FROM games WHERE game_id = $1) + (SELECT count(*) FROM tournament_games WHERE match_id = $1)
				     + (SELECT count(*) FROM pairwise_matches WHERE match_id = $1)`, game).Scan(&left); err != nil || left != 0 {
				t.Errorf("the game and the run's rows for it after the reset = %d, %v; want none", left, err)
			}
		})
	}
}
