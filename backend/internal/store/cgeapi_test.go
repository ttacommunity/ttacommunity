//go:build integration

package store

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestCGEAPIKnownSaysWhatWeDoNotHold(t *testing.T) {
	pool, b := catalogue(t)
	ensurePlayers(t, pool, b.n("ann"), b.n("bob"), b.n("cat"), b.n("old_cat"), b.n("dan"))
	addAccounts(t, pool,
		cgeAccount{CGEUser: int64(b.num(1)), Player: b.n("ann")},
		cgeAccount{CGEUser: int64(b.num(2)), Player: b.n("bob"), Name: b.n("Twin")},
		cgeAccount{CGEUser: int64(b.num(3)), Player: b.n("cat"), Name: b.n("Twin")},
		cgeAccount{CGEUser: int64(b.num(4)), Player: b.n("old_cat"), Name: b.n("Renewed"), Deleted: true},
		cgeAccount{CGEUser: int64(b.num(5)), Player: b.n("dan"), Name: b.n("Renewed")},
		cgeAccount{CGEUser: int64(b.num(6)), Player: b.n("old_cat"), Name: b.n("Gone"), Deleted: true},
	)
	addCGETournaments(t, pool, cgeTournament{ID: b.num(41), Name: "Held Cup", Status: "running"},
		cgeTournament{ID: b.num(42), Name: "Our Cup", Status: "running", Tournament: b.slug, Season: "2031"})
	exec(t, pool, "running the season here", `
		UPDATE tournaments t SET run_here = true FROM series se WHERE se.series_id = t.series_id AND se.slug = $1`, b.slug)
	addSampleGames(t, pool, game{name: b.n("coded"), date: time.Date(2031, 1, 2, 0, 0, 0, 0, time.UTC)})
	setShareCode(t, pool, b.n("coded"), b.code("KALOBE"))

	got, err := CGEAPIKnown(context.Background(), pool,
		[]int{b.num(41), b.num(42), b.num(43)},
		[]string{b.n("ANN"), b.n("Twin"), b.n("Renewed"), b.n("Gone"), b.n("Stranger")},
		[]string{b.code("KALOBE"), b.code("NEWONE")})
	if err != nil {
		t.Fatalf("CGEAPIKnown: %v", err)
	}
	if want := []int{b.num(43)}; !slices.Equal(got.NewTournaments, want) {
		t.Errorf("tournaments new to us = %v, want %v", got.NewTournaments, want)
	}
	if want := []int{b.num(42)}; !slices.Equal(got.RunHere, want) {
		t.Errorf("tournaments run here = %v, want %v", got.RunHere, want)
	}
	if want := []string{b.n("Gone"), b.n("Stranger")}; !slices.Equal(got.NoAccount, want) {
		t.Errorf("logins of no account = %v, want %v: one in another case and one beside a deleted account match", got.NoAccount, want)
	}
	if want := []string{b.n("Twin")}; !slices.Equal(got.SeveralAccounts, want) {
		t.Errorf("logins of several accounts = %v, want %v", got.SeveralAccounts, want)
	}
	if want := []string{b.code("NEWONE")}; !slices.Equal(got.NewCodes, want) {
		t.Errorf("share codes new to us = %v, want %v", got.NewCodes, want)
	}
}
