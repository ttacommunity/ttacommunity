package main

import (
	"context"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// rolesEnv is a complete config for admin by Discord role, with invented values.
var rolesEnv = map[string]string{
	"DISCORD_ROLES_TOKEN":     "invented-token",
	"DISCORD_ROLES_SERVER":    "400000000000000001",
	"DISCORD_ADMIN_ROLES":     "600000000000000001, 600000000000000003",
	"DISCORD_ORGANISER_ROLES": "600000000000000002",
	"DISCORD_OWNER_ROLES":     "600000000000000004",
	"DISCORD_TESTER_ROLES":    "600000000000000005",
}

func TestRolesAreOffWithNoneOfTheirConfig(t *testing.T) {
	got, err := openRoles(func(string) string { return "" }, http.DefaultClient, "http://127.0.0.1:1", time.Now)
	if err != nil || got != nil {
		t.Errorf("openRoles with nothing set = %v, %v; want nil and no error: only the list lets people in", got, err)
	}
}

func TestRolesAskTheConfiguredServerAsTheBot(t *testing.T) {
	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bot invented-token" || !strings.HasPrefix(r.URL.Path, "/guilds/400000000000000001/members/") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		roles := map[string]string{
			"100000000000000001": `["600000000000000003"]`,
			"100000000000000002": `["600000000000000002"]`,
			"100000000000000003": `["600000000000000009"]`,
			"100000000000000004": `["600000000000000004"]`,
			"100000000000000005": `["600000000000000005"]`,
		}[strings.TrimPrefix(r.URL.Path, "/guilds/400000000000000001/members/")]
		if roles == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, `{"user":{"id":"`+strings.TrimPrefix(r.URL.Path, "/guilds/400000000000000001/members/")+`","username":"someone"},"roles":`+roles+`}`)
	}))
	t.Cleanup(discord.Close)
	roles, err := openRoles(func(k string) string { return rolesEnv[k] }, discord.Client(), discord.URL, time.Now)
	if err != nil || roles == nil {
		t.Fatalf("openRoles with a full config = %v, %v", roles, err)
	}
	tests := []struct {
		name, user, want string
		wantIn           bool
	}{
		{name: "the second admin role listed", user: "100000000000000001", want: "admin", wantIn: true},
		{name: "the organiser role", user: "100000000000000002", want: "organiser", wantIn: true},
		{name: "the owner role", user: "100000000000000004", want: "owner", wantIn: true},
		{name: "the tester role", user: "100000000000000005", want: "tester", wantIn: true},
		{name: "another role", user: "100000000000000003", want: "", wantIn: true},
		{name: "someone outside the server", user: "100000000000000009", want: "", wantIn: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, in, err := roles.Of(context.Background(), tt.user)
			if err != nil || got.Role != tt.want || in != tt.wantIn {
				t.Errorf("Of(%s) = %+v, %t, %v; want the role %q, %t", tt.user, got, in, err, tt.want, tt.wantIn)
			}
		})
	}
}

func TestRolesRefuseHalfTheirConfig(t *testing.T) {
	tests := []struct {
		name, key, value, want string
	}{
		{name: "no token", key: "DISCORD_ROLES_TOKEN", value: "", want: "DISCORD_ROLES_TOKEN"},
		{name: "no server", key: "DISCORD_ROLES_SERVER", value: "", want: "DISCORD_ROLES_SERVER"},
		{name: "a server that is not an id", key: "DISCORD_ROLES_SERVER", value: "ttacommunity", want: "DISCORD_ROLES_SERVER"},
		{name: "an admin role that is not an id", key: "DISCORD_ADMIN_ROLES", value: "600000000000000001,SiteAdmin", want: "DISCORD_ADMIN_ROLES"},
		{name: "an organiser role that is not an id", key: "DISCORD_ORGANISER_ROLES", value: "@everyone", want: "DISCORD_ORGANISER_ROLES"},
		{name: "an empty role between commas", key: "DISCORD_ADMIN_ROLES", value: "600000000000000001,,600000000000000003", want: "DISCORD_ADMIN_ROLES"},
		{name: "one role as both", key: "DISCORD_ORGANISER_ROLES", value: "600000000000000003", want: "both"},
		{name: "one role as owner and tester", key: "DISCORD_TESTER_ROLES", value: "600000000000000004", want: "both"},
		{name: "an owner role that is not an id", key: "DISCORD_OWNER_ROLES", value: "Owner", want: "DISCORD_OWNER_ROLES"},
		{name: "a tester role that is not an id", key: "DISCORD_TESTER_ROLES", value: "Member", want: "DISCORD_TESTER_ROLES"},
		{name: "the server's own id as a role, which everyone holds", key: "DISCORD_ADMIN_ROLES", value: "400000000000000001", want: "everyone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := maps.Clone(rolesEnv)
			env[tt.key] = tt.value
			got, err := openRoles(func(k string) string { return env[k] }, http.DefaultClient, "http://127.0.0.1:1", time.Now)
			if err == nil || got != nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("openRoles = %v, %v; want a refusal naming %s", got, err, tt.want)
			}
			if err != nil && strings.Contains(err.Error(), "invented-token") {
				t.Errorf("the refusal holds the token: %v", err)
			}
		})
	}
	t.Run("no role at all", func(t *testing.T) {
		env := maps.Clone(rolesEnv)
		for _, k := range []string{"DISCORD_OWNER_ROLES", "DISCORD_ADMIN_ROLES", "DISCORD_ORGANISER_ROLES", "DISCORD_TESTER_ROLES"} {
			env[k] = ""
		}
		if got, err := openRoles(func(k string) string { return env[k] }, http.DefaultClient, "http://127.0.0.1:1", time.Now); err == nil || got != nil {
			t.Errorf("openRoles with a token and server but no role = %v, %v; want a refusal", got, err)
		}
	})
	t.Run("only the tester role, which lets nobody into admin", func(t *testing.T) {
		env := maps.Clone(rolesEnv)
		for _, k := range []string{"DISCORD_OWNER_ROLES", "DISCORD_ADMIN_ROLES", "DISCORD_ORGANISER_ROLES"} {
			env[k] = ""
		}
		if got, err := openRoles(func(k string) string { return env[k] }, http.DefaultClient, "http://127.0.0.1:1", time.Now); err == nil || got != nil {
			t.Errorf("openRoles with only a tester role = %v, %v; want a refusal", got, err)
		}
	})
}
