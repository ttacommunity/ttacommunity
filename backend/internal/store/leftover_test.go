//go:build integration

package store

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestLeftOverIsATestDatabaseMadeOverAnHourAgo(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	at := func(ago time.Duration) int64 { return now.Add(-ago).Unix() }
	for _, c := range []struct {
		name     string
		database string
		want     bool
	}{
		{"a test's copy made two hours ago", fmt.Sprintf("ratings_test_%d_ABCDEFGHIJKL", at(2*time.Hour)), true},
		{"a template made two hours ago", fmt.Sprintf("ratings_template_%d_ABCDEFGHIJKL", at(2*time.Hour)), true},
		{"a shared copy made two hours ago", fmt.Sprintf("ratings_shared_%d_ABCDEFGHIJKL", at(2*time.Hour)), true},
		{"made a minute ago", fmt.Sprintf("ratings_test_%d_ABCDEFGHIJKL", at(time.Minute)), false},
		{"made an hour ago to the second", fmt.Sprintf("ratings_test_%d_ABCDEFGHIJKL", at(time.Hour)), false},
		{"no time in its name", "ratings_test_ABCDEFGHIJKL", false},
		{"the ratings database", "ratings", false},
		{"a database that only starts alike", fmt.Sprintf("ratings_dev_%d_ABCDEFGHIJKL", at(2*time.Hour)), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := leftOver(c.database, now); got != c.want {
				t.Errorf("leftOver(%q) = %v, want %v", c.database, got, c.want)
			}
		})
	}
}

func TestARunDropsTheTestDatabasesAKilledRunLeft(t *testing.T) {
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatalf("connecting to the test server: %v", err)
	}
	// Registered first, so it runs after the cleanups that drop the databases below.
	t.Cleanup(func() { admin.Close(context.Background()) })
	old := fmt.Sprintf("ratings_test_%d_%s", time.Now().Add(-2*time.Hour).Unix(), rand.Text()[:12])
	fresh := testDBName("test")
	for _, name := range []string{old, fresh} {
		if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
			t.Fatalf("creating %s: %v", name, err)
		}
		t.Cleanup(func() {
			if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
				t.Errorf("dropping %s: %v", name, err)
			}
		})
	}

	if err := dropLeftOver(ctx, admin, time.Now()); err != nil {
		t.Fatalf("dropLeftOver: %v", err)
	}

	for name, want := range map[string]bool{old: false, fresh: true} {
		var exists bool
		if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
			t.Fatalf("looking for %s: %v", name, err)
		}
		if exists != want {
			t.Errorf("%s exists = %v, want %v", name, exists, want)
		}
	}
}
