package main

import (
	"encoding/json"
	"strings"
	"testing"

	"ttacommunity/backend/internal/store"
)

func TestNewsPushPayloadOpensASitePageOrTheNews(t *testing.T) {
	link := func(s string) *string { return &s }
	tests := []struct {
		name string
		link *string
		want string
	}{
		{"no link", nil, "/news/"},
		{"a page of the site", link("/blitz/winter/"), "/blitz/winter/"},
		{"another site", link("https://example.com/post"), "/news/"},
		{"another site without a scheme", link("//example.com/post"), "/news/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got struct{ URL string }
			if err := json.Unmarshal(newsPushPayload(store.NewsPush{ID: 3, Title: "Winter blitz", Body: "Sign-ups open.", Link: tt.link}), &got); err != nil {
				t.Fatalf("payload: %v", err)
			}
			if got.URL != tt.want {
				t.Errorf("url = %q, want %q", got.URL, tt.want)
			}
		})
	}
}

func TestExcerptCutsLongTextAtAWord(t *testing.T) {
	tests := []struct {
		name, text string
		limit      int
		want       string
	}{
		{"short text whole", "Sign-ups open.", 20, "Sign-ups open."},
		{"long text at the last word that fits", "Sign-ups for the winter blitz open today", 20, "Sign-ups for the…"},
		{"lines joined", "Sign-ups\nopen.", 20, "Sign-ups open."},
		{"one long word cut inside it", strings.Repeat("a", 30), 10, strings.Repeat("a", 10) + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := excerpt(tt.text, tt.limit); got != tt.want {
				t.Errorf("excerpt(%q, %d) = %q, want %q", tt.text, tt.limit, got, tt.want)
			}
		})
	}
}
