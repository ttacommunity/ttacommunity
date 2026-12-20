package discordbot_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/discordbot"
)

func zone(t *testing.T, typed string) discordbot.Zone {
	t.Helper()
	z, err := discordbot.ReadZone(typed)
	if err != nil {
		t.Fatalf("ReadZone(%q): %v", typed, err)
	}
	return z
}

func TestReadClockReadsTheWaysATimeIsWritten(t *testing.T) {
	tests := []struct{ typed, want string }{
		{"19:30", "19:30"},
		{"1930", "19:30"},
		{"730", "07:30"},
		{"7:30pm", "19:30"},
		{"7:30 PM", "19:30"},
		{"7pm", "19:00"},
		{"7 am", "07:00"},
		{"12am", "00:00"},
		{"12pm", "12:00"},
		{"12:15am", "00:15"},
		{"0:05", "00:05"},
		{"19.30", "19:30"},
		{" 23:59 ", "23:59"},
	}
	for _, tt := range tests {
		t.Run(tt.typed, func(t *testing.T) {
			got, err := discordbot.ReadClock(tt.typed)
			if err != nil || got.String() != tt.want {
				t.Errorf("ReadClock(%q) = %q, %v, want %q", tt.typed, got, err, tt.want)
			}
		})
	}
}

func TestReadClockRefusesWhatIsNotATime(t *testing.T) {
	for _, typed := range []string{"", "19", "7", "24:00", "19:60", "13pm", "0am", "7:5", "19:30:00", "half past", "-1:00"} {
		t.Run(typed, func(t *testing.T) {
			if got, err := discordbot.ReadClock(typed); err == nil {
				t.Errorf("ReadClock(%q) = %q, want it refused", typed, got)
			}
		})
	}
}

func TestReadZoneReadsNamesRegionsAndOffsets(t *testing.T) {
	at := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		typed, wantName string
		wantOffset      int
	}{
		{"Europe/Berlin", "Europe/Berlin", 60},
		{"europe/berlin", "Europe/Berlin", 60},
		{"Sydney", "Australia/Sydney", 660},
		{"new york", "America/New_York", -300},
		{"US East", "US East", -300},
		{"UTC", "UTC", 0},
		{"+10", "UTC+10", 600},
		{"-5", "UTC-5", -300},
		{"+5:30", "UTC+5:30", 330},
		{"+0530", "UTC+5:30", 330},
		{"UTC+10", "UTC+10", 600},
		{"gmt-3", "UTC-3", -180},
		{"+14", "UTC+14", 840},
		{"-12", "UTC-12", -720},
		{"+0", "UTC", 0},
	}
	for _, tt := range tests {
		t.Run(tt.typed, func(t *testing.T) {
			z := zone(t, tt.typed)
			_, offset := at.In(z.Loc).Zone()
			if z.Name != tt.wantName || offset/60 != tt.wantOffset {
				t.Errorf("ReadZone(%q) = %q at %d min, want %q at %d", tt.typed, z.Name, offset/60, tt.wantName, tt.wantOffset)
			}
		})
	}
}

func TestReadZoneRefusesWhatIsNotAZone(t *testing.T) {
	for _, typed := range []string{"", "Mars/Base", "EST", "Local", "+15", "-13", "+5:75", "10", "berlin west"} {
		t.Run(typed, func(t *testing.T) {
			if z, err := discordbot.ReadZone(typed); err == nil {
				t.Errorf("ReadZone(%q) = %q, want it refused", typed, z.Name)
			}
		})
	}
}

func TestSavedZoneIsTheZoneSetOnTheSite(t *testing.T) {
	tests := []struct {
		saved, wantName, wantLoc string
		wantOK                   bool
	}{
		{"Australia/Sydney", "Australia/Sydney", "Australia/Sydney", true},
		{"Asia/Calcutta", "Asia/Calcutta", "Asia/Calcutta", true},
		{"US East", "US East", "America/New_York", true},
		{"Unknown", "", "", false},
		{"", "", "", false},
		{"Mars/Base", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.saved, func(t *testing.T) {
			z, ok := discordbot.SavedZone(tt.saved)
			if ok != tt.wantOK || (ok && (z.Name != tt.wantName || z.Loc.String() != tt.wantLoc)) {
				t.Errorf("SavedZone(%q) = %+v, %v, want %q in %q, %v", tt.saved, z, ok, tt.wantName, tt.wantLoc, tt.wantOK)
			}
		})
	}
}

