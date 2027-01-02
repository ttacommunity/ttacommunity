//go:build integration

package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestAPlayerIsShownTheBlitzTimesTheyWereToldOfUntilTheySeeThem(t *testing.T) {
	a, p, _, _, matches, b := blitzPlayers(t)
	ctx := context.Background()
	evening := playersAt.Add(6 * time.Hour)
	answer := func(name, what string) {
		t.Helper()
		if err := p.SetBlitzMatchTime(ctx, tokenHash(strings.ToLower(b.n(name))), b.slug, "2026", matches[0], what, evening, "", playersAt); err != nil {
			t.Fatalf("%s answering %s: %v", name, what, err)
		}
	}
	claim := func(at time.Time) {
		t.Helper()
		if _, err := a.ClaimBlitzTimeNotices(ctx, at); err != nil {
			t.Fatalf("ClaimBlitzTimeNotices: %v", err)
		}
	}
	unseen := func(why, name string, want int) {
		t.Helper()
		got, err := p.UnseenBlitz(ctx, tokenHash(strings.ToLower(b.n(name))), playersAt)
		if err != nil {
			t.Fatalf("UnseenBlitz(%s): %v", name, err)
		}
		if got.Count != want || (want > 0 && (got.Slug != b.slug || got.Edition != "2026")) {
			t.Errorf("%s, %s's unseen = %+v, want %d at %s 2026", why, name, got, want, b.slug)
		}
	}
	seen := func(name string, at time.Time) {
		t.Helper()
		if err := p.MarkBlitzSeen(ctx, tokenHash(strings.ToLower(b.n(name))), at); err != nil {
			t.Fatalf("MarkBlitzSeen(%s): %v", name, err)
		}
	}

	answer("Ann", "propose")
	unseen("before Bob is told of Ann's proposal", "Bob", 0)
	claim(playersAt)
	unseen("once told of Ann's proposal", "Bob", 1)
	unseen("having proposed", "Ann", 0)
	seen("Bob", playersAt.Add(time.Minute))
	unseen("once Bob has seen his game", "Bob", 0)
	answer("Bob", "accept")
	claim(playersAt.Add(2 * time.Minute))
	unseen("once told Bob accepted", "Ann", 1)
	unseen("having accepted", "Bob", 0)
}

func TestAChoosingSeedIsShownTheirChoiceUntilTheyChoose(t *testing.T) {
	alone(t) // the claim takes every edition's open choice
	s := stepladderRound(t)
	ctx := context.Background()
	unseen := func(why string, want int) {
		t.Helper()
		got, err := s.p.UnseenBlitz(ctx, tokenHash(strings.ToLower(s.b.n("Cy"))), playersAt)
		if err != nil {
			t.Fatalf("UnseenBlitz(Cy): %v", err)
		}
		if got.Count != want {
			t.Errorf("%s, Cy's unseen = %+v, want %d", why, got, want)
		}
	}
	s.decide()
	unseen("before Cy is told to choose", 0)
	if _, err := s.a.ClaimBlitzChoiceNotices(ctx, playersAt); err != nil {
		t.Fatalf("ClaimBlitzChoiceNotices: %v", err)
	}
	unseen("once told to choose", 1)
	if err := s.choose("Cy", 4, 5); err != nil {
		t.Fatalf("choosing: %v", err)
	}
	unseen("once Cy has chosen", 0)
}
