//go:build integration

package store

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// feedStore is a fresh database's admin store, on the admin login as the job and the api use it.
func feedStore(t *testing.T) (*AdminStore, built) {
	t.Helper()
	pool := db(t)
	return NewAdminStore(asAdminLogin(t, pool)), build(pool, "feeds")
}

// newItem reads feed once, priming it, then records the new item n, which queues it.
func newItem(t *testing.T, a *AdminStore, feed int64, n int) {
	t.Helper()
	recordItems(t, a, feed, rssAt)
	recordItems(t, a, feed, rssAt.Add(time.Minute), item(n, fmt.Sprintf("Item %d", n), ""))
}

func TestSendingLocksNoEndpointWhileDiscordAnswers(t *testing.T) {
	ctx := context.Background()
	pool := alone(t) // sends every due notification
	a, other := NewAdminStore(asAdminLogin(t, pool)), NewAdminStore(asAdminLogin(t, pool))
	feed := rssFeed(t, build(pool, "feeds"), a, 1)
	var ids []int64
	for i, name := range []string{"First", "Second"} {
		id, err := a.AddNotificationEndpoint(ctx, NotificationEndpoint{Name: name, URL: webhook(i + 1), Format: "discord", Feeds: []int64{feed}}, rssAt)
		if err != nil {
			t.Fatalf("AddNotificationEndpoint(%s): %v", name, err)
		}
		ids = append(ids, id)
	}
	newItem(t, a, feed, 1)
	var editErr error
	if _, err := a.SendNotifications(ctx, rssAt.Add(time.Minute), 10, func(_ context.Context, _ Notification, e NotificationEndpoint) error {
		if e.ID == ids[1] {
			short, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			editErr = other.SetNotificationEndpoint(short, NotificationEndpoint{ID: ids[0], Name: "First, renamed", URL: webhook(1), Format: "discord", Feeds: []int64{feed}})
		}
		return nil
	}); err != nil {
		t.Fatalf("SendNotifications: %v", err)
	}
	if editErr != nil {
		t.Errorf("editing the first endpoint while the second was sent to: %v, want no wait for the sending batch", editErr)
	}
	if e, _ := a.NotificationEndpoint(ctx, ids[0]); e.LastSentAt == nil || e.Name != "First, renamed" {
		t.Errorf("first endpoint = %q sent at %v, want the edit kept and its delivery recorded", e.Name, e.LastSentAt)
	}
}
