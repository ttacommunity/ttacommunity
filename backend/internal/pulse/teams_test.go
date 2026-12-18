// Tests for TTA-themed 2v2 team name generation and custom team name validation.
package pulse

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func TestGenerateUniqueTeamName(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	taken := make(map[string]bool)
	for i := 0; i < 50; i++ {
		name := GenerateUniqueTeamName(taken, rng)
		if _, err := ValidateTeamName(name); err != nil {
			t.Fatalf("generated name %q failed validation: %v", name, err)
		}
		if len(strings.Fields(name)) < 3 {
			t.Errorf("generated name %q should have at least 3 words", name)
		}
		low := strings.ToLower(name)
		if taken[low] {
			t.Fatalf("duplicate generated name %q", name)
		}
		taken[low] = true
	}
}

func TestValidateTeamName(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "clean TTA name", input: "  Enlightened   Bronze Knights ", want: "Enlightened Bronze Knights"},
		{name: "punctuation allowed", input: "Caesar's Iron-Fist & Co", want: "Caesar's Iron-Fist & Co"},
		{name: "normal word containing ass substring", input: "Classic Titans Arsenal", want: "Classic Titans Arsenal"},
		{name: "too short", input: "AB", wantErr: true},
		{name: "too long", input: strings.Repeat("A", 33), wantErr: true},
		{name: "no letters", input: "12345", wantErr: true},
		{name: "bad characters", input: "Team <script>", wantErr: true},
		{name: "url rejected", input: "Visit https example", wantErr: true},
		{name: "profanity blocked", input: "The Shitshow", wantErr: true},
		{name: "spaced profanity blocked", input: "F u c k Knights", wantErr: true},
		{name: "leetspeak profanity blocked", input: "B1tch Slayers", wantErr: true},
		{name: "exact short profanity blocked", input: "Big Ass Team", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateTeamName(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Errorf("ValidateTeamName(%q) = %q, want error", tc.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateTeamName(%q) unexpected err: %v", tc.input, err)
			}
			if got != tc.want {
				t.Errorf("ValidateTeamName(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
