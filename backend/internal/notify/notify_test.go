package notify_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/notify"
	"ttacommunity/backend/internal/store"
)

const admin = "https://admin.example.test"

func blitz(kind, result string) store.Notification {
	return store.Notification{Kind: kind, Slug: "us_open", Series: "US Open", Edition: "2026", Round: 2, A: "Ann", B: "Bob",
		Result: result}
}

// failed is Ann and Bob's game number (0 in a one-game match) of US Open 2026's round 2, failed for failure.
func failed(failure string, number int) store.Notification {
	n := blitz("blitz_game_failed", "")
	n.Game, n.Failure = number, failure
	return n
}

// pact is Ann's pact report on a 1v1 Pulse game, naming accused ("" for no one), with note.
func pact(accused, note string) store.Notification {
	return store.Notification{Kind: "pulse_pact_report", Pact: store.PactNotice{Reporter: "Ann", Accused: accused, Mode: "1v1", Game: "Pulse game", Code: "ABCD12", Note: note}}
}

// text is n as a plain endpoint's embed says it: its heading in bold, then its text.
func text(n store.Notification) string {
	e := notify.Payload(n, store.NotificationEndpoint{}, admin).Embeds[0]
	return "**" + e.Title + "**: " + e.Description
}

func TestText(t *testing.T) {
	gameTwo := blitz("blitz_report", "b")
	gameTwo.Game = 2
	tests := []struct {
		name string
		n    store.Notification
		want string
	}{
		{"a new player linked by their CGE account", store.Notification{Kind: "sign_up", Name: "Dee", SignIns: []string{"cge"}, LinkedHow: "cge"},
			"**New player**: someone signed in with CGE for the first time and was linked by their CGE account to **Dee**. <" + admin + "/#members>"},
		{"a new player linked automatically", store.Notification{Kind: "sign_up", Name: "Dee", SignIns: []string{"discord"}, LinkedHow: "match"},
			"**New player**: someone signed in with Discord for the first time and was linked automatically to **Dee**. <" + admin + "/#members>"},
		{"a new player not linked", store.Notification{Kind: "sign_up", SignIns: []string{"email"}},
			"**New player**: someone signed in with email for the first time and is not linked to a TTA username yet. <" + admin + "/#members>"},
		{"a new player an admin linked before this was sent", store.Notification{Kind: "sign_up", Name: "Dee", SignIns: []string{"google"}, LinkedHow: "approved"},
			"**New player**: someone signed in with Google for the first time and was linked by an admin to **Dee**. <" + admin + "/#members>"},
		{"a new player with several sign-ins", store.Notification{Kind: "sign_up", Name: "Eve", SignIns: []string{"discord", "email", "google"}, LinkedHow: "match"},
			"**New player**: someone signed in with Discord, email and Google for the first time and was linked automatically to **Eve**. <" + admin + "/#members>"},
		{"a game CGE recorded", blitz("blitz_report", "a"),
			"**Blitz result**: US Open 2026, round 2: Ann beat Bob, on CGE. <" + admin + "/blitz/?t=us_open&e=2026>"},
		{"a game of a best of 3", gameTwo,
			"**Blitz result**: US Open 2026, round 2, game 2: Bob beat Ann, on CGE. <" + admin + "/blitz/?t=us_open&e=2026>"},
		{"a draw", blitz("blitz_report", "draw"),
			"**Blitz result**: US Open 2026, round 2: Ann and Bob drew, on CGE. <" + admin + "/blitz/?t=us_open&e=2026>"},
		{"names written as typed, not as markdown or mentions", store.Notification{Kind: "sign_up", Name: "@everyone <@100000000000000001> **x**", SignIns: []string{"email"}, LinkedHow: "match"},
			`**New player**: someone signed in with email for the first time and was linked automatically to **@everyone \<@100000000000000001\> \*\*x\*\***. <` + admin + "/#members>"},
		{"a feed failing, its reason gone by when it is sent", store.Notification{Kind: "feed_failed", FeedKind: "rss", FeedName: "Example news"},
			"**RSS feed failing**: Example news has failed its last 3 reads. <" + admin + "/#notifications>"},
		{"an RSS feed failing", store.Notification{Kind: "feed_failed", FeedKind: "rss", FeedName: "Example *news*", FeedError: "the feed answered 404"},
			`**RSS feed failing**: Example \*news\* has failed its last 3 reads: the feed answered 404. <` + admin + "/#notifications>"},
		{"an RSS feed reading again", store.Notification{Kind: "feed_recovered", FeedKind: "rss", FeedName: "https://news.example.com/feed"},
			`**RSS feed reading again**: https://news.example.com/feed reads again; its new posts are posted. <` + admin + "/#notifications>"},
		{"feedback from a player, quoted", store.Notification{Kind: "feedback", Name: "Ann", Feedback: store.FeedbackNotice{Kind: "feedback", Message: "Love the *new* menu.\nThanks!", Page: "/ratings/"}},
			"**Feedback**: from **Ann** on /ratings/:\n> Love the \\*new\\* menu.\n> Thanks!\n<" + admin + "/#feedback>"},
		{"a problem from a player not linked yet, on no page", store.Notification{Kind: "feedback", Feedback: store.FeedbackNotice{Kind: "problem", Message: "@everyone the page is blank"}},
			"**Problem reported**: from a player not linked to a TTA username yet:\n> @everyone the page is blank\n<" + admin + "/#feedback>"},
		{"a withdrawal on the site from an edition on CGE", store.Notification{Kind: "blitz_withdrawal", Name: "Ann *x*", Slug: "us_open", Series: "US Open", Edition: "2026", CGETournament: 6033},
			`**Blitz withdrawal**: **Ann \*x\*** withdrew from US Open 2026 on the site. If CGE still has them in the tournament, take them out there: <https://account.czechgames.com/tournaments/detail/6033> · <` + admin + "/blitz/?t=us_open&e=2026>"},
		{"a game CGE refused", failed("refused", 2),
			"**Blitz game failed**: US Open 2026, round 2, game 2: Ann v Bob. CGE refused to make it. They start it again by saying they are ready again. <" + admin + "/blitz/?t=us_open&e=2026>"},
		{"a game not made in time", failed("late", 0),
			"**Blitz game failed**: US Open 2026, round 2: Ann v Bob. It was not made on CGE within 5 minutes of its start. They start it again by saying they are ready again. <" + admin + "/blitz/?t=us_open&e=2026>"},
		{"a pact report naming a player", pact("Bob", "We agreed a pact.\nThey *broke* it."),
			"**Pulse pact report**: **Ann** reported **Bob** in the 1v1 game Pulse game (ABCD12):\n> We agreed a pact.\n> They \\*broke\\* it.\n<" + admin + "/#pulse>"},
		{"a pact report naming no one, with no note", pact("", ""),
			"**Pulse pact report**: **Ann** reported a broken pact in the 1v1 game Pulse game (ABCD12).\n<" + admin + "/#pulse>"},
		{"an edition's address escaped", store.Notification{Kind: "blitz_report", Slug: "us_open", Series: "US Open", Edition: "Season 1 & 2", Round: 1, A: "Ann", B: "Bob", Result: "a"},
			"**Blitz result**: US Open Season 1 & 2, round 1: Ann beat Bob, on CGE. <" + admin + "/blitz/?t=us_open&e=Season+1+%26+2>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := text(tt.n); got != tt.want {
				t.Errorf("Text(%+v)\n got = %q\nwant %q", tt.n, got, tt.want)
			}
		})
	}
}

