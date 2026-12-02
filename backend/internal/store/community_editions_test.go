//go:build integration

package store

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// addEdition creates a shown community edition for year with the scores given as (player, event, score).
func addEdition(t *testing.T, pool *pgxpool.Pool, slug string, year int, scores ...any) {
	t.Helper()
	ctx := context.Background()
	if err := NewAdminStore(pool).CreateCommunityEdition(ctx, CommunityEdition{Slug: slug, Name: slug, Year: year, Visible: true}); err != nil {
		t.Fatalf("CreateCommunityEdition(%s): %v", slug, err)
	}
	for i := 0; i+2 < len(scores); i += 3 {
		if _, err := pool.Exec(ctx, "INSERT INTO community_scores (edition, player_id, event, score, source) VALUES ($1, $2, $3, $4, 'sheet')",
			slug, playerID(t, pool, scores[i].(string)), scores[i+1], scores[i+2]); err != nil {
			t.Fatalf("adding a score to %s: %v", slug, err)
		}
	}
}
