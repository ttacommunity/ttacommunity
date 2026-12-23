//go:build integration

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ownCatalogue narrows a catalogue to the tournaments b built and the CGE tournaments it numbered or linked.
func ownCatalogue(b built, v CatalogueView) CatalogueView {
	own := CatalogueView{Tournaments: []CatalogueEntry{}, CGE: []CGEEntry{}}
	for _, e := range v.Tournaments {
		if b.plain(e.Slug) != e.Slug {
			own.Tournaments = append(own.Tournaments, e)
		}
	}
	for _, c := range v.CGE {
		if b.plain(c.Tournament) != c.Tournament || (c.ID >= b.num(0) && c.ID < b.num(0)+10_000) {
			own.CGE = append(own.CGE, c)
		}
	}
	return own
}

// withOwnSpans records run's catalogue spans as withSpans does, then keeps only the tournaments b built, as if the run's
// catalogue held nothing else.
func withOwnSpans(t *testing.T, pool *pgxpool.Pool, run int64, b built) {
	t.Helper()
	withSpans(t, pool, run)
	if _, err := pool.Exec(context.Background(), `DELETE FROM catalogue_spans WHERE run_id = $1
		AND series_id NOT IN (SELECT series_id FROM series WHERE slug LIKE '%' || $2)`, run, strings.TrimPrefix(b.n("x"), "x")); err != nil {
		t.Fatalf("keeping run %d's spans of the test's own tournaments: %v", run, err)
	}
}

// ownLines takes b's suffixes back out of lines read back.
func ownLines(b built, lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = b.plain(l)
	}
	return out
}

// podiumLines gives each recent podium as "slug season finished names".
func podiumLines(ps []RecentPodium) []string {
	var got []string
	for _, p := range ps {
		var names []string
		for _, place := range p.Podium {
			names = append(names, place.Name)
		}
		got = append(got, fmt.Sprintf("%s %s %s %s", p.Slug, p.Season, p.Finished.Format(time.DateOnly), strings.Join(names, ",")))
	}
	return got
}

// podiumNames returns the names on each season's podium, in order.
func podiumNames(seasons []CatalogueSeason) [][]string {
	var got [][]string
	for _, s := range seasons {
		var names []string
		for _, p := range s.Podium {
			names = append(names, p.Name)
		}
		got = append(got, names)
	}
	return got
}

func TestAShownTournamentHasAPageBeforeItsGamesCount(t *testing.T) {
	pool := shared(t)
	run := publishedRun(t, pool)
	tests := []struct {
		name   string
		shown  bool
		season string // "running": its one season's games are all running; "empty": a season admin added, no games
		found  bool
	}{
		{"a shown tournament whose games are all running", true, "running", true},
		{"a hidden tournament whose games are all running", false, "running", false},
		{"a shown tournament with only a season added in admin", true, "empty", true},
		{"a hidden tournament with only a season added in admin", false, "empty", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := build(pool, "catalogue")
			slug := b.n("wimbledon")
			if tt.season == "running" {
				addSampleGames(t, pool, game{b.n("Wimbledon 2026 Stage 1 - group 1 game 1"), slug, "2026", "Stage 1", "group 1", 1, day("2026-07-01")})
				setGameState(t, pool, b.n("Wimbledon 2026%"), "running")
			} else {
				addSeries(t, pool, slug)
				exec(t, pool, "adding a season with no games", `INSERT INTO tournaments (series_id, label)
					SELECT series_id, '2026' FROM series WHERE slug = $1`, slug)
			}
			setShown(t, pool, slug, tt.shown)
			exec(t, pool, "leaving it unrated", `DELETE FROM ranking_series WHERE series_id = (SELECT series_id FROM series WHERE slug = $1)`, slug)
			exec(t, pool, "linking a CGE tournament", `INSERT INTO cge_tournaments (cge_tournament, name, status, series_id)
				SELECT $2, 'Wimbledon', 'running', series_id FROM series WHERE slug = $1`, slug, b.num(1))
			withOwnSpans(t, pool, run, b)
			ctx := context.Background()
			r := NewRatingsReader(asReader(t, pool))

			_, err := r.CatalogueTournament(ctx, run, slug)
			if found := err == nil; found != tt.found || (err != nil && !errors.Is(err, ErrTournamentNotFound)) {
				t.Errorf("CatalogueTournament(%s) err = %v, want found %v", tt.season, err, tt.found)
			}
			view, err := r.Catalogue(ctx, run)
			if err != nil {
				t.Fatalf("Catalogue: %v", err)
			}
			listed := slices.ContainsFunc(ownCatalogue(b, view).Tournaments, func(e CatalogueEntry) bool { return e.Slug == slug })
			if listed != tt.found {
				t.Errorf("Catalogue lists it = %v, want %v", listed, tt.found)
			}
			inCGE := slices.ContainsFunc(ownCatalogue(b, view).CGE, func(c CGEEntry) bool { return c.ID == b.num(1) })
			if inCGE != tt.found {
				t.Errorf("Catalogue lists its CGE tournament = %v, want %v", inCGE, tt.found)
			}
		})
	}
}