func TestPayloadPutsTheEndpointsPrefixAsTheMessagesText(t *testing.T) {
	n := store.Notification{Kind: "sign_up", Name: "Eve", SignIns: []string{"discord"}, LinkedHow: "match"}
	for _, tt := range []struct{ prefix, want string }{{"", ""}, {"[dev]", `\[dev\]`}} {
		e := store.NotificationEndpoint{Prefix: tt.prefix}
		if got := notify.Payload(n, e, admin).Content; got != tt.want {
			t.Errorf("Payload with prefix %q: text = %q, want %q", tt.prefix, got, tt.want)
		}
		if got := notify.TestPayload(e).Content; got != tt.want {
			t.Errorf("TestPayload with prefix %q: text = %q, want %q", tt.prefix, got, tt.want)
		}
	}
}

// discord is a stub Discord webhook answering status, recording the body it was sent.
func discord(t *testing.T, status int, got *map[string]any) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("request = %s %s, want POST of application/json", r.Method, r.Header.Get("Content-Type"))
		}
		if err := json.Unmarshal(body, got); err != nil {
			t.Errorf("body %q is not JSON: %v", body, err)
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(s.Close)
	return s
}

func TestPostSendsTheMessageWithNoMentionsAllowed(t *testing.T) {
	var got map[string]any
	s := discord(t, http.StatusNoContent, &got)
	if err := notify.NewDiscord(s.Client()).Send(context.Background(), s.URL+"/api/webhooks/1/token", notify.WebhookMessage{Content: "hello @everyone"}); err != nil {
		t.Fatalf("Post: %v", err)
	}
	if got["content"] != "hello @everyone" {
		t.Errorf("content = %v, want the message", got["content"])
	}
	mentions, _ := json.Marshal(got["allowed_mentions"])
	if string(mentions) != `{"parse":[]}` {
		t.Errorf("allowed_mentions = %s, want {\"parse\":[]}", mentions)
	}
}

