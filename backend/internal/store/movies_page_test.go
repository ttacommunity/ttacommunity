//go:build integration

package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	aliceChannel = "UC0000000000000000000001"
	bobChannel   = "UC0000000000000000000002"
)

// moviesFixtureAndOwner is moviesFixture, with the owner's pool for adding more.
func moviesFixtureAndOwner(t *testing.T) (*RatingsReader, *pgxpool.Pool) {
	t.Helper()
	pool := alone(t) // the Movies feed lists every channel's videos
	ctx := context.Background()
	addPlayers(t, pool, "Alice")
	a := NewAdminStore(asAdminLogin(t, pool))
	now := time.Date(2026, 11, 14, 15, 0, 0, 0, time.UTC)
	alice := "Alice"
	if _, err := a.AddMovieChannel(ctx, aliceChannel, "Alice Casts", &alice, false, now); err != nil {
		t.Fatalf("AddMovieChannel Alice: %v", err)
	}
	if _, err := a.AddMovieChannel(ctx, bobChannel, "Bob Plays", nil, false, now); err != nil {
		t.Fatalf("AddMovieChannel Bob: %v", err)
	}
	save := func(id, channel, title string, at time.Time, tta bool) {
		v := PushedVideo{VideoID: id, ChannelID: channel, Title: title, PublishedAt: at, ThumbnailURL: "x", TTA: tta, Reason: "invented"}
		if err := a.SaveMovieVideo(ctx, v, now); err != nil {
			t.Fatalf("SaveMovieVideo %s: %v", id, err)
		}
	}
	for i := 1; i <= 30; i++ {
		save(fmt.Sprintf("alice%06d", i), aliceChannel, fmt.Sprintf("Game %02d", i), now.Add(time.Duration(i-40)*time.Hour), true)
	}
	save("bob00000001", bobChannel, "Another Opening", now.Add(-time.Minute), true)
	save("bob00000002", bobChannel, "Zebra Strategy", now.Add(-100*time.Hour), true)
	save("bob00000003", bobChannel, "Chess Stream", now, false)
	return NewRatingsReader(asReader(t, pool)), pool
}
