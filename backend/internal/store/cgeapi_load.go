// Loading what CGE's API gave: each game is matched to one of ours in its group or added to it, and CGE's id for
// each player is learned from the seats. PlanCGEAPI reads, ApplyCGEAPI writes one import batch.
package store

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ttacommunity/backend/internal/cge"
	"ttacommunity/backend/internal/cgeextract"
)

// CGEAPITournament is a tournament as CGE's API gave it, with the stages read of it.
type CGEAPITournament struct {
	cge.Tournament
	Stages []CGEAPIStage
}

// CGEAPIStage is a stage with its settings (nil for none read), its games by group, and its groups' standings.
type CGEAPIStage struct {
	cge.StageRef
	Settings  *cge.StageSettings
	Groups    []cge.GameGroup
	Standings []cge.Group
}

// Why a load leaves a game of CGE's unwritten.
const (
	HeldPlayer = "a player we cannot tell"
	HeldGroup  = "a group of ours without CGE's id may be its group"
	HeldCode   = "a game of ours that was replaced or removed has its share code"
	HeldResult = "a result without the place or score it needs"
	HeldCopy   = "a game of ours has its players, with another result or in another group"
)

// CGEAPIGame is one of CGE's games as a load meets it: CGE's name and id for its group, our group for that (0 for
// none yet), our game it
// matches (0 for a new one), our player for each seat (0 for a seat without an account), and why it is held back
// ("" when it is written). ByCode says our game was found by its share code; then Elsewhere says ours sits in
// another group than ours for CGE's group, and Differs that ours was played with another result.
type CGEAPIGame struct {
	Tournament, Stage          int
	Group                      string
	GroupID                    int
	Game                       cge.Game
	OurGroup, OurGame          int64
	Players                    []int64
	Held                       string
	ByCode, Elsewhere, Differs bool
}

// CGEAPIPlan is how CGE's games meet ours, before anything is written: the tournaments left out as seasons run on
// this site, every other game that has a share code, our player for each of CGE's ids not held yet, and the login
// of each of CGE's ids to add a player for. Skipped counts, by CGE's state, the games with no share code, which
// are not loaded; Dropped counts the timed-out seats left out of their games as players who never played them.
type CGEAPIPlan struct {
	RunHere []int
	Games   []CGEAPIGame
	Learned map[string]int64
	New     map[string]string
	Skipped map[string]int
	Dropped int
	// Groups are CGE's groups by CGE's id, with ours for each.
	Groups map[int]CGEAPIGroup
}

// GroupsUntold lists CGE's groups ("tournament/stage/name") that ours cannot be told for.
func (p CGEAPIPlan) GroupsUntold() []string {
	var untold []string
	for _, g := range p.Groups {
		if g.Untold {
			untold = append(untold, g.place())
		}
	}
	slices.Sort(untold)
	return untold
}

// PlanCGEAPI matches the games of tournaments to ours, writing nothing. A game is ours by its share code, wherever
// ours sits; one with no share code yet is counted and left out. A group is ours by CGE's id for it, else as
// tellGroups says. A player is ours by CGE's id, else by the seat of the matched
// game, else by a login only one player has as a name. A login no player has is a player to add, whose seats hold
// 0 until then; a game with a player none of those tell (a login several have, a deleted account) is held back.
func PlanCGEAPI(ctx context.Context, pool *pgxpool.Pool, tournaments []CGEAPITournament) (CGEAPIPlan, error) {
	plan := CGEAPIPlan{Learned: map[string]int64{}, New: map[string]string{}, Skipped: map[string]int{}}
	var all []int
	var ids, logins, codes []string
	for _, t := range tournaments {
		all = append(all, t.ID)
		for _, st := range t.Stages {
			for _, gr := range st.Groups {
				for _, g := range gr.Games {
					if g.ShareCode != "" {
						codes = append(codes, g.ShareCode)
					}
					for _, s := range g.Players {
						if s.Player != nil {
							ids, logins = append(ids, s.Player.ID), append(logins, strings.ToLower(s.Player.Login))
						}
					}
				}
			}
			for _, p := range listed(st.Standings) {
				ids, logins = append(ids, p.ID), append(logins, strings.ToLower(p.Login))
			}
		}
	}
	var err error
	if plan.RunHere, err = collect[int](ctx, pool, `
		SELECT c.cge_tournament FROM cge_tournaments c JOIN tournaments t USING (tournament_id)
		WHERE t.run_here AND c.cge_tournament = ANY($1::int[]) ORDER BY 1`, all); err != nil {
		return CGEAPIPlan{}, fmt.Errorf("reading the CGE tournaments run on this site: %w", err)
	}
	known, err := pairs[string](ctx, pool, "SELECT cge_id, player_id FROM cge_ids WHERE cge_id = ANY($1)", ids)
	if err != nil {
		return CGEAPIPlan{}, fmt.Errorf("reading the CGE ids we hold: %w", err)
	}
	named, err := pairs[string](ctx, pool, `
		SELECT x, CASE WHEN count(*) = 1 THEN min(p.player_id) ELSE 0 END FROM (SELECT DISTINCT unnest($1::text[])) AS l(x) JOIN LATERAL (
			SELECT player_id FROM player_accounts WHERE lower(name) = x AND NOT deleted
			UNION SELECT player_id FROM players WHERE lower(name) = x) p ON true
		WHERE x <> '' GROUP BY x`, logins)
	if err != nil {
		return CGEAPIPlan{}, fmt.Errorf("reading the players of the logins: %w", err)
	}
	taken, err := collect[string](ctx, pool, "SELECT share_code FROM games WHERE share_code = ANY($1)", codes)
	if err != nil {
		return CGEAPIPlan{}, fmt.Errorf("reading the share codes we hold: %w", err)
	}
	coded, err := gamesByCode(ctx, pool, codes)
	if err != nil {
		return CGEAPIPlan{}, fmt.Errorf("reading our games of the share codes: %w", err)
	}
	if plan.Groups, err = planGroups(ctx, pool, tournaments, plan.RunHere, coded); err != nil {
		return CGEAPIPlan{}, fmt.Errorf("matching CGE's groups to ours: %w", err)
	}
	who := func(p cge.Player) int64 {
		if id := known[p.ID]; id != 0 {
			return id
		}
		if id := plan.Learned[p.ID]; id != 0 {
			return id
		}
		return named[strings.ToLower(p.Login)]
	}
	fresh := func(p cge.Player) bool {
		_, has := named[strings.ToLower(p.Login)]
		return p.Login != "" && !has && known[p.ID] == 0
	}
	for _, t := range tournaments {
		if slices.Contains(plan.RunHere, t.ID) {
			continue
		}
		for _, st := range t.Stages {
			for _, gr := range st.Groups {
				gr.Games = playedSeats(&plan, gr, st.Standings)
				if err := planGroup(ctx, pool, &plan, t.ID, st.Number, gr, who, fresh, known, taken, coded); err != nil {
					return CGEAPIPlan{}, fmt.Errorf("matching CGE tournament %d's stage %d: %w", t.ID, st.Number, err)
				}
			}
			for _, p := range listed(st.Standings) {
				switch ours := who(p); {
				case known[p.ID] != 0 || plan.Learned[p.ID] != 0:
				case ours != 0:
					plan.Learned[p.ID] = ours
				case fresh(p):
					plan.New[p.ID] = p.Login
				}
			}
		}
	}
	return plan, nil
}

