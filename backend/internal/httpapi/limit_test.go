package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestLimiterAllowsSoManyAKeyInEachWindow(t *testing.T) {
	start := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	l := newLimiter(2, time.Minute)
	steps := []struct {
		name string
		key  string
		at   time.Duration
		want bool
	}{
		{"the first", "a", 0, true},
		{"the second", "a", 10 * time.Second, true},
		{"one too many", "a", 20 * time.Second, false},
		{"another key meanwhile", "b", 20 * time.Second, true},
		{"still within the window", "a", 59 * time.Second, false},
		{"once the window has passed", "a", 60 * time.Second, true},
	}
	for _, s := range steps {
		if got := l.allow(s.key, start.Add(s.at)); got != s.want {
			t.Errorf("%s: allow(%q) after %v = %v, want %v", s.name, s.key, s.at, got, s.want)
		}
	}
}

func TestLimiterForgetsKeysWhoseWindowHasPassed(t *testing.T) {
	start := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	l := newLimiter(1, time.Minute)
	for i := range 5000 {
		l.allow(fmt.Sprint(i), start)
	}
	l.allow("later", start.Add(2*time.Minute))
	if n := len(l.seen); n != 1 {
		t.Errorf("keys kept after their windows passed = %d, want 1", n)
	}
}

// callbacks sends n replays of a CGE callback with a code CGE refuses to one api, each from the address ip(i), and
// returns where each went and how many times CGE was asked.
func callbacks(t *testing.T, n int, ip func(i int) string) ([]string, int) {
	t.Helper()
	f := newFakeSignIns()
	mux := NewMux(&fakeRatings{}, nil, f, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), &recordedRequests{}, stepClock(time.Millisecond))
	do := func(path, from string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("CF-Connecting-IP", from)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	started := do("/v1/auth/cge", "192.0.2.1")
	to, err := url.Parse(started.Header().Get("Location"))
	flow := cookieNamed(started, flowCookie)
	if err != nil || flow == nil {
		t.Fatalf("starting with CGE = %d to %q, want a flow cookie", started.Code, started.Header().Get("Location"))
	}
	var went []string
	for i := range n {
		rec := do("/v1/auth/cge/callback?code=bad-code&state="+url.QueryEscape(to.Query().Get("state")), ip(i), &http.Cookie{Name: flowCookie, Value: flow.Value})
		back, _ := url.Parse(rec.Header().Get("Location"))
		went = append(went, back.Query().Get("signin"))
	}
	return went, f.cgeAsked
}

func TestOneVisitorReplayingACallbackStopsReachingTheProvider(t *testing.T) {
	went, asked := callbacks(t, exchangesPerVisitor+2, func(int) string { return "192.0.2.7" })
	for i, got := range went {
		want := "failed"
		if i >= exchangesPerVisitor {
			want = "busy"
		}
		if got != want {
			t.Errorf("callback %d ended signin=%q, want %q", i+1, got, want)
		}
	}
	if asked != exchangesPerVisitor {
		t.Errorf("CGE was asked %d times, want %d: the visitor's limit", asked, exchangesPerVisitor)
	}
}

func TestManyVisitorsTogetherStayUnderCGEsOwnLimit(t *testing.T) {
	went, asked := callbacks(t, cgeExchangesPerMinute+3, func(i int) string { return fmt.Sprintf("198.51.100.%d", i) })
	if last := went[len(went)-1]; last != "busy" {
		t.Errorf("the callback past CGE's limit ended signin=%q, want busy", last)
	}
	if asked != cgeExchangesPerMinute {
		t.Errorf("CGE was asked %d times, want %d: the cap on exchanges", asked, cgeExchangesPerMinute)
	}
}
