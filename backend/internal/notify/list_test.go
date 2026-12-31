package notify_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/notify"
	"ttacommunity/backend/internal/store"
)

// listCard is list's monthly ratings card, for January 2027.
func listCard(list store.ListNews) notify.Embed {
	list.Month, list.Closed = "2027-01", time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	n := store.Notification{Kind: "ratings_list", Run: store.RunNotice{ID: 7, Link: leaderboard}, List: list}
	return notify.Payload(n, store.NotificationEndpoint{}, admin).Embeds[0]
}

// section is the text under the heading holding name, "" when the card has none.
func section(e notify.Embed, name string) string {
	for _, f := range e.Fields {
		if strings.Contains(f.Name, name) {
			return f.Value
		}
	}
	return ""
}

func TestTheMonthlyRatingsShowTheTopTenAndItsMoves(t *testing.T) {
	country := "CA"
	e := listCard(store.ListNews{ListMoves: store.ListMoves{
		Top: []store.ListPlace{
			{Name: "Player_One", Country: &country, Place: 1, Was: 5, CRating: 1901.6},
			{Name: "Two", Place: 2, Was: 1, CRating: 1900},
			{Name: "Three", Place: 3, Was: 3, CRating: 1890},
			{Name: "Four", Place: 4, Was: 0, CRating: 1880},
			{Name: "Five", Place: 5, Was: 15, CRating: 1870},
		},
		Out: []store.ListPlace{{Name: "Six", Place: 11, Was: 4}, {Name: "Seven", Place: 0, Was: 6}},
	}})
	want := "👑 **Player\\_One** is the new number one, up from 5th.\n\n" +
		"1\\. 🇨🇦 **Player\\_One** · 1902 ▲4\n2\\. **Two** · 1900 ▼1\n3\\. **Three** · 1890\n4\\. **Four** · 1880 🆕\n5\\. **Five** · 1870 ▲10"
	if e.Title != "The January 2027 ratings are out" || e.URL != leaderboard || e.Description != want {
		t.Errorf("card = %q linking %q:\n%s\nwant January 2027 linking the leaderboard:\n%s", e.Title, e.URL, e.Description, want)
	}
	if got, want := section(e, "Top 10"), "In: **Four** (new → 4th)\nIn: **Five** (15th → 5th)\nOut: **Six** (4th → 11th)\nOut: **Seven** (6th → inactive)"; got != want {
		t.Errorf("top 10 changes = %q, want %q", got, want)
	}
}

func TestTheMonthlyRatingsShowWhoClimbedWonAndPlayed(t *testing.T) {
	e := listCard(store.ListNews{
		ListMoves: store.ListMoves{
			Climber: &store.ListPlace{Name: "Ann", Place: 19, Was: 41, Changed: 50.7},
			New:     []store.ListPlace{{Name: "Bob", Place: 89, Was: 107}},
		},
		Champions: []store.MonthChampion{
			{Tournament: "World Championship", Players: []string{"Player_One"}},
			{Tournament: "Mercurial Ladder", Players: []string{"Cy"}},
			{Tournament: "Team Cup", Players: []string{"Dee", "Eve"}, Team: "Aces"},
			{Tournament: "Sodium Ladder", Players: []string{"Fay", "Gus"}},
		},
		Games: 2272, Players: 1153,
	})
	for name, want := range map[string]string{
		"Biggest climber":       "**Ann** (41st → 19th), +51 points",
		"New in the top 100":    "**Bob** (107th → 89th)",
		"Champions in December": "World Championship: 🥇 ||**Player\\_One**||\nTeam Cup: 🥇 ||**Aces** (**Dee** and **Eve**)||\nLadders: ||**Cy**|| (Mercurial), ||**Fay** and **Gus**|| (Sodium)",
		"December in numbers":   "2,272 rated games · 1,153 players",
		"All the ratings":       "[See the full ratings](" + leaderboard + ")",
	} {
		if got := section(e, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestAMonthWithNothingToSayLeavesItsSectionsOut(t *testing.T) {
	e := listCard(store.ListNews{ListMoves: store.ListMoves{Top: []store.ListPlace{{Name: "Ann", Place: 1, Was: 1, CRating: 1900}}}})
	if e.Description != "1\\. **Ann** · 1900" || len(e.Fields) != 1 || section(e, "All the ratings") == "" {
		t.Errorf("card = %q with %+v, want Ann alone and only the link's section", e.Description, e.Fields)
	}
}

func TestALongMonthStaysWithinDiscordsLimitsWithNoSpoilerLeftOpen(t *testing.T) {
	var list store.ListNews
	for i := range 40 {
		list.New = append(list.New, store.ListPlace{Name: fmt.Sprintf("player%02d", i), Place: i + 1})
		list.Champions = append(list.Champions, store.MonthChampion{Tournament: fmt.Sprintf("Tournament %02d", i), Players: []string{"Somebody Longnamed"}})
	}
	e := listCard(list)
	if got := section(e, "New in the top 100"); !strings.HasSuffix(got, "\nand 30 more") || strings.Count(got, "\n") != 10 {
		t.Errorf("new in the top 100 = %q, want ten named and 30 more", got)
	}
	won := section(e, "Champions")
	if n := len([]rune(won)); n > 1024 || n < 900 || strings.Count(won, "||")%2 != 0 || !strings.HasSuffix(won, "||") {
		t.Errorf("champions = %d characters ending %q, want whole lines within 1024", n, won[len(won)-20:])
	}
}