// members returns the players CGE lists in a group: those of its standings, then its others.
func members(gr cge.Group) []cge.Player {
	var all []cge.Player
	for _, s := range gr.Standings {
		all = append(all, s.Player)
	}
	return append(all, gr.Players...)
}

// listed returns the players CGE lists in the regular groups of groups.
func listed(groups []cge.Group) []cge.Player {
	var all []cge.Player
	for _, gr := range groups {
		if gr.Type == "regular" {
			all = append(all, members(gr)...)
		}
	}
	return all
}

// codedGame is a game of ours found by its share code, with the group it sits in.
type codedGame struct {
	cge.OurGame
	group int64
}

// gamesByCode returns our games of codes by share code, but those replaced or removed.
func gamesByCode(ctx context.Context, pool *pgxpool.Pool, codes []string) (map[string]codedGame, error) {
	rows, err := pool.Query(ctx, `
		SELECT g.game_id, coalesce(g.cge_name, ''), g.share_code, g.state = 'played', coalesce(g.group_id, 0),
		       coalesce(s.player_id, 0), coalesce(s.starting_position + 1, 0), coalesce(s.culture, 0)
		FROM games g LEFT JOIN seats s USING (game_id)
		WHERE g.share_code = ANY($1) AND g.state NOT IN ('replaced', 'removed')
		ORDER BY g.game_id, s.seat`, codes)
	if err != nil {
		return nil, err
	}
	got := map[string]codedGame{}
	var o codedGame
	var s cge.OurSeat
	_, err = pgx.ForEachRow(rows, []any{&o.ID, &o.Name, &o.ShareCode, &o.Played, &o.group, &s.Player, &s.Position, &s.Culture}, func() error {
		held, ok := got[o.ShareCode]
		if !ok {
			held = o
		}
		if s.Player != 0 {
			held.Seats = append(slices.Clone(held.Seats), s)
		}
		got[o.ShareCode] = held
		return nil
	})
	return got, err
}

// playedSeats returns gr's games that have a share code, counting the others in plan.Skipped, each without the
// timed-out seats of players who never played it. CGE lists a player taken out of a group before its game started
// as a seat that timed out, and lists that player nowhere in the stage: not in a group's standings, nor among the
// players of a bye or dropped group (where one who abandons the tournament, whose time-outs are real, is moved).
// Such a seat is left out and counted in plan.Dropped, the rest keeping their order from seat 1. A stage with no
// groups read keeps every seat.
func playedSeats(plan *CGEAPIPlan, gr cge.GameGroup, stage []cge.Group) []cge.Game {
	var games []cge.Game
	for _, g := range gr.Games {
		if g.ShareCode == "" {
			plan.Skipped[g.State]++
			continue
		}
		games = append(games, g)
	}
	listed := map[string]bool{}
	for _, group := range stage {
		for _, row := range group.Standings {
			listed[row.Player.ID] = true
		}
		for _, p := range group.Players {
			listed[p.ID] = true
		}
	}
	if len(listed) == 0 {
		return games
	}
	for i, g := range games {
		if g.State != "finished" {
			continue
		}
		kept := slices.DeleteFunc(slices.Clone(g.Players), func(s cge.Seat) bool {
			return s.Player != nil && s.Result == cgeextract.TimedOut && !listed[s.Player.ID]
		})
		if len(kept) == len(g.Players) {
			continue
		}
		plan.Dropped += len(g.Players) - len(kept)
		for n := range kept {
			kept[n].Seat = n + 1
		}
		games[i].Players = kept
	}
	return games
}