func TestPostCutsAMessageToDiscordsLimit(t *testing.T) {
	var got map[string]any
	s := discord(t, http.StatusNoContent, &got)
	if err := notify.NewDiscord(s.Client()).Send(context.Background(), s.URL, notify.WebhookMessage{Content: strings.Repeat("é", 2500)}); err != nil {
		t.Fatalf("Post: %v", err)
	}
	if n := len([]rune(got["content"].(string))); n != 2000 {
		t.Errorf("content is %d characters, want 2000", n)
	}
}

func TestPostFailsWithoutSayingTheURL(t *testing.T) {
	refusing := func(status int) string {
		var got map[string]any
		return discord(t, status, &got).URL + "/api/webhooks/1/secret-token"
	}
	tests := []struct {
		name, url  string
		wantStatus int
	}{
		{"a webhook that is gone", refusing(http.StatusNotFound), http.StatusNotFound},
		{"Discord failing", refusing(http.StatusInternalServerError), http.StatusInternalServerError},
		{"nothing listening", "http://127.0.0.1:1/api/webhooks/1/secret-token", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := notify.NewDiscord(&http.Client{Timeout: 5 * time.Second}).Send(context.Background(), tt.url, notify.WebhookMessage{Content: "hello"})
			if err == nil {
				t.Fatal("Post: nil, want an error")
			}
			if strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), "127.0.0.1") {
				t.Errorf("error %q holds the URL", err)
			}
			var refused *notify.RefusedError
			if got := errors.As(err, &refused); got != (tt.wantStatus != 0) || (got && refused.Status != tt.wantStatus) {
				t.Errorf("error = %v, want a RefusedError of status %d only when Discord answered", err, tt.wantStatus)
			}
		})
	}
}

func urlOf(i *notify.EmbedImage) string {
	if i == nil {
		return ""
	}
	return i.URL
}

func TestOtherNotificationsAreEmbedsHeadedByWhatTheyAre(t *testing.T) {
	e := store.NotificationEndpoint{Look: store.EmbedLook{Colour: "#123abc"}}
	for _, tt := range []struct {
		n                  store.Notification
		title, description string
	}{
		{store.Notification{Kind: "sign_up", Name: "Eve", SignIns: []string{"discord"}, LinkedHow: "match"},
			"New player", "someone signed in with Discord for the first time and was linked automatically to **Eve**. <" + admin + "/#members>"},
		{store.Notification{Kind: "feed_failed", FeedKind: "rss", FeedName: "Example news", FeedError: "the feed answered 403"},
			"RSS feed failing", "Example news has failed its last 3 reads: the feed answered 403. <" + admin + "/#notifications>"},
	} {
		n := tt.n
		p := notify.Payload(n, e, admin)
		if len(p.Embeds) != 1 {
			t.Fatalf("%s: payload = %+v, want one embed", n.Kind, p)
		}
		got := p.Embeds[0]
		if got.Title != tt.title || got.Description != tt.description || got.Color != 0x123abc {
			t.Errorf("%s: embed = %q / %q in %x, want %q / %q in the endpoint's colour", n.Kind, got.Title, got.Description, got.Color, tt.title, tt.description)
		}
	}
	if got := notify.TestPayload(e).Embeds[0]; got.Description != notify.TestText || got.Color != 0x123abc {
		t.Errorf("test embed = %q in %x, want TestText in the endpoint's colour", got.Description, got.Color)
	}
}

