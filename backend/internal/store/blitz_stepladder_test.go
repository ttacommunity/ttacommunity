//go:build integration

package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// stepladder is an edition of one Swiss round, not made, whose stepladder's first round is published: Ann to Hal are
// seeds 1 to 8, and Ann, Cy and Dee are signed in. decide records the round's two winners.
type stepladder struct {
	a      *AdminStore
	p      *PlayerStore
	r      *RatingsReader
	b      built
	ids    []int64
	round  BlitzRound
	decide func()
}

func stepladderRound(t *testing.T) stepladder {
	t.Helper()
	ctx := context.Background()
	pool, a, b := blitzFixture(t)
	names := []string{b.n("Ann"), b.n("Bob"), b.n("Cy"), b.n("Dee"), b.n("Eve"), b.n("Fay"), b.n("Gus"), b.n("Hal")}
	s := stepladder{a: a, b: b, r: NewRatingsReader(asReader(t, pool)), p: NewPlayerStore(asPlayerLogin(t, a.pool.(*pgxpool.Pool)))}
	s.ids = enterBlitz(t, a.pool, b.slug, "2026", names...)
	if err := a.SetTournament(ctx, b.slug, TournamentSettings{Visible: new(true)}); err != nil {
		t.Fatalf("SetTournament(visible): %v", err)
	}
	for i, subject := range map[int]string{0: "100000000000000001", 2: "100000000000000003", 3: "100000000000000004"} {
		token := strings.ToLower(names[i])
		approved(t, a, s.p, addSignedIn(t, s.p.pool, discordID(b.id(subject), token, names[i]), token), names[i])
	}
	if err := a.SetBlitzFormat(ctx, b.slug, "2026", BlitzFormat{SwissRounds: 1, KnockoutSize: 8, Stepladder: true}); err != nil {
		t.Fatalf("SetBlitzFormat: %v", err)
	}
	swiss, err := a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Method: "dutch", Order: "rating", Seed: 1, Matches: []BlitzMatch{
		{A: s.ids[0], B: &s.ids[1]}, {A: s.ids[2], B: &s.ids[3]}, {A: s.ids[4], B: &s.ids[5]}, {A: s.ids[6], B: &s.ids[7]}}})
	if err != nil {
		t.Fatalf("AddBlitzRound(swiss): %v", err)
	}
	if err := a.PublishBlitzRound(ctx, b.slug, "2026", swiss.ID); err != nil {
		t.Fatalf("PublishBlitzRound(swiss): %v", err)
	}
	rule := func(m BlitzMatch) {
		t.Helper()
		if err := a.RecordBlitzRuling(ctx, b.slug, "2026", m.ID, "a", "ruled"); err != nil {
			t.Fatalf("RecordBlitzRuling: %v", err)
		}
	}
	for _, m := range swiss.Matches {
		rule(m)
	}
	s.round, err = a.AddBlitzRound(ctx, b.slug, "2026", BlitzRound{Kind: "knockout", Seed: 2, Matches: []BlitzMatch{
		s.game(0, 5, 8), s.game(1, 6, 7), s.rest(2, 1), s.rest(3, 2), s.rest(4, 3), s.rest(5, 4)}})
	if err != nil {
		t.Fatalf("AddBlitzRound(knockout): %v", err)
	}
	if err := a.PublishBlitzRound(ctx, b.slug, "2026", s.round.ID); err != nil {
		t.Fatalf("PublishBlitzRound(knockout): %v", err)
	}
	s.decide = func() {
		t.Helper()
		rule(s.round.Matches[0])
		rule(s.round.Matches[1])
	}
	return s
}

// game is a match of seeds x and y; rest, seed x sitting the round out.
func (s stepladder) game(slot, x, y int) BlitzMatch {
	return BlitzMatch{A: s.ids[x-1], B: &s.ids[y-1], Slot: &slot, SeedA: &x, SeedB: &y}
}
func (s stepladder) rest(slot, x int) BlitzMatch {
	return BlitzMatch{A: s.ids[x-1], Slot: &slot, SeedA: &x}
}

// choose is name choosing seed opponent with the bye of match i of the round.
func (s stepladder) choose(name string, i, opponent int) error {
	return s.p.ChooseBlitzOpponent(context.Background(), tokenHash(strings.ToLower(s.b.n(name))), s.b.slug, "2026", s.round.Matches[i].ID, s.ids[opponent-1], playersAt)
}