// planGroup adds one CGE group's games to plan: each is our game of its share code (coded), or one to add to the
// group of ours plan tells for it. who tells our player for CGE's, and fresh whether CGE's player is one to add.
func planGroup(ctx context.Context, pool *pgxpool.Pool, plan *CGEAPIPlan, tournament, stage int, gr cge.GameGroup,
	who func(cge.Player) int64, fresh func(cge.Player) bool, known map[string]int64, taken []string, coded map[string]codedGame) error {
	told := plan.Groups[gr.ID]
	group := told.Ours
	var err error
	// For a group new to us, the games we hold anywhere in the CGE stage are looked at for copies only.
	var ours, elsewhere []cge.OurGame
	switch {
	case group != 0:
		ours, err = ourGames(ctx, pool, []int64{group})
	case !told.Untold:
		var inStage pgx.Rows
		if inStage, err = pool.Query(ctx, `
			SELECT gr.group_id FROM groups gr JOIN stages st USING (stage_id)
			WHERE (gr.cge_tournament = $1 AND gr.cge_stage_number = $2) OR (st.cge_tournament = $1 AND st.cge_stage_number = $2)`,
			tournament, stage); err != nil {
			return err
		}
		var others []int64
		if others, err = pgx.CollectRows(inStage, pgx.RowTo[int64]); err == nil {
			elsewhere, err = ourGames(ctx, pool, others)
		}
	}
	if err != nil {
		return err
	}
	seats := map[int64][]cge.OurSeat{}
	for _, o := range ours {
		seats[o.ID] = o.Seats
	}
	used := map[int64]bool{}
	for _, g := range gr.Games {
		if o, ok := coded[g.ShareCode]; ok {
			used[o.ID], seats[o.ID] = true, o.Seats
		}
	}
	for _, g := range gr.Games {
		e := CGEAPIGame{Tournament: tournament, Stage: stage, Group: gr.Name, GroupID: gr.ID, Game: g, OurGroup: group}
		if o, ok := coded[g.ShareCode]; ok {
			e.OurGame, e.ByCode, e.Elsewhere, e.OurGroup = o.ID, true, o.group != group, o.group
			e.Differs = o.Played && g.State == "finished" && !cge.SameScores(g, o.OurGame, who)
		}
		e.Players = cge.SeatPlayers(g, seats[e.OurGame], who)
		untold := false
		for n, s := range g.Players {
			untold = untold || (s.Player != nil && e.Players[n] == 0 && !fresh(*s.Player))
		}
		switch {
		case told.Untold && !e.ByCode:
			e.Held = HeldGroup
		case untold:
			e.Held = HeldPlayer
		case !placeable(g):
			e.Held = HeldResult
		case e.OurGame == 0 && slices.Contains(taken, g.ShareCode):
			e.Held = HeldCode
		case e.OurGame == 0 && slices.ContainsFunc(slices.Concat(ours, elsewhere), func(o cge.OurGame) bool {
			return !used[o.ID] && cge.SamePlayers(g, o, who)
		}):
			e.Held = HeldCopy
		}
		if e.Held == "" {
			for n, s := range g.Players {
				switch {
				case s.Player == nil || known[s.Player.ID] != 0 || plan.Learned[s.Player.ID] != 0:
				case e.Players[n] == 0:
					plan.New[s.Player.ID] = s.Player.Login
				default:
					plan.Learned[s.Player.ID] = e.Players[n]
				}
			}
		}
		plan.Games = append(plan.Games, e)
	}
	return nil
}

// ourGames returns the games we hold in groups, in their order, but those replaced or removed.
func ourGames(ctx context.Context, pool *pgxpool.Pool, groups []int64) ([]cge.OurGame, error) {
	rows, err := pool.Query(ctx, `
		SELECT g.game_id, coalesce(g.cge_name, ''), coalesce(g.share_code, ''), g.state = 'played',
		       coalesce(s.player_id, 0), coalesce(s.starting_position + 1, 0), coalesce(s.culture, 0)
		FROM games g LEFT JOIN seats s USING (game_id)
		WHERE g.group_id = ANY($1) AND g.state NOT IN ('replaced', 'removed')
		ORDER BY g.game_number NULLS LAST, g.game_id, s.seat`, groups)
	if err != nil {
		return nil, err
	}
	var ours []cge.OurGame
	var o cge.OurGame
	var s cge.OurSeat
	_, err = pgx.ForEachRow(rows, []any{&o.ID, &o.Name, &o.ShareCode, &o.Played, &s.Player, &s.Position, &s.Culture}, func() error {
		if n := len(ours); n == 0 || ours[n-1].ID != o.ID {
			ours = append(ours, o)
		}
		if s.Player != 0 {
			ours[len(ours)-1].Seats = append(ours[len(ours)-1].Seats, s)
		}
		return nil
	})
	return ours, err
}

// placeable reports whether cgeextract.Places can place g's seats: each is numbered within the game, a finished
// one has CGE's standing and a resigned one its score.
func placeable(g cge.Game) bool {
	return !slices.ContainsFunc(g.Players, func(s cge.Seat) bool {
		return s.Seat < 1 || s.Seat > len(g.Players) || (s.Result == cgeextract.Finished && s.Standing == nil) ||
			(s.Result == cgeextract.Resigned && s.Score == nil)
	})
}

