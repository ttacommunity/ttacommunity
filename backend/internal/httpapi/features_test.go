package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/features"
	"ttacommunity/backend/internal/store"
)

func (f *fakeRatings) FeatureSettings(context.Context) (map[string]store.FeatureSetting, error) {
	return f.featureSettings, f.featureErr
}

func (f *fakeAdmins) FeatureSettings(context.Context) (map[string]store.FeatureSetting, error) {
	return f.featureSettings, nil
}

func (f *fakeAdmins) SetFeature(_ context.Context, key string, setting features.Setting, _ time.Time) error {
	f.notes = append(f.notes, "feature "+key+" "+string(setting))
	return nil
}

// hideable are two invented features: the current run's route is board's, and the player's own data atlas's.
var hideable = []features.Feature{
	{Key: "board", Name: "Board", About: "An invented board", Routes: []string{"GET /v1/runs/current"}},
	{Key: "atlas", Name: "Atlas", About: "An invented atlas", Routes: []string{"GET /v1/me/data"}},
}

// set is a feature's setting, changed at an invented time.
func set(s features.Setting) store.FeatureSetting {
	return store.FeatureSetting{Setting: s, ChangedAt: time.Date(2031, 2, 1, 9, 0, 0, 0, time.UTC)}
}

// featureDo asks an API holding the hideable features for path from the site, as whoever the cookies sign in.
func featureDo(t *testing.T, ratings *fakeRatings, signIns SignIns, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Origin", siteOrigin)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	muxWith(hideable, ratings, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond)).ServeHTTP(rec, req)
	return rec
}

func TestAFeaturesRouteAnswersOnlyThoseItIsShownTo(t *testing.T) {
	const visitor, player, tester, organiser, admin, owner = "a visitor", "a player", "a tester", "an organiser", "an admin", "an owner"
	for _, tt := range []struct {
		name     string
		settings map[string]store.FeatureSetting
		err      error
		sees     []string
	}{
		{"never set", nil, nil, nil},
		{"off", map[string]store.FeatureSetting{"board": set(features.Off), "atlas": set(features.Off)}, nil, nil},
		{"admins only", map[string]store.FeatureSetting{"board": set(features.Admins), "atlas": set(features.Admins)}, nil, []string{organiser, admin, owner}},
		{"on", map[string]store.FeatureSetting{"board": set(features.On), "atlas": set(features.On)}, nil, []string{visitor, player, tester, organiser, admin, owner}},
		{"a setting this version does not know", map[string]store.FeatureSetting{"board": set("beta"), "atlas": set("beta")}, nil, nil},
		{"settings that cannot be read", nil, errors.New("no answer"), nil},
	} {
		for _, who := range []string{visitor, player, tester, organiser, admin, owner} {
			t.Run(tt.name+" to "+who, func(t *testing.T) {
				f := newFakeSignIns()
				var cookies []*http.Cookie
				if who != visitor {
					role := map[string]string{tester: store.RoleTester, organiser: store.RoleOrganiser, admin: store.RoleAdmin, owner: store.RoleOwner}[who]
					cookies = append(cookies, sessionFor(f, "token", store.Account{ID: 7, AdminRole: role}))
				}
				want := http.StatusNotFound
				if slices.Contains(tt.sees, who) {
					want = http.StatusOK
				}
				ratings := &fakeRatings{featureSettings: tt.settings, featureErr: tt.err}
				if got := featureDo(t, ratings, f, "/v1/runs/current", cookies...).Code; got != want {
					t.Errorf("the public route: got = %d, want %d", got, want)
				}
				if who == visitor {
					return // a player's own route asks a visitor to sign in first
				}
				if got := featureDo(t, ratings, f, "/v1/me/data", cookies...).Code; got != want {
					t.Errorf("the player's route: got = %d, want %d", got, want)
				}
			})
		}
	}
}