func TestSendPostsEmbedsWithNoMentionsAllowed(t *testing.T) {
	var got map[string]any
	s := discord(t, http.StatusNoContent, &got)
	p := notify.Payload(rssItem("A *bold* claim", ""), store.NotificationEndpoint{}, admin)
	if err := notify.NewDiscord(s.Client()).Send(context.Background(), s.URL, p); err != nil {
		t.Fatalf("Send: %v", err)
	}
	embeds, _ := got["embeds"].([]any)
	if len(embeds) != 1 || embeds[0].(map[string]any)["title"] != `A \*bold\* claim` {
		t.Errorf("embeds = %v, want the post's", got["embeds"])
	}
	if _, ok := got["content"]; ok {
		t.Errorf("content = %v, want none sent", got["content"])
	}
	if mentions, _ := json.Marshal(got["allowed_mentions"]); string(mentions) != `{"parse":[]}` {
		t.Errorf("allowed_mentions = %s, want {\"parse\":[]}", mentions)
	}
}

func TestAnEndpointsNameAvatarForumAndRoleShapeEveryMessage(t *testing.T) {
	e := store.NotificationEndpoint{Prefix: "[dev]", Username: "TTA News", AvatarURL: "https://example.com/a.png", Forum: true, RoleID: "100000000000000002"}
	tests := []struct {
		name, wantThread string
		p                notify.WebhookMessage
	}{
		{"a feed item", "A *bold* claim", notify.Payload(rssItem("A *bold* claim", ""), e, admin)},
		{"a new player", "New player", notify.Payload(store.Notification{Kind: "sign_up", Name: "Eve", SignIns: []string{"discord"}, LinkedHow: "match"}, e, admin)},
		{"a test", "Test from ttacommunity admin", notify.TestPayload(e)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.p
			if p.Username != "TTA News" || p.AvatarURL != "https://example.com/a.png" || p.ThreadName != tt.wantThread {
				t.Errorf("name, avatar, thread = %q, %q, %q; want the endpoint's, thread %q", p.Username, p.AvatarURL, p.ThreadName, tt.wantThread)
			}
			if !strings.HasPrefix(p.Content, `\[dev\] <@&100000000000000002>`) || !slices.Equal(p.Roles, []string{"100000000000000002"}) {
				t.Errorf("content = %q, roles = %v; want the prefix, then the role pinged and allowed", p.Content, p.Roles)
			}
		})
	}
	plain := notify.Payload(rssItem("A title", ""), store.NotificationEndpoint{}, admin)
	if plain.ThreadName != "" || plain.Username != "" || len(plain.Roles) != 0 {
		t.Errorf("a plain endpoint's payload = %+v, want no thread, name or role", plain)
	}
}

func TestSendAllowsOnlyTheRoleItPings(t *testing.T) {
	var got map[string]any
	s := discord(t, http.StatusNoContent, &got)
	p := notify.WebhookMessage{Content: "<@&100000000000000002> hi @everyone", Roles: []string{"100000000000000002"}, ThreadName: "Hi", Username: "TTA"}
	if err := notify.NewDiscord(s.Client()).Send(context.Background(), s.URL, p); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if mentions, _ := json.Marshal(got["allowed_mentions"]); string(mentions) != `{"parse":[],"roles":["100000000000000002"]}` {
		t.Errorf("allowed_mentions = %s, want only that role", mentions)
	}
	if got["thread_name"] != "Hi" || got["username"] != "TTA" {
		t.Errorf("thread_name, username = %v, %v; want Hi, TTA", got["thread_name"], got["username"])
	}
}