// pairs runs a query of a key and a player id with one list argument, and returns the ids by key.
func pairs[K comparable](ctx context.Context, pool *pgxpool.Pool, query string, list any) (map[K]int64, error) {
	rows, err := pool.Query(ctx, query, list)
	if err != nil {
		return nil, err
	}
	got := map[K]int64{}
	var k K
	var id int64
	_, err = pgx.ForEachRow(rows, []any{&k, &id}, func() error {
		got[k] = id
		return nil
	})
	return got, err
}

// CGEAPIApplied counts what a load of CGE's API answer wrote: the games matched to ours and how many of those took
// a new state, the games added, those held back by reason, those of a league season that cannot be told
// (Unplaced), CGE's ids learned, the players added for logins no player had, and the groups, hidden series and
// catalogue tournaments made.
type CGEAPIApplied struct {
	BatchID                           int64
	Matched, Updated, Added, Unplaced int
	Held                              map[string]int
	IDsLearned, PlayersAdded          int
	// SettingsWritten counts our stages whose settings changed.
	SettingsWritten                            int
	GroupsAdded, SeriesAdded, TournamentsAdded int
	// GroupsLinked counts our groups that took CGE's id, and GroupsNamed those that took its name for them.
	GroupsLinked, GroupsNamed int
	// GroupsDropped counts our groups without a game that CGE lists no more, which are deleted; GroupsUnlisted are
	// those with games ("tournament/stage/name"), which are kept.
	GroupsDropped  int
	GroupsUnlisted []string
	// GroupsRead counts our groups that took CGE's state and games by state; GroupsLeft, CGE's groups that took
	// none: ours cannot be told.
	GroupsRead, GroupsLeft int
}

// ApplyCGEAPI writes plan (PlanCGEAPI's, of the same tournaments) as one import batch, in one transaction: CGE's
// id for each player learned; a player, with CGE's id, for each login to add; each matched game's CGE name, its share code where ours has none, and, while ours
// is not played yet, its state and result; each new game with its seats, in our group for its CGE group, made
// with its stage as the extract load makes them; and the tournaments in the catalogue. A game we hold as played
// keeps its result, and one changed in admin its state. now dates a game with no time of its own.
func ApplyCGEAPI(ctx context.Context, pool *pgxpool.Pool, tournaments []CGEAPITournament, plan CGEAPIPlan, now time.Time) (CGEAPIApplied, error) {
	return applyCGEAPI(ctx, pool, tournaments, plan, now, true)
}

// DryRunCGEAPI is ApplyCGEAPI rolled back: what the load would write, counted, with nothing written.
func DryRunCGEAPI(ctx context.Context, pool *pgxpool.Pool, tournaments []CGEAPITournament, plan CGEAPIPlan, now time.Time) (CGEAPIApplied, error) {
	return applyCGEAPI(ctx, pool, tournaments, plan, now, false)
}

// The file CGE's API games are recorded as coming from.
const apiFile = "cge-api"

// apiLoad is one load of CGE's API answer under way: its transaction, what it has counted, and what it has looked
// up once: our series by CGE tournament, our group by CGE's id (told by the plan, or made), each group's game numbers and how its games are named.
type apiLoad struct {
	tx       pgx.Tx
	got      CGEAPIApplied
	now      time.Time
	linked   map[int]int64
	told     map[int]CGEAPIGroup
	groups   map[int]int64
	numbers  map[int64][]int
	prefixes map[int64]string
	stages   map[int64]*string
	lastGame time.Time
	added    map[string]int64
}

