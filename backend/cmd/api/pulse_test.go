package main

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"

	"ttacommunity/backend/internal/store"
)

// settings is a getenv over the settings given.
func settings(pairs ...string) func(string) string {
	set := map[string]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		set[pairs[i]] = pairs[i+1]
	}
	return func(k string) string { return set[k] }
}

func TestPulseWebPushIsOffOrFullySetUp(t *testing.T) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	public, private := base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(key.Bytes())
	tests := []struct {
		name          string
		getenv        func(string) string
		support       string
		wantOn, wantE bool
	}{
		{"no key set: off", settings(), "help@example.test", false, false},
		{"both keys and the support address", settings("VAPID_PUBLIC_KEY", public, "VAPID_PRIVATE_KEY", private), "help@example.test", true, false},
		{"both keys and a subject of their own", settings("VAPID_PUBLIC_KEY", public, "VAPID_PRIVATE_KEY", private, "VAPID_SUBJECT", "https://ttac.example"), "", true, false},
		{"the public key alone", settings("VAPID_PUBLIC_KEY", public), "help@example.test", false, true},
		{"the private key alone", settings("VAPID_PRIVATE_KEY", private), "help@example.test", false, true},
		{"keys that are not keys", settings("VAPID_PUBLIC_KEY", "abc", "VAPID_PRIVATE_KEY", "def"), "help@example.test", false, true},
		{"keys with nobody for a push service to write to", settings("VAPID_PUBLIC_KEY", public, "VAPID_PRIVATE_KEY", private), "", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sender, err := openWebPush(tt.getenv, tt.support)
			if (err != nil) != tt.wantE || (sender != nil) != tt.wantOn {
				t.Errorf("openWebPush = sender %v, err %v; want on %v, an error %v", sender != nil, err, tt.wantOn, tt.wantE)
			}
		})
	}
}

func TestPulseGamesAreOffOrFullySetUp(t *testing.T) {
	local := []string{"API_ADDR", "127.0.0.1:8080"}
	with := func(base []string, more ...string) func(string) string {
		return settings(append(append([]string{}, base...), more...)...)
	}
	tests := []struct {
		name          string
		getenv        func(string) string
		wantOn, wantE bool
	}{
		{"nothing set: no games", with(local), false, false},
		{"the application's keys", with(local, "CGE_CLIENT_ID", "id", "CGE_CLIENT_SECRET", "secret"), true, false},
		{"half the keys", with(local, "CGE_CLIENT_ID", "id"), false, true},
		{"the stand-in on this machine", with(local, "PULSE_DEV_MOCK", "1"), true, false},
		{"the stand-in on another address", settings("API_ADDR", ":8080", "PULSE_DEV_MOCK", "1"), false, true},
		{"the stand-in in Kubernetes", with(local, "PULSE_DEV_MOCK", "1", "KUBERNETES_SERVICE_HOST", "10.0.0.1"), false, true},
		{"the stand-in beside the keys", with(local, "PULSE_DEV_MOCK", "1", "CGE_CLIENT_ID", "id", "CGE_CLIENT_SECRET", "secret"), false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			games, err := openPulseCGE(tt.getenv)
			if (err != nil) != tt.wantE || (games != nil) != tt.wantOn {
				t.Errorf("openPulseCGE = client %v, err %v; want one %v, an error %v", games != nil, err, tt.wantOn, tt.wantE)
			}
		})
	}
}

// fakeServer is the official server as a test bot sees it: who is in it, its name, and whether Discord answers.
type fakeServer struct {
	members map[string]bool
	down    bool
}

func (f fakeServer) IsMember(_ context.Context, guild, user string) (bool, error) {
	if f.down {
		return false, errors.New("discord is down")
	}
	return guild == officialDiscordServer && f.members[user], nil
}

func (f fakeServer) GuildName(_ context.Context, guild string) (string, error) {
	if f.down || guild != officialDiscordServer {
		return "", errors.New("no such server")
	}
	return "Invented Server", nil
}

func TestTheDiscordStatusSaysWhatAReadyCheckMessageNeeds(t *testing.T) {
	in := fakeServer{members: map[string]bool{"100000000000000001": true}}
	tests := []struct {
		name    string
		bot     discordServer
		discord string
		want    store.DiscordStatus
	}{
		{"a member of the official server", in, "100000000000000001", store.DiscordStatus{State: "member", Server: "Invented Server"}},
		{"signed in with Discord but not in the server", in, "100000000000000002", store.DiscordStatus{State: "not-member", Server: "Invented Server"}},
		{"no Discord sign-in", in, "", store.DiscordStatus{State: "no-login", Server: "Invented Server"}},
		{"a site with no bot", nil, "100000000000000001", store.DiscordStatus{State: "unavailable"}},
		{"Discord not answering", fakeServer{down: true}, "100000000000000001", store.DiscordStatus{State: "unavailable"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := discordStatus(context.Background(), tt.bot, tt.discord); got != tt.want {
				t.Errorf("discordStatus = %+v, want %+v", got, tt.want)
			}
		})
	}
}
