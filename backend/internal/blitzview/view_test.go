package blitzview

import (
	"reflect"
	"testing"
	"time"

	"ttacommunity/backend/internal/blitz"
	"ttacommunity/backend/internal/store"
)

var publishedAt = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

// edition is an edition of swiss rounds and a knockout of knockout, its entrants Ann (1, signed in with Discord),
// Bob (2), Cid (3) and Dee (4).
func edition(swiss, knockout int, rounds ...store.BlitzRound) store.BlitzEdition {
	ed := store.BlitzEdition{Rounds: rounds}
	ed.Format = store.BlitzFormat{SwissRounds: swiss, KnockoutSize: knockout}
	ed.Points = blitz.FIDEScoring
	for i, name := range []string{"Ann", "Bob", "Cid", "Dee"} {
		ed.Entrants = append(ed.Entrants, store.BlitzEntrant{ID: int64(i + 1), Name: name, Status: "active"})
	}
	ed.Entrants[0].DiscordName, ed.Entrants[0].DiscordID = "ann", "100000000000000051"
	return ed
}

// round is round number of kind, published unless draft, with matches.
func round(number int, kind string, draft bool, matches ...store.BlitzMatch) store.BlitzRound {
	r := store.BlitzRound{ID: int64(100 + number), Number: number, Kind: kind, Matches: matches}
	if !draft {
		r.PublishedAt = &publishedAt
	}
	return r
}

// match is a, b (0 for the bye) and the result.
func match(a, b int64, result string) store.BlitzMatch {
	m := store.BlitzMatch{A: a, Result: result}
	if b != 0 {
		m.B = &b
	}
	return m
}

// thirdPlace is match a v b, the third-place match, with the result.
func thirdPlace(a, b int64, result string) store.BlitzMatch {
	m := match(a, b, result)
	m.ThirdPlace = true
	return m
}

