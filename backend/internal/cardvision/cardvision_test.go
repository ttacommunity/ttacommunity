package cardvision

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
