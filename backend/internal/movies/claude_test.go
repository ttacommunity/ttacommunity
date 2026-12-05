package movies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

const inventedClaudeKey = "invented-claude-key-000000000000000000"

var inventedTags = []string{"commentary", "guide", "tournament game", "casual game", "2p", "3p"}

// fakeClaude answers like the Messages API with status and body, keeping each request's headers and JSON.
func fakeClaude(t *testing.T, status int, body string, headers *[]http.Header, requests *[]map[string]any) *Claude {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req map[string]any
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Errorf("the request is not JSON: %v", err)
		}
		if headers != nil {
			*headers = append(*headers, r.Header.Clone())
		}
		if requests != nil {
			*requests = append(*requests, req)
		}
		if r.URL.Path != "/v1/messages" || r.Method != http.MethodPost {
			t.Errorf("asked %s %s, want POST /v1/messages", r.Method, r.URL.Path)
		}
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return NewClaude(nil, srv.URL, inventedClaudeKey)
}

// answer is a Messages API response whose text block holds text, stopped for reason.
func answer(reason, text string) string {
	quoted, _ := json.Marshal(text)
	return fmt.Sprintf(`{"model":"claude-opus-5-5","stop_reason":%q,"content":[{"type":"thinking","thinking":""},{"type":"text","text":%s}]}`, reason, quoted)
}

func inventedVideo() VideoDetails {
	return VideoDetails{
		VideoID: "vid00000001", Channel: "Invented Caster", Title: "Autumn Cup round 3: ann vs bob",
		Description: "Replay code: ABCDEFGHIJ", PublishedAt: time.Date(2026, 11, 14, 14, 17, 33, 0, time.UTC),
	}
}

func TestReadTextAsksClaudeForAReadingInOurTags(t *testing.T) {
	var headers []http.Header
	var requests []map[string]any
	c := fakeClaude(t, http.StatusOK, answer("end_turn", `{"tags":["tournament game","2p"],"share_code":"ABCDEFGHIJ","players":["ann","bob"]}`), &headers, &requests)
	got, err := c.ReadText(context.Background(), inventedVideo(), inventedTags)
	if err != nil {
		t.Fatalf("ReadText: %v", err)
	}
	if !slices.Equal(got.Tags, []string{"tournament game", "2p"}) || got.Code != "ABCDEFGHIJ" || !slices.Equal(got.Players, []string{"ann", "bob"}) {
		t.Errorf("ReadText = %+v, want the tags, code and players Claude answered", got)
	}
	if len(requests) != 1 {
		t.Fatalf("%d requests, want 1", len(requests))
	}
	h, req := headers[0], requests[0]
	if h.Get("x-api-key") != inventedClaudeKey || h.Get("anthropic-version") != "2026-10-21" {
		t.Errorf("headers x-api-key set = %v, anthropic-version = %q, want the key and 2026-10-21", h.Get("x-api-key") != "", h.Get("anthropic-version"))
	}
	if req["model"] != "claude-opus-5-5" {
		t.Errorf("model = %v, want claude-opus-5-5", req["model"])
	}
	for _, removed := range []string{"temperature", "top_p", "top_k"} {
		if _, ok := req[removed]; ok {
			t.Errorf("the request sends %s, which this API version refuses", removed)
		}
	}
	sent, _ := json.Marshal(req)
	for _, want := range []string{"Autumn Cup round 3: ann vs bob", "Replay code: ABCDEFGHIJ", "Invented Caster", "2026-11-14"} {
		if !strings.Contains(string(sent), want) {
			t.Errorf("the request does not carry %q", want)
		}
	}
	format, _ := req["output_config"].(map[string]any)["format"].(map[string]any)
	schema, _ := json.Marshal(format["schema"])
	if format["type"] != "json_schema" || !strings.Contains(string(schema), `"enum":["commentary","guide","tournament game","casual game","2p","3p"]`) {
		t.Errorf("output format = %v with schema %s, want a JSON schema whose tags are the list given", format["type"], schema)
	}
}

