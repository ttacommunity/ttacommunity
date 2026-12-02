// Unit tests of the extract load's decisions about what it read: no database.
package store

import (
	"slices"
	"testing"
	"time"
	"ttacommunity/backend/internal/cgeextract"
)

func TestChangedAnything(t *testing.T) {
	tests := []struct {
		name string
		got  CGEApplied
		want bool
	}{
		{"nothing changed", CGEApplied{Matched: 40, PlayersAdded: 2, TournamentsUpdated: 1}, false},
		{"a game added", CGEApplied{Added: 1}, true},
		{"a game changed", CGEApplied{GamesChanged: 1}, true},
		{"a game removed", CGEApplied{GamesRemoved: 1}, true},
		{"a copy removed", CGEApplied{CopiesRemoved: 1}, true},
		{"a seat added", CGEApplied{SeatsAdded: 1}, true},
		{"a seat removed", CGEApplied{SeatsRemoved: 1}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := changedAnything(tt.got); got != tt.want {
				t.Errorf("changedAnything(%+v) = %v, want %v: only games and seats make a data load", tt.got, got, tt.want)
			}
		})
	}
}

func TestTournamentStatus(t *testing.T) {
	done := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	if got := tournamentStatus(cgeextract.Tournament{}); got != "running" {
		t.Errorf("a tournament not finished = %q, want running", got)
	}
	if got := tournamentStatus(cgeextract.Tournament{Finished: &done}); got != "finished" {
		t.Errorf("a finished tournament = %q, want finished", got)
	}
}

func TestRefusalFile(t *testing.T) {
	if got := refusalFile(cgeextract.Refusal{}); got != extractFile {
		t.Errorf("a refusal of the extract's rows = %q, want %q", got, extractFile)
	}
	if got := refusalFile(cgeextract.Refusal{File: "/data/cge/2026-11-03/special.csv"}); got != "special.csv" {
		t.Errorf("a refusal from another file = %q, want its base name, special.csv", got)
	}
}

func TestSplitRunHere(t *testing.T) {
	games := []cgeextract.Game{{SessionID: 1, TournamentID: 10}, {SessionID: 2, TournamentID: 20}, {SessionID: 3, TournamentID: 10}}
	kept, runHere := splitRunHere(games, []int{20})
	if len(kept) != 2 || kept[0].SessionID != 1 || kept[1].SessionID != 3 || runHere != 1 {
		t.Errorf("splitRunHere = %+v, %d; want sessions 1 and 3, and 1 left out as run here", kept, runHere)
	}
}

func TestAddName(t *testing.T) {
	names := map[string][]int{}
	addName(names, "Ann", 7)
	addName(names, "ANN", 7)
	addName(names, "ann", 8)
	if got := names["ann"]; len(got) != 2 || got[0] != 7 || got[1] != 8 || len(names) != 1 {
		t.Errorf("names = %v, want ann's accounts 7 and 8, once each, under the lower-case name", names)
	}
}

func TestGroupOurs(t *testing.T) {
	rows := []ourSeatRow{
		{game: cgeextract.OurGame{ID: 5, Session: 50}, seat: cgeextract.OurSeat{Seat: 1, Name: "ann"}},
		{game: cgeextract.OurGame{ID: 5, Session: 50}, seat: cgeextract.OurSeat{Seat: 2, Name: "bob"}},
		{game: cgeextract.OurGame{ID: 6}, seat: cgeextract.OurSeat{Seat: 1, Name: "cy"}},
	}
	got := groupOurs(rows)
	if len(got) != 2 || len(got[0].Seats) != 2 || got[0].Session != 50 || len(got[1].Seats) != 1 || got[1].Seats[0].Name != "cy" {
		t.Errorf("groupOurs = %+v, want game 5 with two seats then game 6 with one", got)
	}
}

func TestCompleteFromHeld(t *testing.T) {
	score := 50.0
	games := []cgeextract.Game{
		{SessionID: 1, PlayersInGame: 3, Seats: []cgeextract.Seat{{SessionID: 1, PlayerID: 11, PlayerName: "ann", FinishStatus: "finished"}}},
		{SessionID: 2, PlayersInGame: 2, Seats: []cgeextract.Seat{{SessionID: 2, PlayerID: 21}, {SessionID: 2, PlayerID: 22}}},
		{SessionID: 3, PlayersInGame: 2, Seats: []cgeextract.Seat{{SessionID: 3, PlayerID: 31}}},
	}
	held := map[int][]cgeextract.Seat{1: {
		{PlayerID: 11, PlayerName: "ann"},
		{PlayerID: 12, PlayerName: "bob", StartingPosition: 2, Score: &score, FinishStatus: "finished"},
		{PlayerID: 13, PlayerName: "cy"},
	}}
	got, partial := completeFromHeld(games, held, map[[2]int]bool{{1, 13}: true})
	if len(got) != 2 || partial != 1 {
		t.Fatalf("completeFromHeld = %d games, %d partial; want 2, and session 3 (held nowhere) left out as partial", len(got), partial)
	}
	one := got[0].Seats
	if len(one) != 2 || one[1].PlayerID != 12 || one[1].PlayerName != "bob" || one[1].StartingPosition != 2 || one[1].Score == nil || *one[1].Score != 50 || one[1].SessionID != 1 {
		t.Errorf("session 1's seats = %+v; want ann's, then bob's as held (cy's removed, ann's not twice)", one)
	}
	if len(got[1].Seats) != 2 {
		t.Errorf("a whole game = %+v, want it as it was", got[1])
	}
}

func TestRemovedSessions(t *testing.T) {
	x := cgeextract.Extract{
		Seats:   []cgeextract.Seat{{SessionID: 1, PlayerID: 11}, {SessionID: 2, PlayerID: 21}},
		Removed: []cgeextract.Seat{{SessionID: 2, PlayerID: 22}, {SessionID: 2, PlayerID: 0}, {SessionID: 3, PlayerID: 31}},
	}
	present, removed, gone := removedSessions(x)
	if !present[1] || !present[2] || len(present) != 2 {
		t.Errorf("present = %v, want sessions 1 and 2", present)
	}
	if !removed[3] || len(removed) != 1 {
		t.Errorf("removed = %v, want session 3 alone: a session with rows left is not removed", removed)
	}
	if len(gone) != 1 || gone[0] != [2]int{2, 22} {
		t.Errorf("seats gone = %v, want session 2's player 22 (no seat for player 0)", gone)
	}
}

func TestClassifyOurs(t *testing.T) {
	rows := []ourGameState{
		{id: 1, gone: true, played: true},
		{id: 2, gone: true},
		{id: 3, gone: true, changed: true},
		{id: 4, gone: true},
		{id: 5},
	}
	removed, played, missing := classifyOurs(rows, map[int64]int{4: 400})
	if !slices.Equal(removed, []int64{1, 2}) || played != 1 || !slices.Equal(missing, []int64{5}) {
		t.Errorf("classifyOurs = removed %v (%d played), missing %v; want 1 and 2 (1 played), missing 5: matched and changed games kept",
			removed, played, missing)
	}
}