func TestAForumPostPutsItsTextOnTheCard(t *testing.T) {
	forum := store.NotificationEndpoint{Forum: true, Prefix: "[dev]", Look: store.DefaultLook}
	tests := []struct {
		name        string
		look        store.EmbedLook
		wantContent string
	}{
		{"its text", store.DefaultLook, `\[dev\] Hello`},
		{"no text shown", store.EmbedLook{Colour: "#ff4500", Text: "none", Image: true}, `\[dev\]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := forum
			e.Look = tt.look
			n := rssItem("A title", "")
			n.RSS.Item.Summary = "Hello"
			p := notify.Payload(n, e, admin)
			if p.Content != tt.wantContent || p.Embeds[0].Description != "" {
				t.Errorf("text = %q, embed text = %q; want %q on the card and none in the embed", p.Content, p.Embeds[0].Description, tt.wantContent)
			}
		})
	}
	n := store.Notification{Kind: "sign_up", Name: "Eve", SignIns: []string{"discord"}, LinkedHow: "match"}
	p := notify.Payload(n, forum, admin)
	if !strings.HasPrefix(p.Content, `\[dev\] someone signed in`) || p.Embeds[0].Description != "" || p.Embeds[0].Title != "New player" {
		t.Errorf("a forum's new player = %q with embed %+v, want its body on the card and its heading in the embed", p.Content, p.Embeds[0])
	}
}

func TestAForumPostsLongTextIsCutAtAWordWithinDiscordsLimit(t *testing.T) {
	n := rssItem("A title", "")
	n.RSS.Item.Summary = strings.Repeat("word ", 700)
	e := store.NotificationEndpoint{Forum: true, Prefix: "[dev]", RoleID: "100000000000000002", Look: store.DefaultLook}
	p := notify.Payload(n, e, admin)
	if got := []rune(p.Content); len(got) > 2000 || !strings.HasSuffix(p.Content, "word…") || !strings.HasPrefix(p.Content, `\[dev\] <@&100000000000000002> word`) {
		t.Errorf("text is %d characters ending %q, want at most 2000, the prefix and ping first, cut at a word", len(got), string(got[len(got)-8:]))
	}
}

func rssItem(title, image string) store.Notification {
	return store.Notification{Kind: "rss_item", FeedID: 5, RSS: store.RSSNotice{Feed: "Example news", Item: store.RSSItem{
		ItemID: "item-1", Title: title, URL: "https://news.example.com/1", Summary: `A long summary of the news, \*escaped\* already`,
		ImageURL: image, PublishedAt: time.Date(2026, 11, 18, 1, 0, 0, 0, time.UTC),
	}}}
}

func TestAnRSSItemIsACardHeadedByItsFeedInItsEndpointsLook(t *testing.T) {
	const image = "https://cdn.example.com/a.jpg"
	for _, tt := range []struct {
		name      string
		look      store.EmbedLook
		wantText  string
		wantImage string
	}{
		{"all of it", store.EmbedLook{Colour: "#123abc", Text: "full", Image: true}, `A long summary of the news, \*escaped\* already`, image},
		{"its start", store.EmbedLook{Colour: "#123abc", Text: "short", Image: true}, `A long summary of the news, \*escaped\* already`, image},
		{"no text or image", store.EmbedLook{Colour: "#123abc", Text: "none"}, "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := notify.Payload(rssItem("A *bold* title", image), store.NotificationEndpoint{Look: tt.look}, admin)
			if len(p.Embeds) != 1 {
				t.Fatalf("payload = %+v, want one embed", p)
			}
			e := p.Embeds[0]
			if e.Author == nil || e.Author.Name != "New on Example news" || e.Title != `A \*bold\* title` || e.URL != "https://news.example.com/1" || e.Color != 0x123abc {
				t.Errorf("embed = %+v, want headed New on Example news, the title escaped, linking the item, in the endpoint's colour", e)
			}
			if e.Description != tt.wantText || urlOf(e.Image) != tt.wantImage {
				t.Errorf("text, image = %q, %q; want %q, %q", e.Description, urlOf(e.Image), tt.wantText, tt.wantImage)
			}
		})
	}
}

func TestAnRSSItemInAForumOpensAThreadByItsTitleOrElseItsFeed(t *testing.T) {
	forum := store.NotificationEndpoint{Forum: true, Look: store.DefaultLook}
	for _, tt := range []struct{ title, want string }{
		{"A title", "A title"},
		{"", "Example news"},
	} {
		p := notify.Payload(rssItem(tt.title, "https://cdn.example.com/a.jpg"), forum, admin)
		if p.ThreadName != tt.want || urlOf(p.Embeds[0].Image) != "https://cdn.example.com/a.jpg" {
			t.Errorf("title %q: thread %q, image %v; want thread %q and the image in the embed", tt.title, p.ThreadName, p.Embeds[0].Image, tt.want)
		}
	}
}

func TestALongFeedbackIsCutToDiscordsLimitKeepingItsLink(t *testing.T) {
	n := store.Notification{Kind: "feedback", Name: "Ann", Feedback: store.FeedbackNotice{Kind: "feedback", Message: strings.Repeat("a\n", 999) + "a", Page: "/" + strings.Repeat("p", 299)}}
	got := notify.Payload(n, store.NotificationEndpoint{}, admin).Embeds[0].Description
	if len([]rune(got)) > 4096 || !strings.HasSuffix(got, "<"+admin+"/#feedback>") {
		t.Errorf("description of %d characters ends %q, want at most 4096 ending with the Feedback tab's link", len([]rune(got)), got[len(got)-40:])
	}
}
