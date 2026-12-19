// Pushing site news: each item, once it is published, to the devices of the members who chose news.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/webpush"
)

// newsPushTTL is how long a push service keeps a news push for a device that is offline: a day, in seconds.
const newsPushTTL = 24 * 60 * 60

// newsExcerptRunes is about how much of an item's text a notification shows.
const newsExcerptRunes = 140

// runNewsPushLoop pushes due news every thirty seconds until ctx ends; with push off there is nothing to send.
func runNewsPushLoop(ctx context.Context, admins *store.AdminStore, push *webpush.Sender, log *slog.Logger) {
	if admins == nil || push == nil {
		return
	}
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			round, cancel := context.WithTimeout(ctx, time.Minute)
			sendNewsPushes(round, admins, push, now.UTC(), log)
			cancel()
		}
	}
}

// sendNewsPushes claims the items due by now and pushes each to every device that wants news, deleting a device
// its push service says is gone.
func sendNewsPushes(ctx context.Context, admins *store.AdminStore, push *webpush.Sender, now time.Time, log *slog.Logger) {
	items, err := admins.ClaimNewsPushes(ctx, now)
	if err != nil {
		log.Error("news push claim failed", "err", err)
		return
	}
	if len(items) == 0 {
		return
	}
	devices, err := admins.NewsPushDevices(ctx)
	if err != nil {
		log.Error("news push devices failed", "err", err)
		return
	}
	failed := 0
	for _, item := range items {
		payload := newsPushPayload(item)
		for _, d := range devices {
			err := push.Send(ctx, webpush.Subscription{Endpoint: d.Endpoint, P256DH: d.P256DH, Auth: d.Auth}, payload, newsPushTTL)
			if errors.Is(err, webpush.ErrGone) {
				_ = admins.DeletePulsePushEndpoint(ctx, d.Endpoint)
			} else if err != nil {
				failed++
			}
		}
	}
	log.Info("news pushed", "items", len(items), "devices", len(devices), "failed", failed)
}

// newsPushPayload is the notification for item: its title, the start of its text, and its link when that is a
// page of the site, else the news page.
func newsPushPayload(item store.NewsPush) []byte {
	url := "/news/"
	if item.Link != nil && strings.HasPrefix(*item.Link, "/") && !strings.HasPrefix(*item.Link, "//") {
		url = *item.Link
	}
	payload, _ := json.Marshal(map[string]any{
		"title": item.Title,
		"body":  excerpt(item.Body, newsExcerptRunes),
		"tag":   fmt.Sprintf("news-%d", item.ID),
		"url":   url,
	})
	return payload
}

// excerpt is text cut to at most limit runes, at the last space before it, with an ellipsis when it was cut.
func excerpt(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	cut := string([]rune(text)[:limit])
	if i := strings.LastIndex(cut, " "); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " .,;:") + "…"
}
