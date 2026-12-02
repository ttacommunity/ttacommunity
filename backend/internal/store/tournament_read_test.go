//go:build integration

package store

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// classified is a game as the engine classifies it.
type classified struct {
	season, nameSeason int
	division, source   *string
	inRecords          bool
}

func classifyGame(t *testing.T, pool *pgxpool.Pool, run, match int64, series string, c classified) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO tournament_games (run_id, match_id, series, season, name_season, division, group_label, division_source, in_records)
		VALUES ($1, $2, $8, $3, $4, $5, $5, $6, $7)`, run, match, c.season, c.nameSeason, c.division, c.source, c.inRecords, series)
	if err != nil {
		t.Fatalf("classifying game %d: %v", match, err)
	}
}
