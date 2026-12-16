package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/store"
)

var newsAt = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func (f *fakeRatings) News(_ context.Context, _ time.Time, signedIn bool) ([]store.NewsItem, error) {
	f.newsSignedIn = append(f.newsSignedIn, signedIn)
	return f.news, nil
}

func (f *fakeRatings) NewsBanner(context.Context, time.Time) (store.NewsItem, bool, error) {
	if f.banner == nil {
		return store.NewsItem{}, false, nil
	}
	return *f.banner, true, nil
}

func (f *fakeSignIns) MarkNewsSeen(_ context.Context, account int64, _ time.Time) error {
	f.notes = append(f.notes, fmt.Sprint("news_seen:", account))
	return nil
}

func (f *fakeSignIns) DismissBanner(_ context.Context, account, news int64) error {
	if news == 99 {
		return store.ErrNoNews
	}
	f.notes = append(f.notes, fmt.Sprint("banner:", account, ":", news))
	return nil
}

func (f *fakeSignIns) DismissNews(_ context.Context, account, news int64) error {
	if news == 99 {
		return store.ErrNoNews
	}
	f.notes = append(f.notes, fmt.Sprint("dismissed:", account, ":", news))
	return nil
}

func (f *fakeSignIns) DismissedNews(context.Context, int64) ([]int64, error) {
	return f.dismissedNews, nil
}

func (*fakeAdmins) AdminNews(context.Context) ([]store.AdminNewsItem, error) {
	return []store.AdminNewsItem{{NewsItem: store.NewsItem{ID: 3, Title: "Ratings out", Audience: "site", PublishedAt: newsAt}, Seen: 214}}, nil
}

func (f *fakeAdmins) AddNews(_ context.Context, n store.NewsItem) (int64, error) {
	if n.Title == "" {
		return 0, store.BadNewsError{Rule: "a news item's title is 1 to 100 characters"}
	}
	f.notes = append(f.notes, "add news "+n.Title+" "+n.Audience)
	return 4, nil
}

func (f *fakeAdmins) SetNews(_ context.Context, n store.NewsItem) error {
	if n.ID != 3 {
		return store.ErrNoNews
	}
	f.notes = append(f.notes, fmt.Sprintf("set news %d %s", n.ID, n.Title))
	return nil
}

func (f *fakeAdmins) RemoveNews(_ context.Context, id int64) error {
	if id != 3 {
		return store.ErrNoNews
	}
	f.notes = append(f.notes, fmt.Sprintf("remove news %d", id))
	return nil
}

