// The cge-deleted command: asks CGE which players deleted their account and anonymises what we keep about them.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

// deletedWindow is how far back the command asks when given no time: as long as CGE keeps deletions listed.
// Anonymising again changes nothing, so every run can ask for the whole of it.
const deletedWindow = 90 * 24 * time.Hour

// deletedSince is the time to ask CGE for deletions from: since, or deletedWindow before now when since is zero.
func deletedSince(since, now time.Time) time.Time {
	if since.IsZero() {
		return now.Add(-deletedWindow)
	}
	return since
}

// runCGEDeleted asks CGE, as the application of CGE_CLIENT_ID and CGE_CLIENT_SECRET, for the players who deleted
// their account since a time, anonymises them and writes the counts to w. Without apply it is rolled back, and a
// database whose schema is behind the code is refused; with it, the pending migrations are applied first.
func runCGEDeleted(w io.Writer, since time.Time, apply bool, now func() time.Time) error {
	id, secret := os.Getenv("CGE_CLIENT_ID"), os.Getenv("CGE_CLIENT_SECRET")
	if id == "" || secret == "" {
		return errors.New("CGE_CLIENT_ID and CGE_CLIENT_SECRET are not both set")
	}
	app, err := cge.NewApp(cge.Config{ClientID: id, ClientSecret: secret}, &http.Client{Timeout: 2 * time.Minute}, wait)
	if err != nil {
		return err
	}
	with := withCurrentRatings
	if apply {
		with = withRatings
	}
	return with(func(ctx context.Context, pool *pgxpool.Pool) error {
		from := deletedSince(since, now())
		deleted, err := app.DeletedPlayers(ctx, from)
		if err != nil {
			return err
		}
		ids := make([]string, len(deleted))
		for i, d := range deleted {
			ids[i] = d.ID
		}
		anonymise := store.DryRunAnonymiseCGEPlayers
		if apply {
			anonymise = store.AnonymiseCGEPlayers
		}
		got, err := anonymise(ctx, pool, ids, now())
		if err != nil {
			return err
		}
		writeCGEDeleted(w, from, len(ids), got, apply)
		return nil
	})
}

// writeCGEDeleted writes what anonymising n deleted players wrote, or with a dry run would write. It names no one.
func writeCGEDeleted(w io.Writer, since time.Time, n int, got store.CGEAnonymised, apply bool) {
	fmt.Fprintf(w, "CGE lists %d players who deleted their account since %s\n", n, since.UTC().Format(time.RFC3339))
	if apply {
		fmt.Fprint(w, "anonymised\n")
	} else {
		fmt.Fprint(w, "anonymising would write (nothing is written without -apply)\n")
	}
	fmt.Fprintf(w, "  known        %d of them hold something here that was not anonymised yet\n", got.Known)
	fmt.Fprintf(w, "  players      %d renamed and hidden, their earlier names deleted\n", got.Players)
	fmt.Fprintf(w, "  members      %d renamed, their details cleared\n", got.Members)
	fmt.Fprintf(w, "  sign-ins     %d CGE sign-ins deleted\n", got.SignIns)
	fmt.Fprintf(w, "  accounts     %d deleted (no other way in), %d unlinked from their member\n", got.AccountsDeleted, got.AccountsUnlinked)
}
