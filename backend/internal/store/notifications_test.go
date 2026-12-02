//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// sendsAt is when the tests' outbox is sent, after the reports.
var sendsAt = reportsAt.Add(time.Minute)

// webhook is an invented Discord webhook URL, numbered n.
func webhook(n int) string {
	return fmt.Sprintf("https://discord.com/api/webhooks/10000000000000000%d/token-%d", n, n)
}

// endpoint adds an endpoint named name taking events, and returns its id.
func endpoint(t *testing.T, a *AdminStore, name string, n int, events ...string) int64 {
	t.Helper()
	id, err := a.AddNotificationEndpoint(context.Background(), NotificationEndpoint{Name: name, URL: webhook(n), Format: "discord", Events: events}, reportsAt)
	if err != nil {
		t.Fatalf("AddNotificationEndpoint(%s): %v", name, err)
	}
	return id
}

// outboxFixture is reportsFixture with its link requests already answered and sent, the admin store on the admin
// login, and one endpoint taking every event.
func outboxFixture(t *testing.T) (*AdminStore, *PlayerStore, []int64, built) {
	t.Helper()
	alone(t) // sends every due notification
	a, p, _, _, matches, b := reportsFixture(t)
	admin := NewAdminStore(asAdminLogin(t, a.pool.(*pgxpool.Pool)))
	endpoint(t, admin, "Everything", 1, "link_request", "blitz_report", "blitz_flag")
	if got := sent(t, admin, sendsAt); len(got) != 0 {
		t.Fatalf("the fixture's answered requests sent %q, want nothing", got)
	}
	return admin, p, matches, b
}

// sent sends the outbox's due notifications at now and returns each as notificationLine writes it.
func sent(t *testing.T, a *AdminStore, now time.Time) []string {
	t.Helper()
	var got []string
	if _, err := a.SendNotifications(context.Background(), now, 10, func(_ context.Context, n Notification, _ NotificationEndpoint) error {
		got = append(got, notificationLine(n))
		return nil
	}); err != nil {
		t.Fatalf("SendNotifications: %v", err)
	}
	return got
}

// notificationLine writes what a notification tells, without its id.
func notificationLine(n Notification) string {
	switch n.Kind {
	case "sign_up":
		return fmt.Sprintf("%s name=%s sign-ins=%s linked=%s", n.Kind, n.Name, strings.Join(n.SignIns, ","), n.LinkedHow)
	case "link_request":
		return fmt.Sprintf("%s name=%s sign-ins=%s", n.Kind, n.Name, strings.Join(n.SignIns, ","))
	}
	return fmt.Sprintf("%s %s/%s %q round=%d %s v %s result=%s by=%s corrected=%t flag=%s", n.Kind, n.Slug, n.Edition, n.Series,
		n.Round, n.A, n.B, n.Result, n.ReportedBy, n.Corrected, n.FlagReason)
}

func TestOnlyOnePassSendsAtATimeSoNotificationsGoInOrder(t *testing.T) {
	a, p, _, b := outboxFixture(t)
	ctx := context.Background()
	for _, who := range []struct{ id, user, name string }{{b.id("100000000000000005"), b.n("eve"), b.n("Eve")}, {b.id("100000000000000006"), b.n("fay"), "Fay"}} {
		l := signedIn(t, p, discordID(who.id, who.user, who.name), who.user)
		if err := p.RequestLink(ctx, l.ID, who.name, reportsAt); err != nil {
			t.Fatalf("RequestLink(%s): %v", who.name, err)
		}
	}
	var first []string
	var meanwhile []string
	// A sign-in's own notification, which this endpoint does not take, comes first: 2 is Eve's sign-in and request.
	got, err := a.SendNotifications(ctx, sendsAt, 2, func(_ context.Context, n Notification, _ NotificationEndpoint) error {
		first = append(first, notificationLine(n))
		meanwhile = sent(t, a, sendsAt)
		return nil
	})
	if err != nil || got != (NotificationsSent{Sent: 1}) {
		t.Fatalf("SendNotifications(2) = %+v, %v (first %q, meanwhile %q); want Eve's request sent", got, err, first, meanwhile)
	}
	if len(meanwhile) != 0 {
		t.Errorf("a second pass meanwhile sent %q, want nothing: it would go ahead of the first pass's next", meanwhile)
	}
	if rest := sent(t, a, sendsAt); len(rest) != 1 || len(first) != 1 || rest[0] == first[0] {
		t.Errorf("sent %q then %q, want each report once, in turn", first, rest)
	}
}