func TestEveryoneReadsTheNewsWithoutPlayersItemsAndTheBanner(t *testing.T) {
	f := &fakeRatings{news: []store.NewsItem{{ID: 2, Title: "Blitz sign-ups", Audience: "news_page", PublishedAt: newsAt}}}
	rec, _ := serve(t, f, "/v1/news")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != cacheCurrent {
		t.Fatalf("GET /v1/news = %d %q %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "0", `{"id": 2, "title": "Blitz sign-ups", "audience": "news_page", "link": null, "banner_until": null}`)
	if !slices.Equal(f.newsSignedIn, []bool{false}) {
		t.Errorf("News asked with signed in %v, want [false]", f.newsSignedIn)
	}
	for _, tt := range []struct {
		name   string
		banner *store.NewsItem
		want   int
	}{
		{"none", nil, http.StatusNoContent},
		{"one", &store.NewsItem{ID: 5, Title: "Ratings out", Audience: "site", PublishedAt: newsAt}, http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec, _ := serve(t, &fakeRatings{banner: tt.banner}, "/v1/news/banner")
			if rec.Code != tt.want || rec.Header().Get("Cache-Control") != cacheCurrent {
				t.Fatalf("GET /v1/news/banner = %d %q %s, want %d", rec.Code, rec.Header().Get("Cache-Control"), rec.Body, tt.want)
			}
			if tt.banner != nil {
				wantJSON(t, rec.Body.Bytes(), "", `{"id": 5, "title": "Ratings out"}`)
			}
		})
	}
}

func TestASignedInPlayerReadsEveryItemMarkedUnreadWhenMissedAndDismissed(t *testing.T) {
	f := &fakeRatings{news: []store.NewsItem{
		{ID: 4, Title: "closed banner", Audience: "site", PublishedAt: newsAt.Add(3 * time.Hour)},
		{ID: 3, Title: "new, dismissed", Audience: "players", PublishedAt: newsAt.Add(2 * time.Hour)},
		{ID: 2, Title: "new", Audience: "players", PublishedAt: newsAt.Add(time.Hour)},
		{ID: 1, Title: "old", Audience: "news_page", PublishedAt: newsAt.Add(-time.Hour)},
	}}
	signIns := newFakeSignIns()
	signIns.dismissedNews = []int64{1, 3}
	closed := int64(4)
	cookie := sessionFor(signIns, "session-token", store.Account{ID: 7, NewsSeenAt: newsAt, DismissedBanner: &closed})
	rec := playerDoWith(t, f, signIns, http.MethodGet, "/v1/me/news", "", "", cookie)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != cacheNone {
		t.Fatalf("GET /v1/me/news = %d %q %s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "0", `{"id": 4, "unread": false, "dismissed": false}`)
	wantJSON(t, rec.Body.Bytes(), "1", `{"id": 3, "unread": false, "dismissed": true}`)
	wantJSON(t, rec.Body.Bytes(), "2", `{"id": 2, "unread": true, "dismissed": false}`)
	wantJSON(t, rec.Body.Bytes(), "3", `{"id": 1, "unread": false, "dismissed": true}`)
	if !slices.Equal(f.newsSignedIn, []bool{true}) {
		t.Errorf("News asked with signed in %v, want [true]", f.newsSignedIn)
	}
	if rec := playerDoWith(t, f, signIns, http.MethodGet, "/v1/me/news", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /v1/me/news signed out = %d, want 401", rec.Code)
	}
}

func TestMeCarriesTheUnseenNewsAndTheBannerDismissed(t *testing.T) {
	signIns := newFakeSignIns()
	dismissed := int64(5)
	cookie := sessionFor(signIns, "session-token", store.Account{ID: 7, Provider: "discord", UnseenNews: 3, DismissedBanner: &dismissed})
	rec := playerDo(t, signIns, http.MethodGet, "/v1/me", "", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/me = %d %s", rec.Code, rec.Body)
	}
	wantJSON(t, rec.Body.Bytes(), "", `{"unseen_news": 3, "dismissed_banner": 5}`)
}

func TestAPlayerMarksTheNewsSeenClosesABannerAndDismissesAnItem(t *testing.T) {
	signIns := newFakeSignIns()
	cookie := sessionFor(signIns, "session-token", store.Account{ID: 7})
	for _, tt := range []struct {
		name, path, origin string
		want               int
	}{
		{"seen", "/v1/me/news/seen", siteOrigin, http.StatusNoContent},
		{"banner closed", "/v1/me/news/5/close-banner", siteOrigin, http.StatusNoContent},
		{"dismissed", "/v1/me/news/4/dismiss", siteOrigin, http.StatusNoContent},
		{"no such banner", "/v1/me/news/99/close-banner", siteOrigin, http.StatusNotFound},
		{"no such item", "/v1/me/news/99/dismiss", siteOrigin, http.StatusNotFound},
		{"seen from another site", "/v1/me/news/seen", "https://evil.example", http.StatusForbidden},
		{"banner closed from another site", "/v1/me/news/6/close-banner", "https://evil.example", http.StatusForbidden},
		{"dismissed from another site", "/v1/me/news/6/dismiss", "https://evil.example", http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if rec := playerDo(t, signIns, http.MethodPost, tt.path, tt.origin, "", cookie); rec.Code != tt.want {
				t.Errorf("POST %s from %s = %d %s, want %d", tt.path, tt.origin, rec.Code, rec.Body, tt.want)
			}
		})
	}
	if want := "news_seen:7|banner:7:5|dismissed:7:4"; strings.Join(signIns.notes, "|") != want {
		t.Errorf("changes = %q, want %q", signIns.notes, want)
	}
}

func TestAnAdminPostsChangesAndRemovesNews(t *testing.T) {
	const site, owner = "https://ttac-admin.example", "111111111111111111"
	f := &fakeAdmins{}
	rec := adminDoAs(t, f, owner, http.MethodGet, "/v1/admin/news", "", "")
	var list []AdminNewsItem
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].Seen != 214 {
		t.Fatalf("GET news = %d %s, want one item seen by 214", rec.Code, rec.Body)
	}
	body := `{"title": "Ratings out", "body": "", "audience": "players", "published_at": "2026-12-01T09:00:00Z"}`
	rec = adminDoAs(t, f, owner, http.MethodPost, "/v1/admin/news", site, body)
	var made AdminNewsItem
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || rec.Code != http.StatusCreated || made.Id != 4 || made.Audience != "players" {
		t.Fatalf("POST news = %d %s, want 201 with id 4", rec.Code, rec.Body)
	}
	for _, step := range []struct{ method, path, body string }{
		{http.MethodPut, "/v1/admin/news/3", strings.Replace(body, "Ratings out", "Renamed", 1)},
		{http.MethodDelete, "/v1/admin/news/3", ""},
	} {
		if rec := adminDoAs(t, f, owner, step.method, step.path, site, step.body); rec.Code != http.StatusNoContent {
			t.Errorf("%s %s = %d %s, want 204", step.method, step.path, rec.Code, rec.Body)
		}
	}
	if want := "add news Ratings out players|set news 3 Renamed|remove news 3"; strings.Join(f.notes, "|") != want {
		t.Errorf("changes = %q, want %q", f.notes, want)
	}
	if want := []string{"news.add 4", "news.set 3", "news.remove 3"}; len(f.audits) != len(want) {
		t.Errorf("audits = %q, want %q", f.audits, want)
	} else {
		for i, w := range want {
			if f.audits[i] != owner+" "+w {
				t.Errorf("audit %d = %q, want %q", i, f.audits[i], owner+" "+w)
			}
		}
	}
}

func TestNewsChangesAreRefusedWhenTheyShouldBe(t *testing.T) {
	const site, owner, org = "https://ttac-admin.example", "111111111111111111", "222222222222222222"
	body := `{"title": "X", "body": "", "audience": "site", "published_at": "2026-12-01T09:00:00Z"}`
	tests := []struct {
		name, who, method, path, origin, body string
		want                                  int
	}{
		{"an organiser lists", org, http.MethodGet, "/v1/admin/news", "", "", http.StatusForbidden},
		{"an organiser posts", org, http.MethodPost, "/v1/admin/news", site, body, http.StatusForbidden},
		{"an organiser removes", org, http.MethodDelete, "/v1/admin/news/3", site, "", http.StatusForbidden},
		{"another site", owner, http.MethodPost, "/v1/admin/news", "https://evil.example", body, http.StatusForbidden},
		{"a rule broken", owner, http.MethodPost, "/v1/admin/news", site, strings.Replace(body, `"X"`, `""`, 1), http.StatusBadRequest},
		{"no such item changed", owner, http.MethodPut, "/v1/admin/news/8", site, body, http.StatusNotFound},
		{"no such item removed", owner, http.MethodDelete, "/v1/admin/news/8", site, "", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeAdmins{}
			if rec := adminDoAs(t, f, tt.who, tt.method, tt.path, tt.origin, tt.body); rec.Code != tt.want {
				t.Errorf("%s %s = %d %s, want %d", tt.method, tt.path, rec.Code, rec.Body, tt.want)
			}
			if len(f.notes) != 0 || len(f.audits) != 0 {
				t.Errorf("changes %q, audits %q; want none", f.notes, f.audits)
			}
		})
	}
}