// addGroup adds a hidden group named name under parent ("" for the top level), as admin's New group does.
func addGroup(t *testing.T, pool *pgxpool.Pool, slug, name, parent string) {
	t.Helper()
	exec(t, pool, "adding a group", `INSERT INTO series (slug, name, is_group, kind, parent_id)
		VALUES ($1, $2, true, 'group', (SELECT series_id FROM series WHERE slug = NULLIF($3, '')))`, slug, name, parent)
}

// moveInto puts a tournament or group under parent, "" for the top level.
func moveInto(t *testing.T, pool *pgxpool.Pool, slug, parent string) {
	t.Helper()
	exec(t, pool, "moving it", `UPDATE series SET parent_id = (SELECT series_id FROM series WHERE slug = NULLIF($2, ''))
		WHERE slug = $1`, slug, parent)
}

// ownTree gives the catalogue's tournaments of b as "slug<parent" and its groups of b as "group slug<parent".
func ownTree(b built, v CatalogueView) []string {
	var got []string
	for _, e := range ownCatalogue(b, v).Tournaments {
		got = append(got, b.plain(e.Slug)+"<"+b.plain(e.Parent))
	}
	for _, g := range v.Groups {
		if b.plain(g.Slug) != g.Slug {
			got = append(got, "group "+b.plain(g.Slug)+"<"+b.plain(g.Parent))
		}
	}
	slices.Sort(got)
	return got
}

func TestCatalogueListsEachShownTournamentInItsGroups(t *testing.T) {
	pool := shared(t)
	run := publishedRun(t, pool)
	b := build(pool, "catalogue")
	ctx := context.Background()
	addSeries(t, pool, b.n("worlds"), b.n("wimbledon"), b.n("slow_burn"), b.n("intermezzo"))
	addGroup(t, pool, b.n("circuit"), b.n("Circuit"), "")
	addGroup(t, pool, b.n("outer"), b.n("Outer"), "")
	addGroup(t, pool, b.n("inner"), b.n("Inner"), b.n("outer"))
	addGroup(t, pool, b.n("unseen"), b.n("Unseen"), "")
	moveInto(t, pool, b.n("wimbledon"), b.n("inner"))
	moveInto(t, pool, b.n("worlds"), b.n("circuit"))
	moveInto(t, pool, b.n("slow_burn"), b.n("unseen"))
	setShown(t, pool, b.n("slow_burn"), false)
	withOwnSpans(t, pool, run, b)
	r := NewRatingsReader(asReader(t, pool))

	steps := []struct {
		name, move, to string
		want           []string
	}{
		{"as built", "", "", []string{"group circuit<", "group inner<outer", "group outer<", "intermezzo<", "wimbledon<inner", "worlds<circuit"}},
		{"a tournament moved into a circuit", "intermezzo", "circuit",
			[]string{"group circuit<", "group inner<outer", "group outer<", "intermezzo<circuit", "wimbledon<inner", "worlds<circuit"}},
		{"and out again", "intermezzo", "", []string{"group circuit<", "group inner<outer", "group outer<", "intermezzo<", "wimbledon<inner", "worlds<circuit"}},
		{"a group's only shown tournament moved out, and its group's", "wimbledon", "",
			[]string{"group circuit<", "intermezzo<", "wimbledon<", "worlds<circuit"}},
	}
	for _, st := range steps {
		if st.move != "" {
			moveInto(t, pool, b.n(st.move), b.n(st.to))
		}
		view, err := r.Catalogue(ctx, run)
		if err != nil {
			t.Fatalf("%s: Catalogue: %v", st.name, err)
		}
		if got := ownTree(b, view); !slices.Equal(got, st.want) {
			t.Errorf("%s: tree = %q, want %q", st.name, got, st.want)
		}
	}
}

