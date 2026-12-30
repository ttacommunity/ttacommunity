package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/cardvision"
	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/ttacards"
)

func (f *fakeRatings) GameCards(_ context.Context, gameID int64) (store.GameCards, error) {
	if gameID == 42 {
		return store.GameCards{
			GameID: 42, Name: "Test Match", Date: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
			PlayerCount: 2, Rated: true,
			Seats: []store.GameSeatCards{
				{Seat: 1, Player: "Ann", Placement: 1, Culture: 200, Leaders: []string{"moses"}, Wonders: []string{"pyramids"}},
				{Seat: 2, Player: "Bob", Placement: 2, Culture: 150, Leaders: nil, Wonders: nil},
			},
		}, nil
	}
	return store.GameCards{}, store.ErrGameNotFound
}

func (f *fakeRatings) CardStats(_ context.Context, filter store.CardStatsFilter) (store.CardStatsResult, error) {
	if filter.Format == "2v2" && filter.Series == "team_cup" && filter.Year == 2026 {
		wd, sd, gd, elo, eloSE := 0.125, 0.08, 0.15, 18.4, 9.2
		minR := 1900.0
		return store.CardStatsResult{
			LoggedGames:     2,
			Baseline:        store.CardStatsBaseline{LoggedSeats: 2, WinRate: 0.5, AvgScore: 0.67, GlickoDelta: &gd, GlickoSeats: 2},
			Cards:           []store.CardStat{{ID: "homer", Name: "Homer", Age: ttacards.AgeA, Kind: ttacards.KindLeader, Appearances: 2, Wins: 1, AvgScore: 0.75, WinRateDelta: &wd, AvgScoreDelta: &sd, GlickoDelta: &gd, GlickoAppearances: 2, CardElo: &elo, CardEloSE: &eloSE}},
			AvailableSeries: []store.CardStatsSeriesOption{{Slug: "team_cup", Name: "Team Cup", Games: 2}},
			AvailableYears:  []int{2026},
			AvailableTiers:  []store.CardStatsTierOption{{ID: "top_15", Label: "Top 15 (1900+)", MinRating: &minR}},
		}, nil
	}
	if filter.Tier == "top_15" && filter.Matchup == "underdog" {
		return store.CardStatsResult{
			LoggedGames: 3,
			Baseline:    store.CardStatsBaseline{LoggedSeats: 3, WinRate: 0.33, AvgScore: 0.5},
			Cards:       []store.CardStat{{ID: "moses", Name: "Moses", Age: ttacards.AgeA, Kind: ttacards.KindLeader, Appearances: 3, Wins: 1, AvgScore: 0.5}},
		}, nil
	}
	if filter.Time == "superblitz" {
		return store.CardStatsResult{
			LoggedGames: 4,
			Baseline:    store.CardStatsBaseline{LoggedSeats: 4, WinRate: 0.5, AvgScore: 0.5},
			Cards:       []store.CardStat{{ID: "homer", Name: "Homer", Age: ttacards.AgeA, Kind: ttacards.KindLeader, Appearances: 4, Wins: 2, AvgScore: 0.5}},
		}, nil
	}
	return store.CardStatsResult{
		LoggedGames: 1,
		Cards: []store.CardStat{
			{ID: "moses", Name: "Moses", Age: ttacards.AgeA, Kind: ttacards.KindLeader, Appearances: 1, Wins: 1, AvgScore: 1.0},
		},
		AvailableSeries: []store.CardStatsSeriesOption{},
		AvailableYears:  []int{},
	}, nil
}

