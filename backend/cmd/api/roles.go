// Admin by Discord role: which server's roles let people into admin, set up from the environment.
package main

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"ttacommunity/backend/internal/adminroles"
	"ttacommunity/backend/internal/notify"
)

var discordID = regexp.MustCompile(`^[0-9]{17,20}$`)

// openRoles returns the Discord server roles that let people into admin, from getenv's DISCORD_ROLES_TOKEN (the
// token of a bot in the server, which needs no permission there), DISCORD_ROLES_SERVER (the server's id),
// DISCORD_ADMIN_ROLES and DISCORD_ORGANISER_ROLES (role ids, comma-separated). With none set it returns nil:
// admin's own list lets people in. Some set but not the token, the server and a role, or an id that is not
// one, is an error. Discord is called at api over hc.
func openRoles(getenv func(string) string, hc *http.Client, api string, now func() time.Time) (*adminroles.Roles, error) {
	token, server := getenv("DISCORD_ROLES_TOKEN"), getenv("DISCORD_ROLES_SERVER")
	admin, organiser := getenv("DISCORD_ADMIN_ROLES"), getenv("DISCORD_ORGANISER_ROLES")
	if token == "" && server == "" && admin == "" && organiser == "" {
		return nil, nil
	}
	if token == "" {
		return nil, errors.New("DISCORD_ROLES_TOKEN is not set, and admin by Discord role is half set up")
	}
	if !discordID.MatchString(server) {
		return nil, errors.New("DISCORD_ROLES_SERVER must be the Discord server's id")
	}
	cfg := adminroles.Config{Server: server}
	var err error
	if cfg.Admin, err = roleIDs("DISCORD_ADMIN_ROLES", admin, server); err != nil {
		return nil, err
	}
	if cfg.Organiser, err = roleIDs("DISCORD_ORGANISER_ROLES", organiser, server); err != nil {
		return nil, err
	}
	if len(cfg.Admin)+len(cfg.Organiser) == 0 {
		return nil, errors.New("DISCORD_ADMIN_ROLES and DISCORD_ORGANISER_ROLES name no role, and admin by Discord role is half set up")
	}
	for _, id := range cfg.Admin {
		if slices.Contains(cfg.Organiser, id) {
			return nil, fmt.Errorf("role %s is in both DISCORD_ADMIN_ROLES and DISCORD_ORGANISER_ROLES", id)
		}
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
