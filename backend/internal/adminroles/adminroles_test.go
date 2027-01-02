package adminroles_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"ttacommunity/backend/internal/adminroles"
	"ttacommunity/backend/internal/notify"
)

const server = "400000000000000001"

var config = adminroles.Config{
	Server:    server,
	Owner:     []string{"600000000000000004"},
	Admin:     []string{"600000000000000001", "600000000000000003"},
	Organiser: []string{"600000000000000002"},
	Tester:    []string{"600000000000000005"},
}

// fakeServer is a Discord server: its members, the calls made to it, and an error to give instead.
type fakeServer struct {
	members []notify.GuildMember
	calls   []string
	err     error
}

func (f *fakeServer) Member(_ context.Context, guild, user string) (notify.GuildMember, bool, error) {
	f.calls = append(f.calls, guild+"/"+user)
	if f.err != nil {
		return notify.GuildMember{}, false, f.err
	}
	for _, m := range f.members {
		if m.ID == user {
			return m, true, nil
		}
	}
	return notify.GuildMember{}, false, nil
}

func (f *fakeServer) Members(_ context.Context, guild string) ([]notify.GuildMember, error) {
	f.calls = append(f.calls, guild+"/everyone")
	return f.members, f.err
}

func member(id, name string, roles ...string) notify.GuildMember {
	return notify.GuildMember{ID: id, Name: name, Roles: roles}
}

func TestOfGivesTheRoleTheServersRolesMake(t *testing.T) {
	discord := &fakeServer{members: []notify.GuildMember{
		member("100000000000000001", "Ada", "600000000000000009", "600000000000000001"),
		member("100000000000000002", "Bo", "600000000000000002"),
		member("100000000000000003", "Cy", "600000000000000002", "600000000000000003"),
		member("100000000000000004", "Di", "600000000000000009"),
		member("100000000000000005", "Ed"),
		member("100000000000000006", "Flo", "600000000000000001", "600000000000000004"),
		member("100000000000000007", "Gus", "600000000000000005"),
		member("100000000000000008", "Hal", "600000000000000005", "600000000000000002"),
	}}
	roles := adminroles.New(discord, config, time.Now)
	tests := []struct {
		name, user string
		want       adminroles.Person
		wantIn     bool
	}{
		{name: "an admin role among others", user: "100000000000000001", want: adminroles.Person{DiscordID: "100000000000000001", Name: "Ada", Role: "admin"}, wantIn: true},
		{name: "the organiser role", user: "100000000000000002", want: adminroles.Person{DiscordID: "100000000000000002", Name: "Bo", Role: "organiser"}, wantIn: true},
		{name: "both: admin wins", user: "100000000000000003", want: adminroles.Person{DiscordID: "100000000000000003", Name: "Cy", Role: "admin"}, wantIn: true},
		{name: "the owner role and an admin role: owner wins", user: "100000000000000006", want: adminroles.Person{DiscordID: "100000000000000006", Name: "Flo", Role: "owner"}, wantIn: true},
		{name: "the tester role", user: "100000000000000007", want: adminroles.Person{DiscordID: "100000000000000007", Name: "Gus", Role: "tester"}, wantIn: true},
		{name: "tester and organiser: organiser wins", user: "100000000000000008", want: adminroles.Person{DiscordID: "100000000000000008", Name: "Hal", Role: "organiser"}, wantIn: true},
		{name: "a role that is none of them", user: "100000000000000004", want: adminroles.Person{DiscordID: "100000000000000004", Name: "Di"}, wantIn: true},
		{name: "a member with no roles", user: "100000000000000005", want: adminroles.Person{DiscordID: "100000000000000005", Name: "Ed"}, wantIn: true},
		{name: "someone outside the server", user: "100000000000000009", wantIn: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, in, err := roles.Of(context.Background(), tt.user)
			if err != nil || got != tt.want || in != tt.wantIn {
				t.Errorf("Of(%s) = %+v, %t, %v; want %+v, %t", tt.user, got, in, err, tt.want, tt.wantIn)
			}
		})
	}
	if len(discord.calls) == 0 || discord.calls[0] != server+"/100000000000000001" {
		t.Errorf("asked Discord %v, want the configured server and the person", discord.calls)
	}
}

