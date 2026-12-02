// Unit tests of the notification outbox's rules: who takes what, sending a pass, and what follows it. No database.
package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestEndpointTakes(t *testing.T) {
	feed := int64(4)
	takesFeed := NotificationEndpoint{ID: 1, Feeds: []int64{feed}, FeedOptions: []FeedOptions{{Feed: feed}}}
	tests := []struct {
		name string
		e    NotificationEndpoint
		n    Notification
		want bool
	}{
		{"an event it takes", NotificationEndpoint{Events: []string{"link_request"}}, Notification{Kind: "link_request"}, true},
		{"an event it does not", NotificationEndpoint{Events: []string{"sign_up"}}, Notification{Kind: "link_request"}, false},
		{"a feed failing, to one taking feed_failing", NotificationEndpoint{Events: []string{"feed_failing"}}, Notification{Kind: "feed_recovered"}, true},
		{"a Blitz thread, to one taking blitz_threads", NotificationEndpoint{Events: []string{"blitz_threads"}}, Notification{Kind: "blitz_deadline"}, true},
		{"a reminder for this endpoint", NotificationEndpoint{ID: 3, Events: []string{"blitz_reminder"}}, Notification{Kind: "blitz_reminder", ForEndpoint: 3}, true},
		{"a reminder for another", NotificationEndpoint{ID: 3, Events: []string{"blitz_reminder"}}, Notification{Kind: "blitz_reminder", ForEndpoint: 4}, false},
		{"a stream ending where it was posted", NotificationEndpoint{ID: 1}, Notification{Kind: "twitch_ended", Twitch: TwitchNotice{Posts: map[int64]DiscordPost{1: {}}}}, true},
		{"a stream ending elsewhere", NotificationEndpoint{ID: 2}, Notification{Kind: "twitch_ended", Twitch: TwitchNotice{Posts: map[int64]DiscordPost{1: {}}}}, false},
		{"a YouTube stream of a feed it takes", takesFeed, Notification{Kind: "youtube_live", FeedID: feed}, true},
		{"a YouTube stream of another feed", takesFeed, Notification{Kind: "youtube_live", FeedID: 9}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.e.takes(tt.n); got != tt.want {
				t.Errorf("takes = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNotificationRetry(t *testing.T) {
	for attempts, want := range map[int]time.Duration{1: time.Minute, 2: 2 * time.Minute, 4: 8 * time.Minute, 7: time.Hour, 9: time.Hour} {
		if got := notificationRetry(attempts); got != want {
			t.Errorf("notificationRetry(%d) = %v, want %v: doubling from a minute, an hour at most", attempts, got, want)
		}
	}
}

func TestDeliver(t *testing.T) {
	takes := func(id int64) NotificationEndpoint { return NotificationEndpoint{ID: id, Events: []string{"sign_up"}} }
	endpoints := []NotificationEndpoint{takes(1), takes(2), {ID: 3, Events: []string{"sign_up"}, Paused: true}, {ID: 4, Events: []string{"other"}}, takes(5)}
	n := Notification{Kind: "sign_up"}
	failing := map[int64]error{2: errors.New("down"), 5: ErrPutOff}
	var asked []int64
	send := func(_ context.Context, _ Notification, e NotificationEndpoint) error {
		asked = append(asked, e.ID)
		return failing[e.ID]
	}
	sent, deliveries, failed, putOff := deliver(context.Background(), n, true, []int64{1}, endpoints, send)
	if !slices.Equal(asked, []int64{2, 5}) {
		t.Errorf("sent to %v, want 2 and 5: not 1 (had it), 3 (paused) or 4 (does not take it)", asked)
	}
	if !slices.Equal(sent, []int64{1}) || len(deliveries) != 2 || !failed || putOff {
		t.Errorf("sent %v, %d deliveries, failed %v, put off %v; want [1], 2, true, false: one failure was not put off", sent, len(deliveries), failed, putOff)
	}
	asked = nil
	if sent, _, failed, _ := deliver(context.Background(), n, false, nil, endpoints, send); len(asked) != 0 || len(sent) != 0 || failed {
		t.Errorf("a notification no longer open went to %v, want none", asked)
	}
}

func TestFateOf(t *testing.T) {
	tests := []struct {
		name           string
		failed, putOff bool
		attempts       int
		want           dueFate
	}{
		{"sent", false, false, 1, fateDone},
		{"failed, tries left", true, false, 3, fateRetry},
		{"failed the last time", true, false, MaxNotificationAttempts, fateDone},
		{"put off", true, true, MaxNotificationAttempts + 5, fatePutOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fateOf(tt.failed, tt.putOff, tt.attempts); got != tt.want {
				t.Errorf("fateOf = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTallyPass(t *testing.T) {
	var done NotificationsSent
	tallyPass(&done, false, false, true, 1, 1)
	tallyPass(&done, false, false, true, 0, 1)
	tallyPass(&done, true, false, true, 0, 2)
	tallyPass(&done, true, false, true, 0, MaxNotificationAttempts)
	tallyPass(&done, true, true, true, 0, MaxNotificationAttempts)
	if done.Sent != 1 || done.Failed != 3 || done.GaveUp != 1 {
		t.Errorf("tally = %+v, want 1 sent (one sent to nobody is not), 3 failed, 1 given up (not the one put off)", done)
	}
}

func TestDeliveryError(t *testing.T) {
	if got := deliveryError(errors.New(strings.Repeat("é", maxFeedError+5))); len([]rune(got)) != maxFeedError {
		t.Errorf("a long error keeps %d characters, want %d", len([]rune(got)), maxFeedError)
	}
	if got := deliveryError(errors.New("down")); got != "down" {
		t.Errorf("a short error = %q, want it whole", got)
	}
}

func TestDueKey(t *testing.T) {
	a := dueKey(Notification{Kind: "blitz_reminder", ForEndpoint: 2}, 7)
	if a != dueKey(Notification{Kind: "blitz_reminder", ForEndpoint: 2}, 7) || a == dueKey(Notification{Kind: "blitz_reminder", ForEndpoint: 3}, 7) || a == dueKey(Notification{Kind: "blitz_round"}, 7) {
		t.Errorf("dueKey tells a notification from its twin badly: %q", a)
	}
}
