package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
	"ttacommunity/backend/internal/winchance"
)

type winChanceRatingsStub struct {
	readsOnly
	players  map[string]store.Player
	inputs   map[string]store.WinChanceInputs
	history  store.SharedGames
	pairwise []store.PairwiseRecord
	forms    []store.PlayerForm
}

func (s *winChanceRatingsStub) Player(_ context.Context, run int64, name string) (store.Player, error) {
	if run != 7 {
		return store.Player{}, store.ErrRunNotFound
	}
	p, ok := s.players[strings.ToLower(name)]
	if !ok {
		return store.Player{}, store.ErrPlayerNotFound
	}
	return p, nil
}

func (s *winChanceRatingsStub) WinChanceInputs(_ context.Context, run int64, model string, format int) (store.WinChanceInputs, error) {
	if run != 7 {
		return store.WinChanceInputs{}, store.ErrRunNotFound
	}
	in, ok := s.inputs[model+" "+strconv.Itoa(format)]
	if !ok {
		return store.WinChanceInputs{}, store.ErrNoWinChance
	}
	return in, nil
}

func (s *winChanceRatingsStub) SharedGames(_ context.Context, run int64, names []string) (store.SharedGames, error) {
	if run != 7 {
		return store.SharedGames{}, store.ErrRunNotFound
	}
	if s.history.FormatGames > 0 || s.history.TotalGames > 0 {
		return s.history, nil
	}
	players := make([]store.SharedPlayerStats, len(names))
	for i, n := range names {
		players[i] = store.SharedPlayerStats{Name: n, Places: make([]int, len(names))}
	}
	return store.SharedGames{Players: players}, nil
}

func (s *winChanceRatingsStub) PairwiseRecords(_ context.Context, run int64, _ []string) ([]store.PairwiseRecord, error) {
	if run != 7 {
		return nil, store.ErrRunNotFound
	}
	return s.pairwise, nil
}

func (s *winChanceRatingsStub) PlayerForms(_ context.Context, run int64, _ string, _ int, _ []string) ([]store.PlayerForm, error) {
	if run != 7 {
		return nil, store.ErrRunNotFound
	}
	return s.forms, nil
}

