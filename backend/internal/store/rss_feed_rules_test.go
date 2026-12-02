// Unit tests of an RSS feed's title, the items it keeps and what the database's refusals mean: no database.
package store

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestFeedTitle(t *testing.T) {
	if got := feedTitle("  News  "); got != "News" {
		t.Errorf("feedTitle = %q, want it trimmed", got)
	}
	if got := feedTitle(strings.Repeat("é", maxFeedTitle+5)); len([]rune(got)) != maxFeedTitle {
		t.Errorf("a long title keeps %d characters, want %d", len([]rune(got)), maxFeedTitle)
	}
}

func TestStoredItem(t *testing.T) {
	at := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	it := RSSItem{ItemID: "a1", Title: "Worlds", URL: "https://news.example.com/a1", Summary: "Text", ImageURL: "https://news.example.com/a1.png", PublishedAt: at}
	if got := storedItem(it, true); got != it {
		t.Errorf("a primed feed's item = %+v, want it whole", got)
	}
	if got := storedItem(it, false); got != (RSSItem{ItemID: "a1", PublishedAt: at}) {
		t.Errorf("a first read's item = %+v, want its id and date alone", got)
	}
}

func TestRSSFeedRefusal(t *testing.T) {
	for code, want := range map[string]error{"23514": ErrBadRSSFeed, "23505": ErrRSSFeedExists} {
		if err := rssFeedRefusal(&pgconn.PgError{Code: code}); !errors.Is(err, want) {
			t.Errorf("a refusal coded %s = %v, want %v", code, err, want)
		}
	}
	other := &pgconn.PgError{Code: "23502"}
	if err := rssFeedRefusal(other); err != other {
		t.Errorf("another refusal = %v, want it as it was", err)
	}
}