func (f *fakeRatings) CardDetail(_ context.Context, cardID string, withIDs []string, filter store.CardStatsFilter, page int) (store.CardDetailResult, error) {
	card, ok := ttacards.LookupStatCard(cardID)
	if !ok {
		return store.CardDetailResult{}, store.ErrBadGameCards
	}
	var withCards []ttacards.Card
	for _, id := range withIDs {
		if wc, ok := ttacards.LookupStatCard(id); ok {
			withCards = append(withCards, wc)
		}
	}
	gd, elo, eloSE := 0.12, 14.5, 8.3
	code := "ABCDE"
	return store.CardDetailResult{
		Card:        card,
		WithCards:   withCards,
		LoggedGames: 1,
		Baseline:    store.CardStatsBaseline{LoggedSeats: 2, WinRate: 0.5, AvgScore: 0.5, GlickoDelta: &gd, GlickoSeats: 2},
		Stats:       store.CardStat{ID: card.ID, Name: card.Name, Age: card.Age, Kind: card.Kind, Appearances: 1, Wins: 1, AvgScore: 1.0, GlickoDelta: &gd, GlickoAppearances: 1, CardElo: &elo, CardEloSE: &eloSE},
		ByFormat:    []store.CardFormatStat{{Format: "2p", Appearances: 1, Wins: 1, AvgScore: 1.0}, {Format: "3p"}, {Format: "4p"}},
		Games: store.CardGamesPage{
			Page:  page,
			Pages: 1,
			Total: 1,
			Items: []store.CardGameRow{{
				GameID: 10, Date: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				Tournament: "Test Cup", PlayerCount: 2, Rated: true, SuperBlitz: filter.Time == "superblitz",
				ReplayCode: &code,
				Holder:     store.CardGameHolder{Seat: 1, Player: "Ann", Place: 1, Culture: 200, NormScore: 1.0, GlickoDelta: &gd},
				Seats: []store.CardGameSeat{
					{Seat: 1, Player: "Ann", Place: 1, Culture: 200},
					{Seat: 2, Player: "Bob", Place: 2, Culture: 150},
				},
			}},
		},
	}, nil
}

func (f *fakeRatings) CardSprites(_ context.Context) ([]store.CardSprite, error) {
	return nil, nil
}

func (f *fakeRatings) AdminReplayCodesPreview(_ context.Context, filter store.ReplayCodesFilter) (store.ReplayCodesPreview, error) {
	series := "Test League"
	return store.ReplayCodesPreview{
		TotalMatching: 42,
		ReturnedCount: func() int {
			if filter.Limit > 0 && filter.Limit < 42 {
				return filter.Limit
			}
			return 42
		}(),
		Sample: []store.ReplayCodeSample{
			{
				ShareCode:   "HEKANUJIMA",
				Date:        time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				GameName:    "Round 1",
				PlayerCount: 2,
				Rated:       true,
				CardsLogged: filter.CardsLogged == "logged",
				SeriesName:  &series,
			},
		},
		AvailableSeries: []store.CardStatsSeriesOption{{Slug: "test_league", Name: "Test League", Games: 42}},
		AvailableYears:  []int{2026, 2025},
		AvailableTiers:  []store.CardStatsTierOption{},
	}, nil
}

func (f *fakeRatings) AdminReplayCodesList(_ context.Context, filter store.ReplayCodesFilter) ([]string, error) {
	codes := []string{"HEKANUJIMA", "BIKUDOZUMA", "MOGIDOZUMA"}
	if filter.Order == "oldest" {
		codes = []string{"MOGIDOZUMA", "BIKUDOZUMA", "HEKANUJIMA"}
	}
	if filter.Limit > 0 && filter.Limit < len(codes) {
		codes = codes[:filter.Limit]
	}
	return codes, nil
}

func (f *fakeSignIns) SaveGameCards(_ context.Context, _, playerID int64, isAdmin bool, gameID int64, _ []store.SeatCardsInput) error {
	if gameID == 999 {
		return store.ErrGameNotFound
	}
	if !isAdmin && playerID != 11 {
		return store.ErrNotParticipant
	}
	return nil
}

func (f *fakeSignIns) SaveCardSprites(_ context.Context, _ int64, items []store.CardSpriteInput) (int, error) {
	return len(items), nil
}

