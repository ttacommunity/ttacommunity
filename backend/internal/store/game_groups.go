// The groups of a stage that no points add up in, for the Tournaments page: their players and how each game ended.
package store

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
)

// GroupStatus is how far a group has got.
type GroupStatus string

// The statuses of a group: no game started, some still to finish, all over.
const (
	GroupWaiting  GroupStatus = "waiting"
	GroupRunning  GroupStatus = "running"
	GroupFinished GroupStatus = "finished"
)

// GameGroup is a group without a table: its players and its games in order. Match is whether the same players meet in
// every one of several games, so that the games each won decide it.
type GameGroup struct {
	Name    string
	Status  GroupStatus
	Match   bool
	Players []GroupPlayer
	Games   []GroupGame
}

// GroupPlayer is a player of a group. Won is the games of a match they won alone, 0 outside a match.
type GroupPlayer struct {
	id   int64
	Name string
	Won  int
}

// GroupGame is a game of a group: Number is its number there, nil for none, and State played, running or prepared.
// Seats are in place order, or in the order of the group's players in a match.
type GroupGame struct {
	id     int64
	Number *int
	State  string
	Seats  []GroupSeat
}

// GroupSeat is a player of a game. Place is nil until it is played, and Score nil for a player without one, such as
// one who resigned. Outcome is "" where it is not known.
type GroupSeat struct {
	id      int64
	Name    string
	Place   *int
	Score   *float64
	Outcome string
}

// shownGroupGames is the SQL condition of a game g that a group lists.
const shownGroupGames = `g.state IN ('played', 'running', 'prepared')`

// peopledStage is the SQL condition of a stage st with a group that has a player or a game to list.
const peopledStage = `EXISTS (SELECT FROM groups gr WHERE gr.stage_id = st.stage_id AND (
	EXISTS (SELECT FROM group_members m WHERE m.group_id = gr.group_id)
	OR EXISTS (SELECT FROM games g JOIN seats USING (game_id) WHERE g.group_id = gr.group_id AND ` + shownGroupGames + `)))`

