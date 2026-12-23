// Game name formatting for scheduled TTA Pulse matches within the 45-character limit.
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
		return "2on2"
	default:
		return string(mode)
	}
}

// FormatGameName builds a match name like "Alice vs Bob S1-2p-#13" (or "Alice&Bob vs Carol&Dave S1-2on2-#13")
// capped at MaxGameNameLen runes. Longer player names are shortened from the longest first so the tag always fits.
func FormatGameName(seasonSlug string, mode MatchMode, num int, players []SeatedPlayer) string {
	label := gameNameModeLabel(mode)
	season := strings.ToUpper(strings.TrimSpace(seasonSlug))
	tag := fmt.Sprintf("%s-#%d", label, num)
	if season != "" {
		tag = fmt.Sprintf("%s-%s-#%d", season, label, num)
	}

	budget := MaxGameNameLen - utf8.RuneCountInString(tag) - 1
	if budget <= 0 {
		return truncateRunes(tag, MaxGameNameLen)
	}

	if body := formatMatchPlayers(mode, players, budget); body != "" {
		return body + " " + tag
	}
	fallback := fmt.Sprintf("Pulse %s %s", label, tag)
	if utf8.RuneCountInString(fallback) <= MaxGameNameLen {
		return fallback
	}
	return truncateRunes(tag, MaxGameNameLen)
}

func formatMatchPlayers(mode MatchMode, players []SeatedPlayer, budget int) string {
	if mode == Match2v2 {
		var t1, t2 [][]rune
		for _, p := range players {
			r := []rune(strings.TrimSpace(p.Name))
			if len(r) == 0 {
				continue
			}
			switch p.Team {
			case 1:
				t1 = append(t1, r)
			case 2:
				t2 = append(t2, r)
			}
		}
		if len(t1) > 0 && len(t2) > 0 {
			all := append(append([][]rune(nil), t1...), t2...)
			split := len(t1)
			render := func() string {
				return joinRunes(all[:split], "&") + " vs " + joinRunes(all[split:], "&")
			}
			if fitNames(all, render, budget) {
				return render()
			}
			return ""
		}
	}

	var names [][]rune
	for _, p := range players {
		if r := []rune(strings.TrimSpace(p.Name)); len(r) > 0 {
			names = append(names, r)
		}
	}
	if len(names) == 0 {
		return ""
	}
	render := func() string {
		return joinRunes(names, " vs ")
	}
	if fitNames(names, render, budget) {
		return render()
	}
	return ""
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
