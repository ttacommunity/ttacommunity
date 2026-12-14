// A sync asks CGE which players deleted their account and anonymises what we keep about them.
package main

import (
	"context"
	"fmt"
	"io"
	"slices"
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

// anonymiseDeleted asks src for the players who deleted their CGE account in the time CGE lists them for, adds
// seen, the deleted accounts the tournaments just read hold (CGE lists only players who approved our
// application), anonymises them all in pool's database (rolled back without apply) and writes the counts to w.
func anonymiseDeleted(ctx context.Context, w io.Writer, src deletedSource, pool *pgxpool.Pool, seen []string, apply bool, now func() time.Time) error {
	from := now().Add(-deletedWindow)
	deleted, err := src.DeletedPlayers(ctx, from)
	if err != nil {
		return err
	}
	ids := deletedIDs(deleted, seen)
	anonymise := store.DryRunAnonymiseCGEPlayers
	if apply {
		anonymise = store.AnonymiseCGEPlayers
	}
	got, err := anonymise(ctx, pool, ids, now())
	if err != nil {
		return err
	}
	writeCGEDeleted(w, from, len(deleted), len(ids)-len(deleted), got, apply)
	return nil
}

// deletedIDs returns CGE's ids of the players to anonymise, each once: those CGE listed, then those of seen it
// did not list.
func deletedIDs(listed []cge.Deleted, seen []string) []string {
	var ids []string
	for _, d := range listed {
		if !slices.Contains(ids, d.ID) {
			ids = append(ids, d.ID)
		}
	}
	for _, id := range seen {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// writeCGEDeleted writes what anonymising the n deleted players CGE listed and the seen more the tournaments
// held wrote, or with a dry run would write. It names no one.
func writeCGEDeleted(w io.Writer, since time.Time, n, seen int, got store.CGEAnonymised, apply bool) {
	fmt.Fprintf(w, "CGE lists %d players who deleted their account since %s; the tournaments read hold %d more deleted accounts\n",
		n, since.UTC().Format(time.RFC3339), seen)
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
