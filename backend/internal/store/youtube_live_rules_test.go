// Unit tests of what a check of a YouTube stream records and which notice it queues: no database.
package store

import (
	"testing"
	"time"
)

func TestYouTubeCheckTimes(t *testing.T) {
	now := time.Date(2026, 5, 1, 20, 0, 0, 0, time.UTC)
	at := func(m int) *time.Time { t := now.Add(time.Duration(m) * time.Minute); return &t }
	tests := []struct {
		name                         string
		c                            YouTubeCheck
		wasStarted                   bool
		wantStart, wantEnd, wantNext *time.Time
	}{
		{"scheduled", YouTubeCheck{NextCheckAt: at(60)}, false, nil, nil, at(60)},
		{"live", YouTubeCheck{StartedAt: at(-5), NextCheckAt: at(5)}, false, at(-5), nil, at(5)},
		{"ended", YouTubeCheck{StartedAt: at(-60), EndedAt: at(-1)}, true, at(-60), at(-1), nil},
		{"ended without a start: it started when it ended", YouTubeCheck{EndedAt: at(-1)}, false, at(-1), at(-1), nil},
		{"gone once started: ended now", YouTubeCheck{Gone: true, NextCheckAt: at(5)}, true, nil, &now, nil},
		{"gone before it started: no end", YouTubeCheck{Gone: true, NextCheckAt: at(5)}, false, nil, nil, nil},
	}
	same := func(a, b *time.Time) bool { return (a == nil) == (b == nil) && (a == nil || a.Equal(*b)) }
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end, next := youtubeCheckTimes(tt.c, tt.wasStarted, now)
			if !same(start, tt.wantStart) || !same(end, tt.wantEnd) || !same(next, tt.wantNext) {
				t.Errorf("youtubeCheckTimes = %v, %v, %v; want %v, %v, %v", start, end, next, tt.wantStart, tt.wantEnd, tt.wantNext)
			}
		})
	}
}

func TestYouTubeNotice(t *testing.T) {
	now := time.Date(2026, 5, 1, 20, 0, 0, 0, time.UTC)
	tests := []struct {
		name                  string
		wasStarted            bool
		started, ended        *time.Time
		shown, paused, posted bool
		want                  string
	}{
		{"it starts", false, &now, nil, true, false, false, "youtube_live"},
		{"still live", true, &now, nil, true, false, true, ""},
		{"not shown on Movies", false, &now, nil, false, false, false, ""},
		{"the feed paused", false, &now, nil, true, true, false, ""},
		{"scheduled", false, nil, nil, true, false, false, ""},
		{"ended once posted", true, &now, &now, true, false, true, "youtube_ended"},
		{"ended, never posted", true, &now, &now, false, false, false, ""},
		{"started and ended between checks", false, &now, &now, true, false, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := youtubeNotice(tt.wasStarted, tt.started, tt.ended, tt.shown, tt.paused, tt.posted); got != tt.want {
				t.Errorf("youtubeNotice = %q, want %q", got, tt.want)
			}
		})
	}
}
