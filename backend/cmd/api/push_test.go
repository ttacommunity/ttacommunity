package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/webpush"
)

// stubPush records what it is asked to send and answers each endpoint with the error given for it.
type stubPush struct {
	answers map[string]error
	sent    []string
	payload []byte
	ttl     int
}

func (s *stubPush) Send(_ context.Context, sub webpush.Subscription, payload []byte, ttl int) error {
	s.sent = append(s.sent, sub.Endpoint)
	s.payload, s.ttl = payload, ttl
	return s.answers[sub.Endpoint]
}

func devicesAt(endpoints ...string) []store.PushDevice {
	var out []store.PushDevice
	for _, e := range endpoints {
		out = append(out, store.PushDevice{Endpoint: e})
	}
	return out
}

func TestAPushCarriesItsNoticeAsTheServiceWorkerReadsIt(t *testing.T) {
	push := &stubPush{}
	notice := pushNotice{Title: "Ready check", Body: "Confirm now", Tag: "pulse-ready-check-1798884000", URL: "/pulse/", Urgent: true}
	sendPush(context.Background(), push, nil, devicesAt("https://a.example"), notice, 120)
	var got struct {
		Title, Body, Tag, URL string
		Urgent                bool
	}
	if err := json.Unmarshal(push.payload, &got); err != nil {
		t.Fatalf("payload %q: %v", push.payload, err)
	}
	if got.Title != notice.Title || got.Body != notice.Body || got.Tag != notice.Tag || got.URL != notice.URL || got.Urgent != notice.Urgent {
		t.Errorf("payload = %+v, want %+v", got, notice)
	}
	if push.ttl != 120 {
		t.Errorf("ttl = %d, want 120", push.ttl)
	}
}

func TestAPushGoesToEveryDeviceAndForgetsOnlyThoseGone(t *testing.T) {
	failed := errors.New("push service returned status 500")
	push := &stubPush{answers: map[string]error{"https://gone.example": webpush.ErrGone, "https://down.example": failed}}
	var forgotten []string
	forget := func(_ context.Context, endpoint string) error {
		forgotten = append(forgotten, endpoint)
		return nil
	}
	got := sendPush(context.Background(), push, forget, devicesAt("https://gone.example", "https://down.example", "https://ok.example"), pushNotice{Title: "News"}, 60)
	if len(push.sent) != 3 {
		t.Errorf("sent to %v, want all three devices", push.sent)
	}
	if len(forgotten) != 1 || forgotten[0] != "https://gone.example" {
		t.Errorf("forgot %v, want only https://gone.example", forgotten)
	}
	if got.Sent != 1 || got.Gone != 1 || got.Failed != 1 || !errors.Is(got.Err, failed) {
		t.Errorf("result = %+v, want 1 sent, 1 gone, 1 failed with its error", got)
	}
}

func TestABlitzAlertIsNamedForItsGame(t *testing.T) {
	game := func(round, number int) store.BlitzAlert {
		return store.BlitzAlert{Slug: "winter_blitz", Edition: "2027", Round: round, Game: number}
	}
	tests := []struct {
		name string
		kind string
		al   store.BlitzAlert
		want string
	}{
		{"names the kind and the game", "ready", game(2, 1), "blitz-ready-winter_blitz-2027-2-1"},
		{"another game of the round", "ready", game(2, 2), "blitz-ready-winter_blitz-2027-2-2"},
		{"the same game starting", "starting", game(2, 1), "blitz-starting-winter_blitz-2027-2-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := blitzAlertTag(tt.kind, tt.al); got != tt.want {
				t.Errorf("blitzAlertTag(%q, %+v) = %q, want %q", tt.kind, tt.al, got, tt.want)
			}
		})
	}
}
