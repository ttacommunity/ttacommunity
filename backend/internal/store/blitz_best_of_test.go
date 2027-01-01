//go:build integration

package store

import (
	"context"
	"errors"
	"testing"
)

// bestOfThree is blitzPlayers's edition taken to a published knockout of four after one Swiss round: Ann (seed 1)
// v Bob (seed 4) and Cy (seed 2) v Dee (seed 3), the round offering best of 3, or one game when bestOf is 1. Ann and
// Bob are signed in. It returns the stores, the entrants' ids, the knockout round's id and its two matches' ids.
func bestOfThree(t *testing.T, bestOf int) (*AdminStore, *PlayerStore, *RatingsReader, []int64, int64, []int64, built) {
	t.Helper()
	a, p, reader, ids, swiss, b := blitzPlayers(t)
	ctx := context.Background()
	if err := a.SetBlitzFormat(ctx, b.slug, "2026", BlitzFormat{SwissRounds: 1, KnockoutSize: 4}); err != nil {
		t.Fatalf("SetBlitzFormat: %v", err)
	}
	for _, m := range swiss {
		if err := a.RecordBlitzRuling(ctx, b.slug, "2026", m, "a", "ruled"); err != nil {
			t.Fatalf("RecordBlitzRuling: %v", err)
		}
	}
	ko := func(x, y int64, slot, seedX, seedY int) BlitzMatch {
		return BlitzMatch{A: x, B: &y, Slot: new(slot), SeedA: new(seedX), SeedB: new(seedY)}
	}
	r, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Kind: "knockout", Seed: 2, Matches: []BlitzMatch{ko(ids[0], ids[1], 0, 1, 4), ko(ids[2], ids[3], 1, 2, 3)}})
	if err != nil {
		t.Fatalf("AddBlitzRound(knockout): %v", err)
	}
	if err := a.SetBlitzRoundBestOf(ctx, b.slug, "2026", r.ID, bestOf); err != nil {
		t.Fatalf("SetBlitzRoundBestOf(%d): %v", bestOf, err)
	}
	if err := a.PublishBlitzRound(ctx, b.slug, "2026", r.ID); err != nil {
		t.Fatalf("PublishBlitzRound(knockout): %v", err)
	}
	return a, p, reader, ids, r.ID, []int64{r.Matches[0].ID, r.Matches[1].ID}, b
}

// won is a game side a won (a), side b won (b), or a draw.
func won(code, by string) BlitzGame {
	g := BlitzGame{ShareCode: code, A: finished(45, 1), B: finished(45, 2), Finished: finishedAt}
	switch by {
	case "a":
		g.A.Culture = 50
	case "b":
		g.B.Culture = 50
	}
	return g
}

// agreed makes match a best of 3 as its players agree it: Ann proposes, Bob accepts.
func agreed(t *testing.T, b built, p *PlayerStore, match int64) {
	t.Helper()
	for _, s := range []struct{ token, answer string }{{b.n("ann"), "propose"}, {b.n("bob"), "accept"}} {
		if err := p.AnswerBlitzBestOf(context.Background(), tokenHash(s.token), b.slug, "2026", match, s.answer, playersAt); err != nil {
			t.Fatalf("AnswerBlitzBestOf(%s, %s): %v", s.token, s.answer, err)
		}
	}
}

// digit writes a number from 0 to 9.
func digit(n int) string { return string(rune('0' + n)) }