func TestAdminTurnsACardOnEveryTournamentOffAndOnAndThePageStillAnswers(t *testing.T) {
	pool := shared(t)
	run := publishedRun(t, pool)
	b := build(pool, "catalogue")
	ctx := context.Background()
	addSeries(t, pool, b.n("wimbledon"))
	addGroup(t, pool, b.n("circuit"), b.n("Circuit"), "")
	addSeries(t, pool, b.n("worlds"))
	moveInto(t, pool, b.n("worlds"), b.n("circuit"))
	withOwnSpans(t, pool, run, b)
	a := NewAdminStore(asAdminLogin(t, pool))
	r := NewRatingsReader(asReader(t, pool))

	for _, slug := range []string{b.n("wimbledon"), b.n("circuit")} {
		for _, on := range []bool{true, false, true} {
			if err := a.SetTournament(ctx, slug, TournamentSettings{CardShown: &on}); err != nil {
				t.Fatalf("SetTournament(%s, card %v): %v", b.plain(slug), on, err)
			}
			view, err := r.Catalogue(ctx, run)
			if err != nil {
				t.Fatalf("Catalogue: %v", err)
			}
			got, found := false, false
			for _, e := range view.Tournaments {
				if e.Slug == slug {
					got, found = e.CardShown, true
				}
			}
			for _, g := range view.Groups {
				if g.Slug == slug {
					got, found = g.CardShown, true
				}
			}
			if !found || got != on {
				t.Errorf("%s turned %v: listed %v, card shown %v", b.plain(slug), on, found, got)
			}
			if admin, err := a.Tournament(ctx, slug); err != nil || admin.CardShown != on {
				t.Errorf("%s turned %v: admin reads %v (%v)", b.plain(slug), on, admin.CardShown, err)
			}
		}
	}
	off := false
	if err := a.SetTournament(ctx, b.n("wimbledon"), TournamentSettings{CardShown: &off}); err != nil {
		t.Fatalf("SetTournament: %v", err)
	}
	if _, err := r.CatalogueTournament(ctx, run, b.n("wimbledon")); err != nil {
		t.Errorf("CatalogueTournament with its card off: %v, want its page", err)
	}
}

// playedIn records names as players of tournament slug in run's catalogue.
func playedIn(t *testing.T, pool *pgxpool.Pool, run int64, slug string, names ...string) {
	t.Helper()
	ensurePlayers(t, pool, names...)
	exec(t, pool, "recording its players", `INSERT INTO catalogue_players (run_id, series_id, player_id)
		SELECT $1, (SELECT series_id FROM series WHERE slug = $2), player_id FROM players WHERE name = ANY($3)`, run, slug, names)
}

func TestCatalogueCountsAGroupsPlayersOnceAcrossItsShownTournaments(t *testing.T) {
	pool := shared(t)
	run := publishedRun(t, pool)
	b := build(pool, "catalogue")
	addSeries(t, pool, b.n("worlds"), b.n("wimbledon"), b.n("slow_burn"))
	addGroup(t, pool, b.n("circuit"), b.n("Circuit"), "")
	addGroup(t, pool, b.n("inner"), b.n("Inner"), b.n("circuit"))
	moveInto(t, pool, b.n("worlds"), b.n("circuit"))
	moveInto(t, pool, b.n("slow_burn"), b.n("circuit"))
	moveInto(t, pool, b.n("wimbledon"), b.n("inner"))
	setShown(t, pool, b.n("slow_burn"), false)
	withOwnSpans(t, pool, run, b)
	playedIn(t, pool, run, b.n("worlds"), b.n("Ann"), b.n("Bob"))
	playedIn(t, pool, run, b.n("wimbledon"), b.n("Bob"), b.n("Cat"))
	playedIn(t, pool, run, b.n("slow_burn"), b.n("Dan"))

	view, err := NewRatingsReader(asReader(t, pool)).Catalogue(context.Background(), run)
	if err != nil {
		t.Fatalf("Catalogue: %v", err)
	}
	got := map[string]int{}
	for _, g := range view.Groups {
		got[b.plain(g.Slug)] = g.Players
	}
	for slug, want := range map[string]int{"circuit": 3, "inner": 2} {
		if got[slug] != want {
			t.Errorf("%s players = %d, want %d", slug, got[slug], want)
		}
	}
}