func (f *fakeSignIns) UpdateCardSprite(_ context.Context, spriteID int64, cardID string) (store.CardSprite, error) {
	if spriteID == 999 {
		return store.CardSprite{}, store.ErrSpriteNotFound
	}
	return store.CardSprite{SpriteID: spriteID, CardID: cardID, Kind: ttacards.KindLeader}, nil
}

func (f *fakeSignIns) DeleteCardSprite(_ context.Context, spriteID int64) error {
	if spriteID == 999 {
		return store.ErrSpriteNotFound
	}
	return nil
}

func TestGetGameCardsAndCardStats(t *testing.T) {
	f := &fakeRatings{}
	rec, _ := serve(t, f, "/v1/games/42/cards")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/games/42/cards = %d %s, want 200", rec.Code, rec.Body.String())
	}
	var gc GameCards
	if err := json.Unmarshal(rec.Body.Bytes(), &gc); err != nil {
		t.Fatal(err)
	}
	if gc.GameId != 42 || len(gc.Seats) != 2 || len(gc.Seats[0].Leaders) != 1 {
		t.Fatalf("unexpected GameCards: %+v", gc)
	}

	rec404, _ := serve(t, f, "/v1/games/999/cards")
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("GET /v1/games/999/cards = %d, want 404", rec404.Code)
	}

	recStats, _ := serve(t, f, "/v1/cards/stats?players=2&kind=leader")
	if recStats.Code != http.StatusOK {
		t.Fatalf("GET /v1/cards/stats = %d %s, want 200", recStats.Code, recStats.Body.String())
	}
	wantJSON(t, recStats.Body.Bytes(), "logged_games", `1`)
	wantJSON(t, recStats.Body.Bytes(), "cards.0.id", `"moses"`)
}

func TestPutMyGameCardsPermissions(t *testing.T) {
	f := &fakeRatings{}
	si := newFakeSignIns()
	annCookie := sessionFor(si, "ann-tok", store.Account{ID: 1, Member: &store.LinkedMember{PlayerID: 11, Player: "Ann"}})
	rec := playerDoWith(t, f, si, http.MethodPut, "/v1/me/games/42/cards", siteOrigin, `{"seats":[{"seat":1,"leaders":["moses"],"wonders":[]}]}`, annCookie)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin PUT = %d %s, want 403", rec.Code, rec.Body.String())
	}

	bobCookie := sessionFor(si, "bob-tok", store.Account{ID: 2, Member: &store.LinkedMember{PlayerID: 22, Player: "Bob"}})
	rec403 := playerDoWith(t, f, si, http.MethodPut, "/v1/me/games/42/cards", siteOrigin, `{"seats":[{"seat":1,"leaders":["moses"],"wonders":[]}]}`, bobCookie)
	if rec403.Code != http.StatusForbidden {
		t.Fatalf("outsider PUT = %d %s, want 403", rec403.Code, rec403.Body.String())
	}

	adminCookie := sessionFor(si, "adm-tok", store.Account{ID: 3, AdminRole: store.RoleAdmin})
	recAdmin := playerDoWith(t, f, si, http.MethodPut, "/v1/me/games/42/cards", siteOrigin, `{"seats":[{"seat":1,"leaders":["moses"],"wonders":[]}]}`, adminCookie)
	if recAdmin.Code != http.StatusNoContent {
		t.Fatalf("admin PUT = %d %s, want 204", recAdmin.Code, recAdmin.Body.String())
	}
}

type fakeCardParser struct {
	configured bool
}

