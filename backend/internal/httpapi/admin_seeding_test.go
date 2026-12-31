package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

func (f *fakeAdmins) SeedingPlayers(_ context.Context, names []string, tournament string, _ time.Time) (store.SeedingPlayers, error) {
	f.notes = append(f.notes, strings.Join(names, "|")+" of "+tournament)
	if tournament == "nope" {
		return store.SeedingPlayers{}, store.ErrNoTournament
	}
	return f.toSeed, nil
}

func (f *fakeAdmins) SeedingSignUps(_ context.Context, cgeTournament, stage int, tournament string, _ time.Time) (store.SeedingPlayers, bool, error) {
	f.notes = append(f.notes, fmt.Sprintf("sign-ups %d/%d of %s", cgeTournament, stage, tournament))
	return f.toSeed, stage == 1, nil
}

const seedingPath = "/v1/admin/seeding"

func TestSeedingAList(t *testing.T) {
	rank, month := 41, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	f := &fakeAdmins{toSeed: store.SeedingPlayers{RatingsMonth: &month, Repeated: []string{"ZED"}, Players: []store.SeedingPlayer{
		{Name: "Zed", Given: "Zed"},
		{Name: "Ann, Jr", Given: "Annie", Known: true, Rank: &rank, TimedOut: 2, Games: 40, TournamentTimedOut: 3, TournamentGames: 9, Timeouts: []store.SeededTimeouts{{Tournament: "Worlds", Season: "2026", Games: 2, Last: true}}}}}}
	rec := adminDo(t, f, http.MethodPost, seedingPath, adminOrigin,
		`{"names": "Zed, Annie\r\n\nZED\n", "groups": 1, "group_size": 2, "ordering": "ratings", "deal": "snake", "tournament": "worlds"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if want := []string{"Zed|Annie|ZED of worlds"}; !slices.Equal(f.notes, want) {
		t.Errorf("asked for %q, want %q", f.notes, want)
	}
	wantJSON(t, rec.Body.Bytes(), "ratings_month", `"2026-12-01"`)
	wantJSON(t, rec.Body.Bytes(), "repeated", `["ZED"]`)
	wantJSON(t, rec.Body.Bytes(), "players", `[
		{"name": "Ann, Jr", "given": "Annie", "known": true, "rank": 41, "group": 1, "timed_out": 2, "games": 40, "tournament_timed_out": 3, "tournament_games": 9, "timeouts": [{"tournament": "Worlds", "season": "2026", "games": 2, "last": true}]},
		{"name": "Zed", "given": "Zed", "known": false, "rank": null, "group": 1, "timed_out": 0, "games": 0, "tournament_timed_out": 0, "tournament_games": 0, "timeouts": []}]`)
	wantJSON(t, rec.Body.Bytes(), "csv", `"\ufeffSeed,Player,Rank,Group\r\n1,\"Ann, Jr\",41,1\r\n2,Zed,,1\r\n"`)
}

func TestSeedingAStagesSignUps(t *testing.T) {
	rank := 7
	f := &fakeAdmins{toSeed: store.SeedingPlayers{Players: []store.SeedingPlayer{
		{Name: "Newcomer_Invented", Given: "Newcomer_Invented"}, {Name: "Ann_Invented", Given: "Ann_On_CGE", Known: true, Rank: &rank}}}}
	rec := adminDo(t, f, http.MethodPost, seedingPath, adminOrigin,
		`{"cge_tournament": 61, "stage": 1, "groups": 1, "group_size": 2, "ordering": "ratings", "deal": "snake", "tournament": "worlds"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if want := []string{"sign-ups 61/1 of worlds"}; !slices.Equal(f.notes, want) {
		t.Errorf("asked for %q, want %q", f.notes, want)
	}
	wantJSON(t, rec.Body.Bytes(), "players.0", `{"name": "Ann_Invented", "given": "Ann_On_CGE", "known": true, "rank": 7, "group": 1}`)
	wantJSON(t, rec.Body.Bytes(), "players.1", `{"name": "Newcomer_Invented", "known": false, "rank": null, "group": 1}`)
	wantJSON(t, rec.Body.Bytes(), "csv", `"\ufeffSeed,Player,Rank,Group\r\n1,Ann_Invented,7,1\r\n2,Newcomer_Invented,,1\r\n"`)
}

func TestSeedingTakesAStageOfThousands(t *testing.T) {
	f := &fakeAdmins{toSeed: store.SeedingPlayers{Players: make([]store.SeedingPlayer, 4096)}}
	rec := adminDo(t, f, http.MethodPost, seedingPath, adminOrigin,
		`{"cge_tournament": 61, "stage": 1, "groups": 1024, "group_size": 4, "ordering": "pasted", "deal": "snake"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST = %d %s, want 4,096 players seeded", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "players.4095", `{"group": 1}`)
}

func TestSeedingAListThatDoesNotFillItsGroups(t *testing.T) {
	f := &fakeAdmins{toSeed: store.SeedingPlayers{Players: []store.SeedingPlayer{{Name: "Ann"}, {Name: "Bob"}, {Name: "Cy"}}}}
	for _, groups := range []string{"0", "2"} {
		rec := adminDo(t, f, http.MethodPost, seedingPath, adminOrigin, `{"names": "Ann", "groups": `+groups+`, "group_size": 2, "ordering": "pasted", "deal": "snake"}`)
		wantJSON(t, rec.Body.Bytes(), "csv", `"\ufeffSeed,Player,Rank,Group\r\n1,Ann,,\r\n2,Bob,,\r\n3,Cy,,\r\n"`)
	}
}

func TestSeedingIsRefusedAsItShouldBe(t *testing.T) {
	const names, settings = `"names": "Ann"`, `"groups": 1, "group_size": 2, "ordering": "random", "deal": "snake"`
	tests := []struct {
		name, body string
		want       int
	}{
		{"no names", `{"names": " ,\n", ` + settings + `}`, http.StatusBadRequest},
		{"a name too long", `{"names": "` + strings.Repeat("a", 101) + `", ` + settings + `}`, http.StatusBadRequest},
		{"too many names", `{"names": "` + strings.Repeat("a,", 4097) + `", ` + settings + `}`, http.StatusBadRequest},
		{"groups of one", `{` + names + `, "groups": 1, "group_size": 1, "ordering": "random", "deal": "snake"}`, http.StatusBadRequest},
		{"groups of 65", `{` + names + `, "groups": 1, "group_size": 65, "ordering": "random", "deal": "snake"}`, http.StatusBadRequest},
		{"groups for too many", `{` + names + `, "groups": 1025, "group_size": 4, "ordering": "random", "deal": "snake"}`, http.StatusBadRequest},
		{"an unknown order", `{` + names + `, "groups": 1, "group_size": 2, "ordering": "luck", "deal": "snake"}`, http.StatusBadRequest},
		{"an unknown deal", `{` + names + `, "groups": 1, "group_size": 2, "ordering": "random", "deal": "luck"}`, http.StatusBadRequest},
		{"an unknown tournament", `{` + names + `, ` + settings + `, "tournament": "nope"}`, http.StatusNotFound},
		{"neither names nor a stage's sign-ups", `{` + settings + `}`, http.StatusBadRequest},
		{"names and a stage's sign-ups", `{` + names + `, "cge_tournament": 61, "stage": 1, ` + settings + `}`, http.StatusBadRequest},
		{"a tournament's sign-ups without its stage", `{"cge_tournament": 61, ` + settings + `}`, http.StatusBadRequest},
		{"a stage below 1", `{"cge_tournament": 61, "stage": 0, ` + settings + `}`, http.StatusBadRequest},
		{"a stage whose players were never read", `{"cge_tournament": 61, "stage": 2, ` + settings + `}`, http.StatusNotFound},
		{"more who joined than the tool takes", `{"cge_tournament": 61, "stage": 1, ` + settings + `}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{toSeed: store.SeedingPlayers{Players: make([]store.SeedingPlayer, 4097)}}
			if rec := adminDo(t, f, http.MethodPost, seedingPath, adminOrigin, tt.body); rec.Code != tt.want {
				t.Errorf("POST = %d %s, want %d", rec.Code, rec.Body, tt.want)
			}
		})
	}
}
