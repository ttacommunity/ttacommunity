//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestAPulsePartnerMayBeARatedPlayerWhoNeverSignedIn(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	ctx := context.Background()
	_, session := pulseMember(t, a, p, b, "ann")
	pulsePlayers(t, pool, b.n("Archer"))

	if err := p.SavePulsePreferences(ctx, session, []string{"2v2_fixed"}, nil, []string{b.n("archer")}, PulseChoices{}, signInAt); err != nil {
		t.Fatalf("SavePulsePreferences with a rated player who has no account as partner: %v, want saved", err)
	}
	got, err := p.MyPulsePreferences(ctx, session, signInAt)
	if err != nil {
		t.Fatalf("MyPulsePreferences: %v", err)
	}
	if !slices.Equal(got.PartnerNames, []string{b.n("Archer")}) {
		t.Errorf("partners read back = %v, want [%s]", got.PartnerNames, b.n("Archer"))
	}
}

func TestAPulsePartnerIsRefusedWithWhatIsWrong(t *testing.T) {
	tests := []struct {
		name     string
		modes    []string
		partners func(b built) []string
		// want is a part of the refusal's message.
		want string
	}{
		{"nobody of that name", []string{"2v2_fixed"}, func(b built) []string { return []string{b.n("Nobody")} }, "no rated player is named"},
		{"yourself", []string{"2v2_fixed"}, func(b built) []string { return []string{b.n("ann")} }, "yourself"},
		{"the same partner twice", []string{"2v2_fixed"}, func(b built) []string { return []string{b.n("Archer"), b.n("ARCHER")} }, "twice"},
		{"more than six", []string{"2v2_fixed"}, func(b built) []string { return []string{"a", "b", "c", "d", "e", "f", "g"} }, "at most 6"},
		{"2v2 Fixed with no partner", []string{"2v2_fixed"}, func(built) []string { return nil }, "needs a partner"},
		{"partners without 2v2 Fixed", []string{"1v1"}, func(b built) []string { return []string{b.n("Archer")} }, "only for 2v2 Fixed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool, a, p, b := playersFixture(t)
			ann, session := pulseMember(t, a, p, b, "ann")
			pulsePlayer(t, pool, b, "ann", ann)
			pulsePlayers(t, pool, b.n("Archer"))
			err := p.SavePulsePreferences(context.Background(), session, tt.modes, nil, tt.partners(b), PulseChoices{}, signInAt)
			if !errors.Is(err, ErrPulseBadPartner) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("SavePulsePreferences = %v, want ErrPulseBadPartner saying %q", err, tt.want)
			}
		})
	}
}

func TestNamingAPartnerMakesNoPlayer(t *testing.T) {
	pool, a, p, b := playersFixture(t)
	_, session := pulseMember(t, a, p, b, "ann")
	if _, err := a.AddMember(context.Background(), Member{Name: b.n("Newcomer"), Zone: "Pacific/Auckland"}); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	err := p.SavePulsePreferences(context.Background(), session, []string{"2v2_fixed"}, nil, []string{b.n("Newcomer")}, PulseChoices{}, signInAt)
	if !errors.Is(err, ErrPulseBadPartner) || !strings.Contains(err.Error(), "no rated player is named") {
		t.Errorf("naming a member with no player = %v, want ErrPulseBadPartner saying no rated player is named so", err)
	}
	if got := rowsOf(t, pool, fmt.Sprintf("SELECT count(*) FROM players WHERE name = '%s'", b.n("Newcomer"))); got[0] != "0" {
		t.Errorf("players named Newcomer = %s, want 0: naming a partner makes no player", got[0])
	}
}

func TestTwoMembersNamingEachOthersPlayersArePairedFor2v2Fixed(t *testing.T) {
	s := queuedSlot(t, nil)
	ctx := context.Background()
	for _, name := range []string{"ann", "benny", "cy", "dorothy"} {
		_, s.sessions[name] = pulseMember(t, s.a, s.p, s.b, name)
	}
	join := func(name, partner string) {
		t.Helper()
		if err := s.p.JoinPulseQueue(ctx, s.sessions[name], []string{"2v2_fixed"}, nil, []string{s.b.n(partner)}, false, true, false, s.atOpen); err != nil {
			t.Fatalf("JoinPulseQueue(%s with %s): %v", name, partner, err)
		}
	}
	join("ann", "benny")
	join("benny", "ann")
	join("cy", "dorothy")
	join("dorothy", "cy")
	for name := range s.sessions {
		if err := s.p.MarkPulseReady(ctx, s.sessions[name], s.atReady); err != nil {
			t.Fatalf("MarkPulseReady(%s): %v", name, err)
		}
	}

	if made := s.launch(t, s.atLaunch); made != 1 {
		t.Fatalf("matches made = %d, want one 2v2", made)
	}
	teams := rowsOf(t, s.pool, `SELECT string_agg(p.name, ' ' ORDER BY p.name) FROM pulse_match_players mp JOIN players p USING (player_id)
		WHERE mp.is_fixed_pair GROUP BY mp.team ORDER BY 1`)
	want := []string{s.b.n("ann") + " " + s.b.n("benny"), s.b.n("cy") + " " + s.b.n("dorothy")}
	if !slices.Equal(teams, want) {
		t.Errorf("fixed pairs = %v, want %v", teams, want)
	}
}
