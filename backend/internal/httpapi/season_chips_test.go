package httpapi

import (
	"context"
	"net/http"
	"testing"

	"ttacommunity/backend/internal/features"
	"ttacommunity/backend/internal/store"
)

// fakeChips answers a chip cup's season 1, with the chips feature set to setting.
type fakeChips struct {
	fakeRatings
	calls int
}

func chipsSet(setting features.Setting) *fakeChips {
	return &fakeChips{fakeRatings: fakeRatings{featureSettings: map[string]store.FeatureSetting{"poker-cup-chips": set(setting)}}}
}

func (f *fakeChips) SeasonChips(_ context.Context, _ int64, slug, season string) (store.SeasonChips, error) {
	f.calls++
	if slug != "chip_cup" || season != "1" {
		return store.SeasonChips{}, store.ErrTournamentNotFound
	}
	place, chips, inPlay, pot, out := 1, 2700.0, 1100, 3300, "too_few_chips"
	return store.SeasonChips{Stages: []store.ChipStage{{Number: 1, Label: "Stage 1", Finished: true}}, Players: []store.ChipPlayer{
		{Name: "wren", Stage: 1, Place: &place, Chips: &chips, InPlay: &inPlay, Pot: &pot, Cashback: 50.25, After: []*float64{&chips}, List: &store.ListFigures{Rating: 1500, RD: 50, CRating: 1400, Rank: 9}},
		{Name: "finch", Stage: 1, Out: &out, After: []*float64{nil}}}}, nil
}

func TestASeasonsChipsAnswerOnlyWhileTheFeatureIsShown(t *testing.T) {
	for _, tt := range []struct {
		name, path string
		setting    features.Setting
		want       int
	}{
		{"off", "/v1/runs/7/catalogue/chip_cup/chips?season=1", features.Off, http.StatusNotFound},
		{"admins only, signed out", "/v1/runs/7/catalogue/chip_cup/chips?season=1", features.Admins, http.StatusNotFound},
		{"on", "/v1/runs/7/catalogue/chip_cup/chips?season=1", features.On, http.StatusOK},
		{"a season without chips", "/v1/runs/7/catalogue/chip_cup/chips?season=2", features.On, http.StatusNotFound},
		{"no season", "/v1/runs/7/catalogue/chip_cup/chips", features.On, http.StatusBadRequest},
		{"a bad tournament", "/v1/runs/7/catalogue/Cup/chips?season=1", features.On, http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := chipsSet(tt.setting)
			rec, _ := serve(t, f, tt.path)
			if rec.Code != tt.want {
				t.Errorf("GET %s = %d, want %d", tt.path, rec.Code, tt.want)
			}
			if hidden := tt.setting != features.On || tt.want == http.StatusBadRequest; hidden && f.calls != 0 {
				t.Errorf("GET %s reached the store, want it refused before", tt.path)
			}
		})
	}
}

func TestASeasonsChips(t *testing.T) {
	rec, _ := serve(t, chipsSet(features.On), "/v1/runs/7/catalogue/chip_cup/chips?season=1")
	wantJSON(t, rec.Body.Bytes(), "stages", `[{"number":1,"label":"Stage 1","finished":true}]`)
	wantJSON(t, rec.Body.Bytes(), "players", `[
		{"name":"wren","stage":1,"place":1,"chips":2700,"in_play":1100,"pot":3300,"cashback":50.25,"out":null,"chips_after":[2700],"list":{"rating":1500,"rd":50,"c_rating":1400,"rank":9}},
		{"name":"finch","stage":1,"place":null,"chips":null,"in_play":null,"pot":null,"cashback":0,"out":"too_few_chips","chips_after":[null],"list":null}]`)
}
