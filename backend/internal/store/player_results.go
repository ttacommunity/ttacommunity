// A player's tournament results: one for each edition of a tournament they played in, for their achievements page
// and the medals on their rating chart.
package store

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// PlayerResult is how a player did in one edition of a tournament: a season, a round of a ladder, or one of the
// editions CGE holds as one season's stages.
type PlayerResult struct {
	Slug, Tournament, Kind string
	// Shown is whether the site has a page for the tournament. One hidden has no medal and no rank.
	Shown bool
	// Bracket is whether its season is shown as a bracket.
	Bracket bool
	// Edition is what it is called, and Season the label of the season it is in, which its page goes by.
	Edition, Season       string
	SeasonName, StageName string
	// Stage and Group are the last the player played in, Stage empty in an edition of one stage.
	Stage, Group string
	// StageNumber is Stage's place among the edition's stages: CGE's, else in the order they finished.
	StageNumber int
	// Division is the group's, empty without standings; TopDivision is whether its places are the podium.
	// Level is how high the group is, from 1, the highest: its division among those of its season, or its rung among
	// those of its ladder's round. Nil when it has no order.
	Division    string
	Level       *int
	TopDivision bool
	// Place of Field is their place in a league's group, nil where the run has no standings.
	Place, Field *int
	// Medal is their place on the edition's podium, 0 for none.
	Medal int
	Games int
	playing
	// Finished is the day of the edition's last game, nil while it runs. A league's top division is over once the
	// season's podium is decided, though other divisions still play.
	Finished *time.Time
	// LastPlayed is the day of the player's last game in it.
	LastPlayed time.Time
	// Rank is their rank by the last ratings on or before Finished, nil without one.
	Rank *int
}

// playing is how a player's games went.
type playing struct {
	// Placings counts the games they finished first, second, third and last at the table; a duel is first or last.
	Placings [4]int
	// TableSize is the most players a game had.
	TableSize int
	// Opponents counts the others at each game, and Beaten those who finished below them, one level with them a half.
	Opponents int
	Beaten    float64
}

// plus returns two sets of games as one.
func (p playing) plus(q playing) playing {
	for i, n := range q.Placings {
		p.Placings[i] += n
	}
	p.TableSize = max(p.TableSize, q.TableSize)
	p.Opponents += q.Opponents
	p.Beaten += q.Beaten
	return p
}

// playedGroup is what a player played in one group, with the stage and season it is in.
type playedGroup struct {
	slug, name, kind      string
	shown                 bool
	seasonName, stageName string
	seasonID, stageID     int64
	season, stage, group  string
	stageNumber           int
	games                 int
	playing
	// rungs is every group of a ladder's stage; nil for the other kinds.
	rungs []string
	last  time.Time
	// over is whether CGE has finished the season (a ladder's stage): the one CGE tournament that is the season, else
	// every stage of it. One no sync has read is over.
	over                  bool
	seasonLast, stageLast time.Time
}

// playerStanding is a player's place in a league group's standings; played is their games there.
type playerStanding struct {
	slug, season, group, division string
	level                         *int
	top                           bool
	place, field, played          int
	// finished is whether the season's podium is decided.
	finished bool
}

// stageEdition is a finished edition of a tournament whose stages run in editions: its number, the number of its
// last stage, and the player's place on its podium, 0 for none.
type stageEdition struct {
	number, lastStage, medal int
	finished                 time.Time
}

// periodRank is a player's rank at a rating date.
type periodRank struct {
	day  time.Time
	rank int
}

// PlayerResults returns the stored name and a player's results in a published run: those of running editions first,
// then the latest finished. Games not played and tiebreaks are left out.
func (r *RatingsReader) PlayerResults(ctx context.Context, run int64, asked string) (string, []PlayerResult, error) {
	who, err := r.resolve(ctx, run, asked)
	if err != nil {
		return "", nil, err
	}
	fail := func(what string, err error) (string, []PlayerResult, error) {
		return "", nil, fmt.Errorf("reading run %d's %s: %w", run, what, err)
	}
	groups, err := r.playedGroups(ctx, run, who.ID)
	if err != nil {
		return fail("games by group", err)
	}
	standings, err := r.playerStandings(ctx, run, who.ID)
	if err != nil {
		return fail("standings", err)
	}
	var shown []string
	for _, g := range groups {
		if g.shown && g.kind != "ladder" && !slices.Contains(shown, g.slug) {
			shown = append(shown, g.slug)
		}
	}
	seasons, _, err := r.seasonsWithPodiums(ctx, run, shown)
	if err != nil {
		return fail("podiums", err)
	}
	editions, err := r.stageEditions(ctx, run, who.ID)
	if err != nil {
		return fail("editions", err)
	}
	rows, err := r.pool.Query(ctx, "SELECT period_date, rank FROM player_period_ranks WHERE run_id = $1 AND player_id = $2 ORDER BY period_date", run, who.ID)
	if err != nil {
		return fail("ranks", err)
	}
	ranks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (periodRank, error) {
		var k periodRank
		return k, row.Scan(&k.day, &k.rank)
	})
	if err != nil {
		return fail("ranks", err)
	}
	return who.Name, playerResults(who.Name, groups, standings, seasons, editions, ranks), nil
}

