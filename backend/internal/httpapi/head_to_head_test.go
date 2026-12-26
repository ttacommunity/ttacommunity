package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"ttacommunity/backend/internal/store"
)

type headToHeadStub struct {
	fakeRatings
	asked  []string
	format int
	err    error
}

func (h *headToHeadStub) HeadToHead(_ context.Context, _ int64, names []string, format int) ([]string, []store.Pair, error) {
	h.asked, h.format = names, format
	return []string{"Ann", "Bob"}, []store.Pair{{Name: "Ann", Other: "Bob", Games: 6, Wins: 3, Losses: 2, Draws: 1}}, h.err
}

func TestHeadToHeadGivesEachPairsRecord(t *testing.T) {
	h := &headToHeadStub{}
	rec, _ := serve(t, h, "/v1/runs/7/head-to-head?player=ann&player=+bob+&format=2")
	want := `{"format":2,"pairs":[{"draws":1,"games":6,"losses":2,"name":"Ann","other":"Bob","wins":3}],"players":["Ann","Bob"],"run_id":7}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
		t.Errorf("GET head-to-head = %d %s; want 200 %s", rec.Code, got, want)
	}
	if !slices.Equal(h.asked, []string{"ann", "bob"}) || h.format != 2 {
		t.Errorf("asked for %q in format %d, want ann and bob in 2", h.asked, h.format)
	}
}

func TestHeadToHeadRefuses(t *testing.T) {
	tests := []struct {
		name, query string
		err         error
		want        int
	}{
		{"one player", "player=ann", nil, http.StatusBadRequest},
		{"nine players", "player=a&player=b&player=c&player=d&player=e&player=f&player=g&player=h&player=i", nil, http.StatusBadRequest},
		{"a blank name", "player=ann&player=+", nil, http.StatusBadRequest},
		{"a name twice", "player=ann&player=Ann", nil, http.StatusBadRequest},
		{"a format there is not", "player=ann&player=bob&format=7", nil, http.StatusBadRequest},
		{"a player nobody is", "player=ann&player=nobody", store.ErrPlayerNotFound, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &headToHeadStub{err: tt.err}
			rec, _ := serve(t, h, "/v1/runs/7/head-to-head?"+tt.query)
			if rec.Code != tt.want {
				t.Errorf("GET head-to-head?%s = %d, want %d", tt.query, rec.Code, tt.want)
			}
			if tt.want == http.StatusBadRequest && h.asked != nil {
				t.Errorf("GET head-to-head?%s reached the store", tt.query)
			}
		})
	}
}