func TestAFeaturesAnswerIsCachedOnlyWhereHidingItStillTakesEffect(t *testing.T) {
	for _, tt := range []struct {
		name                 string
		setting              features.Setting
		cache, origin, creds string
	}{
		{"on: everyone's, for a minute", features.On, "public, max-age=60", "*", ""},
		{"admins only: theirs, never kept", features.Admins, "no-store", siteOrigin, "true"},
		{"off: the refusal is not kept", features.Off, "no-store", "*", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeSignIns()
			cookie := sessionFor(f, "token", store.Account{ID: 7, AdminRole: store.RoleAdmin})
			list := []features.Feature{{Key: "board", Routes: []string{"GET /v1/runs/{run}/leaderboard"}}}
			req := httptest.NewRequest(http.MethodGet, "/v1/runs/1/leaderboard?model=glicko2_daneo&format=0", nil)
			req.Header.Set("Origin", siteOrigin)
			req.AddCookie(cookie)
			rec := httptest.NewRecorder()
			ratings := &fakeRatings{featureSettings: map[string]store.FeatureSetting{"board": set(tt.setting)}}
			muxWith(list, ratings, nil, f, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond)).ServeHTTP(rec, req)
			h := rec.Header()
			if got := h.Get("Cache-Control"); got != tt.cache {
				t.Errorf("Cache-Control: got = %q, want %q (status %d)", got, tt.cache, rec.Code)
			}
			if got := h.Get("Access-Control-Allow-Origin"); got != tt.origin {
				t.Errorf("Access-Control-Allow-Origin: got = %q, want %q", got, tt.origin)
			}
			if got := h.Get("Access-Control-Allow-Credentials"); got != tt.creds {
				t.Errorf("Access-Control-Allow-Credentials: got = %q, want %q", got, tt.creds)
			}
		})
	}
}

func TestTheSiteIsToldOfTheFeaturesItMayShow(t *testing.T) {
	ratings := &fakeRatings{featureSettings: map[string]store.FeatureSetting{"board": set(features.On), "atlas": set(features.Admins), "gone": set(features.On)}}
	f := newFakeSignIns()
	player := sessionFor(f, "player", store.Account{ID: 7})
	organiser := sessionFor(f, "organiser", store.Account{ID: 8, AdminRole: store.RoleOrganiser})
	tester := sessionFor(f, "tester", store.Account{ID: 9, AdminRole: store.RoleTester})
	for _, tt := range []struct {
		name, path, want string
		cookies          []*http.Cookie
	}{
		{"everyone, of the open ones", "/v1/features", `["board"]`, nil},
		{"a player, of none for admins", "/v1/me", `[]`, []*http.Cookie{player}},
		{"a tester, of none for admins", "/v1/me", `[]`, []*http.Cookie{tester}},
		{"an organiser, of those for admins", "/v1/me", `["atlas"]`, []*http.Cookie{organiser}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := featureDo(t, ratings, f, tt.path, tt.cookies...)
			wantJSON(t, rec.Body.Bytes(), "features", tt.want)
		})
	}
}

func TestMeAnswersWithoutTheFeatureSettings(t *testing.T) {
	f := newFakeSignIns()
	admin := sessionFor(f, "token", store.Account{ID: 7, AdminRole: store.RoleAdmin})
	rec := featureDo(t, &fakeRatings{featureErr: errors.New("no answer")}, f, "/v1/me", admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/me: got = %d, want 200", rec.Code)
	}
	wantJSON(t, rec.Body.Bytes(), "features", `[]`)
}

func TestAdminSetsWhoAFeatureIsShownTo(t *testing.T) {
	const adminID, organiserID = "111111111111111111", "222222222222222222"
	for _, tt := range []struct {
		name, who, key, body string
		want                 int
		note                 string
	}{
		{"an admin", adminID, "board", `{"setting": "admins"}`, http.StatusNoContent, "feature board admins"},
		{"an organiser", organiserID, "board", `{"setting": "on"}`, http.StatusForbidden, ""},
		{"a feature there is not", adminID, "nope", `{"setting": "on"}`, http.StatusNotFound, ""},
		{"a setting there is not", adminID, "board", `{"setting": "beta"}`, http.StatusBadRequest, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			req := httptest.NewRequest(http.MethodPut, "/v1/admin/features/"+tt.key, strings.NewReader(tt.body))
			req.Header.Set("Cf-Access-Jwt-Assertion", "good-"+tt.who)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "https://ttac-admin.example")
			rec := httptest.NewRecorder()
			muxWith(hideable, &fakeRatings{}, f, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond)).ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("got = %d %s, want %d", rec.Code, rec.Body, tt.want)
			}
			if got := strings.Join(f.notes, "; "); got != tt.note {
				t.Errorf("stored: got = %q, want %q", got, tt.note)
			}
			if audited := len(f.audits) == 1; audited != (tt.note != "") {
				t.Errorf("audits: got = %q", f.audits)
			}
		})
	}
}

