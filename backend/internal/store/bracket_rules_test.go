// Unit tests of how a season's bracket is drawn from the games read, and a Blitz knockout's from its edition: no
// database.
package store

import (
	"fmt"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// bracketLines writes each group of a bracket as "stage|group number|state" and its seats as "entrant name place
// points →next", the name followed by #seed for a seeded seat.
func bracketLines(d SeasonBracket) []string {
	var out []string
	for _, r := range d.Rounds {
		for _, g := range r.Groups {
			line := fmt.Sprintf("%s|%s %d|%s:", r.Stage, g.Name, g.Number, g.State)
			for _, s := range g.Seats {
				points := "-"
				if s.Points != nil {
					points = fmt.Sprint(*s.Points)
				}
				name := s.Name
				if s.Seed > 0 {
					name += fmt.Sprintf("#%d", s.Seed)
				}
				line += fmt.Sprintf(" %d %s %d %s →%d;", s.Entrant, name, s.Place, points, s.Next)
			}
			out = append(out, line)
		}
	}
	return out
}

// bracketGame is one game's row as SeasonBracket reads it: four seats by entrant id, name and place, with points.
func bracketGame(stage, group, state string, seats ...any) bracketRow {
	r := bracketRow{stage: stage, group: group, state: state}
	for i := 0; i+3 < len(seats); i += 4 {
		r.ids = append(r.ids, int64(seats[i].(int)))
		r.names = append(r.names, seats[i+1].(string))
		r.places = append(r.places, int16(seats[i+2].(int)))
		var points *float64
		if p, ok := seats[i+3].(float64); ok {
			points = &p
		}
		r.points = append(r.points, points)
		r.outcomes = append(r.outcomes, nil)
		r.hidden = append(r.hidden, false)
	}
	return r
}

func TestBracketFromRows(t *testing.T) {
	hidden := bracketGame("Stage 1", "group 2", "played", 15, "eve", 1, 6.0, 16, "fay", 2, 3.0, 17, "gus", 3, 1.0, 18, "hal", 4, 0.0)
	hidden.hidden[3] = true
	got, ok := bracketFromRows("2024", []bracketRow{
		bracketGame("Stage 1", "group 1", "played", 11, "ann", 1, 6.0, 12, "bob", 2, 3.0, 13, "cat", 3, 1.0, 14, "dan", 4, 0.0),
		hidden,
		bracketGame("Stage 2", "group 1", "running", 16, "fay", 0, nil, 11, "ann", 0, nil, 15, "eve", 0, nil, 12, "bob", 0, nil),
	})
	want := []string{
		"Stage 1|group 1 1|played: 1 ann 1 6 →1; 2 bob 2 3 →1; 3 cat 3 1 →0; 4 dan 4 0 →0;",
		"Stage 1|group 2 2|played: 5 eve 1 6 →1; 6 fay 2 3 →1; 7 gus 3 1 →0; 8 Deleted player 4 0 →0;",
		"Stage 2|group 1 1|running: 6 fay 0 - →0; 1 ann 0 - →0; 5 eve 0 - →0; 2 bob 0 - →0;",
	}
	if diff := cmp.Diff(want, bracketLines(got)); !ok || diff != "" {
		t.Errorf("the bracket (-want +got):\n%s", diff)
	}
	if _, ok := bracketFromRows("2024", nil); ok {
		t.Error("a season with no games has a bracket, want none")
	}
}

func TestBracketFromRowsSumsAGroupsGames(t *testing.T) {
	got, _ := bracketFromRows("2024", []bracketRow{
		bracketGame("Final", "Final", "played", 1, "ann", 2, 3.0, 2, "bob", 1, 6.0),
		bracketGame("Final", "Final", "played", 1, "ann", 1, 6.0, 2, "bob", 2, 3.0),
		bracketGame("Final", "Final", "played", 1, "ann", 1, 6.0, 2, "bob", 2, 0.0),
	})
	want := []string{"Final|Final 1|played: 1 ann 1 15 →0; 2 bob 1 9 →0;"}
	if diff := cmp.Diff(want, bracketLines(got)); diff != "" {
		t.Errorf("each seat's points summed, its best place, most points first (-want +got):\n%s", diff)
	}
}

func TestBracketGroupState(t *testing.T) {
	for _, tt := range []struct {
		name   string
		states []string
		want   string
	}{
		{"one never played, the others played", []string{"played", "never_played", "played"}, "played"},
		{"one never played, one running", []string{"never_played", "running"}, "running"},
		{"every game never played", []string{"never_played", "never_played"}, "never_played"},
		{"one unconfirmed, the others played", []string{"played", "unconfirmed", "played"}, "unconfirmed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var rows []bracketRow
			for _, s := range tt.states {
				rows = append(rows, bracketGame("Final", "Final", s, 1, "ann", 1, nil))
			}
			got, _ := bracketFromRows("2024", rows)
			if state := got.Rounds[0].Groups[0].State; state != tt.want {
				t.Errorf("a group of games %v is %s, want %s: its least advanced, games never played aside", tt.states, state, tt.want)
			}
		})
	}
}

