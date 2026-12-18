package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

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

func (f *fakeRatings) CardStats(_ context.Context, _ store.CardStatsFilter) (store.CardStatsResult, error) {
	return store.CardStatsResult{
		LoggedGames: 1,
		Cards: []store.CardStat{
			{ID: "moses", Name: "Moses", Age: ttacards.AgeA, Kind: ttacards.KindLeader, Appearances: 1, Wins: 1, AvgScore: 1.0},
		},
	}, nil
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
	if rec.Code != http.StatusNoContent {
		t.Fatalf("participant PUT = %d %s, want 204", rec.Code, rec.Body.String())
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
