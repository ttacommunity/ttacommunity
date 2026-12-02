//go:build integration

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"ttacommunity/backend/internal/challenges"

	"github.com/jackc/pgx/v5/pgxpool"
)

// challenge is a valid challenge of the original set with this id and name.
func challenge(id, name string) challenges.Challenge {
	return challenges.Challenge{ID: id, Set: "original", Group: "classic", Difficulty: 1, Players: 2, Name: name,
		Rules: []string{"Win."}, Opponents: json.RawMessage(`[{"level": "easy", "name": null, "flags": {}}]`)}
}

// withChallengeEntries loads challenges 1ai and 2ai and imports entries, returning the report.
func withChallengeEntries(t *testing.T, pool *pgxpool.Pool, entries ...challenges.ImportedEntry) ChallengeEntriesImported {
	t.Helper()
	ctx := context.Background()
	if _, err := ReplaceChallenges(ctx, pool, []challenges.Challenge{challenge("1ai", "First"), challenge("2ai", "Second")}); err != nil {
		t.Fatalf("ReplaceChallenges: %v", err)
	}
	got, err := ImportChallengeEntries(ctx, pool, entries)
	if err != nil {
		t.Fatalf("ImportChallengeEntries: %v", err)
	}
	return got
}

// imported is an entry from the old site for challenge 1ai, by old id, name and domination, entered on day d of 2025.
func imported(id int64, name string, domination, d int) challenges.ImportedEntry {
	return challenges.ImportedEntry{OldID: id, Challenge: "1ai", Name: name, Domination: domination,
		At: time.Date(2025, 1, d, 12, 0, 0, 0, time.UTC), Source: "web"}
}

func TestImportChallengeEntriesLinksMembersByNameAddingTheNewOnes(t *testing.T) {
	t.Parallel()
	t.Run("import challenge entries links members by name adding the new ones", func(t *testing.T) {
		alone(t) // the challenges and their entries are one list for everyone
		pool, b := catalogue(t)
		ctx := context.Background()
		if _, err := pool.Exec(ctx, "INSERT INTO members (tta_name) VALUES ('Ann'); INSERT INTO players (name) VALUES ('Pat')"); err != nil {
			t.Fatalf("adding Ann and the player Pat: %v", err)
		}
		unknown := imported(5, "Cy", 10, 5)
		unknown.Challenge = "9ai"
		got := withChallengeEntries(t, pool, imported(1, b.n("ann"), 50, 1), imported(2, "Zed", 40, 2), imported(3, "zed", 45, 3), imported(4, "pat", 30, 4), unknown)
		if got.Imported != 4 || got.Linked != 4 || got.Members != 2 || len(got.Refused) != 1 || got.Refused[0].OldID != 5 {
			t.Errorf("ImportChallengeEntries = %+v, want 4 imported, all linked, 2 members added, entry 5 refused", got)
		}
		entries, err := NewRatingsReader(asReader(t, pool)).ChallengeEntries(ctx)
		if err != nil {
			t.Fatalf("ChallengeEntries: %v", err)
		}
		var lines []string
		for _, e := range entries {
			lines = append(lines, fmt.Sprintf("%s linked=%v", e.Player, e.Member != nil))
		}
		if got, want := strings.Join(lines, ", "), "Ann linked=true, Zed linked=true, Zed linked=true, Pat linked=true"; got != want {
			t.Errorf("entries = %q, want %q (a linked entry shows the member's name)", got, want)
		}
		members := rowsOf(t, pool, "SELECT tta_name || ':' || coalesce(player_id::text, '-') FROM members ORDER BY tta_name")
		if len(members) != 3 || members[0] != "Ann:-" || !strings.HasPrefix(members[1], "Pat:") || members[1] == "Pat:-" || members[2] != "Zed:-" {
			t.Errorf("members = %q, want Ann as before, Pat added with the player of that name, Zed added without one", members)
		}
	})

	t.Run("import challenge entries again replaces the imported entries", func(t *testing.T) {
		alone(t) // the challenges and their entries are one list for everyone
		pool, b := catalogue(t)
		withChallengeEntries(t, pool, imported(1, b.n("Ann"), 50, 1), imported(2, "Bob", 40, 2))
		got, err := ImportChallengeEntries(context.Background(), pool, []challenges.ImportedEntry{imported(1, b.n("Ann"), 55, 1)})
		if err != nil {
			t.Fatalf("ImportChallengeEntries again: %v", err)
		}
		if got.Replaced != 2 || got.Imported != 1 {
			t.Errorf("ImportChallengeEntries again = %+v, want 2 replaced, 1 imported", got)
		}
	})

	t.Run("reimporting keeps entries made here", func(t *testing.T) {
		pool, p, r, b := submitting(t)
		ctx := context.Background()
		if _, err := p.SubmitChallengeEntries(ctx, tokenHash(b.n("ann")), []challenges.Submission{{Challenge: "1ai", Domination: 90}}, signInAt); err != nil {
			t.Fatalf("SubmitChallengeEntries: %v", err)
		}
		if _, err := ImportChallengeEntries(ctx, pool, []challenges.ImportedEntry{imported(2, "Old", 45, 2)}); err != nil {
			t.Fatalf("ImportChallengeEntries: %v", err)
		}
		entries, err := r.ChallengeEntries(ctx)
		if err != nil {
			t.Fatalf("ChallengeEntries: %v", err)
		}
		if len(entries) != 2 || entries[0].Player != b.n("Ann") || entries[1].Domination != 45 {
			t.Errorf("entries = %+v, want Ann's kept and the old one replaced", entries)
		}
	})
}

func TestTheSiteSeesNoHiddenEntry(t *testing.T) {
	alone(t) // the challenges and their entries are one list for everyone
	pool, b := catalogue(t)
	hidden := imported(2, "Bob", 90, 2)
	hidden.Hidden, hidden.HiddenReason = true, "a duplicate"
	withChallengeEntries(t, pool, imported(1, b.n("Ann"), 50, 1), hidden)
	entries, err := NewRatingsReader(asReader(t, pool)).ChallengeEntries(context.Background())
	if err != nil {
		t.Fatalf("ChallengeEntries: %v", err)
	}
	if len(entries) != 1 || entries[0].Player != b.n("Ann") {
		t.Errorf("entries = %+v, want only Ann's", entries)
	}
}
