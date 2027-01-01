package main

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/store"
)

func TestWhichTournamentsSignUpsAreRead(t *testing.T) {
	read := store.CGESignUpsRead{ReadAt: *at(10)}
	tests := []struct {
		name    string
		changed time.Time
		held    *store.CGESignUpsRead
		want    bool
	}{
		{"not changed, the last stage played never read", *at(9), &store.CGESignUpsRead{ReadAt: *at(10), Stages: map[int]store.CGESignUpStageHeld{1: {State: "finished"}, 2: {State: "preparing", PlayersRead: true}}}, true},
		{"not changed, the last stage played read", *at(9), &store.CGESignUpsRead{ReadAt: *at(10), Stages: map[int]store.CGESignUpStageHeld{1: {State: "finished"}, 2: {State: "finished", PlayersRead: true}}}, false},
		{"never read", *at(1), nil, true},
		{"changed since it was read", *at(11), &read, true},
		{"changed the moment it was read", *at(10), &read, true},
		{"not changed since it was read", *at(9), &read, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			held := map[int]store.CGESignUpsRead{}
			if tt.held != nil {
				held[7] = *tt.held
			}
			if got := readsSignUps(cge.TournamentRef{ID: 7, ChangedAt: tt.changed}, held); got != tt.want {
				t.Errorf("readsSignUps = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWhichStagesPlayersAreRead(t *testing.T) {
	tests := []struct {
		name  string
		state string
		last  bool
		held  store.CGESignUpStageHeld
		want  bool
	}{
		{"preparing, never listed", "preparing", false, store.CGESignUpStageHeld{}, true},
		{"preparing, read before: its players change", "preparing", false, store.CGESignUpStageHeld{State: "preparing", PlayersRead: true}, true},
		{"running, read while preparing: read once more", "running", false, store.CGESignUpStageHeld{State: "preparing", PlayersRead: true}, true},
		{"running, read since it started", "running", false, store.CGESignUpStageHeld{State: "running", PlayersRead: true}, false},
		{"running, never read", "running", false, store.CGESignUpStageHeld{}, true},
		{"running, listed but never read", "running", false, store.CGESignUpStageHeld{State: "running"}, true},
		{"finished, read while preparing: read once more", "finished", false, store.CGESignUpStageHeld{State: "preparing", PlayersRead: true}, true},
		{"finished, never read: only when asked for", "finished", false, store.CGESignUpStageHeld{}, false},
		{"finished, the last played, never read", "finished", true, store.CGESignUpStageHeld{}, true},
		{"finished, the last played, read", "finished", true, store.CGESignUpStageHeld{State: "finished", PlayersRead: true}, false},
		{"planned", "planned", false, store.CGESignUpStageHeld{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := readsPlayers(tt.state, tt.last, tt.held); got != tt.want {
				t.Errorf("readsPlayers(%q, %v, %+v) = %v, want %v", tt.state, tt.last, tt.held, got, tt.want)
			}
		})
	}
}

func TestTheLastStagePlayed(t *testing.T) {
	for _, tt := range []struct {
		name, state string
		stages      map[int]string
		want        int
	}{
		{"between stages", "between_stages", map[int]string{1: "finished", 2: "finished", 3: "planned"}, 2},
		{"the next one preparing", "preparing", map[int]string{1: "finished", 2: "preparing"}, 1},
		{"one running", "running", map[int]string{1: "finished", 2: "running"}, 0},
		{"over", "finished", map[int]string{1: "finished"}, 0},
		{"none finished", "preparing", map[int]string{1: "preparing"}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := lastPlayed(tt.state, tt.stages); got != tt.want {
				t.Errorf("lastPlayed = %d, want %d", got, tt.want)
			}
		})
	}
}

// signUpsCGE is a CGE with a new cup taking players, an old cup that finished, a league we read while its stage 2
// was preparing, and a cup that has not changed since we read it; held is what we hold of the last two.
func signUpsCGE() (*fakeCGE, map[int]store.CGESignUpsRead, cge.StagePlayer) {
	ann := cge.StagePlayer{Player: cge.Player{ID: "a1", Login: "Ann_Invented"}, Status: "joined", ChangedAt: *at(2)}
	src := &fakeCGE{
		list: []cge.TournamentRef{
			{ID: 42, Name: "Winter Cup", State: "preparing", ChangedAt: *at(3)},
			{ID: 41, Name: "Old Cup", State: "finished", ChangedAt: *at(3)},
			{ID: 40, Name: "League", State: "running", ChangedAt: *at(12)},
			{ID: 39, Name: "Quiet Cup", State: "preparing", ChangedAt: *at(9)},
		},
		stages: map[int][]cge.StageRef{
			42: {{Number: 1, State: "preparing"}, {Number: 2, State: "planned"}},
			41: {{Number: 1, State: "finished"}},
			40: {{Number: 1, State: "finished"}, {Number: 2, State: "running"}},
			39: {{Number: 1, State: "preparing"}},
		},
		players: map[[2]int][]cge.StagePlayer{{42, 1}: {ann}, {41, 1}: {ann}, {40, 2}: {ann}, {39, 1}: {ann}},
	}
	held := map[int]store.CGESignUpsRead{
		40: {ReadAt: *at(10), Stages: map[int]store.CGESignUpStageHeld{1: {State: "finished"}, 2: {State: "preparing", PlayersRead: true}}},
		39: {ReadAt: *at(10), Stages: map[int]store.CGESignUpStageHeld{1: {State: "preparing", PlayersRead: true}}},
	}
	return src, held, ann
}

// stagesRead names the stages of got whose players were read ("42/1"), and those only listed ("42/2 listed").
func stagesRead(got []store.CGESignUps) []string {
	var out []string
	for _, t := range got {
		for _, st := range t.Stages {
			out = append(out, fmt.Sprintf("%d/%d%s", t.Tournament, st.Number, map[bool]string{false: " listed"}[st.Read]))
		}
	}
	return out
}

func TestFetchSignUpsReadsTheStagesTakingPlayersAndListsTheRest(t *testing.T) {
	src, held, ann := signUpsCGE()
	got, _, err := fetchSignUps(context.Background(), src, held, signUpsAsk{})
	if err != nil {
		t.Fatalf("fetchSignUps: %v", err)
	}
	if want := []string{"list", "stages", "players 42/1", "stage", "stages", "stages", "players 40/2", "stage"}; !slices.Equal(src.asked, want) {
		t.Errorf("asked CGE for %q, want %q", src.asked, want)
	}
	if !src.since.IsZero() {
		t.Errorf("listed the tournaments changed since %v, want every tournament", src.since)
	}
	if want := []string{"42/1", "42/2 listed", "41/1 listed", "40/1 listed", "40/2"}; !slices.Equal(stagesRead(got), want) {
		t.Errorf("stages = %q, want %q", stagesRead(got), want)
	}
	if got[0].Name != "Winter Cup" || got[0].State != "preparing" || !slices.Equal(got[0].Stages[0].Players, []cge.StagePlayer{ann}) || got[0].Stages[0].State != "preparing" {
		t.Errorf("the first tournament = %+v, want Winter Cup, preparing, its stage 1 preparing with its player", got[0])
	}
}

func TestFetchSignUpsOfWhatIsAskedFor(t *testing.T) {
	tests := []struct {
		name      string
		ask       signUpsAsk
		wantAsked []string
		want      []string
	}{
		{"a tournament not changed since: its stages taking players, again", signUpsAsk{tournament: 39},
			[]string{"list", "stages", "players 39/1", "stage"}, []string{"39/1"}},
		{"a finished stage never read: that stage, the others only listed", signUpsAsk{tournament: 40, stage: 1},
			[]string{"list", "stages", "players 40/1", "stage"}, []string{"40/1", "40/2 listed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, held, _ := signUpsCGE()
			got, _, err := fetchSignUps(context.Background(), src, held, tt.ask)
			if err != nil {
				t.Fatalf("fetchSignUps: %v", err)
			}
			if !slices.Equal(src.asked, tt.wantAsked) {
				t.Errorf("asked CGE for %q, want %q", src.asked, tt.wantAsked)
			}
			if !slices.Equal(stagesRead(got), tt.want) {
				t.Errorf("stages = %q, want %q", stagesRead(got), tt.want)
			}
		})
	}
}

func TestFetchSignUpsAsksCGEOnlyForWhatItLists(t *testing.T) {
	tests := []struct {
		name      string
		ask       signUpsAsk
		wantAsked []string
	}{
		{"a tournament CGE does not list", signUpsAsk{tournament: 99}, []string{"list"}},
		{"a stage CGE does not list", signUpsAsk{tournament: 41, stage: 5}, []string{"list", "stages"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, held, _ := signUpsCGE()
			if got, _, err := fetchSignUps(context.Background(), src, held, tt.ask); err == nil {
				t.Errorf("fetchSignUps = %+v, want an error", got)
			}
			if !slices.Equal(src.asked, tt.wantAsked) {
				t.Errorf("asked CGE for %q, want %q", src.asked, tt.wantAsked)
			}
		})
	}
}

func TestFetchSignUpsStopsAtARefusal(t *testing.T) {
	for _, fail := range []string{"list", "stages", "players 42/1", "stage"} {
		t.Run(fail, func(t *testing.T) {
			src := &fakeCGE{fail: fail, list: []cge.TournamentRef{{ID: 42, Name: "Winter Cup", State: "preparing"}},
				stages: map[int][]cge.StageRef{42: {{Number: 1, State: "preparing"}}}}
			if got, _, err := fetchSignUps(context.Background(), src, nil, signUpsAsk{}); err == nil {
				t.Errorf("fetchSignUps = %+v, want an error", got)
			}
		})
	}
}

func TestFetchSignUpsKeepsEachStagesStartAndFinish(t *testing.T) {
	src, held, _ := signUpsCGE()
	src.stages[40] = []cge.StageRef{{Number: 1, State: "finished", StartedAt: at(1), FinishedAt: at(5)}, {Number: 2, State: "running", StartedAt: at(6)}}
	got, _, err := fetchSignUps(context.Background(), src, held, signUpsAsk{tournament: 40})
	if err != nil || len(got) != 1 || len(got[0].Stages) != 2 {
		t.Fatalf("fetchSignUps = %+v, %v; want the league with its 2 stages", got, err)
	}
	one, two := got[0].Stages[0], got[0].Stages[1]
	if one.StartedAt == nil || !one.StartedAt.Equal(*at(1)) || one.FinishedAt == nil || !one.FinishedAt.Equal(*at(5)) {
		t.Errorf("stage 1 ran from %v to %v, want %v to %v", one.StartedAt, one.FinishedAt, at(1), at(5))
	}
	if two.StartedAt == nil || !two.StartedAt.Equal(*at(6)) || two.FinishedAt != nil {
		t.Errorf("stage 2 ran from %v to %v, want from %v and not finished", two.StartedAt, two.FinishedAt, at(6))
	}
}

func TestFetchSignUpsNamesTheTournamentsCGEListsUnchanged(t *testing.T) {
	tests := []struct {
		name string
		ask  signUpsAsk
		want []int
	}{
		{"every tournament: the one not changed since it was read", signUpsAsk{}, []int{39}},
		{"one tournament: the others were not looked at", signUpsAsk{tournament: 40}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, held, _ := signUpsCGE()
			_, unchanged, err := fetchSignUps(context.Background(), src, held, tt.ask)
			if err != nil || !slices.Equal(unchanged, tt.want) {
				t.Errorf("unchanged = %v, %v; want %v", unchanged, err, tt.want)
			}
		})
	}
}

func TestFetchSignUpsBringsAStagesPlaces(t *testing.T) {
	four, eight := 4, 8
	src, _, _ := signUpsCGE()
	src.settings = map[[2]int]*cge.StageSettings{{42, 1}: {PlayersInGroup: four, Groups: &eight}}
	got, _, err := fetchSignUps(context.Background(), src, nil, signUpsAsk{tournament: 42})
	if err != nil {
		t.Fatalf("fetchSignUps: %v", err)
	}
	if p := got[0].Stages[0].Places; p == nil || *p != 32 {
		t.Errorf("places = %v, want 32: 8 groups of 4", p)
	}
}
