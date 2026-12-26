package main

import (
	"testing"

	"ttacommunity/backend/internal/store"
)

func TestABlitzGamesStartingAlertNamesTheGameAndLinksItsEdition(t *testing.T) {
	tests := []struct {
		name               string
		al                 store.BlitzAlert
		dm, body, pagePath string
	}{
		{"a first game", store.BlitzAlert{Slug: "us_open", Name: "US Open", Edition: "2026", Round: 3, Game: 1},
			"⚡ Your blitz game is starting: US Open 2026, round 3. It opens in the TTA app in a minute. https://site.example.test/blitz/?t=us_open&e=2026",
			"US Open 2026, round 3: it opens in the TTA app in a minute.", "/blitz/?t=us_open&e=2026"},
		{"game 2 of a best of 3, an edition to escape", store.BlitzAlert{Slug: "nations", Name: "Nations Cup", Edition: "Season 1 & 2", Round: 1, Game: 2},
			"⚡ Your blitz game is starting: Nations Cup Season 1 & 2, round 1, game 2. It opens in the TTA app in a minute. https://site.example.test/blitz/?t=nations&e=Season+1+%26+2",
			"Nations Cup Season 1 & 2, round 1, game 2: it opens in the TTA app in a minute.", "/blitz/?t=nations&e=Season+1+%26+2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dm, body, path := blitzStarting(tt.al, "https://site.example.test/")
			if dm != tt.dm || body != tt.body || path != tt.pagePath {
				t.Errorf("blitzStarting = %q, %q, %q\nwant %q, %q, %q", dm, body, path, tt.dm, tt.body, tt.pagePath)
			}
		})
	}
}

func TestABlitzOpponentReadyAlertNamesThemTheGameAndTheWindow(t *testing.T) {
	al := store.BlitzAlert{Slug: "us_open", Name: "US Open", Edition: "2026", Round: 3, Game: 2, Opponent: "Bob", Minutes: 5}
	dm, body, path := blitzOpponentReady(al, "https://site.example.test")
	wantDM := "⚡ Bob is ready for your blitz game: US Open 2026, round 3, game 2. Say you're ready within 5 minutes to start it. https://site.example.test/blitz/?t=us_open&e=2026"
	wantBody := "Bob is ready: US Open 2026, round 3, game 2. Say you're ready within 5 minutes to start it."
	if dm != wantDM || body != wantBody || path != "/blitz/?t=us_open&e=2026" {
		t.Errorf("blitzOpponentReady = %q, %q, %q\nwant %q, %q, %q", dm, body, path, wantDM, wantBody, "/blitz/?t=us_open&e=2026")
	}
}