func TestABestOfThreeIsWonAtTwoPoints(t *testing.T) {
	t.Parallel()
	t.Run("a best of three is won at two points", func(t *testing.T) {
		tests := []struct {
			name  string
			games []string
			want  string
		}{
			{"one game is not enough", []string{"a"}, ""},
			{"a drawn first game is not enough", []string{"draw"}, ""},
			{"two straight wins", []string{"a", "a"}, "a"},
			{"one each goes to a third", []string{"a", "b"}, ""},
			{"the third decides", []string{"a", "b", "b"}, "b"},
			{"a win and a draw is one and a half", []string{"a", "draw"}, ""},
			{"a win and two draws is two", []string{"a", "draw", "draw"}, "a"},
			{"draw, win, draw makes two for the lower seed", []string{"draw", "b", "draw"}, "b"},
			{"level after three goes to the higher seed", []string{"draw", "draw", "draw"}, "a"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, p, reader, _, _, matches, b := bestOfThree(t, 3)
				agreed(t, b, p, matches[0])
				for i, by := range tt.games {
					if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", matches[0], i+1, won(b.code("BO3-")+digit(i+1), by)); err != nil {
						t.Fatalf("RecordBlitzGame(game %d, %s): %v", i+1, by, err)
					}
				}
				if got := matchNow(t, b, reader, matches[0]).Result; got != tt.want {
					t.Errorf("the match after %v = %q, want %q", tt.games, got, tt.want)
				}
			})
		}
	})

	t.Run("a match takes only the games it needs", func(t *testing.T) {
		tests := []struct {
			name   string
			bestOf int
			agree  bool
			before []string
			number int
			want   error
		}{
			{"a second game of a one-game round", 1, false, []string{"a"}, 2, ErrNoBlitzGame},
			{"a second game before the players agree", 3, false, []string{"a"}, 2, ErrNoBlitzGame},
			{"game 2 before game 1", 3, true, nil, 2, ErrNoBlitzGame},
			{"a fourth game", 3, true, []string{"a", "b", "a"}, 4, ErrNoBlitzGame},
			{"a third game after two straight wins", 3, true, []string{"a", "a"}, 3, ErrBlitzGameNotNeeded},
			{"a third game at one each", 3, true, []string{"a", "b"}, 3, nil},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a, p, _, _, _, matches, b := bestOfThree(t, tt.bestOf)
				if tt.agree {
					agreed(t, b, p, matches[0])
				}
				ctx := context.Background()
				for i, by := range tt.before {
					if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], i+1, won(b.code("NEED-")+digit(i+1), by)); err != nil {
						t.Fatalf("RecordBlitzGame(game %d): %v", i+1, err)
					}
				}
				if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], tt.number, won(b.code("NEED-X"), "a")); !errors.Is(err, tt.want) {
					t.Errorf("RecordBlitzGame(game %d) = %v, want %v", tt.number, err, tt.want)
				}
			})
		}
	})

	t.Run("a ruling decides the whole match", func(t *testing.T) {
		a, p, reader, _, _, matches, b := bestOfThree(t, 3)
		agreed(t, b, p, matches[0])
		ctx := context.Background()
		if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], 1, won(b.code("RULE-1"), "a")); err != nil {
			t.Fatalf("RecordBlitzGame: %v", err)
		}
		if err := a.RecordBlitzRuling(ctx, b.slug, "2026", matches[0], "b", "Ann left"); err != nil {
			t.Fatalf("RecordBlitzRuling: %v", err)
		}
		if m := matchNow(t, b, reader, matches[0]); m.Result != "b" || m.Ruling != "Ann left" {
			t.Errorf("the match = %q ruled %q, want b ruled", m.Result, m.Ruling)
		}
		if err := a.RecordBlitzGame(ctx, b.slug, "2026", matches[0], 2, won(b.code("RULE-2"), "a")); err != nil {
			t.Fatalf("RecordBlitzGame(game 2 after the ruling): %v", err)
		}
		if m := matchNow(t, b, reader, matches[0]); m.Result != "a" || m.Ruling != "" {
			t.Errorf("after an organiser's game 2 = %q ruled %q, want the games' a and no ruling", m.Result, m.Ruling)
		}
	})

	t.Run("a new round is one game a match as saved", func(t *testing.T) {
		a, _, ids, b := blitzWithEntrants(t)
		r, err := a.AddBlitzRound(context.Background(), b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 1, Matches: []BlitzMatch{{A: ids[0], B: &ids[1]}}})
		if err != nil {
			t.Fatalf("AddBlitzRound: %v", err)
		}
		if m := r.Matches[0]; r.BestOf != 1 || m.BestOf != 1 || m.Games == nil || len(m.Games) != 0 {
			t.Errorf("the new round: best of %d, its match best of %d with games %v; want 1, 1 and none", r.BestOf, m.BestOf, m.Games)
		}
	})
}

