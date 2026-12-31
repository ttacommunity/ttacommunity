// The monthly ratings as a Discord card: the top 10 and how it moved, then who climbed, won and played.
package notify

import (
	"fmt"
	"strings"
	"time"

	"ttacommunity/backend/internal/discordbot"
	"ttacommunity/backend/internal/store"
)

// maxNewNamed is how many players new in the top 100 are named; the others are counted.
const maxNewNamed = 10

// listEmbed is a month's rating list as a card in look's colour, linking the leaderboard at its top and foot. A
// section with nothing to say is left out, and champions are hidden as spoilers until tapped.
func listEmbed(n store.Notification, look store.EmbedLook) Embed {
	l := n.List
	title := "The new ratings are out"
	if month, err := time.Parse("2006-01", l.Month); err == nil {
		title = "The " + month.Format("January 2006") + " ratings are out"
	}
	var top []string
	if len(l.Top) > 0 && l.Top[0].Was != 1 {
		top = append(top, "👑 "+bold(l.Top[0].Name)+" is the new number one"+upFrom(l.Top[0].Was)+".", "")
	}
	for _, p := range l.Top {
		top = append(top, fmt.Sprintf("%d\\. %s%s · %.0f%s", p.Place, flag(p.Country), bold(p.Name), p.CRating, moved(p)))
	}
	e := Embed{Title: title, URL: n.Run.Link, Description: whole(top, maxEmbedText), Color: colour(look.Colour)}
	add := func(heading string, lines []string) {
		if len(lines) > 0 {
			e.Fields = append(e.Fields, EmbedField{Name: heading, Value: whole(lines, maxFieldValue)})
		}
	}

	var change []string
	for _, p := range l.Top {
		if p.Was == 0 || p.Was > 10 {
			change = append(change, "In: "+fromTo(p))
		}
	}
	for _, p := range l.Out {
		change = append(change, "Out: "+fromTo(p))
	}
	add("🔀 Top 10", change)
	if c := l.Climber; c != nil && c.Changed >= 0.5 {
		add("🚀 Biggest climber in the top 100", []string{fmt.Sprintf("%s, +%.0f points", fromTo(*c), c.Changed)})
	}
	var entered []string
	for i, p := range l.New {
		if i == maxNewNamed {
			entered = append(entered, fmt.Sprintf("and %d more", len(l.New)-i))
			break
		}
		entered = append(entered, fromTo(p))
	}
	add("💯 New in the top 100", entered)
	month := l.Closed.Format("January")
	add("🏆 Champions in "+month, championLines(l.Champions))
	if l.Games > 0 {
		add("🎲 "+month+" in numbers", []string{thousands(l.Games) + " rated games · " + thousands(l.Players) + " players"})
	}
	add("📊 All the ratings", []string{"[See the full ratings](" + n.Run.Link + ")"})
	return e
}

// championLines names each tournament's champions, one a line, and the ladders' together on the last.
func championLines(champions []store.MonthChampion) []string {
	var lines, ladders []string
	for _, c := range champions {
		names := make([]string, len(c.Players))
		for i, p := range c.Players {
			names[i] = bold(p)
		}
		who := strings.Join(names, " and ")
		if c.Team != "" {
			who = bold(c.Team) + " (" + who + ")"
		}
		who = "||" + who + "||"
		if ladder, ok := strings.CutSuffix(c.Tournament, " Ladder"); ok {
			ladders = append(ladders, who+" ("+discordbot.EscapeMarkdown(ladder)+")")
			continue
		}
		lines = append(lines, discordbot.EscapeMarkdown(c.Tournament)+": 🥇 "+who)
	}
	if len(ladders) > 0 {
		lines = append(lines, "Ladders: "+strings.Join(ladders, ", "))
	}
	return lines
}

// bold is a name in bold, as written.
func bold(name string) string { return "**" + discordbot.EscapeMarkdown(name) + "**" }

// upFrom says the place a new number one rose from, or nothing for one not on the board then.
func upFrom(was int) string {
	if was == 0 {
		return ""
	}
	return ", up from " + discordbot.Ordinal(was)
}

// moved is how many places p rose or fell, or nothing for no change; one not on the board before is new.
func moved(p store.ListPlace) string {
	switch {
	case p.Was == 0:
		return " 🆕"
	case p.Was > p.Place:
		return fmt.Sprintf(" ▲%d", p.Was-p.Place)
	case p.Was < p.Place:
		return fmt.Sprintf(" ▼%d", p.Place-p.Was)
	}
	return ""
}

// fromTo names p with their place before and now: (15th → 9th), (new → 9th) or, for one now inactive,
// (10th → inactive).
func fromTo(p store.ListPlace) string {
	from, to := "new", "inactive"
	if p.Was > 0 {
		from = discordbot.Ordinal(p.Was)
	}
	if p.Place > 0 {
		to = discordbot.Ordinal(p.Place)
	}
	return bold(p.Name) + " (" + from + " → " + to + ")"
}

// flag is a two-letter country code as its flag emoji and a space, or nothing for none.
func flag(code *string) string {
	if code == nil || len(*code) != 2 {
		return ""
	}
	var f strings.Builder
	for _, c := range strings.ToUpper(*code) {
		if c < 'A' || c > 'Z' {
			return ""
		}
		f.WriteRune('🇦' + c - 'A')
	}
	return f.String() + " "
}

// whole joins as many of lines as fit in n characters, never cutting one, so that no spoiler is left open.
func whole(lines []string, n int) string {
	var kept []string
	size := 0
	for _, l := range lines {
		if size += len([]rune(l)) + 1; size > n {
			break
		}
		kept = append(kept, l)
	}
	return strings.Join(kept, "\n")
}