// progressLine is a progress as a test reads it: its status and games prepared, running, cancelled and finished.
func progressLine(p *CGEProgress) string {
	if p == nil {
		return "none"
	}
	return fmt.Sprintf("%s %d/%d/%d/%d", p.State, p.Prepared, p.Running, p.Cancelled, p.Finished)
}

// cgeGroup adds a group named name to stage (made when the season has none of the label) of the season of series
// slug that the sample games made, as a sync read it in state with games prepared, running and finished; never read
// when state is "".
func cgeGroup(t *testing.T, pool *pgxpool.Pool, slug, stage, name, state string, prepared, running, finished int) {
	t.Helper()
	exec(t, pool, "adding a group as CGE lists it", `
		WITH se AS (SELECT tournament_id FROM tournaments JOIN series USING (series_id) WHERE slug = $1),
		     made AS (INSERT INTO stages (tournament_id, label) SELECT tournament_id, $2 FROM se
		              ON CONFLICT (tournament_id, label) DO UPDATE SET label = excluded.label RETURNING stage_id)
		INSERT INTO groups (stage_id, name, cge_state, games_prepared, games_running, games_finished, cge_read_at)
		SELECT stage_id, $3, nullif($4, ''), $5, $6, $7, CASE WHEN $4 <> '' THEN timestamptz '2031-03-06' END FROM made
		ON CONFLICT (stage_id, name, cge_tournament, cge_stage_number, cge_group) DO UPDATE SET cge_state = excluded.cge_state,
			games_prepared = excluded.games_prepared, games_running = excluded.games_running, games_finished = excluded.games_finished,
			cge_read_at = excluded.cge_read_at`, slug, stage, name, state, prepared, running, finished)
}

func TestCatalogueTournamentGivesEachStageAndSeasonCGEsStateAndItsGroupsGames(t *testing.T) {
	pool, b := catalogue(t)
	slug := b.n("wimbledon")
	addSampleGames(t, pool, game{b.n("W31 Stage 1 game 1"), slug, "2031", "Stage 1", "Group A", 0, day("2031-03-01")})
	cgeGroup(t, pool, slug, "Stage 1", "Group A", "finished", 0, 0, 6)
	cgeGroup(t, pool, slug, "Stage 2", "Group B", "prepared", 4, 0, 0)
	cgeGroup(t, pool, slug, "Stage 2", "Group C", "running", 0, 2, 1)
	cgeGroup(t, pool, slug, "Stage 3", "Group D", "", 0, 0, 0)
	exec(t, pool, "giving the stages and the season's CGE tournament CGE's states", `
		WITH se AS (SELECT tournament_id, series_id FROM tournaments JOIN series USING (series_id) WHERE slug = $1),
		     st AS (UPDATE stages s SET cge_state = CASE s.label WHEN 'Stage 1' THEN 'finished' WHEN 'Stage 2' THEN 'running' END
		            FROM se WHERE s.tournament_id = se.tournament_id)
		INSERT INTO cge_tournaments (cge_tournament, name, status, series_id, tournament_id, cge_state, current_stage, stages_total)
		SELECT $2, 'Snail Cup', 'running', series_id, tournament_id, 'running', 2, 3 FROM se`, slug, b.num(31))
	run := publishedRun(t, pool)
	withSpans(t, pool, run)

	got, err := NewRatingsReader(pool).CatalogueTournament(context.Background(), run, slug)
	if err != nil {
		t.Fatalf("CatalogueTournament: %v", err)
	}

	var lines []string
	for _, se := range got.Seasons {
		lines = append(lines, "season "+se.Label+": "+progressLine(se.Progress))
		for _, st := range se.Stages {
			lines = append(lines, fmt.Sprintf("%s (%d games played): %s", st.Label, st.Span.Games, progressLine(st.Progress)))
		}
	}
	want := []string{"season 2031: running 4/2/0/7", "Stage 1 (1 games played): finished 0/0/0/6", "Stage 2 (0 games played): running 4/2/0/1"}
	if !slices.Equal(lines, want) {
		t.Errorf("the tournament's progress = %q, want %q: CGE's own states; a stage CGE lists is shown before a game of it is played, one no sync read is not", lines, want)
	}
}

