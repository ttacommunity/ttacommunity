package main

import "testing"

func TestGameScreenshotsAreNeverReadWithTheMoviesKey(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"only the Movies key is set", map[string]string{"GEMINI_API_KEY": "invented-movies-key"}, ""},
		{"both are set", map[string]string{"GEMINI_API_KEY": "invented-movies-key", "CARDS_GEMINI_API_KEY": "invented-cards-key"}, "invented-cards-key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if key, _ := cardsGemini(func(name string) string { return tt.env[name] }); key != tt.want {
				t.Errorf("key = %q, want %q", key, tt.want)
			}
		})
	}
}
