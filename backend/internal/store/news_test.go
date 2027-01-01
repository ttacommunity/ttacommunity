//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// newsAt is an item of the audience given, published at, titled title.
func newsAt(title, audience string, at time.Time) NewsItem {
	return NewsItem{Title: title, Body: "Text of " + title, Audience: audience, PublishedAt: at}
}

// addNews posts each item, failing the test on an error, and returns their ids in order.
func addNews(t *testing.T, a *AdminStore, items ...NewsItem) []int64 {
	t.Helper()
	ids := make([]int64, len(items))
	for i, n := range items {
		id, err := a.AddNews(context.Background(), n)
		if err != nil {
			t.Fatalf("AddNews(%q): %v", n.Title, err)
		}
		ids[i] = id
	}
	return ids
}

func TestNewsListsItemsPublishedByNowNewestFirstPlayersItemsOnlyWhenSignedIn(t *testing.T) {
	pool := shared(t)
	b := build(pool, "news")
	a, r := NewAdminStore(asAdminLogin(t, pool)), NewRatingsReader(asReader(t, pool))
	t0 := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	addNews(t, a, newsAt(b.n("page"), "news_page", t0), newsAt(b.n("players"), "players", t0.Add(time.Hour)),
		newsAt(b.n("site"), "site", t0.Add(2*time.Hour)), newsAt(b.n("later"), "news_page", t0.Add(5*time.Hour)))
	for _, tt := range []struct {
		name     string
		signedIn bool
		want     []string
	}{
		{"not signed in", false, []string{"site", "page"}},
		{"signed in", true, []string{"site", "players", "page"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.News(context.Background(), t0.Add(3*time.Hour), tt.signedIn)
			if err != nil {
				t.Fatalf("News: %v", err)
			}
			var titles []string
			for _, n := range got {
				if b.plain(n.Title) != n.Title {
					titles = append(titles, b.plain(n.Title))
				}
			}
			if !slices.Equal(titles, tt.want) {
				t.Errorf("News(signed in %v) = %v, want %v", tt.signedIn, titles, tt.want)
			}
		})
	}
}

func TestTheBannerIsTheNewestWholeSiteItemUntilItsBannerEnds(t *testing.T) {
	pool := alone(t) // the banner is chosen from every whole-site item
	a, r := NewAdminStore(asAdminLogin(t, pool)), NewRatingsReader(asReader(t, pool))
	t0 := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	ends := t0.Add(4 * time.Hour)
	second := newsAt("second", "site", t0.Add(2*time.Hour))
	second.BannerUntil = &ends
	addNews(t, a, newsAt("first", "site", t0.Add(time.Hour)), second, newsAt("page only", "news_page", t0.Add(3*time.Hour)),
		newsAt("later", "site", t0.Add(6*time.Hour)))
	for _, tt := range []struct {
		name  string
		hours time.Duration
		want  string
	}{
		{"before any", 0, ""},
		{"the only one", 1, "first"},
		{"a newer replaces it", 3, "second"},
		{"its banner ended, the older stays gone", 5, ""},
		{"a later one once published", 6, "later"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := r.NewsBanner(context.Background(), t0.Add(tt.hours*time.Hour))
			if err != nil {
				t.Fatalf("NewsBanner: %v", err)
			}
			if ok != (tt.want != "") || got.Title != tt.want {
				t.Errorf("NewsBanner at +%dh = %q (%v), want %q", tt.hours, got.Title, ok, tt.want)
			}
		})
	}
}

func TestANewsItemBreakingARuleIsRefusedNamingTheRule(t *testing.T) {
	pool := shared(t)
	a := NewAdminStore(asAdminLogin(t, pool))
	t0 := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	before, long := t0.Add(-time.Hour), strings.Repeat("a", 101)
	link := func(s string) *string { return &s }
	for _, tt := range []struct {
		name string
		edit func(*NewsItem)
		want string // a rule's name, "" for accepted
	}{
		{"a link on the site", func(n *NewsItem) { n.Link = link("/blitz/") }, ""},
		{"an https link", func(n *NewsItem) { n.Link = link("https://example.test/a?b=c") }, ""},
		{"an empty link is none", func(n *NewsItem) { n.Link = link("  ") }, ""},
		{"no title", func(n *NewsItem) { n.Title = "  " }, "news_title_check"},
		{"a title too long", func(n *NewsItem) { n.Title = long }, "news_title_check"},
		{"text too long", func(n *NewsItem) { n.Body = strings.Repeat("a", 2001) }, "news_body_check"},
		{"a script link", func(n *NewsItem) { n.Link = link("javascript:alert(1)") }, "news_link_check"},
		{"an http link", func(n *NewsItem) { n.Link = link("http://example.test/") }, "news_link_check"},
		{"a link with no host", func(n *NewsItem) { n.Link = link("https:///x") }, "news_link_check"},
		{"a link with its text", func(n *NewsItem) { n.Link = link("/blitz/"); n.LinkText = link(" Sign up ") }, ""},
		{"empty link text is none", func(n *NewsItem) { n.Link = link("/blitz/"); n.LinkText = link("  ") }, ""},
		{"link text too long", func(n *NewsItem) { n.Link = link("/blitz/"); n.LinkText = link(long) }, "news_link_text_check"},
		{"link text with no link", func(n *NewsItem) { n.LinkText = link("Sign up") }, "news_link_text_check"},
		{"another audience", func(n *NewsItem) { n.Audience = "everyone" }, "news_audience_check"},
		{"a banner end on a news page item", func(n *NewsItem) { n.Audience = "news_page"; n.BannerUntil = &t0 }, "news_banner_until_check"},
		{"a banner ending before it starts", func(n *NewsItem) { n.BannerUntil = &before }, "news_banner_until_check"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n := newsAt(unique("rule"), "site", t0)
			tt.edit(&n)
			_, err := a.AddNews(context.Background(), n)
			var bad BadNewsError
			switch {
			case tt.want == "" && err != nil:
				t.Errorf("AddNews: %v, want it posted", err)
			case tt.want != "" && (!errors.As(err, &bad) || bad.Rule != newsRules[tt.want]):
				t.Errorf("AddNews = %v, want the rule %s", err, tt.want)
			}
		})
	}
}

