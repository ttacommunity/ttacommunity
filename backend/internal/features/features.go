// Package features lists the site's features that admin can turn on and off.
// Only a feature we may want to hide belongs here (docs/architecture.md#features-we-can-hide).
package features

// Feature is one admin can hide: its key, which the site's menu and pages name it by, what admin calls it, what
// it is, the public and player routes ("GET /v1/…", as the API registers them) that go with it, and the routes of
// other features that carry a part of it, which their handler leaves out unless the caller sees it.
type Feature struct {
	Key, Name, About string
	Routes, Parts    []string
}

// Setting is who a feature is shown to.
type Setting string

// The settings: nobody, signed-in admins and organisers, or everyone.
const (
	Off    Setting = "off"
	Admins Setting = "admins"
	On     Setting = "on"
)

// All is every feature admin can hide, in admin's order. A new one starts Off. Never use a key again.
var All = []Feature{
	{Key: "current-tournaments", Name: "Current tournaments", About: "The tournaments taking players and those under way, with who plays in each",
		Routes: []string{"GET /v1/current-tournaments", "GET /v1/current-tournaments/{cge_tournament}", "GET /v1/me/current-tournaments"}},
	{Key: "game-cards", Name: "Leaders & Wonders", About: "The leaders and wonders logged for each game, their statistics and a page per card, and reading them from a screenshot",
		Routes: []string{"GET /v1/cards/stats", "GET /v1/cards/{card_id}", "GET /v1/games/{game_id}/cards", "PUT /v1/me/games/{game_id}/cards",
			"POST /v1/me/games/{game_id}/cards/parse", "POST /v1/me/cards/sprites"},
		Parts: []string{"GET /v1/runs/{run}/players/{name}/matches"}},
	{Key: "poker-cup-chips", Name: "Poker Cup chips", About: "Each player's chips in the Poker Cup, and who is out of it, on its page and among the current tournaments",
		Routes: []string{"GET /v1/runs/{run}/catalogue/{tournament}/chips"}},
}