func TestEveryListedZoneLoads(t *testing.T) {
	for _, name := range discordbot.ZoneNames() {
		if _, err := time.LoadLocation(name); err != nil {
			t.Errorf("zones.txt lists %q, which Go's zone data does not know: %v", name, err)
		}
	}
	if n := len(discordbot.ZoneNames()); n < 400 {
		t.Errorf("zones.txt lists %d zones, want IANA's 400 and more", n)
	}
}

func TestReadDayReadsADateOrAWeekday(t *testing.T) {
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC) // Mon 21 Dec in Sydney, Sun 20 Dec in Berlin
	tests := []struct{ typed, zone, want string }{
		{"2027-01-09", "Australia/Sydney", "2027-01-09"},
		{"2026-12-01", "Australia/Sydney", "2026-12-01"},
		{"today", "Australia/Sydney", "2026-12-21"},
		{"Today", "Europe/Berlin", "2026-12-20"},
		{"tomorrow", "Europe/Berlin", "2026-12-21"},
		{"sat", "Europe/Berlin", "2026-12-26"},
		{"Saturday", "Australia/Sydney", "2026-12-26"},
		{"mon", "Australia/Sydney", "2026-12-21"},
		{"sun", "Australia/Sydney", "2026-12-27"},
		{"sun", "Europe/Berlin", "2026-12-20"},
	}
	for _, tt := range tests {
		t.Run(tt.typed+" in "+tt.zone, func(t *testing.T) {
			got, err := discordbot.ReadDay(tt.typed, zone(t, tt.zone), now)
			if err != nil || got.String() != tt.want {
				t.Errorf("ReadDay(%q) in %s = %q, %v, want %q", tt.typed, tt.zone, got, err, tt.want)
			}
		})
	}
}

func TestReadDayRefusesWhatIsNotADay(t *testing.T) {
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC)
	for _, typed := range []string{"2027-02-30", "2027-13-01", "9 Jan", "next week", "2027-1-9", "su"} {
		t.Run(typed, func(t *testing.T) {
			if got, err := discordbot.ReadDay(typed, zone(t, "UTC"), now); err == nil {
				t.Errorf("ReadDay(%q) = %q, want it refused", typed, got)
			}
		})
	}
}

func day(t *testing.T, iso string) discordbot.Day {
	t.Helper()
	d, err := discordbot.ReadDay(iso, discordbot.Zone{Loc: time.UTC, Name: "UTC"}, time.Time{})
	if err != nil {
		t.Fatalf("ReadDay(%q): %v", iso, err)
	}
	return d
}

func clock(t *testing.T, typed string) discordbot.Clock {
	t.Helper()
	c, err := discordbot.ReadClock(typed)
	if err != nil {
		t.Fatalf("ReadClock(%q): %v", typed, err)
	}
	return c
}

func TestAtIsTheInstantAClockShowsOnADay(t *testing.T) {
	tests := []struct {
		name, day, clock, zone string
		want                   time.Time
	}{
		{"summer in Sydney", "2026-12-27", "19:30", "Australia/Sydney", time.Date(2026, 12, 27, 8, 30, 0, 0, time.UTC)},
		{"winter in Berlin", "2026-12-27", "19:30", "Europe/Berlin", time.Date(2026, 12, 27, 18, 30, 0, 0, time.UTC)},
		{"Berlin, an hour after its clocks go forward", "2027-03-28", "03:30", "Europe/Berlin", time.Date(2027, 3, 28, 1, 30, 0, 0, time.UTC)},
		{"Berlin, an hour after its clocks go back", "2027-10-31", "03:30", "Europe/Berlin", time.Date(2027, 10, 31, 2, 30, 0, 0, time.UTC)},
		{"Sydney, an hour after its clocks go forward", "2027-10-03", "03:30", "Australia/Sydney", time.Date(2027, 10, 2, 16, 30, 0, 0, time.UTC)},
		{"Sydney, an hour after its clocks go back", "2027-04-04", "03:30", "Australia/Sydney", time.Date(2027, 4, 3, 17, 30, 0, 0, time.UTC)},
		{"a half-hour offset", "2026-12-27", "19:30", "+5:30", time.Date(2026, 12, 27, 14, 0, 0, 0, time.UTC)},
		{"a negative offset into the next day", "2026-12-27", "21:00", "-5", time.Date(2026, 12, 28, 2, 0, 0, 0, time.UTC)},
		{"an offset ignores daylight saving", "2027-03-28", "02:30", "+1", time.Date(2027, 3, 28, 1, 30, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := discordbot.At(day(t, tt.day), clock(t, tt.clock), zone(t, tt.zone))
			if err != nil || !got.Equal(tt.want) {
				t.Errorf("At(%s %s in %s) = %v, %v, want %v", tt.day, tt.clock, tt.zone, got.UTC(), err, tt.want)
			}
		})
	}
}

