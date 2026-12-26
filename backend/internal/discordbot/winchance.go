// /winchance: a table's players in their predicted finishing order, each with their chance of every place.
package discordbot

import (
	"fmt"
	"math"
	"net/url"
	"strings"
)

// WinChancer is one player at the table: where their rating came from (the API's format, all_formats or default),
// whether they have few rated games in the format, and their chance of each place, first place first.
type WinChancer struct {
	Name     string
	Source   string
	FewGames bool
	Places   []float64
}

// ChanceText shows a chance as a whole percentage, never 0% or 100%: "<1%" and ">99%" at the ends.
func ChanceText(c float64) string {
	switch {
	case c < 0.005:
		return "<1%"
	case c > 0.995:
		return ">99%"
	}
	return fmt.Sprintf("%d%%", int(min(99, max(1, math.Round(c*100)))))
}

// WinChanceURL is the site's Win Chance tab for names, in turn order, with seated asking for their seats as given.
func WinChanceURL(site string, names []string, seated bool) string {
	q := url.Values{"player": names, "tab": {"win-chance"}}
	if seated {
		q.Set("seated", "1")
	}
	return strings.TrimSuffix(site, "/") + "/ratings/compare/?" + q.Encode()
}

// WinChanceText is the reply for players, in turn order: a heading, then the predicted finishing order (order, indexes
// into players from first place), each place with its player, their chance of it and of each other place, and why their
// rating is unsure where it is, then a link to the site's full table.
func WinChanceText(players []WinChancer, order []int, seated bool, site string) string {
	n := len(players)
	seating := "seats unknown"
	if seated {
		seating = "seats in the order given"
	}
	names := make([]string, n)
	for i, p := range players {
		names[i] = p.Name
	}
	lines := []string{fmt.Sprintf("**Prediction** · %d-player · %s · Glicko-D", n, seating)}
	for k, i := range order {
		p := players[i]
		others := make([]string, 0, n-1)
		for j, c := range p.Places {
			if j != k {
				others = append(others, placeLabel(j+1)+" "+ChanceText(c))
			}
		}
		line := fmt.Sprintf("%s %s %s (%s)", placeLabel(k+1), EscapeMarkdown(p.Name), ChanceText(p.Places[k]), strings.Join(others, ", "))
		if note := uncertainty(p, n); note != "" {
			line += " · " + note
		}
		lines = append(lines, line)
	}
	lines = append(lines, "[View full table](<"+WinChanceURL(site, names, seated)+">)")
	return strings.Join(lines, "\n")
}

// uncertainty says why p's rating at an n-player table is less sure than most, or "".
func uncertainty(p WinChancer, n int) string {
	switch {
	case p.Source == "default":
		return "unrated"
	case p.Source == "all_formats":
		return fmt.Sprintf("no %d-player rating", n)
	case p.FewGames:
		return "few games"
	}
	return ""
}

// placeLabel is "1st" to "4th".
func placeLabel(k int) string { return []string{"1st", "2nd", "3rd", "4th"}[k-1] }
