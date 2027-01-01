package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

// fakeCGE answers as CGE's API with the tournaments, stages and games it is given, and records what was asked.
type fakeCGE struct {
	list    []cge.TournamentRef
	stages  map[int][]cge.StageRef
	games   map[[2]int][]cge.GameGroup
	players map[[2]int][]cge.StagePlayer
	// settings are the settings of a stage, by its tournament and number.
	settings map[[2]int]*cge.StageSettings
	fail     string
	asked    []string
	since    time.Time
}

func (f *fakeCGE) ask(what string) error {
	f.asked = append(f.asked, what)
	if what == f.fail {
		return errors.New("CGE is down")
	}
	return nil
}

func (f *fakeCGE) Tournaments(_ context.Context, since time.Time) ([]cge.TournamentRef, error) {
	f.since = since
	return f.list, f.ask("list")
}

func (f *fakeCGE) Tournament(_ context.Context, id int) (cge.Tournament, error) {
	return cge.Tournament{TournamentRef: cge.TournamentRef{ID: id}}, f.ask("detail")
}

func (f *fakeCGE) Stages(_ context.Context, id int) ([]cge.StageRef, error) {
	return f.stages[id], f.ask("stages")
}

func (f *fakeCGE) Stage(_ context.Context, id, number int) (cge.Stage, error) {
	return cge.Stage{StageRef: cge.StageRef{Number: number}, Settings: f.settings[[2]int{id, number}]}, f.ask("stage")
}

func (f *fakeCGE) StageGames(_ context.Context, id, number int) ([]cge.GameGroup, error) {
	return f.games[[2]int{id, number}], f.ask("games")
}

func (f *fakeCGE) StagePlayers(_ context.Context, id, number int) ([]cge.StagePlayer, error) {
	return f.players[[2]int{id, number}], f.ask(fmt.Sprintf("players %d/%d", id, number))
}

func (f *fakeCGE) Requests() int { return len(f.asked) }

func at(day int) *time.Time {
	t := time.Date(2031, 3, day, 12, 0, 0, 0, time.UTC)
	return &t
}

func TestFetchCGEReadsTheStagesThatCouldHaveChanged(t *testing.T) {
	stages := []cge.StageRef{
		{Number: 1, State: "finished", FinishedAt: at(1)},
		{Number: 2, State: "finished", FinishedAt: at(10)},
		{Number: 3, State: "running"},
		{Number: 4, State: "planned"},
	}
	tests := []struct {
		name        string
		since       time.Time
		played      time.Time
		wantStages  []int
		wantLeftOut int
	}{
		{"played since a day between two stages' finishes: the earlier one is left out", *at(5), *at(5), []int{2, 3, 4}, 1},
		{"played since the moment a stage finished: it is read", *at(10), *at(10), []int{2, 3, 4}, 1},
		{"played since no time: every stage", time.Time{}, time.Time{}, []int{1, 2, 3, 4}, 0},
		{"every tournament listed, played since a day: the stage finished earlier is still left out", time.Time{}, *at(5), []int{2, 3, 4}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := &fakeCGE{list: []cge.TournamentRef{{ID: 42}}, stages: map[int][]cge.StageRef{42: stages}}
			got, err := fetchTournaments(context.Background(), src, tt.since, tt.played, nil, nil, nil)
			if err != nil {
				t.Fatalf("fetchTournaments: %v", err)
			}
			var read []int
			for _, s := range got.Tournaments[0].Stages {
				read = append(read, s.Number)
			}
			if !slices.Equal(read, tt.wantStages) || got.StagesLeftOut != tt.wantLeftOut {
				t.Errorf("stages read = %v with %d left out, want %v with %d", read, got.StagesLeftOut, tt.wantStages, tt.wantLeftOut)
			}
			if !src.since.Equal(tt.since) {
				t.Errorf("the list was asked for changes since %v, want %v", src.since, tt.since)
			}
		})
	}
}