func (p fakeCardParser) Configured() bool { return p.configured }
func (p fakeCardParser) ParseScreenshotWithSprites(_ context.Context, apiKeyOverride, _ string, _ []byte, _ []cardvision.SeatPlayer, _ []store.CardSprite) (cardvision.ParseResult, error) {
	if !p.configured && apiKeyOverride == "" {
		return cardvision.ParseResult{}, cardvision.ErrNotConfigured
	}
	return cardvision.ParseResult{
		Seats:         []store.SeatCardsInput{{Seat: 1, Leaders: []string{"moses"}, Wonders: []string{"pyramids"}}},
		DetectedIcons: []cardvision.DetectedIcon{},
		UsedAI:        true,
	}, nil
}

func TestPostMyGameCardsParse(t *testing.T) {
	f := &fakeRatings{}
	si := newFakeSignIns()
	annCookie := sessionFor(si, "ann-tok", store.Account{ID: 1, Member: &store.LinkedMember{PlayerID: 11, Player: "Ann"}})
	adminCookie := sessionFor(si, "adm-tok", store.Account{ID: 3, AdminRole: store.RoleAdmin})
	payload := `{"mime_type":"image/png","data":"` + base64.StdEncoding.EncodeToString([]byte("png")) + `"}`

	doParse := func(parser CardParser, cookie *http.Cookie) *httptest.ResponseRecorder {
		mux := NewMux(f, nil, si, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond), WithCardParser(parser))
		req := httptest.NewRequest(http.MethodPost, "/v1/me/games/42/cards/parse", strings.NewReader(payload))
		req.Header.Set("Origin", siteOrigin)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	if rec := doParse(fakeCardParser{configured: true}, annCookie); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin parse = %d %s, want 403", rec.Code, rec.Body.String())
	}
	if rec := doParse(fakeCardParser{configured: false}, adminCookie); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured parse = %d %s, want 503", rec.Code, rec.Body.String())
	}
	// BYOK api_key works even when server key is unset.
	byokPayload := `{"mime_type":"image/png","data":"` + base64.StdEncoding.EncodeToString([]byte("png")) + `","api_key":"browser-key"}`
	mux := NewMux(f, nil, si, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond), WithCardParser(fakeCardParser{configured: false}))
	byokReq := httptest.NewRequest(http.MethodPost, "/v1/me/games/42/cards/parse", strings.NewReader(byokPayload))
	byokReq.Header.Set("Origin", siteOrigin)
	byokReq.Header.Set("Content-Type", "application/json")
	byokReq.AddCookie(adminCookie)
	byokRec := httptest.NewRecorder()
	mux.ServeHTTP(byokRec, byokReq)
	if byokRec.Code != http.StatusOK {
		t.Fatalf("BYOK parse = %d %s, want 200", byokRec.Code, byokRec.Body.String())
	}
	rec := doParse(fakeCardParser{configured: true}, adminCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin parse = %d %s, want 200", rec.Code, rec.Body.String())
	}
	wantJSON(t, rec.Body.Bytes(), "seats.0.leaders.0", `"moses"`)

	// POST /v1/me/cards/sprites is admin-only.
	spriteBody := `{"sprites":[{"card_id":"boudica","kind":"leader","signature":[0.1,0.2,0.3,0.4,0.1,0.2,0.3,0.4,0.1,0.2,0.3,0.4,0.1,0.2,0.3,0.4]}]}`
	if rec := playerDoWith(t, f, si, http.MethodPost, "/v1/me/cards/sprites", siteOrigin, spriteBody, annCookie); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin POST sprites = %d %s, want 403", rec.Code, rec.Body.String())
	}
	if rec := playerDoWith(t, f, si, http.MethodPost, "/v1/me/cards/sprites", siteOrigin, spriteBody, adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("admin POST sprites = %d %s, want 200", rec.Code, rec.Body.String())
	} else {
		wantJSON(t, rec.Body.Bytes(), "saved", `1`)
	}
	if rec := playerDoWith(t, f, si, http.MethodGet, "/v1/me/cards/sprites", siteOrigin, "", annCookie); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin GET sprites = %d, want 403", rec.Code)
	}
	if rec := playerDoWith(t, f, si, http.MethodGet, "/v1/me/cards/sprites", siteOrigin, "", adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("admin GET sprites = %d %s, want 200", rec.Code, rec.Body.String())
	}
	if rec := playerDoWith(t, f, si, http.MethodPatch, "/v1/me/cards/sprites/5", siteOrigin, `{"card_id":"homer"}`, adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("admin PATCH sprite = %d %s, want 200", rec.Code, rec.Body.String())
	}
	if rec := playerDoWith(t, f, si, http.MethodDelete, "/v1/me/cards/sprites/5", siteOrigin, "", adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("admin DELETE sprite = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

func TestGetCardStatsForwardsFormatSeriesYear(t *testing.T) {
	f := &fakeRatings{}
	rec, _ := serve(t, f, "/v1/cards/stats?format=2v2&series=team_cup&year=2026")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/cards/stats filtered = %d %s, want 200", rec.Code, rec.Body.String())
	}
	wantJSON(t, rec.Body.Bytes(), "logged_games", `2`)
	wantJSON(t, rec.Body.Bytes(), "cards.0.id", `"homer"`)
	wantJSON(t, rec.Body.Bytes(), "cards.0.card_elo", `18.4`)
	wantJSON(t, rec.Body.Bytes(), "cards.0.card_elo_se", `9.2`)
	wantJSON(t, rec.Body.Bytes(), "available_series.0.slug", `"team_cup"`)
	wantJSON(t, rec.Body.Bytes(), "available_years.0", `2026`)

	badYear, _ := serve(t, f, "/v1/cards/stats?year=1999")
	if badYear.Code != http.StatusBadRequest {
		t.Fatalf("GET /v1/cards/stats year=1999 = %d, want 400", badYear.Code)
	}

	recTier, _ := serve(t, f, "/v1/cards/stats?tier=top_15&matchup=underdog")
	if recTier.Code != http.StatusOK {
		t.Fatalf("GET /v1/cards/stats tier/matchup = %d %s, want 200", recTier.Code, recTier.Body.String())
	}
	wantJSON(t, recTier.Body.Bytes(), "logged_games", `3`)
	wantJSON(t, recTier.Body.Bytes(), "baseline.logged_seats", `3`)

	recTime, _ := serve(t, f, "/v1/cards/stats?time=superblitz")
	if recTime.Code != http.StatusOK {
		t.Fatalf("GET /v1/cards/stats time=superblitz = %d %s, want 200", recTime.Code, recTime.Body.String())
	}
	wantJSON(t, recTime.Body.Bytes(), "logged_games", `4`)
}

func TestGetCardDetailAndPlayerMatchesCardFilter(t *testing.T) {
	f := &fakeRatings{hidden: map[string]bool{"Bob": true}}
	rec, _ := serve(t, f, "/v1/cards/hammurabi?with=pyramids&time=superblitz")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/cards/hammurabi = %d %s, want 200", rec.Code, rec.Body.String())
	}
	wantJSON(t, rec.Body.Bytes(), "card.id", `"hammurabi"`)
	wantJSON(t, rec.Body.Bytes(), "stats.card_elo", `14.5`)
	wantJSON(t, rec.Body.Bytes(), "stats.card_elo_se", `8.3`)
	wantJSON(t, rec.Body.Bytes(), "with_cards.0.id", `"pyramids"`)
	wantJSON(t, rec.Body.Bytes(), "games.items.0.superblitz", `true`)
	wantJSON(t, rec.Body.Bytes(), "games.items.0.seats.1.player", `"Deleted player"`)

	rec404, _ := serve(t, f, "/v1/cards/not_a_card")
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("GET /v1/cards/not_a_card = %d, want 404", rec404.Code)
	}
	recBadWith, _ := serve(t, f, "/v1/cards/hammurabi?with=bogus")
	if recBadWith.Code != http.StatusBadRequest {
		t.Fatalf("GET /v1/cards/hammurabi?with=bogus = %d, want 400", recBadWith.Code)
	}
	recBadPlayerCard, _ := serve(t, f, "/v1/runs/1/players/Ann/matches?card=bogus")
	if recBadPlayerCard.Code != http.StatusBadRequest {
		t.Fatalf("GET player matches bad card = %d, want 400", recBadPlayerCard.Code)
	}

	recSkipped, _ := serve(t, f, "/v1/cards/none_wonder_a?with=moses")
	if recSkipped.Code != http.StatusOK {
		t.Fatalf("GET /v1/cards/none_wonder_a?with=moses = %d %s, want 200", recSkipped.Code, recSkipped.Body.String())
	}
	recWithSkipped, _ := serve(t, f, "/v1/cards/moses?with=none_wonder_a")
	if recWithSkipped.Code != http.StatusOK {
		t.Fatalf("GET /v1/cards/moses?with=none_wonder_a = %d %s, want 200", recWithSkipped.Code, recWithSkipped.Body.String())
	}
}