func TestBestOfThreeAnswersAreRefused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		bestOf int
		before func(t *testing.T, a *AdminStore, p *PlayerStore, match int64, b built)
		token  string
		answer string
		want   error
	}{
		{"a proposal in a one-game round", 1, nil, "ann", "propose", ErrBlitzBestOfNotOffered},
		{"an answer that is none", 3, nil, "ann", "maybe", ErrBadBlitzBestOf},
		{"accepting with no proposal", 3, nil, "bob", "accept", ErrBadBlitzBestOf},
		{"accepting your own proposal", 3, func(t *testing.T, _ *AdminStore, p *PlayerStore, m int64, b built) { propose(t, b, p, b.n("ann"), m) }, "ann", "accept", ErrBadBlitzBestOf},
		{"withdrawing the opponent's proposal", 3, func(t *testing.T, _ *AdminStore, p *PlayerStore, m int64, b built) { propose(t, b, p, b.n("ann"), m) }, "bob", "withdraw", ErrBadBlitzBestOf},
		{"proposing again once agreed", 3, func(t *testing.T, _ *AdminStore, p *PlayerStore, m int64, b built) { agreed(t, b, p, m) }, "ann", "propose", ErrBlitzBestOfClosed},
		{"proposing once game 1 is recorded", 3, func(t *testing.T, a *AdminStore, _ *PlayerStore, m int64, b built) {
			if err := a.RecordBlitzGame(context.Background(), b.slug, "2026", m, 1, aGame(b.code("CLOSED-1"))); err != nil {
				t.Fatalf("RecordBlitzGame: %v", err)
			}
		}, "ann", "propose", ErrBlitzBestOfClosed},
		{"proposing once an organiser ruled", 3, func(t *testing.T, a *AdminStore, _ *PlayerStore, m int64, b built) {
			if err := a.RecordBlitzRuling(context.Background(), b.slug, "2026", m, "a", "ruled"); err != nil {
				t.Fatalf("RecordBlitzRuling: %v", err)
			}
		}, "ann", "propose", ErrBlitzBestOfClosed},
		{"someone else's match", 3, nil, "ann", "propose", ErrNotYourMatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, p, _, _, _, matches, b := bestOfThree(t, tt.bestOf)
			match := matches[0]
			if tt.want == ErrNotYourMatch {
				match = matches[1]
			}
			if tt.before != nil {
				tt.before(t, a, p, match, b)
			}
			if err := p.AnswerBlitzBestOf(context.Background(), tokenHash(b.n(tt.token)), b.slug, "2026", match, tt.answer, playersAt); !errors.Is(err, tt.want) {
				t.Errorf("AnswerBlitzBestOf(%s, %s) = %v, want %v", b.n(tt.token), tt.answer, err, tt.want)
			}
		})
	}
}

// propose has the player of token propose best of 3 on match.
func propose(t *testing.T, b built, p *PlayerStore, token string, match int64) {
	t.Helper()
	if err := p.AnswerBlitzBestOf(context.Background(), tokenHash(token), b.slug, "2026", match, "propose", playersAt); err != nil {
		t.Fatalf("AnswerBlitzBestOf(%s, propose): %v", token, err)
	}
}

func TestANewKnockoutRoundKeepsTheLastOnesGames(t *testing.T) {
	for _, bestOf := range []int{1, 3} {
		t.Run(digit(bestOf), func(t *testing.T) {
			a, _, _, ids, _, matches, b := bestOfThree(t, bestOf)
			ctx := context.Background()
			for _, m := range matches {
				if err := a.RecordBlitzRuling(ctx, b.slug, "2026", m, "a", "ruled"); err != nil {
					t.Fatalf("RecordBlitzRuling: %v", err)
				}
			}
			final, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Kind: "knockout", Seed: 3, Matches: []BlitzMatch{{A: ids[0], B: &ids[2], Slot: new(0), SeedA: new(1), SeedB: new(2)}}})
			if err != nil {
				t.Fatalf("AddBlitzRound(final): %v", err)
			}
			var got int
			if err := a.pool.QueryRow(ctx, "SELECT best_of FROM blitz_rounds WHERE round_id = $1", final.ID).Scan(&got); err != nil {
				t.Fatalf("reading the final's games: %v", err)
			}
			if got != bestOf {
				t.Errorf("the final after a round of best_of %d: best_of = %d, want %d", bestOf, got, bestOf)
			}
		})
	}
}