func TestASignedInPlayerCountsTheNewsTheyHaveMissedAndKeepsTheBannerTheyClosed(t *testing.T) {
	pool := alone(t) // the count is over every item
	_, a, p, b := playersFixture(t)
	ctx := context.Background()
	l := addSignedIn(t, p.pool, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
	exec(t, pool, "dating the account", "UPDATE accounts SET created_at = $2 WHERE account_id = $1", l.ID, signInAt)
	ids := addNews(t, a, newsAt("before the account", "site", signInAt.Add(-time.Hour)),
		newsAt("one", "players", signInAt.Add(time.Hour)), newsAt("two", "news_page", signInAt.Add(2*time.Hour)),
		newsAt("banner", "site", signInAt.Add(150*time.Minute)), newsAt("not yet", "site", signInAt.Add(10*time.Hour)))
	now := signInAt.Add(3 * time.Hour)
	session := func() Account {
		t.Helper()
		got, err := p.Session(ctx, tokenHash(b.n("token")), now)
		if err != nil {
			t.Fatalf("Session: %v", err)
		}
		return got
	}
	if got := session(); got.UnseenNews != 3 || !got.NewsSeenAt.Equal(signInAt) || got.DismissedBanner != nil {
		t.Errorf("before a visit: unseen %d since %v, closed %v; want 3 since the account was made, none closed",
			got.UnseenNews, got.NewsSeenAt, got.DismissedBanner)
	}
	seen := signInAt.Add(90 * time.Minute)
	if err := p.MarkNewsSeen(ctx, l.ID, seen); err != nil {
		t.Fatalf("MarkNewsSeen: %v", err)
	}
	if got := session(); got.UnseenNews != 2 || !got.NewsSeenAt.Equal(seen) {
		t.Errorf("after a visit: unseen %d since %v; want 2 since %v", got.UnseenNews, got.NewsSeenAt, seen)
	}
	if err := p.DismissBanner(ctx, l.ID, ids[3]); err != nil {
		t.Fatalf("DismissBanner: %v", err)
	}
	if got := session(); got.UnseenNews != 1 || got.DismissedBanner == nil || *got.DismissedBanner != ids[3] {
		t.Errorf("after closing the banner: unseen %d, closed %v; want 1, %d closed", got.UnseenNews, got.DismissedBanner, ids[3])
	}
	if err := p.DismissNews(ctx, l.ID, ids[2]); err != nil {
		t.Fatalf("DismissNews: %v", err)
	}
	if got := session(); got.UnseenNews != 0 {
		t.Errorf("after dismissing the last missed item: unseen %d, want 0", got.UnseenNews)
	}
	if err := p.DismissBanner(ctx, l.ID, ids[4]+1000); !errors.Is(err, ErrNoNews) {
		t.Errorf("DismissBanner(no such item) = %v, want ErrNoNews", err)
	}
}

func TestAdminCountsThePlayersWhoHaveSeenEachItem(t *testing.T) {
	alone(t) // the counts are over every account
	_, a, p, b := playersFixture(t)
	ctx := context.Background()
	one := addSignedIn(t, p.pool, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token-1"))
	two := addSignedIn(t, p.pool, discordID(b.id("100000000000000002"), b.n("player_two"), ""), b.n("token-2"))
	three := addSignedIn(t, p.pool, discordID(b.id("100000000000000003"), b.n("player_three"), ""), b.n("token-3"))
	ids := addNews(t, a, newsAt("page", "news_page", signInAt.Add(time.Hour)), newsAt("banner", "site", signInAt.Add(3*time.Hour)))
	if err := p.MarkNewsSeen(ctx, one.ID, signInAt.Add(2*time.Hour)); err != nil {
		t.Fatalf("MarkNewsSeen: %v", err)
	}
	if err := p.DismissBanner(ctx, two.ID, ids[1]); err != nil {
		t.Fatalf("DismissBanner: %v", err)
	}
	if err := p.DismissNews(ctx, three.ID, ids[0]); err != nil {
		t.Fatalf("DismissNews: %v", err)
	}
	got, err := a.AdminNews(ctx)
	if err != nil {
		t.Fatalf("AdminNews: %v", err)
	}
	seen := map[string]int{}
	for _, n := range got {
		seen[n.Title] = n.Seen
	}
	if seen["page"] != 2 || seen["banner"] != 1 {
		t.Errorf("seen = %v, want page 2 (opened the news page after it, dismissed it), banner 1 (closed it)", seen)
	}
	if err := a.RemoveNews(ctx, ids[1]); err != nil {
		t.Fatalf("RemoveNews: %v", err)
	}
	if l, err := p.Session(ctx, tokenHash(b.n("token-2")), signInAt); err != nil || l.DismissedBanner != nil {
		t.Errorf("after removing the banner they dismissed: %v, %v; want none dismissed", l.DismissedBanner, err)
	}
	for name, err := range map[string]error{
		"RemoveNews": a.RemoveNews(ctx, ids[1]),
		"SetNews":    a.SetNews(ctx, NewsItem{ID: ids[1], Title: "gone", Audience: "news_page", PublishedAt: signInAt}),
	} {
		if !errors.Is(err, ErrNoNews) {
			t.Errorf("%s(a removed item) = %v, want ErrNoNews", name, err)
		}
	}
}

func TestAPlayerDismissesNewsFromTheirAccountPageUntilTheItemIsRemoved(t *testing.T) {
	_, a, p, b := playersFixture(t)
	ctx := context.Background()
	l := addSignedIn(t, p.pool, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
	other := addSignedIn(t, p.pool, discordID(b.id("100000000000000002"), b.n("player_two"), ""), b.n("token-2"))
	ids := addNews(t, a, newsAt(b.n("kept"), "players", signInAt), newsAt(b.n("dismissed"), "site", signInAt))
	for range 2 {
		if err := p.DismissNews(ctx, l.ID, ids[1]); err != nil {
			t.Fatalf("DismissNews: %v", err)
		}
	}
	dismissed := func(account int64) []int64 {
		t.Helper()
		got, err := p.DismissedNews(ctx, account)
		if err != nil {
			t.Fatalf("DismissedNews: %v", err)
		}
		return got
	}
	if got := dismissed(l.ID); !slices.Equal(got, []int64{ids[1]}) {
		t.Errorf("dismissed = %v, want [%d]", got, ids[1])
	}
	if got := dismissed(other.ID); len(got) != 0 {
		t.Errorf("another player's dismissed = %v, want none", got)
	}
	if err := p.DismissNews(ctx, l.ID, ids[1]+1000); !errors.Is(err, ErrNoNews) {
		t.Errorf("DismissNews(no such item) = %v, want ErrNoNews", err)
	}
	if err := a.RemoveNews(ctx, ids[1]); err != nil {
		t.Fatalf("RemoveNews: %v", err)
	}
	if got := dismissed(l.ID); len(got) != 0 {
		t.Errorf("after removing the item: dismissed = %v, want none", got)
	}
}

func TestEveryNewsReaderReturnsAnItemsLinkTextAsLastSaved(t *testing.T) {
	pool := alone(t) // the banner is chosen from every whole-site item
	a, r := NewAdminStore(asAdminLogin(t, pool)), NewRatingsReader(asReader(t, pool))
	t0 := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	link, first, last := "/blitz/", "Sign up", "Join the blitz"
	n := newsAt("linked", "site", t0)
	n.Link, n.LinkText = &link, &first
	n.ID = addNews(t, a, n)[0]
	n.LinkText = &last
	if err := a.SetNews(context.Background(), n); err != nil {
		t.Fatalf("SetNews: %v", err)
	}
	read := map[string]func() ([]NewsItem, error){
		"News": func() ([]NewsItem, error) { return r.News(context.Background(), t0, false) },
		"NewsBanner": func() ([]NewsItem, error) {
			b, _, err := r.NewsBanner(context.Background(), t0)
			return []NewsItem{b}, err
		},
		"AdminNews": func() ([]NewsItem, error) {
			list, err := a.AdminNews(context.Background())
			var out []NewsItem
			for _, x := range list {
				out = append(out, x.NewsItem)
			}
			return out, err
		},
	}
	for name, get := range read {
		t.Run(name, func(t *testing.T) {
			items, err := get()
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			i := slices.IndexFunc(items, func(x NewsItem) bool { return x.ID == n.ID })
			if i < 0 || items[i].LinkText == nil || *items[i].LinkText != last {
				t.Errorf("%s: item %d's link text not %q: %+v", name, n.ID, last, items)
			}
		})
	}
}