func TestFetchCGEReadsEachTournamentFromWhenItWasLastLoaded(t *testing.T) {
	stages := []cge.StageRef{
		{Number: 1, State: "finished", FinishedAt: at(1)},
		{Number: 2, State: "finished", FinishedAt: at(10)},
		{Number: 3, State: "running"},
	}
	const loadedBefore, neverLoaded = 42, 7
	tests := []struct {
		name   string
		asked  time.Time
		loaded map[int]time.Time
		want   map[int][]int
	}{
		{"one loaded on day 5, one never: the first without its earlier stage, the second whole",
			time.Time{}, map[int]time.Time{loadedBefore: *at(5)}, map[int][]int{loadedBefore: {2, 3}, neverLoaded: {1, 2, 3}}},
		{"a time asked for stands in for both",
			*at(11), map[int]time.Time{loadedBefore: *at(5)}, map[int][]int{loadedBefore: {3}, neverLoaded: {3}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := &fakeCGE{
				list:   []cge.TournamentRef{{ID: loadedBefore}, {ID: neverLoaded}},
				stages: map[int][]cge.StageRef{loadedBefore: stages, neverLoaded: stages},
			}
			got, err := fetchTournaments(context.Background(), src, time.Time{}, tt.asked, tt.loaded, nil, nil)
			if err != nil {
				t.Fatalf("fetchTournaments: %v", err)
			}
			if len(got.Tournaments) != len(tt.want) {
				t.Fatalf("tournaments read = %d, want %d", len(got.Tournaments), len(tt.want))
			}
			for _, tournament := range got.Tournaments {
				var read []int
				for _, s := range tournament.Stages {
					read = append(read, s.Number)
				}
				if !slices.Equal(read, tt.want[tournament.ID]) {
					t.Errorf("tournament %d: stages read = %v, want %v", tournament.ID, read, tt.want[tournament.ID])
				}
			}
		})
	}
}

func TestFetchCGEAsksOnceForEachPart(t *testing.T) {
	src := &fakeCGE{
		list:   []cge.TournamentRef{{ID: 42}, {ID: 7}},
		stages: map[int][]cge.StageRef{42: {{Number: 1, State: "running"}}, 7: {{Number: 1, State: "running"}, {Number: 2, State: "planned"}}},
	}
	got, err := fetchTournaments(context.Background(), src, time.Time{}, time.Time{}, nil, nil, nil)
	if err != nil {
		t.Fatalf("fetchTournaments: %v", err)
	}
	want := []string{"list", "detail", "stages", "detail", "stages", "stage", "games", "stage", "games", "stage", "games"}
	if !slices.Equal(src.asked, want) || got.Requests != len(want) {
		t.Errorf("asked %v (%d requests counted), want %v", src.asked, got.Requests, want)
	}
}

func TestFetchCGEStopsAtTheFirstFailure(t *testing.T) {
	for _, part := range []string{"list", "detail", "stages", "stage", "games"} {
		t.Run(part, func(t *testing.T) {
			src := &fakeCGE{list: []cge.TournamentRef{{ID: 42}}, stages: map[int][]cge.StageRef{42: {{Number: 1}}}, fail: part}
			if _, err := fetchTournaments(context.Background(), src, time.Time{}, time.Time{}, nil, nil, nil); err == nil {
				t.Errorf("fetchTournaments with CGE failing on the %s = no error", part)
			}
			if last := src.asked[len(src.asked)-1]; last != part {
				t.Errorf("after the %s failed, %s was still asked for", part, last)
			}
		})
	}
}

func TestTallyCGECountsGamesPlayersAndCodes(t *testing.T) {
	standing, score := 1, 187
	player := func(id, login string) *cge.Player { return &cge.Player{ID: id, Login: login} }
	fetched := cgeFetched{Tournaments: []cgeTournament{
		{Tournament: cge.Tournament{TournamentRef: cge.TournamentRef{ID: 42}, Organiser: player("id-organiser", "Organiser")}, Stages: []cgeStage{{
			Stage: cge.Stage{Groups: []cge.Group{
				{Type: "regular", Standings: []cge.Standing{{Player: cge.Player{ID: "id-player", Login: "Player"}}}},
				{Type: "bye", Players: []cge.Player{{ID: "id-resting", Login: "Resting"}}}}},
			Games: []cge.GameGroup{{Name: "Group A", Games: []cge.Game{
				{State: "finished", ShareCode: "KALOBE", Players: []cge.Seat{
					{Seat: 1, Player: player("id-player", "Player"), Standing: &standing, Score: &score},
					{Seat: 2, Player: player("id-other", "Other")}, {Seat: 3}}},
				{State: "finished", Players: []cge.Seat{{Seat: 1, Player: player("id-gone", "")}, {Seat: 2, Player: player("id-other", "Other")}}},
				{State: "prepared", Players: []cge.Seat{{Seat: 1, Player: player("id-gone", "")}, {Seat: 2, Player: player("id-third", "Third")}}},
			}}},
		}}},
		{Tournament: cge.Tournament{TournamentRef: cge.TournamentRef{ID: 7}}},
	}}
	got := tallyCGE(fetched)
	if want := []int{7, 42}; !slices.Equal(got.Tournaments, want) {
		t.Errorf("tournaments = %v, want %v", got.Tournaments, want)
	}
	if got.Stages != 1 || got.Games != 3 || got.States["finished"] != 2 || got.States["prepared"] != 1 {
		t.Errorf("stages %d, games %d by state %v; want 1 stage and 3 games, 2 finished and 1 prepared", got.Stages, got.Games, got.States)
	}
	if got.Finished != 2 || !slices.Equal(got.Codes, []string{"KALOBE"}) {
		t.Errorf("finished %d with codes %v, want 2 finished and the one code KALOBE", got.Finished, got.Codes)
	}
	if got.Players != 5 || got.Deleted != 1 {
		t.Errorf("players %d, %d of them deleted; want 5 ids of seats, standings and byes (no organiser), 1 without a login", got.Players, got.Deleted)
	}
	if want := []string{"Other", "Player", "Resting", "Third"}; !slices.Equal(got.Logins, want) {
		t.Errorf("logins = %v, want %v: each player's once, none for the deleted account", got.Logins, want)
	}
	if want := []string{"id-gone"}; !slices.Equal(got.DeletedIDs, want) {
		t.Errorf("deleted accounts' ids = %v, want %v: the one player with no login", got.DeletedIDs, want)
	}
	if got.SeatsWithoutPlayer != 1 {
		t.Errorf("seats without a player = %d, want 1", got.SeatsWithoutPlayer)
	}
}

