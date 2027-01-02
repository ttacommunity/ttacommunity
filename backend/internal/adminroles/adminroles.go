// Package adminroles decides each person's level (owner, admin, organiser, tester) from the roles they hold in one
// Discord server.
package adminroles

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"ttacommunity/backend/internal/notify"
)

// keep is how long an answer from Discord is used before it is asked again: how long a removed role still works.
const keep = time.Minute

// Server is a Discord server's members, as a bot in it is told them.
type Server interface {
	Member(ctx context.Context, guild, user string) (notify.GuildMember, bool, error)
	Members(ctx context.Context, guild string) ([]notify.GuildMember, error)
}

// Config is the server whose roles count, and the role ids that make each level.
type Config struct {
	Server                          string
	Owner, Admin, Organiser, Tester []string
}

// Person is someone in the server: their Discord id, the name they go by there, and the level their server
// roles make them, "owner", "admin", "organiser", "tester" or "" for none.
type Person struct {
	DiscordID, Name, Role string
}

type answer struct {
	person   Person
	inServer bool
	at       time.Time
}

// Roles answers from Discord, keeping each answer for a minute.
type Roles struct {
	bot Server
	cfg Config
	now func() time.Time

	mu         sync.Mutex
	seen       map[string]answer
	everyone   []Person
	everyoneAt time.Time
}

// New returns Roles asking bot about cfg's server, telling the time by now.
func New(bot Server, cfg Config, now func() time.Time) *Roles {
	return &Roles{bot: bot, cfg: cfg, now: now, seen: map[string]answer{}}
}

// Of returns the person with this Discord id as the server has them, and whether they are in the server at
// all. When Discord cannot say it returns an error, never an old answer.
func (r *Roles) Of(ctx context.Context, discordID string) (Person, bool, error) {
	now := r.now()
	r.mu.Lock()
	a, ok := r.seen[discordID]
	r.mu.Unlock()
	if ok && now.Sub(a.at) < keep {
		return a.person, a.inServer, nil
	}
	m, in, err := r.bot.Member(ctx, r.cfg.Server, discordID)
	if err != nil {
		return Person{}, false, err
	}
	a = answer{inServer: in, at: now}
	if in {
		a.person = r.person(m)
	}
	r.mu.Lock()
	for id, old := range r.seen {
		if now.Sub(old.at) >= keep {
			delete(r.seen, id)
		}
	}
	r.seen[discordID] = a
	r.mu.Unlock()
	return a.person, a.inServer, nil
}

// Everyone returns the people the server's roles give a level, by name, bots left out. When
// Discord cannot say it returns an error, never an old list.
func (r *Roles) Everyone(ctx context.Context) ([]Person, error) {
	now := r.now()
	r.mu.Lock()
	kept, at := r.everyone, r.everyoneAt
	r.mu.Unlock()
	if !at.IsZero() && now.Sub(at) < keep {
		return slices.Clone(kept), nil
	}
	members, err := r.bot.Members(ctx, r.cfg.Server)
	if err != nil {
		return nil, err
	}
	people := []Person{}
	for _, m := range members {
		if p := r.person(m); p.Role != "" && !m.Bot {
			people = append(people, p)
		}
	}
	slices.SortFunc(people, func(a, b Person) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.DiscordID, b.DiscordID))
	})
	r.mu.Lock()
	r.everyone, r.everyoneAt = people, now
	r.mu.Unlock()
	return slices.Clone(people), nil
}

// person returns m with the highest level their server roles give them, "" for none.
func (r *Roles) person(m notify.GuildMember) Person {
	has := func(wanted []string) bool {
		return slices.ContainsFunc(m.Roles, func(id string) bool { return slices.Contains(wanted, id) })
	}
	p := Person{DiscordID: m.ID, Name: m.Name}
	switch {
	case has(r.cfg.Owner):
		p.Role = "owner"
	case has(r.cfg.Admin):
		p.Role = "admin"
	case has(r.cfg.Organiser):
		p.Role = "organiser"
	case has(r.cfg.Tester):
		p.Role = "tester"
	}
	return p
}