func TestAtRefusesAClockThatIsSkippedOrShownTwice(t *testing.T) {
	tests := []struct {
		name, day, clock, zone string
		want                   error
	}{
		{"Berlin's clocks go forward", "2027-03-28", "02:30", "Europe/Berlin", discordbot.ErrSkipped},
		{"Berlin's clocks go back", "2027-10-31", "02:30", "Europe/Berlin", discordbot.ErrTwice},
		{"Sydney's clocks go forward", "2027-10-03", "02:30", "Australia/Sydney", discordbot.ErrSkipped},
		{"Sydney's clocks go back", "2027-04-04", "02:30", "Australia/Sydney", discordbot.ErrTwice},
		{"a region keeps its city's changes", "2027-03-14", "02:30", "US East", discordbot.ErrSkipped},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := discordbot.At(day(t, tt.day), clock(t, tt.clock), zone(t, tt.zone))
			if !errors.Is(err, tt.want) {
				t.Errorf("At(%s %s in %s) = %v, %v, want %v", tt.day, tt.clock, tt.zone, got.UTC(), err, tt.want)
			}
		})
	}
}

func TestNextIsTheNextTimeAClockComesRound(t *testing.T) {
	tests := []struct {
		name, clock, zone string
		now, want         time.Time
	}{
		{"later today", "19:30", "Australia/Sydney", time.Date(2026, 12, 20, 6, 22, 0, 0, time.UTC), time.Date(2026, 12, 20, 8, 30, 0, 0, time.UTC)},
		{"passed today, so tomorrow", "09:00", "Australia/Sydney", time.Date(2026, 12, 20, 6, 22, 0, 0, time.UTC), time.Date(2026, 12, 20, 22, 0, 0, 0, time.UTC)},
		{"this very minute is today", "17:22", "Australia/Sydney", time.Date(2026, 12, 20, 6, 22, 0, 0, time.UTC), time.Date(2026, 12, 20, 6, 22, 0, 0, time.UTC)},
		{"today on the zone's clock, not UTC's", "01:00", "Europe/Berlin", time.Date(2026, 12, 20, 23, 30, 0, 0, time.UTC), time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)},
		{"a skipped clock already passed today", "02:30", "Europe/Berlin", time.Date(2027, 3, 28, 12, 0, 0, 0, time.UTC), time.Date(2027, 3, 29, 0, 30, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := discordbot.Next(clock(t, tt.clock), zone(t, tt.zone), tt.now)
			if err != nil || !got.Equal(tt.want) {
				t.Errorf("Next(%s in %s) at %v = %v, %v, want %v", tt.clock, tt.zone, tt.now, got.UTC(), err, tt.want)
			}
		})
	}
}

func TestNextRefusesWhenTheNextTimeIsSkippedOrShownTwice(t *testing.T) {
	tests := []struct {
		name, clock, zone string
		now               time.Time
		want              error
	}{
		{"Berlin's clocks go forward tonight", "02:30", "Europe/Berlin", time.Date(2027, 3, 27, 12, 0, 0, 0, time.UTC), discordbot.ErrSkipped},
		{"Sydney's clocks go back tonight", "02:30", "Australia/Sydney", time.Date(2027, 4, 3, 6, 0, 0, 0, time.UTC), discordbot.ErrTwice},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := discordbot.Next(clock(t, tt.clock), zone(t, tt.zone), tt.now); !errors.Is(err, tt.want) {
				t.Errorf("Next(%s in %s) = %v, %v, want %v", tt.clock, tt.zone, got.UTC(), err, tt.want)
			}
		})
	}
}