func TestANotificationBeingSentIsNotSentTwice(t *testing.T) {
	a, p, matches, b := outboxFixture(t)
	ctx := context.Background()
	if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
		t.Fatalf("ReportBlitzGame: %v", err)
	}
	var meanwhile []string
	got, err := a.SendNotifications(ctx, sendsAt, 10, func(context.Context, Notification, NotificationEndpoint) error {
		meanwhile = sent(t, a, sendsAt)
		return nil
	})
	if err != nil || got != (NotificationsSent{Sent: 1}) {
		t.Fatalf("SendNotifications = %+v, %v; want 1 sent", got, err)
	}
	if len(meanwhile) != 0 {
		t.Errorf("a second sender meanwhile sent %q, want nothing", meanwhile)
	}
}

func TestTheDatabaseRefusesABadNotificationEndpoint(t *testing.T) {
	t.Parallel()
	t.Run("the database refuses a bad notification endpoint", func(t *testing.T) {
		good := NotificationEndpoint{Name: "Admins", URL: webhook(2), Format: "discord", Events: []string{"link_request"}}
		tests := []struct {
			name   string
			change func(e *NotificationEndpoint)
		}{
			{"no name", func(e *NotificationEndpoint) { e.Name = "  " }},
			{"a name over 100 characters", func(e *NotificationEndpoint) { e.Name = strings.Repeat("a", 101) }},
			{"a URL that is not Discord's", func(e *NotificationEndpoint) { e.URL = "https://example.com/api/webhooks/100000000000000002/token" }},
			{"a Discord URL over http", func(e *NotificationEndpoint) { e.URL = strings.Replace(webhook(2), "https", "http", 1) }},
			{"a Discord URL that is not a webhook", func(e *NotificationEndpoint) { e.URL = "https://discord.com/channels/100000000000000002/2" }},
			{"a Discord webhook URL with more after it", func(e *NotificationEndpoint) { e.URL = webhook(2) + "/../x" }},
			{"another format", func(e *NotificationEndpoint) { e.Format = "slack" }},
			{"no format", func(e *NotificationEndpoint) { e.Format = "" }},
			{"an unknown event", func(e *NotificationEndpoint) { e.Events = []string{"link_request", "pizza"} }},
			{"a prefix over 20 characters", func(e *NotificationEndpoint) { e.Prefix = strings.Repeat("a", 21) }},
		}
		a := NewAdminStore(asAdminLogin(t, shared(t)))
		ctx := context.Background()
		id := endpoint(t, a, "Kept", 3, "link_request")
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				e := good
				tt.change(&e)
				if _, err := a.AddNotificationEndpoint(ctx, e, reportsAt); !errors.Is(err, ErrBadNotificationEndpoint) {
					t.Errorf("AddNotificationEndpoint: %v, want ErrBadNotificationEndpoint", err)
				}
				e.ID = id
				if err := a.SetNotificationEndpoint(ctx, e); !errors.Is(err, ErrBadNotificationEndpoint) {
					t.Errorf("SetNotificationEndpoint: %v, want ErrBadNotificationEndpoint", err)
				}
			})
		}
	})

	t.Run("an endpoint is not added without AURL", func(t *testing.T) {
		a := NewAdminStore(asAdminLogin(t, shared(t)))
		_, err := a.AddNotificationEndpoint(context.Background(), NotificationEndpoint{Name: "Admins", Format: "discord", Events: []string{"link_request"}}, reportsAt)
		if !errors.Is(err, ErrBadNotificationEndpoint) {
			t.Errorf("AddNotificationEndpoint without a URL: %v, want ErrBadNotificationEndpoint", err)
		}
	})

	t.Run("an endpoint keeps its options and the database checks them", func(t *testing.T) {
		ctx := context.Background()
		a, _ := feedStore(t)
		good := NotificationEndpoint{Name: "Posts", URL: webhook(1), Format: "discord", Username: "TTA News",
			AvatarURL: "https://example.com/news.png", Forum: true, RoleID: "100000000000000002", Paused: true,
			ThreadID: "100000000000000021", BlitzReminderHours: 6, Look: EmbedLook{Colour: "#123abc", Text: "short"}}
		id, err := a.AddNotificationEndpoint(ctx, good, rssAt)
		if err != nil {
			t.Fatalf("AddNotificationEndpoint: %v", err)
		}
		e, _ := a.NotificationEndpoint(ctx, id)
		if e.Username != good.Username || e.AvatarURL != good.AvatarURL || !e.Forum || e.RoleID != good.RoleID || !e.Paused || e.Look != good.Look ||
			e.ThreadID != good.ThreadID || e.BlitzReminderHours != 6 {
			t.Errorf("endpoint = %+v, want its options kept", e)
		}
		for _, tt := range []struct {
			name string
			edit func(e *NotificationEndpoint)
		}{
			{"a name Discord refuses", func(e *NotificationEndpoint) { e.Username = "Discord bot" }},
			{"an avatar over http", func(e *NotificationEndpoint) { e.AvatarURL = "http://example.com/a.png" }},
			{"a role that is not an id", func(e *NotificationEndpoint) { e.RoleID = "@mods" }},
			{"a thread that is not an id", func(e *NotificationEndpoint) { e.ThreadID = "https://discord.com/channels/1/2/3" }},
			{"a reminder over a week ahead", func(e *NotificationEndpoint) { e.BlitzReminderHours = 169 }},
			{"a colour without #", func(e *NotificationEndpoint) { e.Look.Colour = "123abc" }},
			{"a colour name", func(e *NotificationEndpoint) { e.Look.Colour = "orange" }},
			{"an unknown text choice", func(e *NotificationEndpoint) { e.Look.Text = "some" }},
		} {
			t.Run(tt.name, func(t *testing.T) {
				bad := good
				bad.ID = id
				tt.edit(&bad)
				if err := a.SetNotificationEndpoint(ctx, bad); !errors.Is(err, ErrBadNotificationEndpoint) {
					t.Errorf("SetNotificationEndpoint: err = %v, want %v", err, ErrBadNotificationEndpoint)
				}
			})
		}
	})

	t.Run("an endpoint keeps its feeds and refuses an unknown one", func(t *testing.T) {
		ctx := context.Background()
		a, b := feedStore(t)
		one, two := rssFeed(t, b, a, 1), rssFeed(t, b, a, 2)
		id, err := a.AddNotificationEndpoint(ctx, NotificationEndpoint{Name: "News", URL: webhook(1), Format: "discord", Feeds: []int64{two, one, two}}, rssAt)
		if err != nil {
			t.Fatalf("AddNotificationEndpoint: %v", err)
		}
		if e, _ := a.NotificationEndpoint(ctx, id); !slices.Equal(e.Feeds, []int64{one, two}) {
			t.Errorf("feeds = %v, want %v", e.Feeds, []int64{one, two})
		}
		if err := a.SetNotificationEndpoint(ctx, NotificationEndpoint{ID: id, Name: "News", URL: webhook(1), Format: "discord", Feeds: []int64{two}}); err != nil {
			t.Fatalf("SetNotificationEndpoint: %v", err)
		}
		if e, _ := a.NotificationEndpoint(ctx, id); !slices.Equal(e.Feeds, []int64{two}) {
			t.Errorf("feeds after a change = %v, want %v", e.Feeds, []int64{two})
		}
		if err := a.SetNotificationEndpoint(ctx, NotificationEndpoint{ID: id, Name: "News", URL: webhook(1), Format: "discord", Feeds: []int64{999}}); !errors.Is(err, ErrBadNotificationEndpoint) {
			t.Errorf("an unknown feed: err = %v, want %v", err, ErrBadNotificationEndpoint)
		}
		if err := a.RemoveRSSFeed(ctx, two); err != nil {
			t.Fatalf("RemoveRSSFeed: %v", err)
		}
		if e, _ := a.NotificationEndpoint(ctx, id); len(e.Feeds) != 0 {
			t.Errorf("feeds after the feed was removed = %v, want none", e.Feeds)
		}
	})
}