// playedGroups returns what a player played in each group.
// OFFSET 0 and MATERIALIZED make Postgres look up the player's own games and groups, not read every one.
func (r *RatingsReader) playedGroups(ctx context.Context, run, player int64) ([]playedGroup, error) {
	rows, err := r.pool.Query(ctx, `
		WITH mine AS MATERIALIZED (
			SELECT g.group_id, count(*) AS games, max(g.date) AS last,
				count(*) FILTER (WHERE s.place = 1) AS firsts, count(*) FILTER (WHERE s.place = 2 AND o.below > 0) AS seconds,
				count(*) FILTER (WHERE s.place > 2 AND o.below > 0) AS thirds, count(*) FILTER (WHERE s.place > 1 AND o.below = 0) AS lasts,
				max(o.others) + 1 AS table_size, sum(o.others) AS opponents, sum(o.below + o.level / 2.0) AS beaten
			FROM seats s CROSS JOIN LATERAL (SELECT * FROM games WHERE game_id = s.game_id OFFSET 0) g
			CROSS JOIN LATERAL (SELECT count(*) AS others, count(*) FILTER (WHERE x.place > s.place) AS below,
				count(*) FILTER (WHERE x.place = s.place) AS level
				FROM seats x WHERE x.game_id = s.game_id AND x.seat <> s.seat) o
			WHERE s.player_id = $2 AND g.state = 'played'
			  AND NOT EXISTS (SELECT 1 FROM tournament_games x WHERE x.run_id = $1 AND x.match_id = g.game_id AND x.tiebreak)
			GROUP BY g.group_id),
		own AS MATERIALIZED (SELECT mine.*, gr.name, gr.stage_id FROM mine JOIN groups gr USING (group_id))
		SELECT t.slug, t.name, t.kind, `+shownSeries+`, t.tournament_noun, t.stage_noun,
			se.tournament_id, st.stage_id, se.label, st.label, m.name,
			coalesce(st.cge_stage_number, (SELECT count(*) FROM catalogue_spans o WHERE o.run_id = $1 AND o.series_id = t.series_id
				AND o.tournament_id = se.tournament_id AND o.stage_id IS NOT NULL AND o.last_game <= tl.last_game)),
			m.games, m.firsts, m.seconds, m.thirds, m.lasts, m.table_size, m.opponents, m.beaten::float8, m.last,
			CASE WHEN t.kind = 'ladder' THEN coalesce(st.cge_state, 'finished') = 'finished'
			     WHEN c.state IS NOT NULL THEN c.state = 'finished'
			     ELSE stages.over END,
			sl.last_game, tl.last_game,
			CASE WHEN t.kind = 'ladder' THEN ARRAY(SELECT o.name FROM groups o WHERE o.stage_id = st.stage_id) END
		FROM own m JOIN stages st USING (stage_id)
		JOIN tournaments se USING (tournament_id) JOIN series t USING (series_id)
		JOIN catalogue_spans sl ON sl.run_id = $1 AND sl.series_id = t.series_id AND sl.tournament_id = se.tournament_id AND sl.stage_id IS NULL
		JOIN catalogue_spans tl ON tl.run_id = $1 AND tl.series_id = t.series_id AND tl.tournament_id = se.tournament_id AND tl.stage_id = st.stage_id
		JOIN (SELECT tournament_id, bool_and(coalesce(cge_state, 'finished') = 'finished') AS over FROM stages GROUP BY tournament_id) stages
			ON stages.tournament_id = se.tournament_id
		LEFT JOIN (SELECT tournament_id, min(coalesce(cge_state, status)) AS state FROM cge_tournaments
			GROUP BY tournament_id HAVING count(*) = 1) c ON c.tournament_id = se.tournament_id`, run, player)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (playedGroup, error) {
		var g playedGroup
		return g, row.Scan(&g.slug, &g.name, &g.kind, &g.shown, &g.seasonName, &g.stageName, &g.seasonID, &g.stageID, &g.season, &g.stage,
			&g.group, &g.stageNumber, &g.games, &g.Placings[0], &g.Placings[1], &g.Placings[2], &g.Placings[3], &g.TableSize, &g.Opponents, &g.Beaten, &g.last, &g.over, &g.seasonLast, &g.stageLast, &g.rungs)
	})
}