// applyCGEAPI is ApplyCGEAPI, committing only with commit.
func applyCGEAPI(ctx context.Context, pool *pgxpool.Pool, tournaments []CGEAPITournament, plan CGEAPIPlan, now time.Time, commit bool) (CGEAPIApplied, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return CGEAPIApplied{}, fmt.Errorf("starting the load of CGE's API: %w", err)
	}
	defer tx.Rollback(ctx)
	l := apiLoad{tx: tx, now: now, told: plan.Groups, groups: map[int]int64{}, numbers: map[int64][]int{}, prefixes: map[int64]string{},
		stages: map[int64]*string{}, got: CGEAPIApplied{Held: map[string]int{}}}
	if err := tx.QueryRow(ctx, "INSERT INTO import_batches (source) VALUES ('load') RETURNING batch_id").Scan(&l.got.BatchID); err != nil {
		return CGEAPIApplied{}, fmt.Errorf("starting an import batch: %w", err)
	}
	if l.linked, err = cgeSeries(ctx, tx); err != nil {
		return CGEAPIApplied{}, fmt.Errorf("reading the CGE tournaments we link: %w", err)
	}
	for id, player := range plan.Learned {
		tag, err := tx.Exec(ctx, "INSERT INTO cge_ids (cge_id, player_id, batch_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING",
			id, player, l.got.BatchID)
		if err != nil {
			return CGEAPIApplied{}, fmt.Errorf("recording CGE's ids: %w", err)
		}
		l.got.IDsLearned += int(tag.RowsAffected())
	}
	if err := l.addPlayers(ctx, plan.New); err != nil {
		return CGEAPIApplied{}, fmt.Errorf("adding the players new to us: %w", err)
	}
	if err := l.linkGroups(ctx); err != nil {
		return CGEAPIApplied{}, fmt.Errorf("recording CGE's ids and names for our groups: %w", err)
	}
	of := map[[2]int]apiStage{}
	for _, t := range tournaments {
		if slices.Contains(plan.RunHere, t.ID) {
			continue
		}
		if err := l.catalogue(ctx, t); err != nil {
			return CGEAPIApplied{}, fmt.Errorf("writing CGE tournament %d in the catalogue: %w", t.ID, err)
		}
		for _, st := range t.Stages {
			of[[2]int{t.ID, st.Number}] = apiStage{t.Tournament, st.StageRef}
		}
	}
	for i, g := range plan.Games {
		switch {
		case g.Held != "":
			l.got.Held[g.Held]++
			continue
		case g.OurGame != 0:
			err = l.update(ctx, l.seated(g))
		default:
			err = l.add(ctx, l.seated(g), of[[2]int{g.Tournament, g.Stage}], i+1)
		}
		if err != nil {
			return CGEAPIApplied{}, fmt.Errorf("writing CGE tournament %d's stage %d: %w", g.Tournament, g.Stage, err)
		}
	}
	if err := l.stageSettings(ctx, tournaments, plan.RunHere); err != nil {
		return CGEAPIApplied{}, fmt.Errorf("writing the stages' settings: %w", err)
	}
	if err := l.states(ctx, tournaments, plan.RunHere); err != nil {
		return CGEAPIApplied{}, fmt.Errorf("writing CGE's states: %w", err)
	}
	if l.got.Added+l.got.Updated > 0 && !l.lastGame.IsZero() {
		if _, err := tx.Exec(ctx, "INSERT INTO data_loads (batch_id, last_game) VALUES ($1, $2)", l.got.BatchID, l.lastGame); err != nil {
			return CGEAPIApplied{}, fmt.Errorf("recording the data load: %w", err)
		}
	}
	if !commit {
		return l.got, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return CGEAPIApplied{}, fmt.Errorf("committing the load of CGE's API: %w", err)
	}
	return l.got, nil
}

// addPlayers adds a player named by each login of logins (by CGE's id) that no player has yet, whatever its
// capitals, and records CGE's id for the player of the login.
func (l *apiLoad) addPlayers(ctx context.Context, logins map[string]string) error {
	l.added = map[string]int64{}
	for _, id := range slices.Sorted(maps.Keys(logins)) {
		tag, err := l.tx.Exec(ctx, `INSERT INTO players (name) SELECT $1 WHERE NOT EXISTS (SELECT FROM players WHERE lower(name) = lower($1))`,
			logins[id])
		if err != nil {
			return err
		}
		l.got.PlayersAdded += int(tag.RowsAffected())
		var player int64
		if err := l.tx.QueryRow(ctx, `
			WITH p AS (SELECT min(player_id) AS player_id FROM players WHERE lower(name) = lower($2))
			INSERT INTO cge_ids (cge_id, player_id, batch_id) SELECT $1, player_id, $3 FROM p RETURNING player_id`,
			id, logins[id], l.got.BatchID).Scan(&player); err != nil {
			return err
		}
		l.added[id] = player
		l.got.IDsLearned++
	}
	return nil
}

// stageSettings writes, on our stage for each stage of tournaments but those run here, CGE's settings as the
// extract load merges them, and its times, widened and never narrowed.
func (l *apiLoad) stageSettings(ctx context.Context, tournaments []CGEAPITournament, runHere []int) error {
	var settings []cgeextract.StageSettings
	for _, t := range tournaments {
		if slices.Contains(runHere, t.ID) {
			continue
		}
		for _, st := range t.Stages {
			ours, err := cgeStage(ctx, l.tx, t.ID, st.Number)
			if err != nil {
				return err
			}
			if ours == 0 {
				continue
			}
			if err := stageTimes(ctx, l.tx, ours, st.StartedAt, st.FinishedAt); err != nil {
				return err
			}
			if st.Settings != nil {
				settings = append(settings, extractSettings(t.ID, st.Number, *st.Settings))
			}
		}
	}
	writes, err := mergeStages(ctx, l.tx, settings)
	if err != nil {
		return err
	}
	l.got.SettingsWritten, err = writeStageSettings(ctx, l.tx, writes)
	return err
}