func TestACorrectionMadeWhileTheReportIsSentIsSentNext(t *testing.T) {
	a, p, matches, b := outboxFixture(t)
	ctx := context.Background()
	if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, reported(b.code("REP-1")), reportsAt); err != nil {
		t.Fatalf("ReportBlitzGame: %v", err)
	}
	var first []string
	if _, err := a.SendNotifications(ctx, sendsAt, 10, func(_ context.Context, n Notification, _ NotificationEndpoint) error {
		first = append(first, notificationLine(n))
		corrected := BlitzGame{ShareCode: b.code("REP-2"), A: finished(40, 1), B: finished(55, 2), Finished: finishedAt}
		if err := p.ReportBlitzGame(ctx, tokenHash(b.n("ann")), b.slug, "2026", matches[0], 1, corrected, reportsAt); err != nil {
			t.Errorf("ReportBlitzGame(the correction): %v", err)
		}
		return nil
	}); err != nil {
		t.Fatalf("SendNotifications: %v", err)
	}
	want := []string{
		`blitz_report us_open/2026 "US Open" round=1 Ann v Bob result=a by=Ann corrected=false flag=`,
		`blitz_report us_open/2026 "US Open" round=1 Ann v Bob result=b by=Ann corrected=true flag=`,
	}
	if got := append(first, sent(t, a, sendsAt)...); !slices.Equal(got, want) {
		t.Errorf("sent = %q, want %q", got, want)
	}
}