func TestTheHigherSeedJoiningAStepladderChoosesTheirOpponent(t *testing.T) {
	s := stepladderRound(t)
	ctx := context.Background()
	check := func(why string, got, want error) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Errorf("choosing %s = %v, want %v", why, got, want)
		}
	}
	check("before the winners are known", s.choose("Cy", 4, 5), ErrBlitzChoiceEarly)
	s.decide()
	check("as seed 4, the lower seed joining", s.choose("Dee", 5, 5), ErrBlitzNoChoice)
	check("as seed 1, who joins later", s.choose("Ann", 2, 5), ErrBlitzNoChoice)
	check("with someone else's bye", s.choose("Dee", 4, 5), ErrNotYourMatch)
	check("a player who lost", s.choose("Cy", 4, 8), ErrBadBlitzChoice)
	check("not signed in", s.choose("Bob", 3, 5), ErrNoSession)
	check("as seed 3", s.choose("Cy", 4, 6), nil)
	check("again, changing their mind", s.choose("Cy", 4, 5), nil)
	if m := matchNow(t, s.b, s.r, s.round.Matches[4].ID); m.Chosen == nil || *m.Chosen != s.ids[4] {
		t.Errorf("seed 3's choice read back = %v, want entrant %d, the last chosen", m.Chosen, s.ids[4])
	}
	if _, err := s.a.AddBlitzRound(ctx, s.b.slug, "2026", BlitzRound{Kind: "knockout", Seed: 3, Matches: []BlitzMatch{s.game(0, 3, 5), s.game(1, 4, 6), s.rest(2, 1), s.rest(3, 2)}}); err != nil {
		t.Fatalf("AddBlitzRound(second): %v", err)
	}
	check("once the next round is paired", s.choose("Cy", 4, 6), ErrBlitzRoundClosed)
}

func TestResettingAStepladderRoundForgetsTheChoice(t *testing.T) {
	s := stepladderRound(t)
	s.decide()
	if err := s.choose("Cy", 4, 5); err != nil {
		t.Fatalf("choosing: %v", err)
	}
	if err := s.a.ResetBlitzRound(context.Background(), s.b.slug, "2026", s.round.ID); err != nil {
		t.Fatalf("ResetBlitzRound: %v", err)
	}
	if m := matchNow(t, s.b, s.r, s.round.Matches[4].ID); m.Chosen != nil {
		t.Errorf("the choice after a reset = %d, want none", *m.Chosen)
	}
}

func TestSwappingAStepladdersOpponents(t *testing.T) {
	s := stepladderRound(t)
	ctx := context.Background()
	if err := s.a.SwapBlitzOpponents(ctx, s.b.slug, "2026", s.round.ID); !errors.Is(err, ErrBlitzNoSwap) {
		t.Errorf("swapping the first round = %v, want ErrBlitzNoSwap", err)
	}
	s.decide()
	r, err := s.a.AddBlitzRound(ctx, s.b.slug, "2026", BlitzRound{Kind: "knockout", Seed: 3, Matches: []BlitzMatch{s.game(0, 3, 6), s.game(1, 4, 5), s.rest(2, 1), s.rest(3, 2)}})
	if err != nil {
		t.Fatalf("AddBlitzRound(second): %v", err)
	}
	if err := s.a.SwapBlitzOpponents(ctx, s.b.slug, "2026", r.ID); err != nil {
		t.Fatalf("swapping the draft: %v", err)
	}
	ed, err := s.a.BlitzEdition(ctx, s.b.slug, "2026")
	if err != nil {
		t.Fatalf("BlitzEdition: %v", err)
	}
	for i, want := range []int{5, 6} {
		m := matchOf(t, ed, r.Matches[i].ID)
		if *m.B != s.ids[want-1] || *m.SeedB != want {
			t.Errorf("match %d after the swap: entrant %d, seed %d; want seed %d, entrant %d", i+1, *m.B, *m.SeedB, want, s.ids[want-1])
		}
	}
	if err := s.a.PublishBlitzRound(ctx, s.b.slug, "2026", r.ID); err != nil {
		t.Fatalf("PublishBlitzRound: %v", err)
	}
	if err := s.a.SwapBlitzOpponents(ctx, s.b.slug, "2026", r.ID); !errors.Is(err, ErrBlitzNoSwap) {
		t.Errorf("swapping once published = %v, want ErrBlitzNoSwap", err)
	}
}