func TestRelativeSaysHowFarOffATimeIs(t *testing.T) {
	now := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		at   time.Time
		want string
	}{
		{"this minute", now.Add(20 * time.Second), "now"},
		{"a minute", now.Add(time.Minute), "in 1 minute"},
		{"minutes", now.Add(25 * time.Minute), "in 25 minutes"},
		{"hours", now.Add(3*time.Hour + 10*time.Minute), "in 3 hours"},
		{"a week, rounded", now.Add(7*24*time.Hour - 30*time.Minute), "in 7 days"},
		{"months", now.Add(70 * 24 * time.Hour), "in 2 months"},
		{"years", now.Add(800 * 24 * time.Hour), "in 2 years"},
		{"the past", now.Add(-2 * 24 * time.Hour), "2 days ago"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := discordbot.Relative(tt.at, now); got != tt.want {
				t.Errorf("Relative(%v) = %q, want %q", tt.at.Sub(now), got, tt.want)
			}
		})
	}
}

func TestClockChoicesShowHowATimeWasRead(t *testing.T) {
	tests := []struct {
		typed     string
		want      []discordbot.Choice
		wantNamed string
	}{
		{"7:30pm", []discordbot.Choice{{Name: "19:30", Value: "19:30"}}, ""},
		{"", nil, ""},
		{"24", []discordbot.Choice{{Value: "24"}}, "can't read"},
	}
	for _, tt := range tests {
		t.Run(tt.typed, func(t *testing.T) {
			got := discordbot.ClockChoices(tt.typed)
			if len(got) != len(tt.want) {
				t.Fatalf("ClockChoices(%q) = %q, want %q", tt.typed, got, tt.want)
			}
			for k := range got {
				named := tt.want[k].Name == "" && strings.Contains(strings.ToLower(got[k].Name), tt.wantNamed)
				if got[k].Value != tt.want[k].Value || (got[k].Name != tt.want[k].Name && !named) {
					t.Errorf("ClockChoices(%q)[%d] = %q, want %q", tt.typed, k, got[k], tt.want[k])
				}
			}
		})
	}
}

func TestDayChoicesAreTheNextWeekInTheZone(t *testing.T) {
	now := time.Date(2026, 12, 20, 14, 0, 0, 0, time.UTC) // Mon 21 Dec in Sydney, Sun 20 Dec in Berlin
	tests := []struct {
		name, typed, zone string
		want              []string
	}{
		{"a week in Berlin", "", "Europe/Berlin", []string{"Today (Sun 20 Dec)=2026-12-20", "Tomorrow (Mon 21 Dec)=2026-12-21",
			"Tue 22 Dec=2026-12-22", "Wed 23 Dec=2026-12-23", "Thu 24 Dec=2026-12-24", "Fri 25 Dec=2026-12-25", "Sat 26 Dec=2026-12-26"}},
		{"Sydney is a day ahead", "to", "Australia/Sydney", []string{"Today (Mon 21 Dec)=2026-12-21", "Tomorrow (Tue 22 Dec)=2026-12-22"}},
		{"a weekday typed", "sat", "Europe/Berlin", []string{"Sat 26 Dec=2026-12-26"}},
		{"a later date typed", "2027-01-09", "Europe/Berlin", []string{"Sat 9 Jan 2027=2027-01-09"}},
		{"nothing matches", "xyz", "Europe/Berlin", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, c := range discordbot.DayChoices(tt.typed, zone(t, tt.zone), now) {
				got = append(got, c.Name+"="+c.Value)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("DayChoices(%q) in %s = %q, want %q", tt.typed, tt.zone, got, tt.want)
			}
		})
	}
}