func TestBracketNumbersARoundsOnlyGroupOne(t *testing.T) {
	got, _ := bracketFromRows("2024", []bracketRow{
		bracketGame("Stage 1", "group 2", "played", 1, "ann", 1, nil),
		bracketGame("Stage 1", "group 1", "played", 2, "bob", 1, nil),
		bracketGame("Stage 2", "Stage 2", "played", 1, "ann", 1, nil, 2, "bob", 2, nil),
	})
	want := []string{
		"Stage 1|group 1 1|played: 1 bob 1 - →1;",
		"Stage 1|group 2 2|played: 2 ann 1 - →1;",
		"Stage 2|Stage 2 1|played: 2 ann 1 - →0; 1 bob 2 - →0;",
	}
	if diff := cmp.Diff(want, bracketLines(got)); diff != "" {
		t.Errorf("groups by number, a group not named by one numbered by its place (-want +got):\n%s", diff)
	}
}

// knockout is a knockout round's match between a and b in slot, with their seeds.
func knockout(a, b int64, slot, seedA, seedB int, result string) BlitzMatch {
	return BlitzMatch{A: a, B: &b, Slot: new(slot), SeedA: new(seedA), SeedB: new(seedB), Result: result, BestOf: 1}
}

func TestBlitzBracketOf(t *testing.T) {
	ann, bob, cy, dee := int64(1), int64(2), int64(3), int64(4)
	ed := BlitzEdition{Entrants: []BlitzEntrant{{ID: ann, Name: "Ann"}, {ID: bob, Name: "Bob"}, {ID: cy, Name: "Cy"}, {ID: dee, Name: "Dee"}}}
	ed.Rounds = []BlitzRound{{Number: 1, Kind: "swiss"}}
	if got := blitzBracketOf(ed, "2026"); len(got.Rounds) != 0 || !got.Live {
		t.Errorf("before the knockout = %v, want a live bracket with no rounds", bracketLines(got))
	}
	third := knockout(bob, dee, 1, 4, 3, "b")
	third.ThirdPlace = true
	ed.Rounds = append(ed.Rounds,
		BlitzRound{Number: 2, Kind: "knockout", Matches: []BlitzMatch{knockout(cy, dee, 1, 2, 3, "a"), knockout(ann, bob, 0, 1, 4, "a")}},
		BlitzRound{Number: 3, Kind: "knockout", Matches: []BlitzMatch{knockout(ann, cy, 0, 1, 2, ""), third}})
	got := blitzBracketOf(ed, "2026")
	want := []string{
		"Qualifiers|seed 1 1|played: 1 Ann#1 1 - →1;",
		"Qualifiers|seed 4 2|played: 2 Bob#4 1 - →1;",
		"Qualifiers|seed 2 3|played: 3 Cy#2 1 - →2;",
		"Qualifiers|seed 3 4|played: 4 Dee#3 1 - →2;",
		"Round 2|match 1 1|played: 1 Ann#1 1 - →1; 2 Bob#4 2 - →0;",
		"Round 2|match 2 2|played: 3 Cy#2 1 - →1; 4 Dee#3 2 - →0;",
		"Round 3|match 1 1|prepared: 1 Ann#1 0 - →0; 3 Cy#2 0 - →0;",
	}
	if diff := cmp.Diff(want, bracketLines(got)); diff != "" {
		t.Errorf("the bracket, matches by slot (-want +got):\n%s", diff)
	}
	if !got.Rounds[0].Qualifiers || got.Rounds[1].Qualifiers {
		t.Errorf("Qualifiers = %v, %v; want only the first round", got.Rounds[0].Qualifiers, got.Rounds[1].Qualifiers)
	}
	if g := got.ThirdPlace; g == nil || g.State != "played" || g.Seats[0].Name != "Dee" || g.Seats[0].Place != 1 || g.Seats[1].Name != "Bob" {
		t.Errorf("the third-place match = %+v, want Dee's win over Bob, apart from the rounds", g)
	}
}