func TestAdminListsEveryFeatureWithItsSetting(t *testing.T) {
	f := &fakeAdmins{featureSettings: map[string]store.FeatureSetting{"board": set(features.Admins)}}
	for _, tt := range []struct {
		who  string
		want int
	}{{"111111111111111111", http.StatusOK}, {"222222222222222222", http.StatusForbidden}} {
		req := httptest.NewRequest(http.MethodGet, "/v1/admin/features", nil)
		req.Header.Set("Cf-Access-Jwt-Assertion", "good-"+tt.who)
		rec := httptest.NewRecorder()
		muxWith(hideable, &fakeRatings{}, f, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond)).ServeHTTP(rec, req)
		if rec.Code != tt.want {
			t.Fatalf("GET /v1/admin/features as %s: got = %d, want %d", tt.who, rec.Code, tt.want)
		}
		if tt.want == http.StatusOK {
			wantJSON(t, rec.Body.Bytes(), "0.setting", `"admins"`)
			wantJSON(t, rec.Body.Bytes(), "1.setting", `"off"`)
			wantJSON(t, rec.Body.Bytes(), "1.changed_at", `null`)
		}
	}
}

func TestEveryFeatureNamesRoutesTheAPIHas(t *testing.T) {
	patterns := bound{}
	registerRoutes(patterns, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	for _, f := range features.All {
		for _, route := range f.Routes {
			if patterns[route] == nil {
				t.Errorf("feature %q names %q, which the API does not have", f.Key, route)
			}
			if strings.Contains(route, " "+adminPrefix) {
				t.Errorf("feature %q names the admin route %q, which admin's own gate covers", f.Key, route)
			}
		}
	}
}

func TestEveryCardRouteIsHiddenWithTheGameCards(t *testing.T) {
	patterns := bound{}
	registerRoutes(patterns, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	i := slices.IndexFunc(features.All, func(f features.Feature) bool { return f.Key == "game-cards" })
	if i < 0 {
		t.Fatal("no feature game-cards")
	}
	for route := range patterns {
		if strings.Contains(route, "/cards") && !strings.Contains(route, " "+adminPrefix) && !slices.Contains(features.All[i].Routes, route) {
			t.Errorf("%q is not one of game-cards' routes", route)
		}
	}
}

func TestAPlayersGamesShowTheirCardsOnlyToThoseTheGameCardsAreShownTo(t *testing.T) {
	const visitor, player, admin = "a visitor", "a player", "an admin"
	for _, tt := range []struct {
		name    string
		setting features.Setting
		sees    []string
	}{
		{"never set", "", nil},
		{"off", features.Off, nil},
		{"admins only", features.Admins, []string{admin}},
		{"on", features.On, []string{visitor, player, admin}},
	} {
		for _, who := range []string{visitor, player, admin} {
			t.Run(tt.name+" to "+who, func(t *testing.T) {
				signIns := newFakeSignIns()
				var cookies []*http.Cookie
				if who != visitor {
					role := map[string]string{admin: store.RoleAdmin}[who]
					cookies = append(cookies, sessionFor(signIns, "token", store.Account{ID: 7, AdminRole: role}))
				}
				f := &fakePlayers{page: store.MatchPage{Page: 1, Pages: 1, Total: 1, Matches: []store.PlayerMatch{
					{ID: 9, Tournament: "Cup", Date: time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC), PlayerCount: 2, CardsLogged: true,
						Seats: []store.Seat{{Name: "Ann", Score: 70}, {Name: "bob", Score: 90}}},
				}}}
				if tt.setting != "" {
					f.featureSettings = map[string]store.FeatureSetting{"game-cards": set(tt.setting)}
				}
				shown := slices.Contains(tt.sees, who)
				ask := func(path string) *httptest.ResponseRecorder {
					req := httptest.NewRequest(http.MethodGet, path, nil)
					req.Header.Set("Origin", siteOrigin)
					for _, c := range cookies {
						req.AddCookie(c)
					}
					rec := httptest.NewRecorder()
					muxWith(features.All, f, nil, signIns, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond)).ServeHTTP(rec, req)
					return rec
				}

				rec := ask("/v1/runs/7/players/ann/matches")
				if rec.Code != http.StatusOK {
					t.Fatalf("the games: got = %d, want 200", rec.Code)
				}
				if _, got := jsonAt(rec.Body.Bytes(), "matches.0.cards_logged"); got != shown {
					t.Errorf("cards_logged in the games: got = %v, want %v", got, shown)
				}
				if got := rec.Header().Get("Cache-Control"); tt.setting == features.Admins && who == admin && got != "no-store" {
					t.Errorf("Cache-Control of an admin's games while only admins see the cards: got = %q, want no-store", got)
				}

				want := http.StatusNotFound
				if shown {
					want = http.StatusOK
				}
				if got := ask("/v1/runs/7/players/ann/matches?card=hammurabi").Code; got != want {
					t.Errorf("the games with one card: got = %d, want %d", got, want)
				}
			})
		}
	}
}