func TestTheCGESummaryNamesPlayersOnlyWhenAsked(t *testing.T) {
	tally := cgeTally{Tournaments: []int{42}, Stages: 1, Games: 2, Finished: 1, States: map[string]int{"finished": 1, "running": 1},
		Logins: []string{"Player", "Stranger"}, Codes: []string{"KALOBE"}}
	gaps := store.CGEAPIGaps{NewTournaments: []int{42}, NoAccount: []string{"Stranger"}, NewCodes: []string{"KALOBE"}}
	fetched := cgeFetched{Since: *at(5), Requests: 5, Took: 4 * time.Second}
	tests := []struct {
		name  string
		names bool
		want  bool
	}{
		{"by default", false, false},
		{"with -names", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			writeCGESummary(&out, fetched, tally, gaps, tt.names)
			if got := strings.Contains(out.String(), "Stranger"); got != tt.want {
				t.Errorf("the summary names the unmatched login = %v, want %v:\n%s", got, tt.want, out.String())
			}
			if !strings.Contains(out.String(), "5 requests") {
				t.Errorf("the summary lacks the requests used:\n%s", out.String())
			}
		})
	}
}

func TestTheCGELoadSummarySaysWhetherItWroteAndListsHeldGamesOnlyWhenAsked(t *testing.T) {
	plan := store.CGEAPIPlan{Games: []store.CGEAPIGame{
		{Tournament: 42, Stage: 2, Group: "Group A", Game: cge.Game{Name: "Group A - Game 7"}, Held: store.HeldPlayer},
		{Tournament: 42, Stage: 2, Group: "Group A", Game: cge.Game{Name: "Group A - Game 8"}}}}
	got := store.CGEAPIApplied{BatchID: 9, Added: 1, Held: map[string]int{store.HeldPlayer: 1}}
	tests := []struct {
		name         string
		apply, names bool
		want, wantNo string
	}{
		{"a dry run", false, false, "nothing is written without -apply", "Game 7"},
		{"a load", true, false, "loaded as import batch 9", "Game 7"},
		{"with -names", true, true, "tournament 42, stage 2, Group A, Group A - Game 7: " + store.HeldPlayer, "Game 8"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			writeCGELoad(&out, plan, got, tt.apply, tt.names)
			if !strings.Contains(out.String(), tt.want) || strings.Contains(out.String(), tt.wantNo) {
				t.Errorf("the summary lacks %q or holds %q:\n%s", tt.want, tt.wantNo, out.String())
			}
			if !strings.Contains(out.String(), "held back    1 games: 1 "+store.HeldPlayer) {
				t.Errorf("the summary lacks the count of games held back and why:\n%s", out.String())
			}
		})
	}
}