func TestGetWinChance(t *testing.T) {
	de := "DE"
	stub := &winChanceRatingsStub{
		players: map[string]store.Player{
			"alice": {
				Name:    "Alice",
				Country: &de,
				Games:   map[int]int{0: 40, 2: 25, 3: 15},
				Ratings: []store.PlayerRating{
					{Model: "glicko2_daneo", Format: 2, Rating: 1750, RD: 50},
					{Model: "glicko2_daneo_softer", Format: 2, Rating: 1820, RD: 60},
					{Model: "glicko2_daneo", Format: 0, Rating: 1700, RD: 45},
				},
			},
			"bob": {
				Name:  "Bob",
				Games: map[int]int{0: 12, 2: 4},
				Ratings: []store.PlayerRating{
					{Model: "glicko2_daneo", Format: 0, Rating: 1550, RD: 90},
				},
			},
			"carol": {
				Name:  "Carol",
				Games: map[int]int{},
			},
		},
		inputs: map[string]store.WinChanceInputs{
			"glicko2_daneo 2":        {SeatOffsets: []float64{0.08, -0.08}, FormBeta: 0.8, FormK: 10},
			"glicko2_daneo_softer 2": {SeatOffsets: []float64{0.08, -0.08}},
			"glicko2_daneo 3":        {SeatOffsets: []float64{0.05, 0, -0.05}, Exponents: []float64{1.2, 0.5}},
		},
		history: store.SharedGames{
			FormatGames: 5,
			TotalGames:  7,
			Players: []store.SharedPlayerStats{
				{Name: "Alice", Games: 5, Places: []int{3, 2}},
				{Name: "Bob", Games: 5, Places: []int{2, 3}},
			},
		},
		pairwise: []store.PairwiseRecord{
			{A: 0, B: 1, Games: 20, ScoreA: 4},
		},
		forms: []store.PlayerForm{
			{Sum: 2.0, Weight: 10.0},
			{Sum: -1.0, Weight: 10.0},
		},
	}

	mux := NewMux(stub, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond))

	t.Run("2p default model with all_formats fallback and seat advantage", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/runs/7/winchance?player=Alice&player=Bob", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var got WinChance
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.Format != 2 || got.Model != Glicko2Daneo || len(got.Players) != 2 {
			t.Fatalf("unexpected header: %+v", got)
		}
		if got.Players[0].Source != WinChanceRatingSourceFormat || got.Players[0].FewGames {
			t.Fatalf("alice source/few_games = (%q, %v)", got.Players[0].Source, got.Players[0].FewGames)
		}
		if got.Players[1].Source != WinChanceRatingSourceAllFormats || !got.Players[1].FewGames {
			t.Fatalf("bob source/few_games = (%q, %v)", got.Players[1].Source, got.Players[1].FewGames)
		}
		if got.Players[0].SeatsOrdered[0].Chance <= got.Players[0].SeatsUnknown[0].Chance {
			t.Fatalf("expected seat 1 advantage for Alice: ordered=%.4f unknown=%.4f", got.Players[0].SeatsOrdered[0].Chance, got.Players[0].SeatsUnknown[0].Chance)
		}
		if got.Players[0].SeatsUnknown[0].Sd <= 0 {
			t.Fatalf("expected positive SD, got %v", got.Players[0].SeatsUnknown[0].Sd)
		}
		if got.History.FormatGames != 5 || got.History.TotalGames != 7 || got.History.Players[0].Places[0] != 3 {
			t.Fatalf("unexpected history: %+v", got.History)
		}
		if want := []float64{13.9, -13.9}; !slices.Equal(got.SeatOffsets, want) {
			t.Errorf("seat_offsets = %v, want %v rating points", got.SeatOffsets, want)
		}
	})

	t.Run("3p applies the run's seat offsets and exponents", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/runs/7/winchance?player=Alice&player=Bob&player=Carol", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var got WinChance
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		want, err := winchance.Compute(
			[]winchance.Player{{Rating: 1700, RD: 45}, {Rating: 1550, RD: 90}, {Rating: 1500, RD: 350}},
			[]float64{0.05, 0, -0.05}, []float64{1.2, 0.5})
		if err != nil {
			t.Fatalf("Compute: %v", err)
		}
		for name, pair := range map[string][2]WinChanceOrder{
			"seats unknown": {got.MostLikelyOrder.SeatsUnknown, {Players: want.LikelyUnknown.Players, Chance: round4(want.LikelyUnknown.Chance)}},
			"seats ordered": {got.MostLikelyOrder.SeatsOrdered, {Players: want.LikelyOrdered.Players, Chance: round4(want.LikelyOrdered.Chance)}},
		} {
			if !slices.Equal(pair[0].Players, pair[1].Players) || pair[0].Chance != pair[1].Chance {
				t.Errorf("most likely order, %s = %+v, want %+v", name, pair[0], pair[1])
			}
		}
		for i, p := range got.Players {
			for r, place := range p.SeatsOrdered {
				if w := round4(want.SeatsOrdered[i].Places[r].Chance); place.Chance != w {
					t.Errorf("%s place %d = %v, want %v", p.Name, r+1, place.Chance, w)
				}
			}
		}
	})

	t.Run("softer model and default rating fallback", func(t *testing.T) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/runs/7/winchance?player=Alice&player=Carol&model=glicko2_daneo_softer", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var got WinChance
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.Model != Glicko2DaneoSofter {
			t.Fatalf("model = %q, want glicko2_daneo_softer", got.Model)
		}
		if got.Players[0].Rating != 1820 {
			t.Fatalf("alice softer rating = %v, want 1820", got.Players[0].Rating)
		}
		if got.Players[1].Source != WinChanceRatingSourceDefault || got.Players[1].Rating != 1500 || got.Players[1].Rd != 350 || !got.Players[1].FewGames {
			t.Fatalf("carol default fallback = %+v", got.Players[1])
		}
	})

	t.Run("h2h=true adjusts odds using shrunk pairwise residuals", func(t *testing.T) {
		recBase := httptest.NewRecorder()
		mux.ServeHTTP(recBase, httptest.NewRequest(http.MethodGet, "/v1/runs/7/winchance?player=Alice&player=Bob", nil))
		var base WinChance
		if err := json.Unmarshal(recBase.Body.Bytes(), &base); err != nil {
			t.Fatalf("decode base: %v", err)
		}

		recH2H := httptest.NewRecorder()
		mux.ServeHTTP(recH2H, httptest.NewRequest(http.MethodGet, "/v1/runs/7/winchance?player=Alice&player=Bob&h2h=true", nil))
		if recH2H.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", recH2H.Code, recH2H.Body.String())
		}
		var adj WinChance
		if err := json.Unmarshal(recH2H.Body.Bytes(), &adj); err != nil {
			t.Fatalf("decode h2h: %v", err)
		}
		if !adj.H2h || adj.H2hOffsets[0] >= 0 || adj.H2hOffsets[1] <= 0 {
			t.Fatalf("expected negative h2h offset for Alice (4-16 vs Bob), got %v", adj.H2hOffsets)
		}
		if adj.Players[0].SeatsUnknown[0].Chance >= base.Players[0].SeatsUnknown[0].Chance {
			t.Fatalf("expected Alice win chance to drop with h2h=true: base=%.4f adj=%.4f", base.Players[0].SeatsUnknown[0].Chance, adj.Players[0].SeatsUnknown[0].Chance)
		}
	})

	t.Run("form=false disables recent form adjustment", func(t *testing.T) {
		recOn := httptest.NewRecorder()
		mux.ServeHTTP(recOn, httptest.NewRequest(http.MethodGet, "/v1/runs/7/winchance?player=Alice&player=Bob", nil))
		var on WinChance
		if err := json.Unmarshal(recOn.Body.Bytes(), &on); err != nil {
			t.Fatalf("decode on: %v", err)
		}
		if !on.Form || on.FormOffsets[0] <= 0 || on.FormOffsets[1] >= 0 {
			t.Fatalf("expected positive/negative form offsets, got %v", on.FormOffsets)
		}

		recOff := httptest.NewRecorder()
		mux.ServeHTTP(recOff, httptest.NewRequest(http.MethodGet, "/v1/runs/7/winchance?player=Alice&player=Bob&form=false", nil))
		var off WinChance
		if err := json.Unmarshal(recOff.Body.Bytes(), &off); err != nil {
			t.Fatalf("decode off: %v", err)
		}
		if off.Form || off.FormOffsets[0] != 0 || off.FormOffsets[1] != 0 {
			t.Fatalf("expected zero form offsets with form=false, got %v", off.FormOffsets)
		}
		if on.Players[0].SeatsUnknown[0].Chance <= off.Players[0].SeatsUnknown[0].Chance {
			t.Fatalf("expected Alice win chance higher with positive form: on=%.4f off=%.4f", on.Players[0].SeatsUnknown[0].Chance, off.Players[0].SeatsUnknown[0].Chance)
		}
	})

	refusals := []struct {
		name string
		url  string
		code int
	}{
		{name: "too few players", url: "/v1/runs/7/winchance?player=Alice", code: http.StatusBadRequest},
		{name: "too many players", url: "/v1/runs/7/winchance?player=Alice&player=Bob&player=Carol&player=Dave&player=Eve", code: http.StatusBadRequest},
		{name: "duplicate player", url: "/v1/runs/7/winchance?player=Alice&player=alice", code: http.StatusBadRequest},
		{name: "bad model", url: "/v1/runs/7/winchance?player=Alice&player=Bob&model=nope", code: http.StatusBadRequest},
		{name: "unknown player", url: "/v1/runs/7/winchance?player=Alice&player=Nobody", code: http.StatusNotFound},
		{name: "unknown run", url: "/v1/runs/99/winchance?player=Alice&player=Bob", code: http.StatusNotFound},
		{name: "run computed before the fit", url: "/v1/runs/7/winchance?player=Alice&player=Bob&player=Carol&model=glicko2_daneo_softer", code: http.StatusNotFound},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.url, nil))
			if rec.Code != tc.code {
				t.Fatalf("GET %s = %d, want %d (body: %s)", tc.url, rec.Code, tc.code, rec.Body.String())
			}
		})
	}
}
