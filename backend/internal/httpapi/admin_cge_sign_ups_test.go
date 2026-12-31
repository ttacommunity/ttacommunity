package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/enginejob"
	"ttacommunity/backend/internal/store"
)

// fakeSignUps is a tournament the fake holds, with its stages.
type fakeSignUps struct {
	store.CGESignUpTournament
	stages []store.CGESignUpCounts
}

func (f *fakeAdmins) CGESignUpTournaments(context.Context) ([]store.CGESignUpTournament, error) {
	var out []store.CGESignUpTournament
	for _, t := range f.cgeSignUps {
		out = append(out, t.CGESignUpTournament)
	}
	return out, nil
}

func (f *fakeAdmins) CGESignUpStages(_ context.Context, tournament int) (store.CGESignUpTournament, []store.CGESignUpCounts, bool, error) {
	for _, t := range f.cgeSignUps {
		if t.Tournament == tournament {
			return t.CGESignUpTournament, t.stages, true, nil
		}
	}
	return store.CGESignUpTournament{}, nil, false, nil
}

func (f *fakeAdmins) CGESignUpPlayers(_ context.Context, tournament, stage int, _ time.Time) (store.CGESignUpPlayers, bool, error) {
	_, _, found, _ := f.CGESignUpStages(context.Background(), tournament)
	return store.CGESignUpPlayers{Series: f.signUpSeries, Players: f.signUpPlayers}, found && stage == 1, nil
}

func (f *fakeAdmins) StartSignUpsFetch(_ context.Context, tournament, stage int) (string, error) {
	if f.syncErr != nil {
		return "", f.syncErr
	}
	f.notes = append(f.notes, fmt.Sprintf("fetch sign-ups %d/%d", tournament, stage))
	return "sync-admin-a1b2c", nil
}

// summerCup is a fake holding CGE tournament 61 with a finished stage 1, never read, a preparing stage 2 and a
// planned stage 3. CGE was asked of it a day after it was read.
func summerCup() *fakeAdmins {
	at := time.Date(2031, 2, 1, 1, 0, 0, 0, time.UTC)
	started, finished, asked := at.AddDate(0, 0, -20), at.AddDate(0, 0, -10), at.AddDate(0, 0, 1)
	two := store.CGESignUpCounts{Stage: 2, State: "preparing", PlayersReadAt: &at, Players: map[string]int{"joined": 30, "waiting": 2}}
	return &fakeAdmins{syncGoing: true, cgeSignUps: []fakeSignUps{{
		CGESignUpTournament: store.CGESignUpTournament{Tournament: 61, Name: "Summer Cup", State: "between_stages", ReadAt: at, AskedAt: asked,
			LastFinishedAt: &finished, Stages: 2, Latest: &two},
		stages: []store.CGESignUpCounts{two, {Stage: 1, State: "finished", StartedAt: &started, FinishedAt: &finished, Players: map[string]int{}},
			{Stage: 3, State: "planned", Players: map[string]int{}}},
	}}}
}

const (
	signUpsOwner, signUpsOrganiser = "111111111111111111", "222222222222222222"
)

func TestAdminsAndOrganisersSeeCGEsTournamentsWithTheirLatestStage(t *testing.T) {
	for _, who := range []string{signUpsOwner, signUpsOrganiser} {
		rec := adminDoAs(t, summerCup(), who, http.MethodGet, "/v1/admin/cge-sign-ups", "", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET sign-ups as %s = %d %s", who, rec.Code, rec.Body)
		}
		body := rec.Body.Bytes()
		wantJSON(t, body, "running", "true")
		wantJSON(t, body, "tournaments.0", `{"cge_tournament": 61, "name": "Summer Cup", "state": "between_stages", "read_at": "2031-02-01T01:00:00Z", "stages": 2}`)
		wantJSON(t, body, "tournaments.0", `{"asked_at": "2031-02-02T01:00:00Z", "last_finished_at": "2031-01-22T01:00:00Z"}`)
		wantJSON(t, body, "tournaments.0.latest", `{"stage": 2, "state": "preparing", "players_read_at": "2031-02-01T01:00:00Z"}`)
		wantJSON(t, body, "tournaments.0.latest.players", `{"invited": 0, "requested": 0, "joined": 30, "waiting": 2, "declined": 0, "blocked": 0, "not_participating": 0}`)
	}
}

