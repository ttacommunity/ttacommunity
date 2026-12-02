//go:build integration

package store

import (
	"context"
	"testing"
)

func adminTournament(t *testing.T, a *AdminStore, slug string) AdminTournament {
	t.Helper()
	got, err := a.Tournament(context.Background(), slug)
	if err != nil {
		t.Fatalf("Tournament(%s): %v", slug, err)
	}
	return got
}
