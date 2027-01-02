//go:build integration

package store

import (
	"context"
	"slices"
	"testing"
)

func TestAStepladdersChoosingSeedIsToldOnceBothWinnersAreIn(t *testing.T) {
	alone(t) // the claim takes every edition's open choice
	s := stepladderRound(t)
	ctx := context.Background()
	if _, err := s.a.pool.Exec(ctx, `UPDATE accounts SET blitz_discord = true
		WHERE member_id IN (SELECT member_id FROM blitz_entries WHERE entry_id = ANY($1))`, []int64{s.ids[2], s.ids[3]}); err != nil {
		t.Fatalf("turning Cy's and Dee's Discord messages on: %v", err)
	}
	claim := func() []BlitzChoiceNotice {
		t.Helper()
		got, err := s.a.ClaimBlitzChoiceNotices(ctx, playersAt)
		if err != nil {
			t.Fatalf("ClaimBlitzChoiceNotices: %v", err)
		}
		return slices.DeleteFunc(got, func(n BlitzChoiceNotice) bool { return n.Slug != s.b.slug })
	}
	if got := claim(); len(got) != 0 {
		t.Errorf("before the winners are known, told %+v, want nobody", got)
	}
	s.decide()
	got := claim()
	if len(got) != 1 {
		t.Fatalf("once both winners are in, told %d players, want seed 3 alone: %+v", len(got), got)
	}
	n := got[0]
	if n.MatchID != s.round.Matches[4].ID || n.DiscordUserID != s.b.id("100000000000000003") {
		t.Errorf("told match %d at Discord %q, want seed 3's bye %d at Cy's Discord", n.MatchID, n.DiscordUserID, s.round.Matches[4].ID)
	}
	if want := []string{s.b.n("Fay"), s.b.n("Eve")}; !slices.Equal(n.Options, want) || n.Round != 3 {
		t.Errorf("options %q for round %d, want %q (the one met by default first) for round 3", n.Options, n.Round, want)
	}
	if again := claim(); len(again) != 0 {
		t.Errorf("claiming again, told %+v, want nobody: seed 3 was told", again)
	}
}

func TestASeedWhoChoseBeforeBeingToldIsNotTold(t *testing.T) {
	alone(t) // the claim takes every edition's open choice
	s := stepladderRound(t)
	ctx := context.Background()
	if _, err := s.a.pool.Exec(ctx, `UPDATE accounts SET blitz_discord = true
		WHERE member_id = (SELECT member_id FROM blitz_entries WHERE entry_id = $1)`, s.ids[2]); err != nil {
		t.Fatalf("turning Cy's Discord messages on: %v", err)
	}
	s.decide()
	if err := s.choose("Cy", 4, 5); err != nil {
		t.Fatalf("choosing: %v", err)
	}
	got, err := s.a.ClaimBlitzChoiceNotices(ctx, playersAt)
	if err != nil {
		t.Fatalf("ClaimBlitzChoiceNotices: %v", err)
	}
	if slices.ContainsFunc(got, func(n BlitzChoiceNotice) bool { return n.Slug == s.b.slug }) {
		t.Errorf("told %+v, want nobody: seed 3 already chose", got)
	}
}

func TestAResetRoundTellsItsChoosingSeedAgain(t *testing.T) {
	alone(t) // the claim takes every edition's open choice
	s := stepladderRound(t)
	ctx := context.Background()
	if _, err := s.a.pool.Exec(ctx, `UPDATE accounts SET blitz_discord = true
		WHERE member_id = (SELECT member_id FROM blitz_entries WHERE entry_id = $1)`, s.ids[2]); err != nil {
		t.Fatalf("turning Cy's Discord messages on: %v", err)
	}
	told := func() int {
		t.Helper()
		got, err := s.a.ClaimBlitzChoiceNotices(ctx, playersAt)
		if err != nil {
			t.Fatalf("ClaimBlitzChoiceNotices: %v", err)
		}
		return len(slices.DeleteFunc(got, func(n BlitzChoiceNotice) bool { return n.Slug != s.b.slug }))
	}
	s.decide()
	told()
	if err := s.a.ResetBlitzRound(ctx, s.b.slug, "2026", s.round.ID); err != nil {
		t.Fatalf("ResetBlitzRound: %v", err)
	}
	s.decide()
	if got := told(); got != 1 {
		t.Errorf("after a reset and both winners again, told %d players, want seed 3 again", got)
	}
}