func TestZoneChoicesPutTheSavedZoneFirst(t *testing.T) {
	now := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	tests := []struct {
		name, typed, saved string
		wantFirst          discordbot.Choice
	}{
		{"nothing typed", "", "Australia/Sydney", discordbot.Choice{Name: "Australia/Sydney (yours, now UTC+11)", Value: "Australia/Sydney"}},
		{"a saved region", "", "US East", discordbot.Choice{Name: "US East (yours, now UTC-5)", Value: "US East"}},
		{"typed part of the saved zone", "syd", "Australia/Sydney", discordbot.Choice{Name: "Australia/Sydney (yours, now UTC+11)", Value: "Australia/Sydney"}},
		{"typed another zone", "berlin", "Australia/Sydney", discordbot.Choice{Name: "Europe/Berlin (now UTC+1)", Value: "Europe/Berlin"}},
		{"typed a city's name with a space", "new york", "", discordbot.Choice{Name: "America/New_York (now UTC-5)", Value: "America/New_York"}},
		{"typed an offset", "+5:30", "Australia/Sydney", discordbot.Choice{Name: "UTC+5:30", Value: "UTC+5:30"}},
		{"no zone saved", "", "Unknown", discordbot.Choice{Name: "US West (now UTC-8)", Value: "US West"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := discordbot.ZoneChoices(tt.typed, tt.saved, now)
			if len(got) == 0 || got[0] != tt.wantFirst {
				t.Errorf("ZoneChoices(%q, saved %q) = %q, want %q first", tt.typed, tt.saved, got, tt.wantFirst)
			}
		})
	}
}

func TestZoneChoicesAreAtMostDiscordsLimit(t *testing.T) {
	if got := discordbot.ZoneChoices("a", "Australia/Sydney", time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)); len(got) != 25 {
		t.Errorf("ZoneChoices(\"a\") gave %d, want Discord's 25 at most, and that many match", len(got))
	}
}

func TestStampTextIsWhatDiscordShowsOnEachClock(t *testing.T) {
	at := time.Date(2026, 12, 27, 8, 30, 0, 0, time.UTC)
	now := at.Add(-7 * 24 * time.Hour)
	z := discordbot.Zone{Loc: time.FixedZone("", 11*3600), Name: "America/New_York"}
	tests := []struct {
		name, got, want string
	}{
		{"the bare code, which Copy Text copies as it is", discordbot.StampCode(at), "<t:1798360200:F>"},
		{"the code shown, how far off, the zone, and how to use it", discordbot.StampPreview(at, z, now), "`<t:1798360200:F>`\nin 7 days · set as America/New\\_York\n" +
			"Copy Text on this message copies just the code. Paste it anywhere, and each reader sees the time on their own clock."},
		{"posted for everyone", discordbot.StampShared(at, z), "<t:1798360200:F> (<t:1798360200:R>)\n-# set as America/New\\_York"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestATimeProblemSaysWhatToDo(t *testing.T) {
	tests := []struct {
		name, got, want string
	}{
		{"skipped", discordbot.TimeProblem(discordbot.ErrSkipped, "02:30", "Europe/Berlin"), "doesn't happen"},
		{"twice", discordbot.TimeProblem(discordbot.ErrTwice, "02:30", "Europe/Berlin"), "happens twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(tt.got, tt.want) || !strings.Contains(tt.got, "offset") {
				t.Errorf("%q, want it to say %q and offer an offset", tt.got, tt.want)
			}
		})
	}
}

func TestClockChoicesOfferAnHoursHalfHours(t *testing.T) {
	tests := []struct {
		typed string
		want  []string
	}{
		{"23", []string{"23:00", "23:30"}},
		{"23:", []string{"23:00", "23:30"}},
		{"0", []string{"00:00", "00:30"}},
		{"12", []string{"12:00", "12:30"}},
		{"7", []string{"07:00", "07:30", "19:00", "19:30"}},
		{"07", []string{"07:00", "07:30", "19:00", "19:30"}},
		{"7p", []string{"19:00"}},
		{"7a", []string{"07:00"}},
	}
	for _, tt := range tests {
		t.Run(tt.typed, func(t *testing.T) {
			var got []string
			for _, c := range discordbot.ClockChoices(tt.typed) {
				if c.Name != c.Value {
					t.Errorf("ClockChoices(%q) has %q showing %q, want each to show what it fills in", tt.typed, c.Value, c.Name)
				}
				got = append(got, c.Value)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ClockChoices(%q) = %q, want %q", tt.typed, got, tt.want)
			}
		})
	}
}