func TestCatalogueStageGroupsGivesAStagesGroupsWithTheirPlayers(t *testing.T) {
	pool, b := catalogue(t)
	slug := b.n("wimbledon")
	addSampleGames(t, pool, game{b.n("W31 Stage 1 game 1"), slug, "2031", "Stage 1", "Group A", 0, day("2031-03-01")})
	cgeGroup(t, pool, slug, "Stage 2", "Group C", "running", 0, 2, 1)
	cgeGroup(t, pool, slug, "Stage 2", "Group B", "prepared", 4, 0, 0)
	ensurePlayers(t, pool, b.n("cat"), b.n("dan"))
	hideAccount(t, pool, b.n("dan"), "deleted")
	exec(t, pool, "listing Group B's players", `INSERT INTO group_members (group_id, player_id)
		SELECT gr.group_id, p.player_id FROM groups gr JOIN stages st USING (stage_id) JOIN tournaments USING (tournament_id) JOIN series USING (series_id),
		players p WHERE slug = $1 AND gr.name = 'Group B' AND p.name = ANY($2)`, slug, []string{b.n("cat"), b.n("dan")})
	run := publishedRun(t, pool)
	withSpans(t, pool, run)
	r := NewRatingsReader(pool)

	got, err := r.CatalogueStageGroups(context.Background(), run, slug, "2031", "Stage 2")
	if err != nil {
		t.Fatalf("CatalogueStageGroups: %v", err)
	}

	var lines []string
	for _, g := range got {
		lines = append(lines, fmt.Sprintf("%s: %s: %s", g.Name, progressLine(g.Progress), b.plain(strings.Join(g.Players, ", "))))
	}
	want := []string{"Group B: prepared 4/0/0/0: Deleted player, cat", "Group C: running 0/2/0/1: "}
	if !slices.Equal(lines, want) || got[0].PlayerCount != 2 {
		t.Errorf("Stage 2's groups = %q (%d players counted in the first), want %q with 2 counted", lines, got[0].PlayerCount, want)
	}
	for _, unknown := range [][2]string{{"2031", "Stage 9"}, {"1999", "Stage 2"}} {
		if _, err := r.CatalogueStageGroups(context.Background(), run, slug, unknown[0], unknown[1]); !errors.Is(err, ErrTournamentNotFound) {
			t.Errorf("CatalogueStageGroups(season %s, %s) err = %v, want not found", unknown[0], unknown[1], err)
		}
	}
}

func TestCatalogueStageGroupsNamesNoPlayerOfAPool(t *testing.T) {
	pool, b := catalogue(t)
	slug := b.n("wimbledon")
	addSampleGames(t, pool, game{b.n("W31 Stage 1 game 1"), slug, "2031", "Stage 1", "Group A", 0, day("2031-03-01")})
	cgeGroup(t, pool, slug, "Stage 2", "Pool", "running", 0, 2, 1)
	cgeGroup(t, pool, slug, "Stage 2", "Twelve", "running", 0, 2, 1)
	for i := range 13 {
		name := b.n(fmt.Sprintf("pooled%02d", i))
		ensurePlayers(t, pool, name)
		exec(t, pool, "listing a group's players", `INSERT INTO group_members (group_id, player_id)
			SELECT gr.group_id, p.player_id FROM groups gr JOIN stages st USING (stage_id) JOIN tournaments USING (tournament_id) JOIN series USING (series_id),
			players p WHERE slug = $1 AND p.name = $2 AND (gr.name = 'Pool' OR (gr.name = 'Twelve' AND $3 < 12))`, slug, name, i)
	}
	run := publishedRun(t, pool)
	withSpans(t, pool, run)

	got, err := NewRatingsReader(pool).CatalogueStageGroups(context.Background(), run, slug, "2031", "Stage 2")
	if err != nil {
		t.Fatalf("CatalogueStageGroups: %v", err)
	}

	var lines []string
	for _, g := range got {
		lines = append(lines, fmt.Sprintf("%s: %d counted, %d named", g.Name, g.PlayerCount, len(g.Players)))
	}
	if want := []string{"Pool: 13 counted, 0 named", "Twelve: 12 counted, 12 named"}; !slices.Equal(lines, want) {
		t.Errorf("the groups' players = %q, want %q: a group of more than 12 is a pool, counted and not named", lines, want)
	}
}
