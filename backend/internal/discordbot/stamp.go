// /time: reading a time, a day and a zone as players type them, the instant they make, the suggestions shown while
// typing, and the reply: a Discord timestamp, which each reader sees on their own clock.
package discordbot

import (
	_ "embed"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ttacommunity/backend/internal/blitz"
)

// MaxChoices is the most suggestions Discord shows for an option.
const MaxChoices = 25

// ErrSkipped and ErrTwice are a clock time a zone's clocks skip, or show twice, at a daylight-saving change.
var (
	ErrSkipped = errors.New("skipped at a daylight-saving change")
	ErrTwice   = errors.New("shown twice at a daylight-saving change")
)

//go:embed zones.txt
var zonesFile string

var zoneNames = func() []string {
	var names []string
	for line := range strings.Lines(zonesFile) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			names = append(names, line)
		}
	}
	return names
}()

// ZoneNames are the IANA zones suggested while a zone is typed.
func ZoneNames() []string { return slices.Clone(zoneNames) }

// Choice is one suggestion: what it shows, and what picking it fills in.
type Choice struct{ Name, Value string }

// Clock is a time of day, to the minute.
type Clock struct{ Hour, Minute int }

func (c Clock) String() string { return fmt.Sprintf("%02d:%02d", c.Hour, c.Minute) }

var clockPattern = regexp.MustCompile(`^(\d{1,2})(?:[:.]?(\d{2}))?\s*(?:([ap])m?)?$`)

// hourPattern is a bare hour, as typed on the way to a time: 23, 7, 23:.
var hourPattern = regexp.MustCompile(`^(\d{1,2}):?$`)

// ReadClock reads 19:30, 1930, 19.30, 7:30pm, 7pm or 7p. A bare hour needs am or pm, so 7 is not read as 07:00.
func ReadClock(typed string) (Clock, error) {
	m := clockPattern.FindStringSubmatch(strings.ToLower(strings.TrimSpace(typed)))
	if m == nil || (m[2] == "" && m[3] == "") {
		return Clock{}, fmt.Errorf("not a time: %q", typed)
	}
	h, _ := strconv.Atoi(m[1])
	minute := 0
	if m[2] != "" {
		minute, _ = strconv.Atoi(m[2])
	}
	if m[3] != "" {
		if h < 1 || h > 12 {
			return Clock{}, fmt.Errorf("not a time: %q", typed)
		}
		h %= 12
		if m[3] == "p" {
			h += 12
		}
	}
	if h > 23 || minute > 59 {
		return Clock{}, fmt.Errorf("not a time: %q", typed)
	}
	return Clock{h, minute}, nil
}

// Zone is where a time is set: its clocks, and the name the reply shows it by.
type Zone struct {
	Loc  *time.Location
	Name string
}

var offsetPattern = regexp.MustCompile(`^(?:utc|gmt)?\s*([+-])(\d{1,2})(?::?(\d{2}))?$`)

// ReadZone reads an IANA zone in any case, a blitz region, a city alone when one zone has it, UTC, or an offset:
// +10, -5, +5:30, UTC+10. An offset is from -12 to +14 and keeps no daylight saving.
func ReadZone(typed string) (Zone, error) {
	t := strings.TrimSpace(typed)
	key := zoneKey(t)
	if m := offsetPattern.FindStringSubmatch(strings.ToLower(t)); m != nil {
		h, _ := strconv.Atoi(m[2])
		minutes := 0
		if m[3] != "" {
			minutes, _ = strconv.Atoi(m[3])
		}
		total := h*60 + minutes
		if m[1] == "-" {
			total = -total
		}
		if minutes > 59 || total < -12*60 || total > 14*60 {
			return Zone{}, fmt.Errorf("not an offset: %q", typed)
		}
		return Zone{Loc: time.FixedZone(offsetName(total*60), total*60), Name: offsetName(total * 60)}, nil
	}
	if i := slices.IndexFunc(blitz.Regions, func(r blitz.Region) bool { return strings.EqualFold(r.Name, t) }); i >= 0 {
		z, _ := SavedZone(blitz.Regions[i].Name)
		return z, nil
	}
	if i := slices.IndexFunc(zoneNames, func(n string) bool { return zoneKey(n) == key }); i >= 0 {
		return named(zoneNames[i])
	}
	var cities []string
	for _, n := range zoneNames {
		if city := n[strings.LastIndex(n, "/")+1:]; key != "" && zoneKey(city) == key {
			cities = append(cities, n)
		}
	}
	if len(cities) == 1 {
		return named(cities[0])
	}
	if strings.Contains(t, "/") {
		return named(t)
	}
	return Zone{}, fmt.Errorf("not a time zone: %q", typed)
}

// named is the IANA zone name, or an error when Go's zone data has none by that name.
func named(name string) (Zone, error) {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return Zone{}, fmt.Errorf("not a time zone: %q", name)
	}
	return Zone{Loc: loc, Name: name}, nil
}