func TestTheCGELoadSummarySaysHowGamesWereLinkedAndWhichDiffer(t *testing.T) {
	game := func(name string) cge.Game { return cge.Game{Name: name, ShareCode: "KALOBE"} }
	plan := store.CGEAPIPlan{Skipped: map[string]int{"running": 2, "prepared": 1}, Dropped: 4, Games: []store.CGEAPIGame{
		{Tournament: 42, Stage: 2, Group: "Group A", Game: game("Game 1"), OurGame: 1, ByCode: true},
		{Tournament: 42, Stage: 2, Group: "Group A", Game: game("Game 2"), OurGame: 2, OurGroup: 77, ByCode: true, Elsewhere: true},
		{Tournament: 42, Stage: 2, Group: "Group A", Game: game("Game 3"), OurGame: 3, ByCode: true, Differs: true},
		{Tournament: 42, Stage: 2, Group: "Group A", Game: cge.Game{Name: "Game 4"}, OurGame: 4},
		{Tournament: 42, Stage: 2, Group: "Group A", Game: cge.Game{Name: "Game 5"}},
		{Tournament: 42, Stage: 2, Group: "Group A", Game: game("Game 6"), OurGame: 6, ByCode: true, Held: store.HeldPlayer}}}
	tests := []struct {
		name  string
		names bool
		want  []string
		not   []string
	}{
		{"the counts", false, []string{
			"1 of them sit in another group of ours than CGE's",
			"left out     3 games with no share code yet: 1 prepared, 2 running",
			"seats        4 timed-out seats left out",
			"differing    1 played games of ours hold another result than CGE's"}, []string{"Game 2", "Game 3"}},
		{"with -names, each game of ours elsewhere and each that differs", true, []string{
			"tournament 42, stage 2, Group A, Game 2 (KALOBE): our group 77",
			"tournament 42, stage 2, Group A, Game 3 (KALOBE)\n"}, []string{"Game 1 (", "Game 4 (", "Game 6 ("}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			writeCGELoad(&out, plan, store.CGEAPIApplied{Held: map[string]int{store.HeldPlayer: 1}}, false, tt.names)
			for _, want := range tt.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("the summary lacks %q:\n%s", want, out.String())
				}
			}
			for _, not := range tt.not {
				if strings.Contains(out.String(), not) {
					t.Errorf("the summary holds %q:\n%s", not, out.String())
				}
			}
		})
	}
}

func TestParseSince(t *testing.T) {
	tests := []struct {
		name, in string
		want     time.Time
		wantErr  bool
	}{
		{"nothing: every tournament", "", time.Time{}, false},
		{"a day", "2031-03-05", time.Date(2031, 3, 5, 0, 0, 0, 0, time.UTC), false},
		{"a time with a zone", "2031-03-05T12:00:00+01:00", time.Date(2031, 3, 5, 11, 0, 0, 0, time.UTC), false},
		{"a time with no zone", "2031-03-05T12:00:00", time.Time{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSince(tt.in)
			if !got.Equal(tt.want) || (err != nil) != tt.wantErr {
				t.Errorf("parseSince(%q) = %v, %v; want %v, error %v", tt.in, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestFetchCGEWritesWhatItFoundAndEachTournamentAsItIsRead(t *testing.T) {
	src := &fakeCGE{
		list: []cge.TournamentRef{{ID: 42, Name: "Snail Cup"}, {ID: 7, Name: "Slow Ladder"}},
		stages: map[int][]cge.StageRef{
			42: {{Number: 1, State: "finished", FinishedAt: at(1)}, {Number: 2, State: "running"}},
			7:  {{Number: 1, State: "running"}},
		},
		games: map[[2]int][]cge.GameGroup{{42, 2}: {{Name: "Group A", Games: []cge.Game{{Name: "Game 1"}, {Name: "Game 2"}}}}},
	}
	var out bytes.Buffer

	if _, err := fetchTournaments(context.Background(), src, time.Time{}, time.Time{}, map[int]time.Time{42: *at(5)}, nil, &out); err != nil {
		t.Fatalf("fetchTournaments: %v", err)
	}

	want := "found 2 tournaments to read, 1 of them not loaded before: every stage of those is read\n" +
		"listing their stages\n" +
		"reading 2 stages and their games; 1 stages are left out, finished before their tournament was last loaded\n" +
		"  read Snail Cup: 1 stages, 2 games\n" +
		"  read Slow Ladder: 1 stages, 0 games\n"
	if out.String() != want {
		t.Errorf("the fetch wrote:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestFetchCGESaysHowManyStagesItHasReadOfThoseItWill(t *testing.T) {
	src := &fakeCGE{
		list: []cge.TournamentRef{{ID: 42}, {ID: 7}},
		stages: map[int][]cge.StageRef{
			42: {{Number: 1, State: "finished", FinishedAt: at(1)}, {Number: 2, State: "running"}},
			7:  {{Number: 1, State: "running"}, {Number: 2, State: "planned"}},
		},
	}
	var seen [][2]int

	if _, err := fetchTournaments(context.Background(), src, time.Time{}, *at(5), nil, func(done, total int) { seen = append(seen, [2]int{done, total}) }, nil); err != nil {
		t.Fatalf("fetchTournaments: %v", err)
	}
	if want := [][2]int{{1, 3}, {2, 3}, {3, 3}}; !slices.Equal(seen, want) {
		t.Errorf("progress = %v, want %v: three stages to read, the finished one left out", seen, want)
	}
}