func TestOfKeepsAnAnswerForAMinuteAndNoLonger(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	discord := &fakeServer{members: []notify.GuildMember{member("100000000000000001", "Ada", "600000000000000001")}}
	roles := adminroles.New(discord, config, func() time.Time { return now })
	ask := func(user string) (string, bool) {
		t.Helper()
		p, in, err := roles.Of(context.Background(), user)
		if err != nil {
			t.Fatalf("Of(%s): %v", user, err)
		}
		return p.Role, in
	}
	ask("100000000000000001")
	ask("100000000000000009")
	discord.members = nil
	now = now.Add(59 * time.Second)
	if role, in := ask("100000000000000001"); role != "admin" || !in || len(discord.calls) != 2 {
		t.Errorf("59 s on: %q, %t after %d calls; want the kept answer and no new call", role, in, len(discord.calls))
	}
	if _, in := ask("100000000000000009"); in || len(discord.calls) != 2 {
		t.Errorf("59 s on, someone outside: in %t after %d calls; want the kept answer and no new call", in, len(discord.calls))
	}
	now = now.Add(2 * time.Second)
	if role, in := ask("100000000000000001"); role != "" || in || len(discord.calls) != 3 {
		t.Errorf("61 s on: %q, %t after %d calls; want Discord asked again: they have left", role, in, len(discord.calls))
	}
}

func TestOfNeverKeepsOrGuessesWhenDiscordFails(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	discord := &fakeServer{members: []notify.GuildMember{member("100000000000000001", "Ada", "600000000000000001")}}
	roles := adminroles.New(discord, config, func() time.Time { return now })
	if _, _, err := roles.Of(context.Background(), "100000000000000001"); err != nil {
		t.Fatalf("Of: %v", err)
	}
	now = now.Add(2 * time.Minute)
	discord.err = errors.New("calling Discord: timeout")
	if p, in, err := roles.Of(context.Background(), "100000000000000001"); err == nil || p.Role != "" || in {
		t.Errorf("Discord failing after the answer aged = %+v, %t, %v; want an error and no role", p, in, err)
	}
	discord.err = nil
	if p, _, err := roles.Of(context.Background(), "100000000000000001"); err != nil || p.Role != "admin" || len(discord.calls) != 3 {
		t.Errorf("Discord back = %+v, %v after %d calls; want it asked again, the failure not kept", p, err, len(discord.calls))
	}
}

func TestEveryoneListsThePeopleARoleLetsInByName(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	discord := &fakeServer{members: []notify.GuildMember{
		member("100000000000000004", "zed", "600000000000000002"),
		member("100000000000000001", "Ada", "600000000000000003"),
		member("100000000000000002", "No Role"),
		member("100000000000000003", "Other Role", "600000000000000009"),
		{ID: "100000000000000005", Name: "A Bot", Roles: []string{"600000000000000001"}, Bot: true},
		member("100000000000000006", "bo", "600000000000000002", "600000000000000001"),
		member("100000000000000007", "Cy", "600000000000000005"),
	}}
	roles := adminroles.New(discord, config, func() time.Time { return now })
	want := []adminroles.Person{
		{DiscordID: "100000000000000001", Name: "Ada", Role: "admin"},
		{DiscordID: "100000000000000006", Name: "bo", Role: "admin"},
		{DiscordID: "100000000000000007", Name: "Cy", Role: "tester"},
		{DiscordID: "100000000000000004", Name: "zed", Role: "organiser"},
	}
	got, err := roles.Everyone(context.Background())
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Everyone = %+v, %v; want %+v", got, err, want)
	}

	discord.members = discord.members[1:2]
	now = now.Add(59 * time.Second)
	if got, err := roles.Everyone(context.Background()); err != nil || len(got) != 4 || len(discord.calls) != 1 {
		t.Errorf("59 s on: %d people, %v after %d calls; want the kept list and no new call", len(got), err, len(discord.calls))
	}
	now = now.Add(2 * time.Second)
	if got, err := roles.Everyone(context.Background()); err != nil || len(got) != 1 || got[0].Name != "Ada" {
		t.Errorf("61 s on: %+v, %v; want Discord asked again: only Ada is left", got, err)
	}
	now = now.Add(2 * time.Minute)
	discord.err = errors.New("calling Discord: timeout")
	if got, err := roles.Everyone(context.Background()); err == nil || got != nil {
		t.Errorf("Discord failing = %+v, %v; want an error and no old list", got, err)
	}
}
