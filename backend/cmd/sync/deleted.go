// A sync asks CGE which players deleted their account and anonymises what we keep about them.
package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

// deletedWindow is how far back a sync asks: as long as CGE keeps deletions listed. Anonymising again changes
// nothing, so every sync asks for the whole of it.
const deletedWindow = 90 * 24 * time.Hour

// deletedSource is what a sync reads of CGE's deleted players: cge.App's.
type deletedSource interface {
	DeletedPlayers(ctx context.Context, since time.Time) ([]cge.Deleted, error)
}

// anonymiseDeleted asks src for the players who deleted their CGE account in the time CGE lists them for,
// anonymises them in pool's database (rolled back without apply) and writes the counts to w.
func anonymiseDeleted(ctx context.Context, w io.Writer, src deletedSource, pool *pgxpool.Pool, apply bool, now func() time.Time) error {
	from := now().Add(-deletedWindow)
	deleted, err := src.DeletedPlayers(ctx, from)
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
