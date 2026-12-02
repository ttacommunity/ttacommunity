//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// rssAt is when the tests' RSS feeds are read.
var rssAt = time.Date(2026, 11, 18, 1, 0, 0, 0, time.UTC)

// rssFeed adds an RSS feed read from an invented address numbered n, and returns its id.
func rssFeed(t *testing.T, b built, a *AdminStore, n int) int64 {
	t.Helper()
	id, err := a.AddRSSFeed(context.Background(), "https://news.example.com/"+b.n(fmt.Sprintf("feed-%d", n))+".xml", rssAt)
	if err != nil {
		t.Fatalf("AddRSSFeed: %v", err)
	}
	return id
}

// item is an invented item numbered n, with its title and summary.
func item(n int, title, summary string) RSSItem {
	return RSSItem{ItemID: fmt.Sprintf("https://news.example.com/item-%d", n), Title: title, URL: fmt.Sprintf("https://news.example.com/item-%d", n),
		Summary: summary, ImageURL: "https://news.example.com/item.png", PublishedAt: rssAt.Add(-time.Duration(n) * time.Minute)}
}

// recordItems records items for feed at now, titled "Example news", and returns how many it queued.
func recordItems(t *testing.T, a *AdminStore, feed int64, now time.Time, items ...RSSItem) int {
	t.Helper()
	queued, err := a.RecordRSSItems(context.Background(), feed, "Example news", items, now)
	if err != nil {
		t.Fatalf("RecordRSSItems: %v", err)
	}
	return queued
}

func TestRSSFeedsRefuseWhatTheDatabaseRefuses(t *testing.T) {
	ctx := context.Background()
	a, b := feedStore(t)
	rssFeed(t, b, a, 1)
	for _, tt := range []struct {
		name, url string
		want      error
	}{
		{"http", "http://news.example.com/feed.xml", ErrBadRSSFeed},
		{"no scheme", "news.example.com/feed.xml", ErrBadRSSFeed},
		{"a password", "https://user:secret@news.example.com/feed.xml", ErrBadRSSFeed},
		{"a space", "https://news.example.com/my feed.xml", ErrBadRSSFeed},
		{"too long", "https://news.example.com/" + strings.Repeat("a", 2000), ErrBadRSSFeed},
		{"one already there, in other letters", "https://NEWS.example.com/" + b.n("feed-1") + ".xml", ErrRSSFeedExists},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := a.AddRSSFeed(ctx, tt.url, rssAt); !errors.Is(err, tt.want) {
				t.Errorf("AddRSSFeed(%q): err = %v, want %v", tt.url, err, tt.want)
			}
		})
	}
	for name, err := range map[string]error{
		"pausing":  a.SetRSSFeed(ctx, -1, true),
		"removing": a.RemoveRSSFeed(ctx, -1),
	} {
		if !errors.Is(err, ErrNoRSSFeed) {
			t.Errorf("%s an unknown feed: err = %v, want %v", name, err, ErrNoRSSFeed)
		}
	}
	streamer := twitchFeed(t, b, a, "some_streamer", "100000001")
	if err := a.SetRSSFeed(ctx, streamer, true); !errors.Is(err, ErrNoRSSFeed) {
		t.Errorf("pausing a Twitch feed as RSS: err = %v, want %v", err, ErrNoRSSFeed)
	}
}