// states records what CGE says of each tournament, stage and regular group of tournaments, but those run here:
// its state, the tournament's current stage and number of stages, and the group's games by CGE's state, replacing
// what was held. A group CGE lists that we hold none for is made, as listedGroup tells, and a group's members
// take the players CGE lists in it whose CGE id we hold. A group of ours CGE lists no more goes, as dropUnlisted tells.
func (l *apiLoad) states(ctx context.Context, tournaments []CGEAPITournament, runHere []int) error {
	for _, t := range tournaments {
		if slices.Contains(runHere, t.ID) {
			continue
		}
		if _, err := l.tx.Exec(ctx, `UPDATE cge_tournaments SET cge_state = $2, current_stage = $3, stages_total = $4, cge_read_at = $5
			WHERE cge_tournament = $1`, t.ID, t.State, t.CurrentStage, t.StagesTotal, l.now); err != nil {
			return err
		}
		for _, st := range t.Stages {
			games := map[int]map[string]int{}
			for _, gr := range st.Groups {
				games[gr.ID] = map[string]int{}
				for _, g := range gr.Games {
					games[gr.ID][g.State]++
				}
			}
			for _, gr := range st.Standings {
				if gr.Type != "regular" {
					continue
				}
				group, err := l.listedGroup(ctx, t, st.StageRef, gr)
				if err != nil {
					return err
				}
				if group == 0 {
					l.got.GroupsLeft++
					continue
				}
				n := games[gr.ID]
				if _, err := l.tx.Exec(ctx, `UPDATE groups SET cge_state = $2, games_prepared = $3, games_running = $4, games_cancelled = $5,
					games_finished = $6, cge_read_at = $7 WHERE group_id = $1`,
					group, gr.State, n["prepared"], n["running"], n["cancelled"], n["finished"], l.now); err != nil {
					return err
				}
				l.got.GroupsRead++
				var ids []string
				for _, p := range members(gr) {
					ids = append(ids, p.ID)
				}
				if _, err := l.tx.Exec(ctx, `INSERT INTO group_members (group_id, player_id)
					SELECT DISTINCT $1::bigint, player_id FROM cge_ids WHERE cge_id = ANY($2) ON CONFLICT DO NOTHING`, group, ids); err != nil {
					return err
				}
			}
			if err := l.dropUnlisted(ctx, t.ID, st); err != nil {
				return err
			}
			ours, err := cgeStage(ctx, l.tx, t.ID, st.Number)
			if err != nil {
				return err
			}
			if _, err := l.tx.Exec(ctx, "UPDATE stages SET cge_state = $2, cge_read_at = $3 WHERE stage_id = $1", ours, st.State, l.now); err != nil {
				return err
			}
		}
	}
	return nil
}

