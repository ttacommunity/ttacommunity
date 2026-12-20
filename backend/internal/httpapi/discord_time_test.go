package httpapi

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

// timeAsked is /time with options, the asker having saved zone on the site ("" for never signed in).
func timeAsked(t *testing.T, zone, options string) DiscordReply {
	t.Helper()
	app := &fakeDiscord{}
	if zone != "" {
		app.members = map[string]store.DiscordMember{asker: {State: store.DiscordFound, Name: "Quill", Zone: zone}}
	}
	return discordReply(t, discordDo(newDiscordRatings(), app, discordKey, command("time", options), slog.New(slog.DiscardHandler)))
}

func opt(name, value string) string {
	return fmt.Sprintf(`{"name":%q,"type":3,"value":%q}`, name, value)
}

func TestTimeGivesTheCodeAloneToTheAsker(t *testing.T) {
	// The test clock starts at Sunday 11 October 2026 12:00 UTC: 14:00 in Berlin, 23:00 in Sydney.
	tests := []struct {
		name, saved, options string
		want                 time.Time
		wantSetAs            string
	}{
		{"the zone typed, later today", "", opt("time", "19:30") + "," + opt("zone", "Europe/Berlin"),
			time.Date(2026, 10, 11, 17, 30, 0, 0, time.UTC), "Europe/Berlin"},
		{"the zone saved, so tomorrow there", "Australia/Sydney", opt("time", "9am"),
			time.Date(2026, 10, 11, 22, 0, 0, 0, time.UTC), "Australia/Sydney"},
		{"a saved region, on a date", "US East", opt("time", "7pm") + "," + opt("date", "2026-10-20"),
			time.Date(2026, 10, 20, 23, 0, 0, 0, time.UTC), "US East"},
		{"a typed zone over the saved one", "Australia/Sydney", opt("time", "1930") + "," + opt("zone", "+5:30") + "," + opt("date", "2026-10-12"),
			time.Date(2026, 10, 12, 14, 0, 0, 0, time.UTC), "UTC+5:30"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := timeAsked(t, tt.saved, tt.options)
			wantMessage(t, r, true, "")
			if got, want := *r.Data.Content, fmt.Sprintf("```\n<t:%d:F>\n```", tt.want.Unix()); got != want {
				t.Errorf("content = %q, want %q", got, want)
			}
			if r.Data.Embeds == nil || len(*r.Data.Embeds) != 1 || !strings.Contains((*r.Data.Embeds)[0].Description, "set as "+tt.wantSetAs) {
				t.Errorf("embeds = %+v, want one showing it set as %q", r.Data.Embeds, tt.wantSetAs)
			}
		})
	}
}

func TestTimeSharedShowsOnEachReadersClock(t *testing.T) {
	r := timeAsked(t, "", opt("time", "19:30")+","+opt("zone", "+10")+","+opt("date", "2026-10-12")+`,{"name":"share","type":5,"value":true}`)
	at := time.Date(2026, 10, 12, 9, 30, 0, 0, time.UTC).Unix()
	wantMessage(t, r, false, fmt.Sprintf("<t:%d:F> (<t:%d:R>)", at, at))
	wantMessage(t, r, false, "set as UTC+10")
	if r.Data.Embeds != nil {
		t.Errorf("embeds = %+v, want none when shared", *r.Data.Embeds)
	}
}

func TestTimeTellsTheAskerAloneWhatItCannotRead(t *testing.T) {
	tests := []struct {
		name, saved, options, want string
	}{
		{"no zone typed or saved", "Unknown", opt("time", "19:30"), "https://site.example/account/"},
		{"never signed in", "", opt("time", "19:30"), "zone:+10"},
		{"a time it can't read", "Europe/Berlin", opt("time", "19"), "Can't read the time"},
		{"a day that isn't one", "Europe/Berlin", opt("time", "19:30") + "," + opt("date", "2027-02-30"), "is not a day"},
		{"a zone it can't read", "Europe/Berlin", opt("time", "19:30") + "," + opt("zone", "Mars"), "is not a time zone"},
		{"skipped in Berlin", "Europe/Berlin", opt("time", "02:30") + "," + opt("date", "2027-03-28"), "doesn't happen"},
		{"shown twice in Sydney", "Australia/Sydney", opt("time", "02:30") + "," + opt("date", "2027-04-04"), "happens twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantMessage(t, timeAsked(t, tt.saved, tt.options+`,{"name":"share","type":5,"value":true}`), true, tt.want)
		})
	}
}

func TestTimeSaysWhenTheAccountsDoNotAnswer(t *testing.T) {
	app := &fakeDiscord{err: errors.New("database is down")}
	r := discordReply(t, discordDo(newDiscordRatings(), app, discordKey, command("time", opt("time", "19:30")), slog.New(slog.DiscardHandler)))
	wantMessage(t, r, true, "not answering")
}

func TestTimeSuggestsForTheOptionBeingTyped(t *testing.T) {
	suggest := func(options string) string {
		return `{"type":4,"data":{"name":"time","options":[` + options + `]},"member":{"user":{"id":"` + asker + `"}}}`
	}
	focus := func(name, value string) string {
		return fmt.Sprintf(`{"name":%q,"type":3,"value":%q,"focused":true}`, name, value)
	}
	tests := []struct {
		name, options, wantFirst string
	}{
		{"the time as read", focus("time", "7:30pm"), "19:30"},
		{"days in the saved zone", focus("date", ""), "Today (Sun 11 Oct)"},
		{"days in the zone typed", opt("zone", "Pacific/Auckland") + "," + focus("date", ""), "Today (Mon 12 Oct)"},
		{"the saved zone first", focus("zone", ""), "Europe/Berlin (yours, now UTC+2)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ratings := newDiscordRatings()
			app := &fakeDiscord{members: map[string]store.DiscordMember{asker: {State: store.DiscordNotLinked, Zone: "Europe/Berlin"}}}
			r := discordReply(t, discordDo(ratings, app, discordKey, suggest(tt.options), slog.New(slog.DiscardHandler)))
			if r.Type != 8 || r.Data == nil || r.Data.Choices == nil || len(*r.Data.Choices) == 0 || (*r.Data.Choices)[0].Name != tt.wantFirst {
				t.Errorf("reply = %+v, want choices starting %q", r.Data, tt.wantFirst)
			}
			if len(ratings.searched) != 0 {
				t.Errorf("searched players for %q, want no player search for /time", ratings.searched)
			}
		})
	}
}

func TestTimesReplyFollowsItsSetting(t *testing.T) {
	app := &fakeDiscord{commands: map[string]store.CommandSettings{"time": {Name: "time", On: true, Reply: "always_shared"}}}
	r := discordReply(t, discordDo(newDiscordRatings(), app, discordKey, command("time", opt("time", "19:30")+","+opt("zone", "UTC")), slog.New(slog.DiscardHandler)))
	wantMessage(t, r, false, "<t:")
}