func TestRound(t *testing.T) {
	deadline := time.Date(2026, 3, 8, 18, 0, 0, 0, time.UTC)
	swiss := round(2, "swiss", false, match(1, 2, ""), match(3, 0, "a"))
	swiss.Deadline = &deadline
	ann := blitz.Person{Name: "Ann", Discord: "ann", DiscordID: "100000000000000051"}
	tests := []struct {
		name   string
		ed     store.BlitzEdition
		number int
		want   store.BlitzNews
		ok     bool
	}{
		{"a Swiss round with a bye and a deadline", edition(3, 0, round(1, "swiss", false), swiss), 2,
			store.BlitzNews{Title: "Round 2", Games: [][2]blitz.Person{{ann, {Name: "Bob"}}}, Byes: []blitz.Person{{Name: "Cid"}}, Deadline: &deadline}, true},
		{"a knockout round named by its stage", edition(1, 2, round(1, "swiss", false), round(2, "knockout", false, match(4, 1, ""))), 2,
			store.BlitzNews{Title: "Round 2 · Final", Games: [][2]blitz.Person{{{Name: "Dee"}, ann}}}, true},
		{"a final round with its third-place match apart", edition(1, 4, round(1, "swiss", false), round(2, "knockout", false), round(3, "knockout", false, match(1, 3, ""), thirdPlace(4, 2, ""))), 3,
			store.BlitzNews{Title: "Round 3 · Final", Games: [][2]blitz.Person{{ann, {Name: "Cid"}}}, ThirdPlace: &[2]blitz.Person{{Name: "Dee"}, {Name: "Bob"}}}, true},
		{"a draft round", edition(3, 0, round(1, "swiss", true, match(1, 2, ""))), 1, store.BlitzNews{}, false},
		{"no such round", edition(3, 0, round(1, "swiss", false, match(1, 2, ""))), 2, store.BlitzNews{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Round(tt.ed, tt.number)
			if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Round(%d) = %+v, %v, want %+v, %v", tt.number, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestPodium(t *testing.T) {
	swiss := []store.BlitzRound{
		round(1, "swiss", false, match(1, 2, "a"), match(3, 4, "a")),
		round(2, "swiss", false, match(1, 3, "a"), match(4, 2, "a")),
	}
	semis := round(3, "knockout", false, match(1, 4, "a"), match(2, 3, "b"))
	places := func(names ...[]string) []store.BlitzPlace {
		var out []store.BlitzPlace
		for i, n := range names {
			var who []blitz.Person
			for _, name := range n {
				who = append(who, blitz.Person{Name: name})
			}
			out = append(out, store.BlitzPlace{Place: i + 1, People: who})
		}
		return out
	}
	tests := []struct {
		name string
		ed   store.BlitzEdition
		want []store.BlitzPlace
		ok   bool
	}{
		{"a final won: its loser second, the semi-finals' losers third",
			edition(2, 4, append(swiss, semis, round(4, "knockout", false, match(1, 3, "b")))...),
			places([]string{"Cid"}, []string{"Ann"}, []string{"Dee", "Bob"}), true},
		{"a knockout of two: no third", edition(2, 2, append(swiss, round(3, "knockout", false, match(1, 3, "a")))...),
			places([]string{"Ann"}, []string{"Cid"}), true},
		{"a third-place match won: its winner third", edition(2, 4, append(swiss, semis, round(4, "knockout", false, match(1, 3, "b"), thirdPlace(4, 2, "b")))...),
			places([]string{"Cid"}, []string{"Ann"}, []string{"Bob"}), true},
		{"a final won, its third-place match not", edition(2, 4, append(swiss, semis, round(4, "knockout", false, match(1, 3, "b"), thirdPlace(4, 2, "")))...), nil, false},
		{"a third-place match won, the final not", edition(2, 4, append(swiss, semis, round(4, "knockout", false, match(1, 3, ""), thirdPlace(4, 2, "a")))...), nil, false},
		{"a final not yet won", edition(2, 4, append(swiss, semis, round(4, "knockout", false, match(1, 3, "")))...), nil, false},
		{"a final still a draft", edition(2, 4, append(swiss, semis, round(4, "knockout", true, match(1, 3, "a")))...), nil, false},
		{"the Swiss rounds only, when a knockout follows", edition(2, 4, swiss...), nil, false},
		{"Swiss only, every game played: the standings' top three", edition(2, 0, swiss...),
			places([]string{"Ann"}, []string{"Cid"}, []string{"Dee"}), true},
		{"Swiss only, a game of the last round unplayed",
			edition(2, 0, swiss[0], round(2, "swiss", false, match(1, 3, "a"), match(4, 2, ""))), nil, false},
		{"Swiss only, a round still to come", edition(3, 0, swiss...), nil, false},
		{"Swiss only, its last round a draft", edition(2, 0, swiss[0], round(2, "swiss", true, match(1, 3, "a"), match(4, 2, "a"))), nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Podium(tt.ed)
			if ok != tt.ok || !reflect.DeepEqual(byName(got), tt.want) {
				t.Errorf("Podium = %+v, %v, want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

// byName is podium with each person by name alone.
func byName(podium []store.BlitzPlace) []store.BlitzPlace {
	var out []store.BlitzPlace
	for _, p := range podium {
		var who []blitz.Person
		for _, person := range p.People {
			who = append(who, blitz.Person{Name: person.Name})
		}
		out = append(out, store.BlitzPlace{Place: p.Place, People: who})
	}
	return out
}

func TestAPodiumNamesItsPeopleAsDiscordCan(t *testing.T) {
	ed := edition(1, 2, round(1, "swiss", false, match(1, 2, "a"), match(3, 4, "a")), round(2, "knockout", false, match(3, 1, "a")))
	got, ok := Podium(ed)
	want := blitz.Person{Name: "Ann", Discord: "ann", DiscordID: "100000000000000051"}
	if !ok || len(got) != 2 || len(got[1].People) != 1 || got[1].People[0] != want {
		t.Errorf("Podium = %+v, %v; want Ann second with her Discord name and id", got, ok)
	}
}

func TestPodiumSharesAPlaceOnlyTheDrawSeparates(t *testing.T) {
	ed := edition(1, 0, round(1, "swiss", false, match(1, 2, "draw"), match(3, 4, "draw")))
	got, ok := Podium(ed)
	if !ok || len(got) != 1 || got[0].Place != 1 || len(got[0].People) != 4 {
		t.Errorf("Podium of four draws = %+v, %v, want all four sharing first", got, ok)
	}
}

func TestReminder(t *testing.T) {
	deadline := time.Date(2026, 3, 8, 18, 0, 0, 0, time.UTC)
	open := round(1, "swiss", false, match(1, 2, "a"), match(3, 4, ""), match(2, 0, "a"))
	open.Deadline = &deadline
	tests := []struct {
		name string
		ed   store.BlitzEdition
		want store.BlitzNews
		ok   bool
	}{
		{"only the games without a result, no bye", edition(1, 0, open),
			store.BlitzNews{Title: "Round 1", Games: [][2]blitz.Person{{{Name: "Cid"}, {Name: "Dee"}}}, Deadline: &deadline}, true},
		{"every game played", edition(1, 0, round(1, "swiss", false, match(1, 2, "a"), match(3, 4, "draw"))), store.BlitzNews{}, false},
		{"a draft", edition(1, 0, round(1, "swiss", true, match(1, 2, ""))), store.BlitzNews{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Reminder(tt.ed, 1)
			if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Reminder = %+v, %v, want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestAReminderNamesTheThirdPlaceMatchApart(t *testing.T) {
	final := round(3, "knockout", false, match(1, 3, "a"), thirdPlace(4, 2, ""))
	got, ok := Reminder(edition(1, 4, round(1, "swiss", false), round(2, "knockout", false), final), 3)
	want := store.BlitzNews{Title: "Round 3 · Final", ThirdPlace: &[2]blitz.Person{{Name: "Dee"}, {Name: "Bob"}}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("Reminder = %+v, %v; want %+v: only the third-place match still to play", got, ok, want)
	}
}

func TestAThirdPlaceGamesThreadIsTitledByItsStage(t *testing.T) {
	withID := func(id int64, m store.BlitzMatch) store.BlitzMatch { m.ID = id; return m }
	final := round(3, "knockout", false, withID(7, match(1, 3, "")), withID(8, thirdPlace(4, 2, "")))
	_, games := ThreadsByMatch(edition(1, 4, round(1, "swiss", false), round(2, "knockout", false), final), 3)
	if games[8].Title != "Round 3 · Third-place match" || games[7].Title != "" {
		t.Errorf("the titles = %q and %q, want the final's by its round and game, the third-place match's %q", games[7].Title, games[8].Title, "Round 3 · Third-place match")
	}
}

func TestGameThread(t *testing.T) {
	deadline := publishedAt.Add(72 * time.Hour)
	withID := func(id int64, m store.BlitzMatch) store.BlitzMatch { m.ID = id; return m }
	dated := func(r store.BlitzRound) store.BlitzRound { r.Deadline = &deadline; return r }
	tests := []struct {
		name   string
		r      store.BlitzRound
		match  int64
		want   string
		wantOK bool
	}{
		{"a game to play", dated(round(1, "swiss", false, withID(7, match(3, 4, "")), withID(8, match(1, 2, "")))), 8, "Round 1 Game 2 Ann v Bob", true},
		{"a round with no deadline", round(1, "swiss", false, withID(7, match(1, 2, ""))), 7, "", false},
		{"a draft", dated(round(1, "swiss", true, withID(7, match(1, 2, "")))), 7, "", false},
		{"a game played", dated(round(1, "swiss", false, withID(7, match(1, 2, "a")))), 7, "", false},
		{"a bye", dated(round(1, "swiss", false, withID(7, match(1, 0, "")))), 7, "", false},
		{"a game no longer in the round", dated(round(1, "swiss", false, withID(7, match(1, 2, "")))), 9, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ed := edition(3, 0, tt.r)
			threads, g, ok := GameThread(ed, 1, tt.match)
			got := ""
			if ok {
				got = threads.Round + " Game " + string(rune('0'+g.Number)) + " " + g.A.Name + " v " + g.B.Name
				if !threads.Deadline.Equal(deadline) || threads.Text != blitz.DefaultThreadText || g.A.DiscordID != "100000000000000051" {
					t.Errorf("threads = %+v, game = %+v, want the round's deadline, the default text and Ann's Discord id", threads, g)
				}
			}
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("GameThread(round 1, match %d) = %q, %t; want %q, %t", tt.match, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestThreadsByMatchKeysEachGameByItsMatch(t *testing.T) {
	deadline := publishedAt.Add(72 * time.Hour)
	withID := func(id int64, m store.BlitzMatch) store.BlitzMatch { m.ID = id; return m }
	r := round(1, "swiss", false, withID(7, match(1, 2, "a")), withID(8, match(3, 4, "")))
	r.Deadline = &deadline
	threads, games := ThreadsByMatch(edition(3, 0, r), 1)
	if !threads.Deadline.Equal(deadline) || len(games) != 2 || games[8].Number != 2 || games[8].A.Name != "Cid" || games[7].B.Name != "Bob" {
		t.Errorf("ThreadsByMatch = %+v, %+v; want both games by match, Cid's second", threads, games)
	}
	if _, games := ThreadsByMatch(edition(3, 0, r), 2); len(games) != 0 {
		t.Errorf("ThreadsByMatch of a round not there = %+v, want none", games)
	}
}

// seeded is knockout match a v b with their seeds sa and sb, and the result.
func seeded(a, b int64, sa, sb int, result string) store.BlitzMatch {
	m := match(a, b, result)
	m.SeedA, m.SeedB = &sa, &sb
	return m
}

func TestPlacings(t *testing.T) {
	swiss := []store.BlitzRound{
		round(1, "swiss", false, match(1, 2, "a"), match(3, 4, "a")),
		round(2, "swiss", false, match(1, 3, "a"), match(4, 2, "a")),
	}
	semis := func(r1, r2 string) store.BlitzRound {
		return round(3, "knockout", false, seeded(1, 4, 1, 4, r1), seeded(3, 2, 2, 3, r2))
	}
	thirdOn := func(ed store.BlitzEdition) store.BlitzEdition { ed.Format.ThirdPlace = true; return ed }
	p := func(id int64, from, to int, playing bool) Placing {
		return Placing{ID: id, PlaceFrom: from, PlaceTo: to, Playing: playing}
	}
	tests := []struct {
		name string
		ed   store.BlitzEdition
		want []Placing
	}{
		{"no knockout", edition(2, 0, swiss...), nil},
		{"the knockout not begun", edition(2, 4, swiss...), nil},
		{"the knockout's first round a draft", edition(2, 4, append(swiss, round(3, "knockout", true, seeded(1, 4, 1, 4, "")))...), nil},
		{"the semi-finals under way, one decided: its loser out at 3rd to 4th, the rest by seed", edition(2, 4, append(swiss, semis("a", ""))...),
			[]Placing{p(1, 1, 2, true), p(3, 1, 4, true), p(2, 1, 4, true), p(4, 3, 4, false)}},
		{"the final under way, no third-place match: the semi-finals' losers share 3rd to 4th", edition(2, 4, append(swiss, semis("a", "b"), round(4, "knockout", false, seeded(1, 2, 1, 3, "")))...),
			[]Placing{p(1, 1, 2, true), p(2, 1, 2, true), p(3, 3, 4, false), p(4, 3, 4, false)}},
		{"the semi-finals decided, a third-place match to come: its players still playing", thirdOn(edition(2, 4, append(swiss, semis("a", "b"))...)),
			[]Placing{p(1, 1, 2, true), p(2, 1, 2, true), p(3, 3, 4, true), p(4, 3, 4, true)}},
		{"everything decided: one place each", thirdOn(edition(2, 4, append(swiss, semis("a", "b"), round(4, "knockout", false, seeded(1, 2, 1, 3, "b"), func() store.BlitzMatch { m := seeded(4, 3, 4, 2, "b"); m.ThirdPlace = true; return m }()))...)),
			[]Placing{p(2, 1, 1, false), p(1, 2, 2, false), p(3, 3, 3, false), p(4, 4, 4, false)}},
		{"a knockout of two: the rest placed by the Swiss standings at once", edition(2, 2, append(swiss, round(3, "knockout", false, seeded(1, 3, 1, 2, "")))...),
			[]Placing{p(1, 1, 2, true), p(3, 1, 2, true), p(4, 3, 3, false), p(2, 4, 4, false)}},
		{"a double loss by ruling: both out", edition(2, 4, append(swiss, semis("double_loss", ""))...),
			[]Placing{p(3, 1, 4, true), p(2, 1, 4, true), p(1, 3, 4, false), p(4, 3, 4, false)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Placings(tt.ed)
			for i := range got {
				got[i].Seed = nil
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Placings = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// stepladderEdition is an edition of one Swiss round, not played, and a stepladder knockout, its entrants 1 to 8 seeded by
// their ids and 9 not qualified; its knockout's rounds are the first n, the higher seed of each game winning but for 8,
// who beats 5.
func stepladderEdition(n int) store.BlitzEdition {
	ed := store.BlitzEdition{Points: blitz.FIDEScoring}
	ed.Format = store.BlitzFormat{SwissRounds: 1, KnockoutSize: 8, Stepladder: true}
	for id := range int64(9) {
		ed.Entrants = append(ed.Entrants, store.BlitzEntrant{ID: id + 1, Name: string(rune('A' + id)), Status: "active", StartingRank: int(id) + 1})
	}
	m := func(a, b int, result string) store.BlitzMatch { return seeded(int64(a), int64(b), a, b, result) }
	rest := func(a int) store.BlitzMatch { r := match(int64(a), 0, ""); r.SeedA = &a; return r }
	rounds := []store.BlitzRound{
		round(1, "swiss", false),
		round(2, "knockout", false, m(5, 8, "b"), m(6, 7, "a"), rest(1), rest(2), rest(3), rest(4)),
		round(3, "knockout", false, m(3, 8, "a"), m(4, 6, "a"), rest(1), rest(2)),
		round(4, "knockout", false, m(1, 4, "a"), m(2, 3, "a")),
		round(5, "knockout", false, m(1, 2, "a")),
	}
	ed.Rounds = rounds[:n+1]
	return ed
}

func TestAStepladderKnockoutPlacesTwoPlayersARound(t *testing.T) {
	type place struct {
		id       int64
		from, to int
		playing  bool
	}
	tests := []struct {
		name   string
		rounds int
		want   []place
	}{
		{"after its first round: the top two cannot fall below 4th, nor the next two below 6th", 1,
			[]place{{1, 1, 4, true}, {2, 1, 4, true}, {3, 1, 6, true}, {4, 1, 6, true}, {6, 1, 6, true}, {8, 1, 6, true}, {5, 7, 8, false}, {7, 7, 8, false}, {9, 9, 9, false}}},
		{"after its second", 2,
			[]place{{1, 1, 4, true}, {2, 1, 4, true}, {3, 1, 4, true}, {4, 1, 4, true}, {6, 5, 6, false}, {8, 5, 6, false}, {5, 7, 8, false}, {7, 7, 8, false}, {9, 9, 9, false}}},
		{"after its final", 4,
			[]place{{1, 1, 1, false}, {2, 2, 2, false}, {3, 3, 4, false}, {4, 3, 4, false}, {6, 5, 6, false}, {8, 5, 6, false}, {5, 7, 8, false}, {7, 7, 8, false}, {9, 9, 9, false}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []place
			for _, p := range Placings(stepladderEdition(tt.rounds)) {
				got = append(got, place{p.ID, p.PlaceFrom, p.PlaceTo, p.Playing})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Placings = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAStepladderKnockoutsPodiumWaitsForItsFourthRound(t *testing.T) {
	if _, ok := Podium(stepladderEdition(3)); ok {
		t.Error("Podium after the semi-finals is finished, want it to wait for the final")
	}
	podium, ok := Podium(stepladderEdition(4))
	if !ok || len(podium) != 3 || podium[0].People[0].Name != "A" || podium[1].People[0].Name != "B" || len(podium[2].People) != 2 {
		t.Errorf("Podium after the final = %+v, %v; want A, B, and the semi-finals' two losers", podium, ok)
	}
}

func TestAStepladderRoundSaysWhoChoseTheirOpponent(t *testing.T) {
	chose := func(rounds int, chosen int64) store.BlitzEdition {
		ed := stepladderEdition(rounds)
		for i, m := range ed.Rounds[rounds-1].Matches {
			if m.B == nil && chosen != 0 && i == len(ed.Rounds[rounds-1].Matches)-2 {
				ed.Rounds[rounds-1].Matches[i].Chosen = &chosen
			}
		}
		return ed
	}
	swapped := chose(2, 0)
	swapped.Rounds[2].Matches[0], swapped.Rounds[2].Matches[1] = seeded(3, 6, 3, 6, "a"), seeded(4, 8, 4, 8, "a")
	tests := []struct {
		name   string
		ed     store.BlitzEdition
		number int
		want   *store.BlitzChoiceNews
	}{
		{"the first knockout round: nobody chose", chose(2, 0), 2, nil},
		{"seed 3 chose seed 8", chose(2, 8), 3, &store.BlitzChoiceNews{By: "C", Opponent: "H", Chose: true}},
		{"seed 3 did not choose, and meets seed 8, the lowest seed left", chose(2, 0), 3, &store.BlitzChoiceNews{By: "C", Opponent: "H"}},
		{"seed 3 did not choose on the site, and the organiser swapped the draft", swapped, 3, &store.BlitzChoiceNews{By: "C", Opponent: "F", Chose: true}},
		{"seed 1 did not choose in the semi-finals", chose(3, 0), 4, &store.BlitzChoiceNews{By: "A", Opponent: "D"}},
		{"the final: nobody chose", chose(4, 0), 5, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			news, ok := Round(tt.ed, tt.number)
			if !ok {
				t.Fatalf("Round(%d) found no round", tt.number)
			}
			if !reflect.DeepEqual(news.Choice, tt.want) {
				t.Errorf("Round(%d).Choice = %+v, want %+v", tt.number, news.Choice, tt.want)
			}
		})
	}
}