// listedGroup returns our group for gr, which CGE lists in t's stage st: the one the plan told, else a new one, made
// with its stage as a game's group is. It returns 0 when ours cannot be told, and, for one new to us, in a stage
// where a group of ours has no CGE name, which may be the same group under ours.
func (l *apiLoad) listedGroup(ctx context.Context, t CGEAPITournament, st cge.StageRef, gr cge.Group) (int64, error) {
	if group, ok := l.groups[gr.ID]; ok {
		return group, nil
	}
	if told := l.told[gr.ID]; told.Ours != 0 || told.Untold {
		return told.Ours, nil
	}
	var unnamed bool
	if err := l.tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM groups gr JOIN stages s USING (stage_id)
		WHERE gr.cge_name IS NULL AND ((gr.cge_tournament = $1 AND gr.cge_stage_number = $2) OR (s.cge_tournament = $1 AND s.cge_stage_number = $2)))`,
		t.ID, st.Number).Scan(&unnamed); err != nil || unnamed {
		return 0, err
	}
	return l.group(ctx, CGEAPIGame{Tournament: t.ID, Stage: st.Number, Group: gr.Name, GroupID: gr.ID}, apiStage{t.Tournament, st})
}

// extractSettings is CGE's settings of a tournament's stage as the extract load holds them.
func extractSettings(tournament, stage int, s cge.StageSettings) cgeextract.StageSettings {
	x := cgeextract.StageSettings{TournamentID: tournament, StageNumber: stage, TimeoutPenalty: s.TimeoutPenalty, IgnoreAI: s.IgnoreAI,
		Points: map[int][]float64{}, EachPlays: map[int]int{}, WinnerScoreMinimum: s.WinnerScoreMinimum,
		Tiebreak2p: strings.Join(s.Tiebreakers.TwoPlayers, ", "), Tiebreak3pPlus: strings.Join(s.Tiebreakers.ThreePlusPlayers, ", ")}
	for n := 2; n <= 4; n++ {
		x.EachPlays[n], x.Points[n] = s.GamesPerPlayer[n], append([]float64{}, s.Scoring[n]...)
	}
	return x
}

// seated returns g with the players this load added in their seats.
func (l *apiLoad) seated(g CGEAPIGame) CGEAPIGame {
	g.Players = slices.Clone(g.Players)
	for i, s := range g.Game.Players {
		if s.Player != nil && g.Players[i] == 0 {
			g.Players[i] = l.added[s.Player.ID]
		}
	}
	return g
}

// apiStage is a stage with its tournament, as a game's date and name need them.
type apiStage struct {
	tournament cge.Tournament
	stage      cge.StageRef
}

// catalogue adds t to the catalogue, or records its name and times there; a status already held is kept.
func (l *apiLoad) catalogue(ctx context.Context, t CGEAPITournament) error {
	status, organiser := "running", ""
	if t.FinishedAt != nil {
		status = "finished"
	}
	if t.Organiser != nil {
		organiser = t.Organiser.Login
	}
	var series *int64
	if s := l.linked[t.ID]; s != 0 {
		series = &s
	}
	var added bool
	err := l.tx.QueryRow(ctx, `
		INSERT INTO cge_tournaments (cge_tournament, name, status, organiser, created, started, finished, series_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (cge_tournament) DO UPDATE SET
		    name = excluded.name, organiser = coalesce(nullif(excluded.organiser, ''), cge_tournaments.organiser),
		    created = coalesce(excluded.created, cge_tournaments.created),
		    started = coalesce(excluded.started, cge_tournaments.started),
		    finished = coalesce(excluded.finished, cge_tournaments.finished)
		RETURNING xmax = 0`, t.ID, t.Name, status, organiser, t.CreatedAt, t.StartedAt, t.FinishedAt, series).Scan(&added)
	if added {
		l.got.TournamentsAdded++
	}
	return err
}

// update writes CGE's name on our matched game, its share code where ours has none and no other game has it, and,
// while ours is prepared or running and not changed in admin, CGE's state and result.
func (l *apiLoad) update(ctx context.Context, g CGEAPIGame) error {
	l.got.Matched++
	x := extractGame(g.Game)
	state := gameState(x)
	var before, after string
	err := l.tx.QueryRow(ctx, `
		WITH old AS (SELECT state FROM games WHERE game_id = $1 FOR UPDATE)
		UPDATE games g SET cge_name = $2,
		    share_code = CASE WHEN g.share_code IS NULL AND $3 <> '' AND NOT EXISTS (SELECT FROM games o WHERE o.share_code = $3)
		                      THEN $3 ELSE g.share_code END,
		    state = CASE WHEN `+l.open("g")+` THEN $4 ELSE g.state END,
		    finished_at = CASE WHEN `+l.open("g")+` THEN coalesce($5, g.finished_at) ELSE g.finished_at END,
		    cge_finished = CASE WHEN `+l.open("g")+` THEN coalesce(($5::timestamptz AT TIME ZONE 'UTC')::date, g.cge_finished) ELSE g.cge_finished END,
		    date = CASE WHEN `+l.open("g")+` THEN coalesce(($5::timestamptz AT TIME ZONE 'UTC')::date, g.date) ELSE g.date END
		FROM old WHERE g.game_id = $1
		RETURNING old.state, g.state`,
		g.OurGame, g.Game.Name, g.Game.ShareCode, state, g.Game.FinishedAt).Scan(&before, &after)
	if err != nil || before == after {
		return err
	}
	l.got.Updated++
	l.finished(g.Game)
	places := cgeextract.Places(x.Seats)
	for i, s := range g.Game.Players {
		if s.Player == nil {
			continue
		}
		outcome, culture, score := seatResult(s)
		tag, err := l.tx.Exec(ctx, `UPDATE seats SET outcome = $3, culture = $4, place = $5, starting_position = $6, cge_score = $7,
			cge_standing = $8 WHERE game_id = $1 AND player_id = $2`,
			g.OurGame, g.Players[i], outcome, culture, places[i], s.Seat-1, score, s.Standing)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			continue
		}
		if _, err := l.tx.Exec(ctx, `
			INSERT INTO seats (game_id, seat, player_id, outcome, culture, place, starting_position, cge_score, cge_standing)
			SELECT $1, coalesce(max(seat), 0) + 1, $2, $3, $4, $5, $6, $7, $8 FROM seats WHERE game_id = $1
			HAVING coalesce(max(seat), 0) < 4`,
			g.OurGame, g.Players[i], outcome, culture, places[i], s.Seat-1, score, s.Standing); err != nil {
			return err
		}
	}
	_, err = l.tx.Exec(ctx, `INSERT INTO group_members (group_id, player_id)
		SELECT g.group_id, s.player_id FROM games g JOIN seats s USING (game_id) WHERE g.game_id = $1 ON CONFLICT DO NOTHING`, g.OurGame)
	return err
}

// open is the SQL for "the game aliased a may still take CGE's state": prepared or running before this load, and
// not changed in admin.
func (l *apiLoad) open(a string) string {
	return "(old.state IN ('prepared', 'running') AND NOT " + changedInAdmin(a+".game_id") + ")"
}

// add writes CGE's game as a new one of ours with its seats, in our group for its CGE group, made when we hold
// none; line is its number in the load.
func (l *apiLoad) add(ctx context.Context, g CGEAPIGame, of apiStage, line int) error {
	group, err := l.group(ctx, g, of)
	if err != nil {
		return err
	}
	if group == 0 {
		l.got.Unplaced++
		return nil
	}
	x := extractGame(g.Game)
	x.StageNumber, x.GroupName = g.Stage, g.Group
	for i := range x.Seats {
		x.Seats[i].TournamentName = of.tournament.Name
	}
	if _, ok := l.numbers[group]; !ok {
		rows, err := l.tx.Query(ctx, `
			SELECT game_number FROM games WHERE group_id = $1 AND game_number IS NOT NULL AND state NOT IN ('replaced', 'removed')`, group)
		if err != nil {
			return err
		}
		if l.numbers[group], err = pgx.CollectRows(rows, pgx.RowTo[int]); err != nil {
			return err
		}
		if l.prefixes[group], err = groupPrefix(ctx, l.tx, group, x, l.stages); err != nil {
			return err
		}
	}
	number := gameNumber(g.Game.Name, l.numbers[group])
	l.numbers[group] = append(l.numbers[group], number)
	date := l.now
	for _, at := range []*time.Time{of.tournament.CreatedAt, of.tournament.StartedAt, of.stage.StartedAt, g.Game.FinishedAt} {
		if at != nil {
			date = *at
		}
	}
	var id int64
	if err := l.tx.QueryRow(ctx, `
		INSERT INTO games (batch_id, source_file, source_line, name, date, state, group_id, game_number, share_code,
		                   cge_name, finished_at, cge_finished, cge_players_in_game)
		VALUES ($1, $2, $3, $4, ($5::timestamptz AT TIME ZONE 'UTC')::date, $6, $7, $8, nullif($9, ''), $10, $11,
		        ($11::timestamptz AT TIME ZONE 'UTC')::date, $12)
		RETURNING game_id`, l.got.BatchID, apiFile, line, fmt.Sprintf("%s game %d", l.prefixes[group], number), date,
		gameState(x), group, number, g.Game.ShareCode, g.Game.Name, g.Game.FinishedAt, len(g.Game.Players)).Scan(&id); err != nil {
		return err
	}
	places := cgeextract.Places(x.Seats)
	seat := 0
	for i, s := range g.Game.Players {
		if s.Player == nil {
			continue
		}
		seat++
		outcome, culture, score := seatResult(s)
		if _, err := l.tx.Exec(ctx, `
			INSERT INTO seats (game_id, seat, player_id, outcome, culture, place, starting_position, cge_score, cge_standing)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			id, seat, g.Players[i], outcome, culture, places[i], s.Seat-1, score, s.Standing); err != nil {
			return err
		}
		if _, err := l.tx.Exec(ctx, "INSERT INTO group_members (group_id, player_id) VALUES ($1, $2) ON CONFLICT DO NOTHING",
			group, g.Players[i]); err != nil {
			return err
		}
	}
	l.got.Added++
	l.finished(g.Game)
	return nil
}