// playerStandings returns a player's place in each league group the run has standings for.
func (r *RatingsReader) playerStandings(ctx context.Context, run, player int64) ([]playerStanding, error) {
	rows, err := r.pool.Query(ctx, `
		WITH held AS MATERIALIZED (SELECT DISTINCT series, season, division FROM tournament_standings WHERE run_id = $1)
		SELECT d.series, d.season::text, d.group_label, d.division,
			(SELECT nullif(count(*), 0) FROM held h WHERE h.series = d.series AND h.season = d.season
				AND array_position(t.divisions, h.division) <= array_position(t.divisions, d.division)),
			d.division = ANY(t.top_divisions),
			d.place, (SELECT count(*) FROM tournament_standings o WHERE o.run_id = d.run_id AND o.series = d.series
				AND o.season = d.season AND o.group_label = d.group_label), d.games, d.finished
		FROM tournament_standings d JOIN series t ON t.slug = d.series
		WHERE d.run_id = $1 AND d.player_id = $2`, run, player)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (playerStanding, error) {
		var s playerStanding
		return s, row.Scan(&s.slug, &s.season, &s.group, &s.division, &s.level, &s.top, &s.place, &s.field, &s.played, &s.finished)
	})
}

// stageEditions returns the finished editions the run worked out of each tournament whose stages run in editions,
// in order, with the player's place on each podium.
func (r *RatingsReader) stageEditions(ctx context.Context, run, player int64) (map[string][]stageEdition, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT d.series, d.season::int, d.finished, coalesce(min(d.place) FILTER (WHERE d.player_id = $2), 0),
			coalesce((SELECT max(st.cge_stage_number) FROM catalogue_spans l JOIN stages st USING (stage_id) JOIN series t ON t.series_id = l.series_id
				WHERE l.run_id = $1 AND t.slug = d.series AND l.last_game <= d.finished), 0)
		FROM tournament_derived_podiums d WHERE d.run_id = $1 AND d.source = 'edition'
		GROUP BY d.series, d.season, d.finished ORDER BY d.series, d.season::int`, run, player)
	if err != nil {
		return nil, err
	}
	got := map[string][]stageEdition{}
	var slug string
	var e stageEdition
	_, err = pgx.ForEachRow(rows, []any{&slug, &e.number, &e.finished, &e.medal, &e.lastStage}, func() error {
		got[slug] = append(got[slug], e)
		return nil
	})
	return got, err
}

// playerResults puts the results of the player called name together: the groups they played in by edition, with
// their standings, the podiums of seasons and of stage editions, and their ranks, earliest first.
func playerResults(name string, groups []playedGroup, standings []playerStanding, seasons map[string]*CatalogueTournament,
	editions map[string][]stageEdition, ranks []periodRank) []PlayerResult {
	type key struct {
		slug          string
		season, stage int64
		number        int
	}
	slices.SortStableFunc(groups, func(a, b playedGroup) int {
		return cmp.Or(a.last.Compare(b.last), cmp.Compare(a.stageNumber, b.stageNumber), cmp.Compare(a.stageID, b.stageID))
	})
	at := map[key]int{}
	got := []PlayerResult{}
	var seasonLast []time.Time // of each result's season
	for _, g := range groups {
		k := key{slug: g.slug, season: g.seasonID}
		r := PlayerResult{Slug: g.slug, Tournament: g.name, Kind: g.kind, Shown: g.shown, Edition: g.season, Season: g.season,
			SeasonName: g.seasonName, StageName: g.stageName, Bracket: hasBracket(seasons[g.slug], g.season)}
		finished, stage, number := &g.seasonLast, g.stage, g.stageNumber
		if !g.over {
			finished = nil
		}
		switch run := editions[g.slug]; {
		case g.kind == "ladder":
			k.stage = g.stageID
			if stage != "" {
				r.Edition, stage = stage, ""
			}
			if g.over {
				finished = &g.stageLast
			}
		case len(run) > 0:
			e, first := editionOf(run, g.stageNumber)
			k.number, number = e.number, g.stageNumber-first+1
			r.Edition, stage, r.Medal = strconv.Itoa(e.number), "Stage "+strconv.Itoa(number), e.medal
			finished = nil
			if !e.finished.IsZero() {
				finished = &e.finished
			}
		default:
			r.Medal = medalIn(seasons[g.slug], g.season, name)
		}
		i, ok := at[k]
		if !ok {
			i = len(got)
			at[k], got = i, append(got, r)
			seasonLast = append(seasonLast, g.seasonLast)
		}
		x := &got[i]
		x.Stage, x.StageNumber, x.Group, x.LastPlayed, x.Finished = stage, number, g.group, g.last, finished
		x.Level = rungLevel(g.slug, g.rungs, g.group)
		x.Games, x.playing = x.Games+g.games, x.playing.plus(g.playing)
	}
	for i := range got {
		x := &got[i]
		if s := mainStanding(standings, x.Slug, x.Season); s != nil {
			x.Group, x.Division, x.Level, x.TopDivision = s.group, s.division, s.level, s.top
			x.Place, x.Field = &s.place, &s.field
			switch {
			case !s.finished:
				x.Finished = nil
			case s.top && x.Finished == nil:
				x.Finished = &seasonLast[i]
			}
		}
		if x.Finished == nil || !x.Shown {
			x.Medal = 0
			continue
		}
		for _, k := range ranks {
			if !k.day.After(*x.Finished) {
				x.Rank = &k.rank
			}
		}
	}
	slices.SortStableFunc(got, func(a, b PlayerResult) int {
		if (a.Finished == nil) != (b.Finished == nil) {
			return btoi(a.Finished != nil) - btoi(b.Finished != nil)
		}
		if a.Finished != nil {
			if c := b.Finished.Compare(*a.Finished); c != 0 {
				return c
			}
		}
		return cmp.Or(b.LastPlayed.Compare(a.LastPlayed), cmp.Compare(a.Tournament, b.Tournament))
	})
	return got
}

// hasBracket reports whether a season of t is shown as a bracket; t is nil for a tournament the site does not show.
func hasBracket(t *CatalogueTournament, season string) bool {
	return t != nil && slices.ContainsFunc(t.Seasons, func(s CatalogueSeason) bool { return s.Label == season && s.Bracket })
}

// namedRungs are the rungs of the Mercurial and Sodium ladders that have a name in place of a number, the lowest first;
// all but Fun are above the numbered ones. One is in CGE's data as "SiIver", with a capital i.
var namedRungs = []string{"fun", "bronze", "silver", "siiver", "gold", "platinum", "master", "grandmaster", "premium", "sodium tier", "mercurial tier"}

var rungNumber = regexp.MustCompile(`-?\d+`)

// rungHeight returns how high a ladder's group is, the higher the better, and false for one whose name has no rung.
// Rung 1 is the top of the Transcontinental Ladder; the others are numbered upwards, and add rungs at the top.
func rungHeight(slug, group string) (int, bool) {
	name := strings.TrimPrefix(strings.ToLower(group), "sodium ladder ")
	for i := len(namedRungs) - 1; i >= 0; i-- {
		if strings.HasPrefix(name, namedRungs[i]) {
			if i == 0 {
				return -1000, true
			}
			return 1000 + i, true
		}
	}
	n, err := strconv.Atoi(rungNumber.FindString(name))
	if slug == "transcontinental_ladder" {
		n = -n
	}
	return n, err == nil
}

// rungLevel returns the place of a group's rung among the rungs of its round, from 1, the highest; nil for a group
// with no rung in its name.
func rungLevel(slug string, rungs []string, group string) *int {
	mine, ok := rungHeight(slug, group)
	if !ok || len(rungs) == 0 {
		return nil
	}
	above := map[int]bool{}
	for _, r := range rungs {
		if h, ok := rungHeight(slug, r); ok && h > mine {
			above[h] = true
		}
	}
	level := len(above) + 1
	return &level
}

// editionOf returns the edition a stage is in, and the number of that edition's first stage: the first of the
// finished editions to end on it or later, else the one running now, which has no finish.
func editionOf(finished []stageEdition, stage int) (stageEdition, int) {
	first := 1
	for _, e := range finished {
		if stage <= e.lastStage {
			return e, first
		}
		first = e.lastStage + 1
	}
	return stageEdition{number: finished[len(finished)-1].number + 1}, first
}

// medalIn returns a player's place on the podium of tournament t's season, 0 for none.
func medalIn(t *CatalogueTournament, season, name string) int {
	if t == nil {
		return 0
	}
	for _, s := range t.Seasons {
		for _, p := range s.Podium {
			if s.Label == season && p.Name == name && p.Place <= 3 {
				return p.Place
			}
		}
	}
	return 0
}

// mainStanding returns the player's standing in a tournament's season, that of the group they played most in; nil
// for none. Standings go by the season's number, which its label is or starts with ("2024 (Age A)").
func mainStanding(standings []playerStanding, slug, season string) *playerStanding {
	var got *playerStanding
	for i := range standings {
		s := &standings[i]
		if s.slug == slug && (season == s.season || strings.HasPrefix(season, s.season+" (")) &&
			(got == nil || s.played > got.played) {
			got = s
		}
	}
	return got
}