// SavedZone is the zone a player saved on the site, a region keeping its city's clocks, with false for none:
// empty, Unknown, or a name Go's zone data does not know.
func SavedZone(saved string) (Zone, bool) {
	if saved == "" || saved == blitz.Unknown {
		return Zone{}, false
	}
	loc, err := blitz.Location(saved)
	if err != nil {
		return Zone{}, false
	}
	return Zone{Loc: loc, Name: saved}, true
}

// zoneKey is a zone name as compared with what was typed: lower case, spaces as underscores.
func zoneKey(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), " ", "_")
}

// offsetName names an offset from UTC in seconds: UTC+10, UTC+5:30, UTC-5, or UTC for none.
func offsetName(seconds int) string {
	if seconds == 0 {
		return "UTC"
	}
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	name := fmt.Sprintf("UTC%s%d", sign, seconds/3600)
	if m := seconds % 3600 / 60; m != 0 {
		name += fmt.Sprintf(":%02d", m)
	}
	return name
}

// Day is a calendar day, as a zone's clocks show it.
type Day struct {
	Year  int
	Month time.Month
	Day   int
}

func (d Day) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day) }

func dayOf(t time.Time) Day { y, m, d := t.Date(); return Day{y, m, d} }

// week is the seven days from today on z's clocks at now, today first.
func week(z Zone, now time.Time) []Day {
	y, m, d := now.In(z.Loc).Date()
	days := make([]Day, 7)
	for k := range days {
		days[k] = dayOf(time.Date(y, m, d+k, 12, 0, 0, 0, time.UTC))
	}
	return days
}

// weekday is d's day of the week.
func (d Day) weekday() time.Weekday {
	return time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, time.UTC).Weekday()
}

// ReadDay reads a date (2027-01-09), today, tomorrow, or a weekday (sat, Saturday): the first of the next seven days
// on z's clocks at now that falls on it, today included.
func ReadDay(typed string, z Zone, now time.Time) (Day, error) {
	t := strings.ToLower(strings.TrimSpace(typed))
	if at, err := time.Parse(time.DateOnly, t); err == nil {
		return dayOf(at), nil
	}
	days := week(z, now)
	switch t {
	case "today":
		return days[0], nil
	case "tomorrow":
		return days[1], nil
	}
	for _, d := range days {
		name := strings.ToLower(d.weekday().String())
		if t == name || t == name[:3] {
			return d, nil
		}
	}
	return Day{}, fmt.Errorf("not a day: %q", typed)
}

// At is the instant z's clocks show c on d, refusing ErrSkipped or ErrTwice when a daylight-saving change skips c
// or shows it twice.
func At(d Day, c Clock, z Zone) (time.Time, error) {
	wall := time.Date(d.Year, d.Month, d.Day, c.Hour, c.Minute, 0, 0, time.UTC)
	var found []time.Time
	for _, around := range []time.Time{wall.Add(-24 * time.Hour), wall.Add(24 * time.Hour)} {
		_, offset := around.In(z.Loc).Zone()
		at := wall.Add(-time.Duration(offset) * time.Second)
		shown := at.In(z.Loc)
		if dayOf(shown) == d && shown.Hour() == c.Hour && shown.Minute() == c.Minute && !slices.ContainsFunc(found, at.Equal) {
			found = append(found, at)
		}
	}
	switch len(found) {
	case 0:
		return time.Time{}, ErrSkipped
	case 1:
		return found[0], nil
	}
	return time.Time{}, ErrTwice
}

// Next is the next time z's clocks show c from now: today's when it has not passed, else tomorrow's.
func Next(c Clock, z Zone, now time.Time) (time.Time, error) {
	days := week(z, now)
	at, err := At(days[0], c, z)
	shown := now.In(z.Loc)
	passed := c.Hour*60+c.Minute < shown.Hour()*60+shown.Minute()
	if (err == nil && !at.Before(now.Truncate(time.Minute))) || (err != nil && !passed) {
		return at, err
	}
	return At(days[1], c, z)
}

// Relative says how far at is from now, as Discord's relative timestamps do: in 7 days, 2 hours ago, now.
func Relative(at, now time.Time) string {
	d := at.Sub(now)
	ahead := d >= 0
	d = d.Abs()
	var n int
	var unit string
	switch minutes := int(math.Round(d.Minutes())); {
	case minutes < 1:
		return "now"
	case minutes < 60:
		n, unit = minutes, "minute"
	case d < 24*time.Hour-30*time.Minute:
		n, unit = int(math.Round(d.Hours())), "hour"
	case d < 30*24*time.Hour:
		n, unit = int(math.Round(d.Hours()/24)), "day"
	case d < 365*24*time.Hour:
		n, unit = int(math.Round(d.Hours()/24/30.44)), "month"
	default:
		n, unit = int(math.Round(d.Hours()/24/365.25)), "year"
	}
	if n != 1 {
		unit += "s"
	}
	if ahead {
		return fmt.Sprintf("in %d %s", n, unit)
	}
	return fmt.Sprintf("%d %s ago", n, unit)
}

