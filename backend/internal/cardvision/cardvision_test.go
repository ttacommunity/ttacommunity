package cardvision

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ttacommunity/backend/internal/ttacards"
)

func TestParserRedactsSecretAndChecksConfig(t *testing.T) {
	p := New("secret-gemini-key", "")
	if strings.Contains(p.String(), "secret-gemini-key") {
		t.Fatalf("String() leaked key: %s", p.String())
	}
	unconfigured := New("", "")
	_, err := unconfigured.ParseScreenshot(context.Background(), "", "image/png", []byte{1, 2, 3}, nil)
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}

func TestParseScreenshotCallsGeminiAndNormalizes(t *testing.T) {
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-goog-api-key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates": [{
				"content": {
					"parts": [{
						"text": "{\"seats\":[{\"seat\":1,\"leaders\":[\"nelson_mandela\",\"moses\",\"bogus\"],\"wonders\":[\"pyramids\",\"pyramids\"]}]}"
					}]
				}
			}]
		}`))
	}))
	defer srv.Close()

	p := New("test-key", "gemini-2.5-flash")
	p.baseURL = srv.URL
	got, err := p.ParseScreenshot(context.Background(), "", "image/png", []byte("pngbytes"), []SeatPlayer{
		{Seat: 1, Player: "DANeo"},
		{Seat: 2, Player: "Archangel"},
	})
	if err != nil {
		t.Fatalf("ParseScreenshot: %v", err)
	}
	if gotKey != "test-key" {
		t.Fatalf("x-goog-api-key = %q, want test-key", gotKey)
	}
	b, _ := json.Marshal(got)
	want := `[{"Seat":1,"Leaders":["moses","nelson_mandela"],"Wonders":["pyramids"]},{"Seat":2,"Leaders":[],"Wonders":[]}]`
	if string(b) != want {
		t.Fatalf("got %s, want %s", b, want)
	}
}

func TestParseScreenshotSkipsThoughtPartsAndFences(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates": [{
				"content": {
					"parts": [
						{"thought": true, "text": "Let me inspect the portraits carefully..."},
						{"text": "` + "```json\\n" + `{\"seats\":[{\"seat\":1,\"leaders\":[\"cleopatra\"],\"wonders\":[\"stonehenge\"]}]}` + "\\n```" + `"}
					]
				}
			}]
		}`))
	}))
	defer srv.Close()

	p := New("test-key", "")
	p.baseURL = srv.URL
	got, err := p.ParseScreenshot(context.Background(), "", "image/png", []byte("pngbytes"), []SeatPlayer{
		{Seat: 1, Player: "DANeo"},
	})
	if err != nil {
		t.Fatalf("ParseScreenshot: %v", err)
	}
	b, _ := json.Marshal(got)
	want := `[{"Seat":1,"Leaders":["cleopatra"],"Wonders":["stonehenge"]}]`
	if string(b) != want {
		t.Fatalf("got %s, want %s", b, want)
	}
}

func TestParseScreenshotSurfacesUpstreamErrorsAndTimeouts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"API key not valid."}}`))
	}))
	defer srv.Close()

	p := New("bad-key", "")
	p.baseURL = srv.URL
	_, err := p.ParseScreenshot(context.Background(), "", "image/png", []byte("pngbytes"), []SeatPlayer{
		{Seat: 1, Player: "DANeo"},
	})
	var upErr *UpstreamError
	if !errors.As(err, &upErr) || upErr.Status != http.StatusBadRequest || !strings.Contains(upErr.Message, "API key not valid") {
		t.Fatalf("got err = %v, want 400 UpstreamError", err)
	}

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	_, err = p.ParseScreenshot(ctx, "", "image/png", []byte("pngbytes"), []SeatPlayer{
		{Seat: 1, Player: "DANeo"},
	})
	if !errors.As(err, &upErr) || upErr.Status != http.StatusGatewayTimeout {
		t.Fatalf("got err = %v, want 504 UpstreamError", err)
	}
}

func TestParseScreenshotFallsBackOn503(t *testing.T) {
	var tried []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tried = append(tried, r.URL.Path)
		if len(tried) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"message":"high demand"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"candidates": [{
				"content": {
					"parts": [{"text": "{\"seats\":[{\"seat\":1,\"leaders\":[\"homer\"],\"wonders\":[]}]}"}]
				}
			}]
		}`))
	}))
	defer srv.Close()

	p := New("test-key", "")
	p.baseURL = srv.URL
	got, err := p.ParseScreenshot(context.Background(), "", "image/png", []byte("pngbytes"), []SeatPlayer{
		{Seat: 1, Player: "DANeo"},
	})
	if err != nil {
		t.Fatalf("ParseScreenshot with 503 fallback: %v", err)
	}
	if len(tried) != 2 || !strings.Contains(tried[0], "gemini-3.5-flash-lite") || !strings.Contains(tried[1], "gemini-3.6-flash") {
		t.Fatalf("tried models = %v, want flash-lite then 3.6-flash", tried)
	}
	if len(got) != 1 || len(got[0].Leaders) != 1 || got[0].Leaders[0] != "homer" {
		t.Fatalf("got = %+v, want [homer]", got)
	}
}

func TestBakedSpritesComplete80Cards(t *testing.T) {
	l, w := CountLearnedSprites(nil)
	if l != 48 || w != 32 {
		t.Fatalf("CountLearnedSprites = (%d, %d), want (48, 32)", l, w)
	}
	for _, sp := range loadBakedSprites() {
		c, ok := ttacards.Lookup(sp.CardID)
		if !ok || string(c.Kind) != sp.Kind || string(c.Age) != sp.Age {
			t.Fatalf("invalid baked sprite metadata: %+v", sp)
		}
	}
}

func TestTheServersKeyStandsInOnlyWhereAllowed(t *testing.T) {
	for _, tc := range []struct {
		name      string
		ownKey    string
		serverKey bool
		wantKey   string
		wantErr   error
	}{
		{name: "an admin with no key of their own", serverKey: true, wantKey: "server-key"},
		{name: "a player with no key of their own", wantErr: ErrNeedsOwnKey},
		{name: "a player with their own key", ownKey: "own-key", wantKey: "own-key"},
		{name: "an admin with their own key", ownKey: "own-key", serverKey: true, wantKey: "own-key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotKey string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotKey = r.Header.Get("x-goog-api-key")
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"seats\":[]}"}]}}]}`))
			}))
			defer srv.Close()
			p := New("server-key", "")
			p.baseURL = srv.URL
			_, err := p.ParseScreenshotWithSprites(context.Background(), tc.ownKey, tc.serverKey, "image/png", []byte("not a screenshot"), nil, nil)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if gotKey != tc.wantKey {
				t.Errorf("Gemini was called with key %q, want %q", gotKey, tc.wantKey)
			}
		})
	}
}