// group returns our group for g's CGE group: the one the plan found, else a new one in our stage for its CGE
// stage, which is made when we hold none. It returns 0 when a league's season cannot be told.
func (l *apiLoad) group(ctx context.Context, g CGEAPIGame, of apiStage) (int64, error) {
	if g.OurGroup != 0 {
		return g.OurGroup, nil
	}
	if group, ok := l.groups[g.GroupID]; ok {
		return group, nil
	}
	var stage int64
	err := l.tx.QueryRow(ctx, `
		SELECT stage_id FROM (SELECT stage_id FROM stages WHERE cge_tournament = $1 AND cge_stage_number = $2
		                      UNION SELECT stage_id FROM groups WHERE cge_tournament = $1 AND cge_stage_number = $2) s
		ORDER BY 1 LIMIT 1`, g.Tournament, g.Stage).Scan(&stage)
	if err == pgx.ErrNoRows {
		stage, err = makeStage(ctx, l.tx, l.linked, g.Tournament, g.Stage, of.tournament.Name, &l.got.SeriesAdded)
	}
	if err != nil || stage == 0 {
		l.groups[g.GroupID] = 0
		return 0, err
	}
	var group int64
	if err := l.tx.QueryRow(ctx, `INSERT INTO groups (stage_id, name, cge_name, cge_tournament, cge_stage_number, cge_group) VALUES ($1, $2, $2, $3, $4, $5)
		RETURNING group_id`, stage, g.Group, g.Tournament, g.Stage, g.GroupID).Scan(&group); err != nil {
		return 0, err
	}
	l.got.GroupsAdded++
	l.groups[g.GroupID] = group
	return group, nil
}

// finished notes a written game's finish, for the day of the load's last game.
func (l *apiLoad) finished(g cge.Game) {
	if g.State == "finished" && g.FinishedAt != nil && g.FinishedAt.After(l.lastGame) {
		l.lastGame = *g.FinishedAt
	}
}

var lastNumber = regexp.MustCompile(`(\d+)\s*$`)

// gameNumber is a new game's number in its group: the number its CGE name ends with, else, or when a game of the
// group has it, one more than the group's highest.
func gameNumber(name string, taken []int) int {
	if m := lastNumber.FindStringSubmatch(name); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && !slices.Contains(taken, n) {
			return n
		}
	}
	highest := 0
	for _, n := range taken {
		highest = max(highest, n)
	}
	return highest + 1
}

// seatResult is a seat's outcome (nil until the game finishes), its culture (CGE's score when it finished, else
// none) and CGE's score.
func seatResult(s cge.Seat) (outcome *string, culture float64, score *float64) {
	if s.Result != "" {
		outcome = &s.Result
	}
	if s.Score != nil {
		v := float64(*s.Score)
		score = &v
		if s.Result == cgeextract.Finished {
			culture = v
		}
	}
	return outcome, culture, score
}

// extractGame is g as the extract's rules read a game: its state, finish and each seat's result.
func extractGame(g cge.Game) cgeextract.Game {
	x := cgeextract.Game{State: g.State, FinishedAt: g.FinishedAt, ShareCode: g.ShareCode, PlayersInGame: len(g.Players)}
	for _, s := range g.Players {
		_, _, score := seatResult(s)
		x.Seats = append(x.Seats, cgeextract.Seat{StartingPosition: s.Seat - 1, FinishStatus: s.Result, Standing: s.Standing, Score: score})
	}
	return x
}

// cgeSeries returns our series for each CGE tournament we link: through the catalogue, or through the stages and
// groups its games sit in.
func cgeSeries(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}) (map[int]int64, error) {
	rows, err := q.Query(ctx, `
		SELECT cge_tournament, series_id FROM cge_tournaments WHERE series_id IS NOT NULL
		UNION SELECT st.cge_tournament, t.series_id FROM stages st JOIN tournaments t USING (tournament_id)
		      WHERE st.cge_tournament IS NOT NULL
		UNION SELECT gr.cge_tournament, t.series_id FROM groups gr JOIN stages st USING (stage_id)
		      JOIN tournaments t USING (tournament_id) WHERE gr.cge_tournament IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	series := map[int]int64{}
	var cgeTournament int
	var id int64
	_, err = pgx.ForEachRow(rows, []any{&cgeTournament, &id}, func() error {
		series[cgeTournament] = id
		return nil
	})
	return series, err
}