// ClockChoices shows how the time typed was read; for a bare hour its half-hours, in the morning and evening for
// 1 to 11; or that it can't be read, keeping what was typed. None before anything is typed.
func ClockChoices(typed string) []Choice {
	t := strings.TrimSpace(typed)
	if t == "" {
		return nil
	}
	if c, err := ReadClock(t); err == nil {
		return []Choice{{Name: c.String(), Value: c.String()}}
	}
	if m := hourPattern.FindStringSubmatch(t); m != nil {
		if h, _ := strconv.Atoi(m[1]); h < 24 {
			hours := []int{h}
			if h >= 1 && h <= 11 {
				hours = append(hours, h+12)
			}
			var choices []Choice
			for _, hour := range hours {
				for _, minute := range []int{0, 30} {
					c := Clock{hour, minute}.String()
					choices = append(choices, Choice{Name: c, Value: c})
				}
			}
			return choices
		}
	}
	t = string([]rune(t)[:min(len([]rune(t)), 40)])
	return []Choice{{Name: "Can't read " + t + ": type 19:30, 1930, 7:30pm or 7pm", Value: t}}
}

// DayChoices are the next seven days on z's clocks at now whose names hold what was typed, or the date typed.
func DayChoices(typed string, z Zone, now time.Time) []Choice {
	t := strings.ToLower(strings.TrimSpace(typed))
	if at, err := time.Parse(time.DateOnly, t); err == nil {
		return []Choice{{Name: at.Format("Mon 2 Jan 2006"), Value: t}}
	}
	var choices []Choice
	for k, d := range week(z, now) {
		name := time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, time.UTC).Format("Mon 2 Jan")
		switch k {
		case 0:
			name = "Today (" + name + ")"
		case 1:
			name = "Tomorrow (" + name + ")"
		}
		if full := strings.ToLower(d.weekday().String()); strings.Contains(strings.ToLower(name), t) || strings.HasPrefix(full, t) {
			choices = append(choices, Choice{Name: name, Value: d.String()})
		}
	}
	return choices
}

// ZoneChoices are the saved zone first when it matches what was typed, then an offset typed, then the zones
// whose names hold it (cities starting with it first), each with its offset at now; with nothing typed, the blitz
// regions follow the saved zone. At most MaxChoices.
func ZoneChoices(typed, saved string, now time.Time) []Choice {
	key := zoneKey(typed)
	var choices []Choice
	own, hasOwn := SavedZone(saved)
	if hasOwn && strings.Contains(zoneKey(own.Name), key) {
		choices = append(choices, Choice{Name: own.Name + " (yours, now " + offsetAt(own, now) + ")", Value: own.Name})
	}
	if z, err := ReadZone(typed); err == nil && z.Loc.String() == z.Name && strings.HasPrefix(z.Name, "UTC") && z.Name != "UTC" {
		choices = append(choices, Choice{Name: z.Name, Value: z.Name})
	}
	add := func(name string) {
		if len(choices) < MaxChoices && !(hasOwn && name == own.Name) {
			z, _ := SavedZone(name)
			choices = append(choices, Choice{Name: name + " (now " + offsetAt(z, now) + ")", Value: name})
		}
	}
	if key == "" {
		for _, r := range blitz.Regions {
			add(r.Name)
		}
		return choices
	}
	var first, rest []string
	for _, n := range zoneNames {
		switch city := zoneKey(n[strings.LastIndex(n, "/")+1:]); {
		case strings.HasPrefix(city, key):
			first = append(first, n)
		case strings.Contains(zoneKey(n), key):
			rest = append(rest, n)
		}
	}
	for _, n := range append(first, rest...) {
		add(n)
	}
	return choices
}

// offsetAt names z's offset from UTC at now.
func offsetAt(z Zone, now time.Time) string {
	_, seconds := now.In(z.Loc).Zone()
	return offsetName(seconds)
}

// StampCode is the timestamp for at alone: Discord shows it on the reader's clock, and Copy Text copies the code.
func StampCode(at time.Time) string { return fmt.Sprintf("<t:%d:F>", at.Unix()) }

// StampPreview shows the code for at as typed, how far it is from now, the zone it was set in, and how to use it.
func StampPreview(at time.Time, z Zone, now time.Time) string {
	return fmt.Sprintf("`<t:%d:F>`\n", at.Unix()) + Relative(at, now) + " · set as " + EscapeMarkdown(z.Name) + "\n" +
		"Copy Text on this message copies just the code. Paste it anywhere, and each reader sees the time on their own clock."
}

// StampShared is at for everyone, each reader seeing it on their own clock, with how far off it is and the zone set.
func StampShared(at time.Time, z Zone) string {
	return fmt.Sprintf("<t:%d:F> (<t:%[1]d:R>)\n-# set as %s", at.Unix(), EscapeMarkdown(z.Name))
}

// TimeProblem tells the asker that clock, on zone's clocks, is skipped or shown twice at a daylight-saving change.
func TimeProblem(err error, clock, zone string) string {
	what := "doesn't happen in " + EscapeMarkdown(zone) + " that day: the clocks go forward"
	if errors.Is(err, ErrTwice) {
		what = "happens twice in " + EscapeMarkdown(zone) + " that day: the clocks go back"
	}
	return clock + " " + what + ". Pick another time, or give the zone as an offset, such as `zone:+10` or `zone:-5`."
}
