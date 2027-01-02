// Levels by Discord role: which server's roles make owners, admins, organisers and testers, set up from the
// environment.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"ttacommunity/backend/internal/adminroles"
	"ttacommunity/backend/internal/notify"
	"ttacommunity/backend/internal/store"
)

var discordID = regexp.MustCompile(`^[0-9]{17,20}$`)

// roleSettings are the settings naming the roles of each level, highest first.
var roleSettings = []string{"DISCORD_OWNER_ROLES", "DISCORD_ADMIN_ROLES", "DISCORD_ORGANISER_ROLES", "DISCORD_TESTER_ROLES"}

// openRoles returns the Discord server roles that give people their levels, from getenv's DISCORD_ROLES_TOKEN
// (the token of a bot in the server, which needs no permission there), DISCORD_ROLES_SERVER (the server's id)
// and roleSettings (role ids, comma-separated). With none set it returns nil: admin's own list decides. Some
// set but not the token, the server and a role that lets someone into admin, a role in two settings, or an id
// that is not one, is an error. Discord is called at api over hc.
func openRoles(getenv func(string) string, hc *http.Client, api string, now func() time.Time) (*adminroles.Roles, error) {
	token, server := getenv("DISCORD_ROLES_TOKEN"), getenv("DISCORD_ROLES_SERVER")
	if token == "" && server == "" && !slices.ContainsFunc(roleSettings, func(k string) bool { return getenv(k) != "" }) {
		return nil, nil
	}
	if token == "" {
		return nil, errors.New("DISCORD_ROLES_TOKEN is not set, and admin by Discord role is half set up")
	}
	if !discordID.MatchString(server) {
		return nil, errors.New("DISCORD_ROLES_SERVER must be the Discord server's id")
	}
	lists := make([][]string, len(roleSettings))
	seen := map[string]string{}
	for i, key := range roleSettings {
		ids, err := roleIDs(key, getenv(key), server)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if other, ok := seen[id]; ok {
				return nil, fmt.Errorf("role %s is in both %s and %s", id, other, key)
			}
			seen[id] = key
		}
		lists[i] = ids
	}
	cfg := adminroles.Config{Server: server, Owner: lists[0], Admin: lists[1], Organiser: lists[2], Tester: lists[3]}
	if len(cfg.Owner)+len(cfg.Admin)+len(cfg.Organiser) == 0 {
		return nil, errors.New("DISCORD_OWNER_ROLES, DISCORD_ADMIN_ROLES and DISCORD_ORGANISER_ROLES name no role, and levels by Discord role are half set up")
	}
	return adminroles.New(notify.NewBot(hc, api, token), cfg, now), nil
}

// roleIDs reads the comma-separated role ids of the setting named key, refusing one that is not an id or is
// the server's own id, which is the role everyone in it holds.
func roleIDs(key, value, server string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var ids []string
	for _, id := range strings.Split(value, ",") {
		id = strings.TrimSpace(id)
		if !discordID.MatchString(id) {
			return nil, fmt.Errorf("%s must be Discord role ids separated by commas", key)
		}
		if id == server {
			return nil, fmt.Errorf("%s names the role everyone in the server holds", key)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// roleHolders is the Discord server as the sync reads it; roleFollower the admins table it keeps in step.
type roleHolders interface {
	Everyone(ctx context.Context) ([]adminroles.Person, error)
}

type roleFollower interface {
	FollowRoles(ctx context.Context, people []store.Admin) error
}

// followRolesEvery is how often the admins table is brought in step with the server's roles.
const followRolesEvery = time.Minute

// followRoles brings admins in step with holders every followRolesEvery until ctx ends.
func followRoles(ctx context.Context, holders roleHolders, admins roleFollower, log *slog.Logger) {
	for {
		followRolesOnce(ctx, holders, admins, log)
		select {
		case <-ctx.Done():
			return
		case <-time.After(followRolesEvery):
		}
	}
}

// followRolesOnce records in admins everyone holders gives a level. When Discord cannot say, it logs an error
// and leaves the table at Discord's last answer, however old.
func followRolesOnce(ctx context.Context, holders roleHolders, admins roleFollower, log *slog.Logger) {
	people, err := holders.Everyone(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("reading the Discord server's roles failed; the site keeps the levels it last had", "err", err)
		}
		return
	}
	rows := make([]store.Admin, len(people))
	for i, p := range people {
		rows[i] = store.Admin{DiscordID: p.DiscordID, Name: p.Name, Role: p.Role}
	}
	if err := admins.FollowRoles(ctx, rows); err != nil && ctx.Err() == nil {
		log.Error("recording the Discord server's roles failed", "err", err)
	}
}
