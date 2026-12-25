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
		name    string
		season  string
		mode    MatchMode
		num     int
		players []SeatedPlayer
		want    string
	}{
		{
			name:    "1v1 normal",
			season:  "Season 1",
			mode:    Match1v1,
			num:     13,
			players: []SeatedPlayer{p("Alice", 0), p("Bob", 0)},
			want:    "Alice vs Bob Season 1 2p #13",
		},
		{
			name:    "1v1 long name trims only longest",
			season:  "Season 1",
			mode:    Match1v1,
			num:     13,
			players: []SeatedPlayer{p("Alice", 0), p("VeryLongTournamentPlayerNameHere", 0)},
			want:    "Alice vs VeryLongTournamentPl Season 1 2p #13",
		},
		{
			name:    "1v1 unicode runes stay within 45",
			season:  "Season 1",
			mode:    Match1v1,
			num:     7,
			players: []SeatedPlayer{p("JörgenÄÖÜß", 0), p("KarelŠČŘŽÝÁÍÉÚŮĚĎŤŇ", 0)},
			want:    "JörgenÄÖÜß vs KarelŠČŘŽÝÁÍÉÚŮĚ Season 1 2p #7",
		},
		{
			name:    "3p normal",
			season:  "Season 1",
			mode:    Match3p,
			num:     4,
			players: []SeatedPlayer{p("Ann", 0), p("Ben", 0), p("Cat", 0)},
			want:    "Ann vs Ben vs Cat Season 1 3p #4",
		},
		{
			name:    "4p normal",
			season:  "Season 1",
			mode:    Match4p,
			num:     2,
			players: []SeatedPlayer{p("Ann", 0), p("Ben", 0), p("Cat", 0), p("Dan", 0)},
			want:    "Ann vs Ben vs Cat vs Dan Season 1 4p #2",
		},
		{
			name:   "2v2 grouped by team",
			season: "Season 1",
			mode:   Match2v2,
			num:    13,
			players: []SeatedPlayer{
				p("Alice", 1),
				p("Carol", 2),
				p("Bob", 1),
				p("Dave", 2),
			},
			want: "Alice&Bob vs Carol&Dave Season 1 2v2 #13",
		},
		{
			name:   "2v2 names too long are left off",
			season: "Season 1",
			mode:   Match2v2,
			num:    100,
			players: []SeatedPlayer{
				p("AlexanderTheGreat", 1),
				p("Bartholomew", 1),
				p("Christopher", 2),
				p("Demetrius", 2),
			},
			want: "Pulse Season 1 2v2 #100",
		},
		{
			name:    "empty season name omits the season",
			season:  "",
			mode:    Match1v1,
			num:     1,
			players: []SeatedPlayer{p("Alice", 0), p("Bob", 0)},
			want:    "Alice vs Bob 2p #1",
		},
		{
			name:    "long season name is shortened, keeping the number",
			season:  "The Very Long Winter Championship Season of 2027",
			mode:    Match1v1,
			num:     13,
			players: []SeatedPlayer{p("Alice", 0), p("Bob", 0)},
			want:    "The Very Long Winter Championship Seas 2p #13",
		},
		{
			name:    "3p names too long are left off",
			season:  "Christmas Season",
			mode:    Match3p,
			num:     4,
			players: []SeatedPlayer{p("Bartholomew", 0), p("Christopher", 0), p("Demetrius", 0)},
			want:    "Pulse Christmas Season 3p #4",
		},
		{
			name:    "4p names left off when one more character would not fit",
			season:  "Christmas Season",
			mode:    Match4p,
			num:     2,
			players: []SeatedPlayer{p("An", 0), p("Ben", 0), p("Cat", 0), p("Dan", 0)},
			want:    "Pulse Christmas Season 4p #2",
		},
		{
			name:    "4p names that fit whole are kept",
			season:  "Christmas Season",
			mode:    Match4p,
			num:     2,
			players: []SeatedPlayer{p("An", 0), p("Be", 0), p("Cat", 0), p("Dan", 0)},
			want:    "An vs Be vs Cat vs Dan Christmas Season 4p #2",
		},
		{
			name:    "1v1 names are cut to keep the whole season",
			season:  "Christmas Season",
			mode:    Match1v1,
			num:     58,
			players: []SeatedPlayer{p("Bartholomew", 0), p("Christopher", 0)},
			want:    "Bartholo vs Christoph Christmas Season 2p #58",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatGameName(tc.season, tc.mode, tc.num, tc.players)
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