func TestPostAdminGameCardsImport(t *testing.T) {
	admins := &fakeAdmins{}
	body := `{"dry_run":true,"overwrite":false,"games":[{"share_code":"ABCDE","seat_count":2,"placements":[{"placement":1,"seat":1,"leaders":["moses"],"wonders":["pyramids"]}]}]}`

	// Organiser is refused.
	recOrg := adminDoAs(t, admins, "222222222222222222", http.MethodPost, "/v1/admin/game-cards/import", adminOrigin, body)
	if recOrg.Code != http.StatusForbidden {
		t.Fatalf("organiser import = %d %s, want 403", recOrg.Code, recOrg.Body.String())
	}

	// Admin dry-run returns 200 and does not write audit.
	recDry := adminDoAs(t, admins, "111111111111111111", http.MethodPost, "/v1/admin/game-cards/import", adminOrigin, body)
	if recDry.Code != http.StatusOK {
		t.Fatalf("admin dry-run import = %d %s, want 200", recDry.Code, recDry.Body.String())
	}
	wantJSON(t, recDry.Body.Bytes(), "dry_run", `true`)
	wantJSON(t, recDry.Body.Bytes(), "imported_games", `1`)
	if len(admins.notes) != 0 {
		t.Fatalf("dry-run wrote audit/notes: %v", admins.notes)
	}

	// Bad payload maps ErrBadGameCards to 400.
	badBody := `{"games":[{"share_code":"BAD","seat_count":2,"placements":[]}]}`
	recBad := adminDoAs(t, admins, "111111111111111111", http.MethodPost, "/v1/admin/game-cards/import", adminOrigin, badBody)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("bad import = %d %s, want 400", recBad.Code, recBad.Body.String())
	}

	// Admin commit imports and writes audit entry.
	commitBody := `{"dry_run":false,"overwrite":true,"games":[{"share_code":"ABCDE","seat_count":2,"placements":[{"placement":1,"seat":1,"leaders":["moses"],"wonders":["pyramids"]}]}]}`
	recCommit := adminDoAs(t, admins, "111111111111111111", http.MethodPost, "/v1/admin/game-cards/import", adminOrigin, commitBody)
	if recCommit.Code != http.StatusOK {
		t.Fatalf("admin commit import = %d %s, want 200", recCommit.Code, recCommit.Body.String())
	}
	wantJSON(t, recCommit.Body.Bytes(), "dry_run", `false`)
	if len(admins.notes) != 1 || admins.notes[0] != "import 1 overwrite=true" {
		t.Fatalf("unexpected notes after commit: %v", admins.notes)
	}
	if len(admins.audits) != 1 || !strings.Contains(admins.audits[0], "game_cards.import") {
		t.Fatalf("unexpected audits after commit: %+v", admins.audits)
	}
}