func TestBlitzBracketOfAStepladderShowsTheSeedsSittingOut(t *testing.T) {
	ed := BlitzEdition{BlitzEditionRow: BlitzEditionRow{Format: BlitzFormat{SwissRounds: 1, KnockoutSize: 8, Stepladder: true}}}
	for id := range int64(8) {
		ed.Entrants = append(ed.Entrants, BlitzEntrant{ID: id + 1, Name: string(rune('A' + id))})
	}
	rest := func(id int64, slot int) BlitzMatch {
		return BlitzMatch{A: id, Slot: &slot, SeedA: new(int(id)), BestOf: 1}
	}
	ed.Rounds = []BlitzRound{{Number: 2, Kind: "knockout", Matches: []BlitzMatch{
		knockout(5, 8, 0, 5, 8, "b"), knockout(6, 7, 1, 6, 7, ""), rest(1, 2), rest(2, 3), rest(3, 4), rest(4, 5)}}}
	got := blitzBracketOf(ed, "2026")
	if !got.Stepladder || len(got.Rounds) != 2 || len(got.Rounds[0].Groups) != 8 {
		t.Fatalf("bracket = %+v, want a stepladder's eight qualifiers and one round", got)
	}
	var byes []string
	for _, g := range got.Rounds[1].Groups {
		if len(g.Seats) == 1 {
			byes = append(byes, fmt.Sprintf("%d %s#%d %s", g.Number, g.Seats[0].Name, g.Seats[0].Seed, g.State))
		}
	}
	if want := []string{"3 A#1 played", "4 B#2 played", "5 C#3 played", "6 D#4 played"}; !slices.Equal(byes, want) {
		t.Errorf("the seeds sitting out = %q, want %q after the matches", byes, want)
	}
}

func TestBlitzBracketOfABestOfThree(t *testing.T) {
	ann, bob := int64(1), int64(2)
	final := knockout(ann, bob, 0, 1, 2, "a")
	final.BestOf = 3
	final.Games = []BlitzMatchGame{{Result: "a"}, {Result: "draw"}, {Result: "b"}}
	ed := BlitzEdition{Entrants: []BlitzEntrant{{ID: ann, Name: "Ann"}, {ID: bob, Name: "Bob"}},
		Rounds: []BlitzRound{{Number: 2, Kind: "knockout", Matches: []BlitzMatch{final}}}}
	lines := bracketLines(blitzBracketOf(ed, "2026"))
	if got, want := lines[len(lines)-1], "Round 2|match 1 1|played: 1 Ann#1 1 1.5 →0; 2 Bob#2 2 1.5 →0;"; got != want {
		t.Errorf("a best of three = %q, want %q: each side's points, a draw half each", got, want)
	}
}
