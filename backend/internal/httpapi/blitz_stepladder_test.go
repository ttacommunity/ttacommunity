package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

func (f *fakeAdmins) SwapBlitzOpponents(_ context.Context, slug, edition string, id int64) error {
	i, err := f.findRound(slug, edition, id)
	if err != nil {
		return err
	}
	r := f.rounds[i]
	if r.PublishedAt != nil {
		return store.ErrBlitzNoSwap
	}
	r.Matches[0].B, r.Matches[1].B = r.Matches[1].B, r.Matches[0].B
	r.Matches[0].SeedB, r.Matches[1].SeedB = r.Matches[1].SeedB, r.Matches[0].SeedB
	f.notes = append(f.notes, fmt.Sprintf("swap %d", id))
	return nil
}

// stepladderEdition is us_open 2026 after its one Swiss round, a stepladder whose first round is played: entrants 1 to 8
// are its seeds, members 1001 to 1008, and seeds 5 and 6 won. chosen is seed 3's choice, 0 for none.
func stepladderEdition(chosen int64) store.BlitzEdition {
	at := time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC)
	ed := store.BlitzEdition{BlitzEditionRow: store.BlitzEditionRow{Slug: "us_open", Name: "US Open", Edition: "2026",
		Format: store.BlitzFormat{SwissRounds: 1, KnockoutSize: 8, Stepladder: true}, Round: new(2), PairedRound: new(2)}}
	for id := range int64(8) {
		ed.Entrants = append(ed.Entrants, store.BlitzEntrant{ID: id + 1, MemberID: 1001 + id, Name: string(rune('A' + id)), Zone: "UTC", Status: "active", StartingRank: int(id) + 1})
	}
	won := func(slot, a, b int) store.BlitzMatch {
		return store.BlitzMatch{ID: int64(20 + slot), A: int64(a), B: new(int64(b)), Slot: &slot, SeedA: &a, SeedB: &b, Result: "a", Ruling: "ruled", DecidedAt: &at, BestOf: 1}
	}
	rest := func(slot, a int) store.BlitzMatch {
		return store.BlitzMatch{ID: int64(20 + slot), A: int64(a), Slot: &slot, SeedA: &a, BestOf: 1}
	}
	matches := []store.BlitzMatch{won(0, 5, 8), won(1, 6, 7), rest(2, 1), rest(3, 2), rest(4, 3), rest(5, 4)}
	if chosen != 0 {
		matches[4].Chosen = &chosen
	}
	ed.Rounds = []store.BlitzRound{{ID: 101, Number: 1, Kind: "swiss", Method: "dutch", PublishedAt: &at, BestOf: 1},
		{ID: 102, Number: 2, Kind: "knockout", PublishedAt: &at, BestOf: 1, Matches: matches}}
	return ed
}

func TestOnlyTheChoosingSeedIsOfferedTheChoice(t *testing.T) {
	tests := []struct {
		name    string
		account store.Account
		chosen  int64
		change  func(*store.BlitzEdition)
		want    map[string]string
	}{
		{"seed 3", member(1003, "C"), 0, nil, map[string]string{"choice.match": `24`, "choice.by.seed": `3`, "choice.chosen": `null`,
			"choice.options.0.name": `"F"`, "choice.options.1.name": `"E"`}},
		{"seed 3, having chosen", member(1003, "C"), 5, nil, map[string]string{"choice.chosen": `5`}},
		{"seed 4, who gets the other", member(1004, "D"), 0, nil, map[string]string{"choice": `null`}},
		{"a winner", member(1005, "E"), 0, nil, map[string]string{"choice": `null`}},
		{"seed 3, a game undecided", member(1003, "C"), 0, func(ed *store.BlitzEdition) { ed.Rounds[1].Matches[0].Result = "" }, map[string]string{"choice": `null`}},
		{"seed 3, the next round paired", member(1003, "C"), 0, func(ed *store.BlitzEdition) { ed.PairedRound = new(3) }, map[string]string{"choice": `null`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ed := stepladderEdition(tt.chosen)
			if tt.change != nil {
				tt.change(&ed)
			}
			f := newFakeSignIns()
			rec := playerDoWith(t, &fakeRatings{run: store.PublishedRun{ID: 7}, blitzEdition: &ed}, f, http.MethodGet, "/v1/me/blitz/us_open/2026", "", "", sessionFor(f, "token", tt.account))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET = %d %s", rec.Code, rec.Body)
			}
			for path, want := range tt.want {
				wantJSON(t, rec.Body.Bytes(), path, want)
			}
		})
	}
}

