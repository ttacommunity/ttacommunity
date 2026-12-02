//go:build integration

package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

// twitchAt is when the tests' streams go live.
var twitchAt = time.Date(2026, 11, 18, 8, 0, 0, 0, time.UTC)

// twitchFeed adds an invented streamer and returns the feed's id.
func twitchFeed(t *testing.T, b built, a *AdminStore, login, userID string) int64 {
	t.Helper()
	login, userID = b.n(login), b.id(userID)
	id, err := a.AddTwitchFeed(context.Background(), login, userID, strings.ToUpper(login[:1])+login[1:], twitchAt)
	if err != nil {
		t.Fatalf("AddTwitchFeed(%s): %v", login, err)
	}
	return id
}
