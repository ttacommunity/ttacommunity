// Game name formatting for scheduled TTA Pulse matches within CGE's 45-character limit.
package pulse

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxGameNameLen is the maximum character length allowed for pulse_matches.game_name.
const MaxGameNameLen = 45

func gameNameModeLabel(mode MatchMode) string {
	switch mode {
	case Match1v1:
		return "2p"
	case Match3p:
		return "3p"
	case Match4p:
		return "4p"
	case Match2v2:
		return "2v2"
	default:
		return string(mode)
	}
}

// FormatGameName builds a match name like "Alice vs Bob Christmas Season 2p #13" from the season's display name,
// capped at MaxGameNameLen runes (CGE's limit). The season, mode and number always stay whole; 1v1 names are cut
// to fit, longest first, while 3p, 4p and 2v2 names appear only when they all fit whole ("Pulse <tag>" otherwise).
func FormatGameName(season string, mode MatchMode, num int, players []SeatedPlayer) string {
	tag := fmt.Sprintf("%s #%d", gameNameModeLabel(mode), num)
	if s := strings.TrimSpace(season); s != "" {
		room := max(MaxGameNameLen-utf8.RuneCountInString(tag)-1, 0)
		tag = strings.TrimSpace(strings.TrimSpace(truncateRunes(s, room)) + " " + tag)
	}

	budget := MaxGameNameLen - utf8.RuneCountInString(tag) - 1
	if body := formatMatchPlayers(mode, players, budget); body != "" {
		return body + " " + tag
	}
	if fallback := "Pulse " + tag; utf8.RuneCountInString(fallback) <= MaxGameNameLen {
		return fallback
	}
	return truncateRunes(tag, MaxGameNameLen)
}

// formatMatchPlayers names the players within budget runes, or returns "" when they do not fit.
func formatMatchPlayers(mode MatchMode, players []SeatedPlayer, budget int) string {
	if budget <= 0 {
		return ""
	}
	var names [][]rune
	var t1, t2 []string
	for _, p := range players {
		r := []rune(strings.TrimSpace(p.Name))
		if len(r) == 0 {
			continue
		}
		names = append(names, r)
		switch p.Team {
		case 1:
			t1 = append(t1, string(r))
		case 2:
			t2 = append(t2, string(r))
		}
	}
	if len(names) == 0 {
		return ""
	}

	var body string
	switch mode {
	case Match1v1:
		render := func() string { return joinRunes(names, " vs ") }
		if !fitNames(names, render, budget) {
			return ""
		}
		return render()
	case Match2v2:
		if len(t1) == 0 || len(t2) == 0 {
			return ""
		}
		body = strings.Join(t1, "&") + " vs " + strings.Join(t2, "&")
	default:
		body = joinRunes(names, " vs ")
	}
	if utf8.RuneCountInString(body) > budget {
		return ""
	}
	return body
}

// fitNames shrinks the longest name slices one rune at a time until render fits within budget runes.
func fitNames(names [][]rune, render func() string, budget int) bool {
	for utf8.RuneCountInString(render()) > budget {
		longest := -1
		for i, n := range names {
			if len(n) > 1 && (longest == -1 || len(n) > len(names[longest])) {
				longest = i
			}
		}
		if longest == -1 {
			return false
		}
		names[longest] = names[longest][:len(names[longest])-1]
	}
	return true
}

func joinRunes(parts [][]rune, sep string) string {
	strs := make([]string, len(parts))
	for i, p := range parts {
		strs[i] = string(p)
	}
	return strings.Join(strs, sep)
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen])
}
