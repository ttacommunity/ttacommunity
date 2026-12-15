// TTA-themed 2v2 team name generator and custom team name validator (charset, length, profanity).
package pulse

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	TeamNameMinLen = 3
	TeamNameMaxLen = 32
)

var ttaAdjectives = []string{
	"Ancient", "Golden", "Iron", "Bold", "Fierce", "Monumental",
	"Peaceful", "Tactical", "Despotic", "Mighty", "Cunning", "Radiant",
	"Imperial", "Sovereign", "Glorious", "Resilient", "Steadfast", "Daring",
}

var ttaFlavors = []string{
	"Bronze", "Baroque", "Industrial", "Atomic", "Tundra", "Cathedral",
	"Colonial", "Civic", "Library", "Hanging", "Urban", "Apostolic",
	"Military", "Cultural", "Wonder", "Marble", "Classical", "Ironclad",
}

var ttaNouns = []string{
	"Knights", "Alchemists", "Legions", "Pioneers", "Riflemen", "Architects",
	"Aviators", "Tribunes", "Engineers", "Senators", "Conquerors", "Monks",
	"Cannons", "Scholars", "Builders", "Navigators", "Artisans", "Sages",
}

// GenerateTeamName produces a 3-word TTA-themed team name using rng.
func GenerateTeamName(rng *rand.Rand) string {
	if rng == nil {
		rng = rand.New(rand.NewPCG(1, 1))
	}
	a := ttaAdjectives[rng.IntN(len(ttaAdjectives))]
	f := ttaFlavors[rng.IntN(len(ttaFlavors))]
	n := ttaNouns[rng.IntN(len(ttaNouns))]
	return a + " " + f + " " + n
}

// GenerateUniqueTeamName picks a TTA-themed team name not present in takenLower (lowercased keys).
func GenerateUniqueTeamName(takenLower map[string]bool, rng *rand.Rand) string {
	if rng == nil {
		rng = rand.New(rand.NewPCG(1, 1))
	}
	for i := 0; i < 64; i++ {
		cand := GenerateTeamName(rng)
		if !takenLower[strings.ToLower(cand)] {
			return cand
		}
	}
	for suffix := 2; suffix < 10000; suffix++ {
		cand := fmt.Sprintf("%s %d", GenerateTeamName(rng), suffix)
		if utf8.RuneCountInString(cand) <= TeamNameMaxLen && !takenLower[strings.ToLower(cand)] {
			return cand
		}
	}
	return GenerateTeamName(rng)
}

// blockedSubstrings are unambiguous profanity/slur stems checked against normalized tokens.
var blockedSubstrings = []string{
	"fuck", "fuk", "shit", "bitch", "cunt", "dickhead", "asshole", "arsehole",
	"bastard", "wanker", "nigger", "nigga", "faggot", "retard", "whore", "slut",
	"motherfuck", "bullshit", "dipshit", "jackass", "dumbass", "pussy", "cocksuck",
	"scheiss", "scheisse", "arschloch", "fotze", "hurensohn", "wichser", "nazi", "hitler",
}

// blockedExactWords are shorter profanity words matched only as whole words (avoiding false positives like "Classic" or "Titans").
var blockedExactWords = map[string]bool{
	"ass": true, "cock": true, "dick": true, "fag": true, "piss": true,
	"tit": true, "tits": true, "twat": true, "cum": true, "porn": true,
	"kys": true, "hure": true, "fick": true,
}

// ValidateTeamName normalizes spacing and checks length (3..32), allowed characters,
// URL rejection, and profanity/slur filtering.
func ValidateTeamName(raw string) (string, error) {
	cleaned := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	n := utf8.RuneCountInString(cleaned)
	if n < TeamNameMinLen || n > TeamNameMaxLen {
		return "", fmt.Errorf("team name must be between %d and %d characters", TeamNameMinLen, TeamNameMaxLen)
	}
	hasLetter := false
	for _, r := range cleaned {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsDigit(r), r == ' ', r == '-', r == '\'', r == '&':
		default:
			return "", fmt.Errorf("team name may only use letters, numbers, spaces, hyphens, apostrophes, or &")
		}
	}
	if !hasLetter {
		return "", fmt.Errorf("team name must contain at least one letter")
	}
	low := strings.ToLower(cleaned)
	if strings.Contains(low, "http") || strings.Contains(low, "www") || strings.Contains(low, "discordgg") {
		return "", fmt.Errorf("team name cannot contain links")
	}
	// Check each word and the joined alphanumeric form (with leetspeak normalization).
	words := strings.Fields(low)
	var joined strings.Builder
	for _, w := range words {
		nw := normalizeLeet(w)
		if blockedExactWords[nw] {
			return "", fmt.Errorf("team name contains disallowed language")
		}
		for _, bad := range blockedSubstrings {
			if strings.Contains(nw, bad) {
				return "", fmt.Errorf("team name contains disallowed language")
			}
		}
		joined.WriteString(nw)
	}
	compact := joined.String()
	for _, bad := range blockedSubstrings {
		if strings.Contains(compact, bad) {
			return "", fmt.Errorf("team name contains disallowed language")
		}
	}
	return cleaned, nil
}

func normalizeLeet(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '0':
			b.WriteByte('o')
		case '1', '!':
			b.WriteByte('i')
		case '3':
			b.WriteByte('e')
		case '4', '@':
			b.WriteByte('a')
		case '5', '$':
			b.WriteByte('s')
		case '7':
			b.WriteByte('t')
		default:
			if unicode.IsLetter(r) {
				b.WriteRune(unicode.ToLower(r))
			}
		}
	}
	return b.String()
}