func TestAPlayersChoiceOfOpponent(t *testing.T) {
	tests := []struct {
		name, body string
		err        error
		want       int
	}{
		{"chosen", `{"opponent": 5}`, nil, http.StatusNoContent},
		{"nobody", `{"opponent": 0}`, nil, http.StatusBadRequest},
		{"not one of the winners", `{"opponent": 8}`, store.ErrBadBlitzChoice, http.StatusBadRequest},
		{"not theirs to choose", `{"opponent": 5}`, store.ErrBlitzNoChoice, http.StatusForbidden},
		{"before the winners are known", `{"opponent": 5}`, store.ErrBlitzChoiceEarly, http.StatusConflict},
		{"the next round paired", `{"opponent": 5}`, store.ErrBlitzRoundClosed, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			f.reportErr = tt.err
			rec := playerDo(t, f, http.MethodPost, "/v1/me/blitz/us_open/2026/matches/24/opponent", siteOrigin, tt.body, sessionFor(f, "token", member(1003, "c")))
			want := ""
			if tt.want == http.StatusNoContent {
				want = "opponent us_open 2026 24 by c: 5"
			}
			if got := strings.Join(f.notes, "|"); rec.Code != tt.want || got != want {
				t.Errorf("POST opponent %s = %d %s, stored %q; want %d and %q", tt.body, rec.Code, rec.Body, got, tt.want, want)
			}
		})
	}
	f := newFakeSignIns()
	if rec := playerDo(t, f, http.MethodPost, "/v1/me/blitz/us_open/2026/matches/24/opponent", "https://elsewhere.example", `{"opponent": 5}`, sessionFor(f, "token", member(1003, "c"))); rec.Code != http.StatusForbidden || len(f.notes) != 0 {
		t.Errorf("from another origin = %d, stored %q; want 403 and nothing", rec.Code, f.notes)
	}
}

func TestAStepladderIsPairedByTheChoiceMade(t *testing.T) {
	const site, org = "https://ttac-admin.example", "222222222222222222"
	tests := []struct {
		name   string
		chosen int64
		want   string
	}{
		{"nobody chosen: seed 3 meets the lowest seed left", 0, "3-6,4-5,bye:1,bye:2"},
		{"seed 3 chose seed 5", 5, "3-5,4-6,bye:1,bye:2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ed := stepladderEdition(tt.chosen)
			f := &fakeAdmins{format: ed.Format, entrants: ed.Entrants, rounds: ed.Rounds}
			do := func(method, path string) []byte {
				t.Helper()
				rec := adminDoWith(t, &fakeRatings{run: store.PublishedRun{ID: 7}}, f, org, method, path, site, `{}`)
				if rec.Code >= 300 {
					t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body)
				}
				return rec.Body.Bytes()
			}
			wantJSON(t, do(http.MethodGet, "/v1/admin/blitz/us_open/2026"), "choice.by.name", `"C"`)
			do(http.MethodPost, "/v1/admin/blitz/us_open/2026/rounds")
			if got := matchText(f.rounds[2].Matches); got != tt.want {
				t.Errorf("round 3 = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestAStepladdersFirstRoundAndItsSemiFinals(t *testing.T) {
	ed := stepladderEdition(0)
	at := ed.Rounds[0].PublishedAt
	third := func(i, j int, a, b int64) store.BlitzMatch {
		return store.BlitzMatch{A: a, B: &b, Slot: &i, SeedA: new(int(a)), SeedB: new(int(b)), Result: "a", DecidedAt: at, BestOf: j}
	}
	rest := func(i int, a int64) store.BlitzMatch {
		return store.BlitzMatch{A: a, Slot: &i, SeedA: new(int(a)), BestOf: 1}
	}
	ed.Format.ThirdPlace = true
	rounds := append(ed.Rounds,
		store.BlitzRound{ID: 103, Number: 3, Kind: "knockout", PublishedAt: at, Matches: []store.BlitzMatch{third(0, 1, 3, 6), third(1, 1, 4, 5), rest(2, 1), rest(3, 2)}},
		store.BlitzRound{ID: 104, Number: 4, Kind: "knockout", PublishedAt: at, Matches: []store.BlitzMatch{third(0, 1, 1, 4), third(1, 1, 2, 3)}})
	for played, want := range map[int]string{3: "1-4,2-3", 4: "1-2,4-3"} {
		ed.Rounds, ed.PairedRound = rounds[:played], &played
		got, err := nextKnockout(ed)
		if err != nil || matchText(got) != want {
			t.Errorf("after %d rounds: %s, %v; want %s", played, matchText(got), err, want)
		}
		if last := got[len(got)-1]; last.ThirdPlace != (played == 4) {
			t.Errorf("after %d rounds the last match is for third place: %v", played, last.ThirdPlace)
		}
	}
}

func TestAnOrganiserSwapsADraftsOpponents(t *testing.T) {
	const site, org = "https://ttac-admin.example", "222222222222222222"
	tests := []struct {
		name, path string
		published  bool
		want       int
	}{
		{"a draft", "102", false, http.StatusNoContent},
		{"a published round", "102", true, http.StatusConflict},
		{"an unknown round", "999", false, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ed := stepladderEdition(0)
			if !tt.published {
				ed.Rounds[1].PublishedAt = nil
			}
			f := &fakeAdmins{format: ed.Format, entrants: ed.Entrants, rounds: ed.Rounds}
			rec := adminDoAs(t, f, org, http.MethodPost, "/v1/admin/blitz/us_open/2026/rounds/"+tt.path+"/swap", site, "")
			audits := 0
			if tt.want == http.StatusNoContent {
				audits = 1
			}
			if rec.Code != tt.want || len(f.audits) != audits || len(f.notes) != audits {
				t.Errorf("POST swap = %d %s, audits %q, changes %q; want %d", rec.Code, rec.Body, f.audits, f.notes, tt.want)
			}
		})
	}
	var body struct{ Error string }
	rec := adminDoAs(t, &fakeAdmins{}, org, http.MethodPost, "/v1/admin/blitz/us_open/2026/rounds/102/swap", "https://elsewhere.example", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusForbidden {
		t.Errorf("from another origin = %d %s, want 403", rec.Code, rec.Body)
	}
}
