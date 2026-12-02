// Unit tests of a notification endpoint's settings and what its feed options let through: no database.
package store

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestFeedOptionsMatchAStream(t *testing.T) {
	stream := TwitchNotice{Category: "Through the Ages", Title: "TTA league night"}
	tests := []struct {
		name string
		o    FeedOptions
		want bool
	}{
		{"no options pass everything", FeedOptions{}, true},
		{"its category, any case", FeedOptions{Categories: []string{"through the ages"}}, true},
		{"another category", FeedOptions{Categories: []string{"Chess"}}, false},
		{"a keyword in the title, any case", FeedOptions{Keywords: []string{"LEAGUE"}}, true},
		{"both needed by default", FeedOptions{Categories: []string{"Chess"}, Keywords: []string{"league"}}, false},
		{"either with any", FeedOptions{Categories: []string{"Chess"}, Keywords: []string{"league"}, Match: "any"}, true},
		{"neither with any", FeedOptions{Categories: []string{"Chess"}, Keywords: []string{"cup"}, Match: "any"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.o.matches(stream); got != tt.want {
				t.Errorf("matches = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFeedOptionsMatchATitleOrItem(t *testing.T) {
	o := FeedOptions{Keywords: []string{"Worlds"}}
	if !o.matchesTitle("the worlds final") || o.matchesTitle("a league night") || !(FeedOptions{}).matchesTitle("anything") {
		t.Error("matchesTitle: want a keyword in any case, none to pass everything")
	}
	if !o.matchesItem(RSSItem{Title: "News", Summary: "Worlds starts"}) || o.matchesItem(RSSItem{Title: "News", Summary: "Nothing"}) {
		t.Error("matchesItem: want a keyword in the title or the summary")
	}
}

func TestEndpointOptions(t *testing.T) {
	e := NotificationEndpoint{Feeds: []int64{1, 2}, FeedOptions: []FeedOptions{{Feed: 2, Keywords: []string{"x"}, WasLive: true}}}
	if o, ok := e.options(2); !ok || len(o.Keywords) != 1 {
		t.Errorf("options(2) = %+v, %v; want its own", o, ok)
	}
	if o, ok := e.options(1); !ok || o.Feed != 1 || len(o.Keywords) != 0 {
		t.Errorf("options(1) = %+v, %v; want the defaults for a feed taken without options", o, ok)
	}
	if _, ok := e.options(3); ok {
		t.Error("options(a feed not taken) = ok, want none")
	}
	if !e.TakesWasLive(2) || e.TakesWasLive(1) {
		t.Error("TakesWasLive: want feed 2's alone")
	}
}

func TestTrimEndpoint(t *testing.T) {
	got := trimEndpoint(NotificationEndpoint{Name: " Admins ", URL: " https://x ", Prefix: " [TTA] "})
	if got.Name != "Admins" || got.URL != "https://x" || got.Prefix != "[TTA]" {
		t.Errorf("trimmed = %q %q %q", got.Name, got.URL, got.Prefix)
	}
	if got.Kind != "webhook" || got.BlitzReminderHours != DefaultBlitzReminderHours || got.Look != DefaultLook || got.Events == nil || got.Feeds == nil {
		t.Errorf("defaults = kind %q, %d hours, look %+v, events %v, feeds %v", got.Kind, got.BlitzReminderHours, got.Look, got.Events, got.Feeds)
	}
	kept := trimEndpoint(NotificationEndpoint{Kind: "bot", BlitzReminderHours: 6, Look: EmbedLook{Colour: "#000000", Text: "none"}})
	if kept.Kind != "bot" || kept.BlitzReminderHours != 6 || kept.Look.Text != "none" {
		t.Errorf("given settings = %+v, want them kept", kept)
	}
}

func TestCleanWords(t *testing.T) {
	if got := cleanWords([]string{" tta ", "", "tta", "worlds"}); !slices.Equal(got, []string{"tta", "worlds"}) {
		t.Errorf("cleanWords = %q, want each once, trimmed, none empty", got)
	}
	if got := cleanWords(nil); got == nil {
		t.Error("cleanWords(nil) = nil, want an empty list")
	}
}

func TestFeedMatch(t *testing.T) {
	if feedMatch(FeedOptions{}) != "all" || feedMatch(FeedOptions{Match: "any"}) != "any" {
		t.Error("feedMatch: want all unless any is chosen")
	}
}

func TestWebhookID(t *testing.T) {
	for url, want := range map[string]string{
		"https://discord.com/api/webhooks/123456789012345678/token": "123456789012345678",
		"https://discord.com/api/webhooks/123456789012345678":       "",
		"https://example.test/hook":                                 "",
	} {
		if got := (NotificationEndpoint{URL: url}).WebhookID(); got != want {
			t.Errorf("WebhookID(%s) = %q, want %q", url, got, want)
		}
	}
}

func TestBadEndpoint(t *testing.T) {
	for _, code := range []string{"23514", "23502", "23503"} {
		if err := badEndpoint(fmt.Errorf("saving: %w", &pgconn.PgError{Code: code})); !errors.Is(err, ErrBadNotificationEndpoint) {
			t.Errorf("a refusal coded %s = %v, want ErrBadNotificationEndpoint", code, err)
		}
	}
	other := errors.New("down")
	if err := badEndpoint(other); !errors.Is(err, other) {
		t.Errorf("another error = %v, want it kept", err)
	}
}