func TestATournamentsStagesSayWhetherTheirPlayersWereRead(t *testing.T) {
	rec := adminDoAs(t, summerCup(), signUpsOrganiser, http.MethodGet, "/v1/admin/cge-sign-ups/61", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET the tournament = %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.Bytes()
	wantJSON(t, body, "tournament", `{"cge_tournament": 61, "name": "Summer Cup"}`)
	wantJSON(t, body, "stages.0", `{"stage": 2, "state": "preparing", "players_read_at": "2031-02-01T01:00:00Z"}`)
	wantJSON(t, body, "stages.1", `{"stage": 1, "state": "finished", "started_at": "2031-01-12T01:00:00Z", "finished_at": "2031-01-22T01:00:00Z"}`)
	if got, there := jsonAt(body, "stages.0.started_at"); there {
		t.Errorf("a stage that has not started has started_at = %v, want it absent", got)
	}
	if got, there := jsonAt(body, "stages.1.players_read_at"); there {
		t.Errorf("a stage never read has players_read_at = %v, want it absent", got)
	}
	if rec := adminDoAs(t, summerCup(), signUpsOwner, http.MethodGet, "/v1/admin/cge-sign-ups/62", "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("a tournament never read = %d, want 404", rec.Code)
	}
}

func TestAStagesPlayersAreListedWithOurPlayerWhereWeHoldOne(t *testing.T) {
	f := summerCup()
	f.signUpPlayers = []store.CGESignUpPlayer{
		{Login: "Ann_On_CGE", Player: "Ann_Invented", Status: "joined", ChangedAt: time.Date(2031, 1, 2, 0, 0, 0, 0, time.UTC),
			PlayerTimeouts: store.PlayerTimeouts{TimedOut: 2, Games: 9, TournamentTimedOut: 1, TournamentGames: 4,
				Timeouts: []store.SeededTimeouts{{Tournament: "Summer Cup", Season: "2030", Games: 1, Last: true}}}},
		{Login: "Newcomer_Invented", Status: "waiting", ChangedAt: time.Date(2031, 1, 3, 0, 0, 0, 0, time.UTC)},
	}
	rec := adminDoAs(t, f, signUpsOrganiser, http.MethodGet, "/v1/admin/cge-sign-ups/61/stages/1", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET the stage's players = %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.Bytes()
	wantJSON(t, body, "players.0", `{"login": "Ann_On_CGE", "player": "Ann_Invented", "status": "joined", "changed_at": "2031-01-02T00:00:00Z"}`)
	wantJSON(t, body, "players.0", `{"timed_out": 2, "games": 9, "tournament_timed_out": 1, "tournament_games": 4}`)
	wantJSON(t, body, "players.0.timeouts", `[{"tournament": "Summer Cup", "season": "2030", "games": 1, "last": true}]`)
	wantJSON(t, body, "players.1", `{"login": "Newcomer_Invented", "status": "waiting", "games": 0}`)
	wantJSON(t, body, "players.1.timeouts", `[]`)
	wantJSON(t, body, "running", "true")
	wantJSON(t, body, "tournament", `{"cge_tournament": 61, "name": "Summer Cup", "asked_at": "2031-02-02T01:00:00Z"}`)
	wantJSON(t, body, "stage", `{"stage": 1, "state": "finished"}`)
	if got, there := jsonAt(body, "series"); there {
		t.Errorf("a tournament linked to none of ours has series = %v, want it absent", got)
	}
	f.signUpSeries = "Summer Cups"
	wantJSON(t, adminDoAs(t, f, signUpsOrganiser, http.MethodGet, "/v1/admin/cge-sign-ups/61/stages/1", "", "").Body.Bytes(), "series", `"Summer Cups"`)
	if got, there := jsonAt(body, "players.1.player"); there {
		t.Errorf("a CGE account we hold no player of has player = %v, want it absent", got)
	}
	for _, path := range []string{"/v1/admin/cge-sign-ups/61/stages/2", "/v1/admin/cge-sign-ups/62/stages/1"} {
		if rec := adminDoAs(t, f, signUpsOwner, http.MethodGet, path, "", ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s, whose players were never read = %d, want 404", path, rec.Code)
		}
	}
}

func TestAdminsAndOrganisersFetchTheSignUps(t *testing.T) {
	const site = "https://ttac-admin.example"
	tests := []struct {
		name, as, body string
		err            error
		wantCode       int
		wantFetch      string
	}{
		{"an admin, every tournament", signUpsOwner, `{}`, nil, http.StatusAccepted, "0/0"},
		{"an organiser, every tournament", signUpsOrganiser, `{}`, nil, http.StatusAccepted, "0/0"},
		{"one tournament", signUpsOrganiser, `{"cge_tournament": 61}`, nil, http.StatusAccepted, "61/0"},
		{"one stage, finished and never read", signUpsOrganiser, `{"cge_tournament": 61, "stage": 1}`, nil, http.StatusAccepted, "61/1"},
		{"a tournament we do not hold", signUpsOwner, `{"cge_tournament": 62}`, nil, http.StatusNotFound, ""},
		{"a stage we do not hold", signUpsOwner, `{"cge_tournament": 61, "stage": 4}`, nil, http.StatusNotFound, ""},
		{"a stage CGE only plans", signUpsOwner, `{"cge_tournament": 61, "stage": 3}`, nil, http.StatusNotFound, ""},
		{"a stage without its tournament", signUpsOwner, `{"stage": 1}`, nil, http.StatusBadRequest, ""},
		{"a tournament below 1", signUpsOwner, `{"cge_tournament": -1}`, nil, http.StatusBadRequest, ""},
		{"a sync already going", signUpsOwner, `{}`, enginejob.ErrRunning, http.StatusConflict, ""},
		{"no sync set up here", signUpsOwner, `{}`, enginejob.ErrNotSetUp, http.StatusServiceUnavailable, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := summerCup()
			f.syncErr = tt.err
			rec := adminDoAs(t, f, tt.as, http.MethodPost, "/v1/admin/cge-sign-ups/fetch", site, tt.body)
			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d %s, want %d", rec.Code, rec.Body, tt.wantCode)
			}
			wantNotes, wantAudits := []string(nil), []string(nil)
			if tt.wantCode == http.StatusAccepted {
				wantJSON(t, rec.Body.Bytes(), "", `{"job": "sync-admin-a1b2c"}`)
				wantNotes, wantAudits = []string{"fetch sign-ups " + tt.wantFetch}, []string{tt.as + " sign-ups.fetch sync-admin-a1b2c"}
			}
			if !slices.Equal(f.notes, wantNotes) || !slices.Equal(f.audits, wantAudits) {
				t.Errorf("notes %q, audits %q; want %q, %q", f.notes, f.audits, wantNotes, wantAudits)
			}
		})
	}
}
