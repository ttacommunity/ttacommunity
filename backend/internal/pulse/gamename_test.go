package pulse

import (
	"testing"
	"unicode/utf8"
)

func TestFormatGameName(t *testing.T) {
	p := func(name string, team int) SeatedPlayer {
		return SeatedPlayer{Name: name, Team: team}
	}
	cases := []struct {
		name       string
		seasonSlug string
		mode       MatchMode
		num        int
		players    []SeatedPlayer
		want       string
	}{
		{
			name:       "1v1 normal",
			seasonSlug: "s1",
			mode:       Match1v1,
			num:        13,
			players:    []SeatedPlayer{p("Alice", 0), p("Bob", 0)},
			want:       "Alice vs Bob S1-2p-#13",
		},
		{
			name:       "1v1 long name trims only longest",
			seasonSlug: "s1",
			mode:       Match1v1,
			num:        13,
			players:    []SeatedPlayer{p("Alice", 0), p("VeryLongTournamentPlayerNameHere", 0)},
			want:       "Alice vs VeryLongTournamentPlayerNa S1-2p-#13",
		},
		{
			name:       "1v1 unicode runes stay within 45",
			seasonSlug: "s1",
			mode:       Match1v1,
			num:        7,
			players:    []SeatedPlayer{p("JörgenÄÖÜß", 0), p("KarelŠČŘŽÝÁÍÉÚŮĚĎŤŇ", 0)},
			want:       "JörgenÄÖÜß vs KarelŠČŘŽÝÁÍÉÚŮĚĎŤŇ S1-2p-#7",
		},
		{
			name:       "3p normal",
			seasonSlug: "s1",
			mode:       Match3p,
			num:        4,
			players:    []SeatedPlayer{p("Ann", 0), p("Ben", 0), p("Cat", 0)},
			want:       "Ann vs Ben vs Cat S1-3p-#4",
		},
		{
			name:       "4p normal",
			seasonSlug: "s1",
			mode:       Match4p,
			num:        2,
			players:    []SeatedPlayer{p("Ann", 0), p("Ben", 0), p("Cat", 0), p("Dan", 0)},
			want:       "Ann vs Ben vs Cat vs Dan S1-4p-#2",
		},
		{
			name:       "2v2 grouped by team",
			seasonSlug: "s1",
			mode:       Match2v2,
			num:        13,
			players: []SeatedPlayer{
				p("Alice", 1),
				p("Carol", 2),
				p("Bob", 1),
				p("Dave", 2),
			},
			want: "Alice&Bob vs Carol&Dave S1-2on2-#13",
		},
		{
			name:       "2v2 long names truncated",
			seasonSlug: "s1",
			mode:       Match2v2,
			num:        100,
			players: []SeatedPlayer{
				p("AlexanderTheGreat", 1),
				p("Bartholomew", 1),
				p("Christopher", 2),
				p("Demetrius", 2),
			},
			want: "Alexan&Bartho vs Christo&Demetri S1-2on2-#100",
		},
		{
			name:       "empty season slug omits season prefix",
			seasonSlug: "",
			mode:       Match1v1,
			num:        1,
			players:    []SeatedPlayer{p("Alice", 0), p("Bob", 0)},
			want:       "Alice vs Bob 2p-#1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatGameName(tc.seasonSlug, tc.mode, tc.num, tc.players)
			if got != tc.want {
				t.Errorf("FormatGameName() = %q (len=%d), want %q (len=%d)", got, utf8.RuneCountInString(got), tc.want, utf8.RuneCountInString(tc.want))
			}
			if n := utf8.RuneCountInString(got); n == 0 || n > MaxGameNameLen {
				t.Errorf("FormatGameName() rune length = %d, want 1..%d", n, MaxGameNameLen)
			}
		})
	}
}

func TestFormatGameNameAlwaysFitsConstraint(t *testing.T) {
	p := func(name string, team int) SeatedPlayer {
		return SeatedPlayer{Name: name, Team: team}
	}
	got := FormatGameName("very-long-season-slug-2026-winter", Match4p, 99999, []SeatedPlayer{
		p("PlayerOneVeryLong", 0),
		p("PlayerTwoVeryLong", 0),
		p("PlayerThreeVeryLong", 0),
		p("PlayerFourVeryLong", 0),
	})
	if n := utf8.RuneCountInString(got); n == 0 || n > MaxGameNameLen {
		t.Errorf("FormatGameName() = %q (rune len=%d), want 1..%d", got, n, MaxGameNameLen)
	}
}
