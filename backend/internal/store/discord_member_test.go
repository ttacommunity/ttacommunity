//go:build integration

package store

import (
	"context"
	"testing"
)

func TestDiscordMemberSaysWhatADiscordAccountIsToUs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		setup     func(t *testing.T, a *AdminStore, p *PlayerStore, b built)
		wantState string
		wantName  string
	}{
		{"never signed in", nil, DiscordNoLogin, ""},
		{"signed in with another provider under the same id", func(t *testing.T, _ *AdminStore, p *PlayerStore, b built) {
			signedIn(t, p, Identity{Provider: "microsoft", Subject: b.id("100000000000000001"), Username: "Player One"}, b.n("token"))
		}, DiscordNoLogin, ""},
		{"another Discord account signed in", func(t *testing.T, _ *AdminStore, p *PlayerStore, b built) {
			signedIn(t, p, discordID(b.id("100000000000000002"), b.n("player_two"), ""), b.n("token"))
		}, DiscordNoLogin, ""},
		{"signed in, not linked", func(t *testing.T, _ *AdminStore, p *PlayerStore, b built) {
			signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
		}, DiscordNotLinked, ""},
		{"linked, then unlinked by an admin", func(t *testing.T, a *AdminStore, p *PlayerStore, b built) {
			l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
			approved(t, a, p, l, b.n("Bob"))
			if err := a.UnlinkAccount(context.Background(), l.ID); err != nil {
				t.Fatalf("UnlinkAccount: %v", err)
			}
		}, DiscordNotLinked, ""},
		{"linked to a member the ratings do not know", func(t *testing.T, a *AdminStore, p *PlayerStore, b built) {
			if _, err := a.AddMember(context.Background(), Member{Name: b.n("ann"), Zone: "UTC"}); err != nil {
				t.Fatalf("AddMember: %v", err)
			}
			approved(t, a, p, signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token")), b.n("ann"))
		}, DiscordNoPlayer, ""},
		{"linked to a rated player", func(t *testing.T, a *AdminStore, p *PlayerStore, b built) {
			approved(t, a, p, signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token")), b.n("bob"))
		}, DiscordFound, "Bob"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, a, p, b := playersFixture(t)
			if tt.setup != nil {
				tt.setup(t, a, p, b)
			}
			got, err := p.DiscordMember(context.Background(), b.id("100000000000000001"))
			if err != nil {
				t.Fatalf("DiscordMember: %v", err)
			}
			if got.State != tt.wantState || got.Name != b.n(tt.wantName) {
				t.Errorf("DiscordMember(%s) = %+v, want state %q, name %q", b.id("100000000000000001"), got, tt.wantState, b.n(tt.wantName))
			}
		})
	}
}

func TestDiscordMemberGivesTheZoneSetOnTheSite(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		setup    func(t *testing.T, a *AdminStore, p *PlayerStore, b built)
		wantZone string
	}{
		{"never signed in", nil, ""},
		{"signed in, no zone set", func(t *testing.T, _ *AdminStore, p *PlayerStore, b built) {
			signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
		}, ""},
		{"signed in, zone set before linking", func(t *testing.T, _ *AdminStore, p *PlayerStore, b built) {
			l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
			setZone(t, p, l, "Australia/Sydney")
		}, "Australia/Sydney"},
		{"linked, the member's zone", func(t *testing.T, a *AdminStore, p *PlayerStore, b built) {
			l := signedIn(t, p, discordID(b.id("100000000000000001"), b.n("player_one"), ""), b.n("token"))
			approved(t, a, p, l, b.n("bob"))
			setZone(t, p, l, "Europe/Berlin")
		}, "Europe/Berlin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, a, p, b := playersFixture(t)
			if tt.setup != nil {
				tt.setup(t, a, p, b)
			}
			got, err := p.DiscordMember(context.Background(), b.id("100000000000000001"))
			if err != nil {
				t.Fatalf("DiscordMember: %v", err)
			}
			if got.Zone != tt.wantZone {
				t.Errorf("DiscordMember(%s).Zone = %q, want %q", b.id("100000000000000001"), got.Zone, tt.wantZone)
			}
		})
	}
}

func setZone(t *testing.T, p *PlayerStore, l Account, zone string) {
	t.Helper()
	if err := p.SetOwnDetails(context.Background(), l.ID, nil, &zone); err != nil {
		t.Fatalf("SetOwnDetails: %v", err)
	}
}