// gameGroups returns the groups of a stage that have players but no table in run: neither points nor, by its
// name or its games, one of a league's groups named in tabled.
func (r *RatingsReader) gameGroups(ctx context.Context, run, stage int64, tabled []string) ([]GameGroup, error) {
	fail := func(err error) ([]GameGroup, error) { return nil, fmt.Errorf("reading a stage's groups: %w", err) }
	rows, err := r.pool.Query(ctx, `
		SELECT gr.group_id, gr.name, coalesce(gr.cge_state, '') FROM groups gr
		WHERE gr.stage_id = $2 AND gr.name <> ALL($3)
		  AND NOT EXISTS (SELECT FROM points_tables x WHERE x.run_id = $1 AND x.stage_id = $2 AND coalesce(x.group_id, gr.group_id) = gr.group_id)
		  AND NOT EXISTS (SELECT FROM games g JOIN tournament_games x ON x.run_id = $1 AND x.match_id = g.game_id
			WHERE g.group_id = gr.group_id AND x.group_label = ANY($3))
		ORDER BY gr.cge_group NULLS LAST, length(gr.name), gr.name, gr.group_id`, run, stage, append([]string{}, tabled...))
	if err != nil {
		return fail(err)
	}
	var ids []int64
	var names, states []string
	var id int64
	var name, state string
	if _, err = pgx.ForEachRow(rows, []any{&id, &name, &state}, func() error {
		ids, names, states = append(ids, id), append(names, name), append(states, state)
		return nil
	}); err != nil {
		return fail(err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT m.group_id, m.player_id, `+shownPlayer("p")+` AS name
		FROM group_members m JOIN players p USING (player_id) WHERE m.group_id = ANY($1) ORDER BY name, m.player_id`, ids)
	if err != nil {
		return fail(err)
	}
	members := map[int64][]GroupPlayer{}
	var p GroupPlayer
	if _, err = pgx.ForEachRow(rows, []any{&id, &p.id, &p.Name}, func() error {
		members[id] = append(members[id], p)
		return nil
	}); err != nil {
		return fail(err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT g.group_id, g.game_id, g.game_number, g.state, s.player_id, `+shownPlayer("p")+` AS name,
			CASE WHEN g.state = 'played' THEN s.place END AS placed,
			CASE WHEN g.state = 'played' AND coalesce(s.outcome, 'finished') = 'finished' THEN s.culture END,
			CASE WHEN g.state = 'played' THEN coalesce(s.outcome, '') ELSE '' END
		FROM games g JOIN seats s USING (game_id) JOIN players p USING (player_id)
		WHERE g.group_id = ANY($1) AND `+shownGroupGames+`
		ORDER BY g.game_number NULLS LAST, g.date, g.game_id, placed, name, s.seat`, ids)
	if err != nil {
		return fail(err)
	}
	games := map[int64][]GroupGame{}
	var g GroupGame
	var s GroupSeat
	if _, err = pgx.ForEachRow(rows, []any{&id, &g.id, &g.Number, &g.State, &s.id, &s.Name, &s.Place, &s.Score, &s.Outcome}, func() error {
		of := games[id]
		if len(of) == 0 || of[len(of)-1].id != g.id {
			of = append(of, g)
		}
		of[len(of)-1].Seats = append(of[len(of)-1].Seats, s)
		games[id] = of
		return nil
	}); err != nil {
		return fail(err)
	}

	got := make([]GameGroup, 0, len(ids))
	for i, id := range ids {
		if len(members[id])+len(games[id]) > 0 {
			got = append(got, newGameGroup(names[i], states[i], members[id], games[id]))
		}
	}
	return got, nil
}

// newGameGroup puts a group together from CGE's state for it ("" for none), its members and its games. One CGE has
// finished drops the games never played to an end, and a player who sat in a game without being a member is added.
func newGameGroup(name, state string, members []GroupPlayer, games []GroupGame) GameGroup {
	played := func(g GroupGame) bool { return g.State == "played" }
	got := GameGroup{Name: name, Status: groupStatus(state, games), Players: members, Games: games}
	if got.Status == GroupFinished {
		got.Games = slices.DeleteFunc(slices.Clone(games), func(g GroupGame) bool { return !played(g) })
	}
	at := func(id int64) int {
		return slices.IndexFunc(got.Players, func(p GroupPlayer) bool { return p.id == id })
	}
	for _, g := range got.Games {
		for _, s := range g.Seats {
			if at(s.id) < 0 {
				got.Players = append(got.Players, GroupPlayer{id: s.id, Name: s.Name})
			}
		}
	}
	got.Match = sameSeats(got.Games)
	if !got.Match {
		return got
	}
	for _, g := range got.Games {
		if first := firsts(g); len(first) == 1 {
			got.Players[at(first[0])].Won++
		}
	}
	slices.SortStableFunc(got.Players, func(a, b GroupPlayer) int { return b.Won - a.Won })
	for _, g := range got.Games {
		slices.SortStableFunc(g.Seats, func(a, b GroupSeat) int { return at(a.id) - at(b.id) })
	}
	return got
}

// groupStatus is how far a group in CGE's state has got; its games say where CGE does not.
func groupStatus(state string, games []GroupGame) GroupStatus {
	count := map[string]int{}
	for _, g := range games {
		count[g.State]++
	}
	switch {
	case state == "finished", state == "" && count["played"] > 0 && count["played"] == len(games):
		return GroupFinished
	case state == "running", count["played"]+count["running"] > 0:
		return GroupRunning
	}
	return GroupWaiting
}

// firsts returns the players placed first in a game: several when it was level, none before it is played.
func firsts(g GroupGame) []int64 {
	var ids []int64
	for _, s := range g.Seats {
		if s.Place != nil && *s.Place == 1 {
			ids = append(ids, s.id)
		}
	}
	return ids
}

// sameSeats reports whether games are several, all between the same players.
func sameSeats(games []GroupGame) bool {
	seated := func(g GroupGame) []int64 {
		ids := make([]int64, len(g.Seats))
		for i, s := range g.Seats {
			ids[i] = s.id
		}
		slices.Sort(ids)
		return ids
	}
	return len(games) > 1 && !slices.ContainsFunc(games, func(g GroupGame) bool { return !slices.Equal(seated(g), seated(games[0])) })
}
