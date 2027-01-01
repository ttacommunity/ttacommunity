package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

type recordingReplayRatings struct {
	fakeRatings
	gotPreviewFilter store.ReplayCodesFilter
	gotListFilter    store.ReplayCodesFilter
}

func (r *recordingReplayRatings) AdminReplayCodesPreview(_ context.Context, filter store.ReplayCodesFilter) (store.ReplayCodesPreview, error) {
	r.gotPreviewFilter = filter
	series := "Test League"
	return store.ReplayCodesPreview{
		TotalMatching: 3,
		ReturnedCount: 2,
		Sample: []store.ReplayCodeSample{
			{
				ShareCode:   "HEKANUJIMA",
				Date:        time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
				GameName:    "Round 1",
				PlayerCount: 2,
				Rated:       true,
				CardsLogged: false,
				SeriesName:  &series,
			},
		},
		AvailableSeries: []store.CardStatsSeriesOption{{Slug: "test_league", Name: "Test League", Games: 3}},
		AvailableYears:  []int{2026, 2025},
		AvailableTiers:  []store.CardStatsTierOption{},
	}, nil
}

func (r *recordingReplayRatings) AdminReplayCodesList(_ context.Context, filter store.ReplayCodesFilter) ([]string, error) {
	r.gotListFilter = filter
	return []string{"HEKANUJIMA", "BIKUDOZUMA"}, nil
}

func TestAdminReplayCodesAuth(t *testing.T) {
	admins := &fakeAdmins{}
	paths := []string{"/v1/admin/replay-codes", "/v1/admin/replay-codes.txt"}

	for _, path := range paths {
		t.Run("unauthenticated "+path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			newMux(&fakeRatings{}, admins, slog.New(slog.DiscardHandler)).ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("GET %s without auth = %d, want 401", path, rec.Code)
			}
		})
		t.Run("organiser refused "+path, func(t *testing.T) {
			rec := adminDoAs(t, admins, "222222222222222222", http.MethodGet, path, adminOrigin, "")
			if rec.Code != http.StatusForbidden {
				t.Errorf("GET %s as organiser = %d, want 403", path, rec.Code)
			}
		})
	}
}

func TestAdminReplayCodesValidation(t *testing.T) {
	admins := &fakeAdmins{}
	bad := []struct {
		name  string
		query string
	}{
		{"bad year low", "?year=1999"},
		{"bad year high", "?year=2100"},
		{"from after to", "?from=2026-10-01&to=2026-09-01"},
		{"limit zero", "?limit=0"},
		{"limit too high", "?limit=50001"},
		{"player too long", "?player=" + strings.Repeat("a", 201)},
		{"series too long", "?series=" + strings.Repeat("s", 101)},
		{"bad cards_logged", "?cards_logged=maybe"},
		{"bad format", "?format=5p"},
		{"bad time", "?time=lightning"},
		{"bad order", "?order=random"},
	}

	for _, tc := range bad {
		t.Run("preview "+tc.name, func(t *testing.T) {
			rec := adminDoAs(t, admins, "111111111111111111", http.MethodGet, "/v1/admin/replay-codes"+tc.query, adminOrigin, "")
			if rec.Code != http.StatusBadRequest {
				t.Errorf("GET /v1/admin/replay-codes%s = %d %s, want 400", tc.query, rec.Code, rec.Body.String())
			}
		})
		t.Run("text "+tc.name, func(t *testing.T) {
			rec := adminDoAs(t, admins, "111111111111111111", http.MethodGet, "/v1/admin/replay-codes.txt"+tc.query, adminOrigin, "")
			if rec.Code != http.StatusBadRequest {
				t.Errorf("GET /v1/admin/replay-codes.txt%s = %d %s, want 400", tc.query, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAdminReplayCodesPreviewAndText(t *testing.T) {
	admins := &fakeAdmins{}
	ratings := &recordingReplayRatings{}
	query := "?cards_logged=all&format=2v2&time=superblitz&series=test_league&year=2026&from=2026-01-01&to=2026-12-31&rated=rated&tier=top_100&player=Ann&order=oldest&limit=2"

	recJSON := adminDoWith(t, ratings, admins, "111111111111111111", http.MethodGet, "/v1/admin/replay-codes"+query, adminOrigin, "")
	if recJSON.Code != http.StatusOK {
		t.Fatalf("GET preview = %d %s, want 200", recJSON.Code, recJSON.Body.String())
	}
	wantJSON(t, recJSON.Body.Bytes(), "total_matching", `3`)
	wantJSON(t, recJSON.Body.Bytes(), "returned_count", `2`)
	wantJSON(t, recJSON.Body.Bytes(), "sample.0.share_code", `"HEKANUJIMA"`)
	wantJSON(t, recJSON.Body.Bytes(), "available_series.0.slug", `"test_league"`)
	if cc := recJSON.Header().Get("Cache-Control"); cc != cacheNone {
		t.Errorf("preview Cache-Control = %q, want %q", cc, cacheNone)
	}
	got := ratings.gotPreviewFilter
	if got.CardsLogged != "all" || got.Format != "2v2" || got.Time != "superblitz" || got.Series != "test_league" || got.Year != 2026 ||
		got.Rated != "rated" || got.Tier != "top_100" || got.Player != "Ann" || got.Order != "oldest" || got.Limit != 2 {
		t.Errorf("unexpected forwarded preview filter: %+v", got)
	}

	recTxt := adminDoWith(t, ratings, admins, "111111111111111111", http.MethodGet, "/v1/admin/replay-codes.txt"+query, adminOrigin, "")
	if recTxt.Code != http.StatusOK {
		t.Fatalf("GET text = %d %s, want 200", recTxt.Code, recTxt.Body.String())
	}
	if ct := recTxt.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("Content-Type = %q, want text/plain", ct)
	}
	if cd := recTxt.Header().Get("Content-Disposition"); cd != `attachment; filename="replay_codes.txt"` {
		t.Errorf("Content-Disposition = %q, want attachment filename replay_codes.txt", cd)
	}
	if cc := recTxt.Header().Get("Cache-Control"); cc != cacheNone {
		t.Errorf("text Cache-Control = %q, want %q", cc, cacheNone)
	}
	wantBody := "# Through the Ages replay codes exported from ttacommunity (2 codes)\n" +
		"# Filters: cards=all, format=2v2, time=superblitz, series=test_league, year=2026, from=2026-01-01, to=2026-12-31, rated=rated, tier=top_100, player=Ann, order=oldest, limit=2\n" +
		"HEKANUJIMA\nBIKUDOZUMA\n"
	if recTxt.Body.String() != wantBody {
		t.Errorf("body got = %q, want %q", recTxt.Body.String(), wantBody)
	}
}
