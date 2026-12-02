// Unit tests of the checks on a Blitz game or ruling, and of how a game decides a match: no database.
package store

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestValidBlitzGame(t *testing.T) {
	when := time.Date(2026, 5, 1, 20, 0, 0, 0, time.UTC)
	done := func(culture float64, turn int) BlitzSide {
		return BlitzSide{Culture: culture, Outcome: "finished", Turn: turn}
	}
	tests := []struct {
		name string
		g    BlitzGame
		want bool
	}{
		{"a game", BlitzGame{ShareCode: "EFGH5678", A: done(180, 1), B: done(170, 2), Finished: when}, true},
		{"one resigned", BlitzGame{A: done(180, 2), B: BlitzSide{Outcome: "resigned", Turn: 1}, Finished: when}, true},
		{"a code over 32 characters", BlitzGame{ShareCode: strings.Repeat("X", 33), A: done(180, 1), B: done(170, 2), Finished: when}, false},
		{"an outcome that is not one", BlitzGame{A: done(180, 1), B: BlitzSide{Outcome: "lost", Turn: 2}, Finished: when}, false},
		{"a negative culture", BlitzGame{A: done(-1, 1), B: done(170, 2), Finished: when}, false},
		{"neither finished", BlitzGame{A: BlitzSide{Outcome: "resigned", Turn: 1}, B: BlitzSide{Outcome: "timed_out", Turn: 2}, Finished: when}, false},
		{"no day played", BlitzGame{A: done(180, 1), B: done(170, 2)}, false},
		{"no turn order", BlitzGame{A: done(180, 0), B: done(170, 0), Finished: when}, false},
		{"one player's turn missing", BlitzGame{A: done(180, 1), B: done(170, 0), Finished: when}, false},
		{"both first", BlitzGame{A: done(180, 1), B: done(170, 1), Finished: when}, false},
		{"a turn past the game's players", BlitzGame{A: done(180, 1), B: done(170, 3), Finished: when}, false},
		{"a turn before the first", BlitzGame{A: done(180, -1), B: done(170, 1), Finished: when}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := tt.g
			if got := validBlitzGame(&g); got != tt.want {
				t.Errorf("validBlitzGame = %v, want %v", got, tt.want)
			}
		})
	}
	g := BlitzGame{ShareCode: " abcd1234 ", A: done(180, 1), B: done(170, 2), Finished: when}
	if validBlitzGame(&g); g.ShareCode != "ABCD1234" {
		t.Errorf("the share code kept as %q, want it in capitals as typed", g.ShareCode)
	}
}

func TestBlitzOutcome(t *testing.T) {
	side := func(culture float64, outcome string) BlitzSide { return BlitzSide{Culture: culture, Outcome: outcome} }
	tests := []struct {
		name           string
		a, b           BlitzSide
		want           string
		placeA, placeB int
	}{
		{"more culture wins", side(200, "finished"), side(150, "finished"), "a", 1, 2},
		{"b's more culture", side(150, "finished"), side(200, "finished"), "b", 2, 1},
		{"level is a draw", side(150, "finished"), side(150, "finished"), "draw", 1, 1},
		{"a resigned loses whatever its culture", side(300, "resigned"), side(10, "finished"), "b", 2, 1},
		{"b timed out", side(10, "finished"), side(300, "timed_out"), "a", 1, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, a, b, placeA, placeB := blitzOutcome(BlitzGame{A: tt.a, B: tt.b})
			if result != tt.want || placeA != tt.placeA || placeB != tt.placeB {
				t.Errorf("blitzOutcome = %s (%d, %d), want %s (%d, %d)", result, placeA, placeB, tt.want, tt.placeA, tt.placeB)
			}
			if (tt.a.Outcome != "finished" && a.Culture != 0) || (tt.b.Outcome != "finished" && b.Culture != 0) {
				t.Errorf("cultures = %v, %v; want 0 for a side that did not finish", a.Culture, b.Culture)
			}
		})
	}
}

func TestCheckRuling(t *testing.T) {
	if got, err := checkRuling("draw", "  Agreed  "); err != nil || got != "Agreed" {
		t.Errorf("checkRuling = %q, %v; want the reason trimmed", got, err)
	}
	for _, c := range [][2]string{{"a", "  "}, {"c", "x"}, {"a", strings.Repeat("x", 1001)}} {
		if _, err := checkRuling(c[0], c[1]); !errors.Is(err, ErrBadBlitzRuling) {
			t.Errorf("checkRuling(%q, %d characters) = %v, want ErrBadBlitzRuling", c[0], len(c[1]), err)
		}
	}
}

func TestKnockoutRulingRefusal(t *testing.T) {
	for _, r := range []string{"draw", "double_loss"} {
		if err := knockoutRulingRefusal("knockout", r); !errors.Is(err, ErrBlitzKnockoutWinner) {
			t.Errorf("a knockout ruling of %s = %v, want ErrBlitzKnockoutWinner", r, err)
		}
		if err := knockoutRulingRefusal("swiss", r); err != nil {
			t.Errorf("a Swiss ruling of %s = %v, want nil", r, err)
		}
	}
	if err := knockoutRulingRefusal("knockout", "a"); err != nil {
		t.Errorf("a knockout won = %v, want nil", err)
	}
}

func TestGameOpenRefusal(t *testing.T) {
	for open, want := range map[string]error{"open": nil, "no-game": ErrNoBlitzGame, "not-needed": ErrBlitzGameNotNeeded} {
		if err := gameOpenRefusal(open); !errors.Is(err, want) {
			t.Errorf("gameOpenRefusal(%s) = %v, want %v", open, err, want)
		}
	}
}

func TestBlitzGameName(t *testing.T) {
	name, source := blitzGameName("US Open", "2026", 3, 1, 1, 77)
	if name != "US Open 2026 Round 3" || source != "blitz match 77" {
		t.Errorf("a single game = %q, %q", name, source)
	}
	name, source = blitzGameName("US Open", "2026", 3, 3, 2, 77)
	if name != "US Open 2026 Round 3 Game 2" || source != "blitz match 77 game 2" {
		t.Errorf("game 2 of a best of three = %q, %q", name, source)
	}
}
