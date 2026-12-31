// Admin's seeding tool: names or a stage's sign-ups in, seeds and groups out, with the CSV file of them. Nothing is stored.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"ttacommunity/backend/internal/seeding"
	"ttacommunity/backend/internal/store"
)

// maxSeeded and maxSeededName are the most players the tool takes and the longest name, in characters.
const (
	maxSeeded     = 4096
	maxSeededName = 100
)

// seedingNames splits a list of names at commas and new lines, leaving out blanks.
func seedingNames(list string) []string {
	names := strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' })
	for i, n := range names {
		names[i] = strings.TrimSpace(n)
	}
	return slices.DeleteFunc(names, func(n string) bool { return n == "" })
}

// badSeeding says what a seeding request lacks, or "" for nothing: it has names or a stage of CGE's, never both.
func badSeeding(b SeedingRequest, names []string) string {
	stage := b.CgeTournament != nil || b.Stage != nil
	switch {
	case stage && (len(names) > 0 || b.CgeTournament == nil || b.Stage == nil || *b.CgeTournament < 1 || *b.Stage < 1):
		return "cge_tournament and stage together, numbers from 1, and no names with them"
	case !stage && (len(names) == 0 || slices.ContainsFunc(names, func(n string) bool { return len([]rune(n)) > maxSeededName })):
		return fmt.Sprintf("give the players' names, each of at most %d characters", maxSeededName)
	case len(names) > maxSeeded:
		return fmt.Sprintf("at most %d players", maxSeeded)
	case b.GroupSize < 2 || b.GroupSize > 64 || b.Groups < 0 || b.Groups > maxSeeded/b.GroupSize:
		return fmt.Sprintf("groups of 2 to 64, for at most %d players", maxSeeded)
	case !b.Ordering.Valid() || !b.Deal.Valid():
		return "a known order and deal"
	}
	return ""
}

// lots draws n players' lots.
func lots(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = rand.Float64()
	}
	return out
}

// seededTimeouts are the seasons a player timed out in, as the API gives them.
func seededTimeouts(timeouts []store.SeededTimeouts) []SeededTimeouts {
	out := make([]SeededTimeouts, len(timeouts))
	for i, o := range timeouts {
		out[i] = SeededTimeouts{Tournament: o.Tournament, Season: o.Season, Games: o.Games, Last: o.Last}
	}
	return out
}

// PostAdminSeeding seeds the players named, or those who joined the stage of CGE's named, and, when they fill the
// groups asked for, deals them.
func (s *server) PostAdminSeeding(ctx context.Context, req PostAdminSeedingRequestObject) (PostAdminSeedingResponseObject, error) {
	var names []string
	if req.Body.Names != nil {
		names = seedingNames(*req.Body.Names)
	}
	if bad := badSeeding(*req.Body, names); bad != "" {
		return PostAdminSeeding400JSONResponse{badRequest400(bad)}, nil
	}
	tournament := ""
	if req.Body.Tournament != nil {
		tournament = *req.Body.Tournament
	}
	var list store.SeedingPlayers
	var err error
	read := true
	if req.Body.CgeTournament != nil {
		list, read, err = s.admins.SeedingSignUps(ctx, *req.Body.CgeTournament, *req.Body.Stage, tournament, s.now())
	} else {
		list, err = s.admins.SeedingPlayers(ctx, names, tournament, s.now())
	}
	switch {
	case errors.Is(err, store.ErrNoTournament):
		return PostAdminSeeding404JSONResponse{notFound404("no such tournament")}, nil
	case err != nil:
		return nil, err
	case !read:
		return PostAdminSeeding404JSONResponse{notFound404("that stage's players have not been read")}, nil
	case len(list.Players) > maxSeeded:
		return PostAdminSeeding400JSONResponse{badRequest400(fmt.Sprintf("at most %d players", maxSeeded))}, nil
	}
	ranks := make([]*int, len(list.Players))
	for i, p := range list.Players {
		ranks[i] = p.Rank
	}
	seeds, err := seeding.Seeds(seeding.Order(req.Body.Ordering), ranks, lots(len(ranks)))
	if err != nil {
		return nil, err
	}
	var groups []int
	if len(seeds) == req.Body.Groups*req.Body.GroupSize {
		if groups, err = seeding.Groups(seeding.Deal(req.Body.Deal), req.Body.Groups, lots(len(seeds))); err != nil {
			return nil, err
		}
	}
	body := Seeding{RatingsMonth: dateOf(list.RatingsMonth), Repeated: orEmpty(list.Repeated), Players: make([]SeededPlayer, len(seeds))}
	rows := [][]string{{"Seed", "Player", "Rank", "Group"}}
	for i, seed := range seeds {
		p := list.Players[seed]
		body.Players[i] = SeededPlayer{Name: p.Name, Given: p.Given, Known: p.Known, Rank: p.Rank, TimedOut: p.TimedOut, Games: p.Games,
			TournamentTimedOut: p.TournamentTimedOut, TournamentGames: p.TournamentGames, Timeouts: seededTimeouts(p.Timeouts)}
		row := []string{strconv.Itoa(i + 1), p.Name, "", ""}
		if p.Rank != nil {
			row[2] = strconv.Itoa(*p.Rank)
		}
		if groups != nil {
			body.Players[i].Group = &groups[i]
			row[3] = strconv.Itoa(groups[i])
		}
		rows = append(rows, row)
	}
	file, err := csvFile(rows)
	if err != nil {
		return nil, err
	}
	body.Csv = file.String()
	return PostAdminSeeding200JSONResponse{Body: body, Headers: PostAdminSeeding200ResponseHeaders{CacheControl: cacheNone}}, nil
}