func TestReadTextRefusesWhatItCannotUse(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		noRead bool
		says   string
	}{
		{"a tag outside the list", http.StatusOK, answer("end_turn", `{"tags":["tournament game","speedrun"],"share_code":"","players":[]}`), true, "speedrun"},
		{"a refusal", http.StatusOK, answer("refusal", ""), true, "refusal"},
		{"an answer cut off", http.StatusOK, answer("max_tokens", `{"tags":["tournam`), true, "max_tokens"},
		{"an answer that is not JSON", http.StatusOK, answer("end_turn", "I think it is a guide."), true, "not the JSON"},
		{"no text in the answer", http.StatusOK, `{"stop_reason":"end_turn","content":[]}`, true, "no text"},
		{"the API refusing the key", http.StatusUnauthorized, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, false, "HTTP 401 (authentication_error)"},
		{"the API overloaded", 529, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`, false, "HTTP 529 (overloaded_error)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := fakeClaude(t, tt.status, tt.body, nil, nil)
			got, err := c.ReadText(context.Background(), inventedVideo(), inventedTags)
			if err == nil {
				t.Fatalf("ReadText = %+v, want an error", got)
			}
			if errors.Is(err, ErrNoReading) != tt.noRead || !strings.Contains(err.Error(), tt.says) {
				t.Errorf("ReadText: %v (ErrNoReading %v), want ErrNoReading %v and %q", err, errors.Is(err, ErrNoReading), tt.noRead, tt.says)
			}
			if strings.Contains(err.Error(), inventedClaudeKey) {
				t.Errorf("the error carries the key: %v", err)
			}
		})
	}
}

func TestClaudeNeverPrintsItsKey(t *testing.T) {
	c := NewClaude(nil, ClaudeAPI, inventedClaudeKey)
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if got := fmt.Sprintf(format, c); strings.Contains(got, inventedClaudeKey) {
			t.Errorf("Sprintf(%q) = %q, which carries the key", format, got)
		}
	}
}

func TestReadFramesSendsTheFramesAndTakesThePlayersInOrder(t *testing.T) {
	var requests []map[string]any
	c := fakeClaude(t, http.StatusOK, answer("end_turn", `{"players":[" cat ","ann","bob"]}`), nil, &requests)
	got, err := c.ReadFrames(context.Background(), inventedVideo(), [][]byte{[]byte("frame one"), []byte("frame two")})
	if err != nil || !slices.Equal(got, []string{"cat", "ann", "bob"}) {
		t.Fatalf("ReadFrames = %q, %v, want cat, ann, bob in that order", got, err)
	}
	content, _ := requests[0]["messages"].([]any)[0].(map[string]any)["content"].([]any)
	var images []string
	for _, block := range content {
		b := block.(map[string]any)
		if b["type"] == "image" {
			src := b["source"].(map[string]any)
			images = append(images, fmt.Sprintf("%v %v %v", src["type"], src["media_type"], src["data"]))
		}
	}
	if want := []string{"base64 image/jpeg ZnJhbWUgb25l", "base64 image/jpeg ZnJhbWUgdHdv"}; !slices.Equal(images, want) {
		t.Errorf("images sent = %q, want %q", images, want)
	}
	if sent, _ := json.Marshal(content); !strings.Contains(string(sent), "Autumn Cup round 3: ann vs bob") {
		t.Error("the request does not carry the video's title")
	}
}

func TestReadFramesTakesOnlyTwoToFourDifferentPlayers(t *testing.T) {
	tests := []struct {
		name, players string
		want          []string
		noRead        bool
	}{
		{name: "no panel in the frames", players: `[]`},
		{name: "two players", players: `["ann","bob"]`, want: []string{"ann", "bob"}},
		{name: "four players", players: `["ann","bob","cat","dan"]`, want: []string{"ann", "bob", "cat", "dan"}},
		{name: "one player", players: `["ann"]`, noRead: true},
		{name: "five players", players: `["ann","bob","cat","dan","eve"]`, noRead: true},
		{name: "a player twice", players: `["ann","bob","ANN"]`, noRead: true},
		{name: "a blank name", players: `["ann"," "]`, noRead: true},
		{name: "a name too long to be one", players: `["ann","` + strings.Repeat("b", 201) + `"]`, noRead: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := fakeClaude(t, http.StatusOK, answer("end_turn", `{"players":`+tt.players+`}`), nil, nil)
			got, err := c.ReadFrames(context.Background(), inventedVideo(), [][]byte{[]byte("frame")})
			if !slices.Equal(got, tt.want) || errors.Is(err, ErrNoReading) != tt.noRead || (err != nil) != tt.noRead {
				t.Errorf("ReadFrames = %q, %v, want %q and ErrNoReading: %v", got, err, tt.want, tt.noRead)
			}
		})
	}
}
