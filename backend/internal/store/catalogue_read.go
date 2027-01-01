package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrTournamentNotFound is returned for a tournament with no placed games.
var ErrTournamentNotFound = errors.New("no tournament with games has this name")

// GameSpan is how many games and players a tournament, season or stage has,
// and the days of its first and last game.
type GameSpan struct {
	Games, Players int
	First, Last    time.Time
}

// shownSeries is true for a series t the site shows: visible, or rated in a ranking.
const shownSeries = `(t.visible OR EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = t.series_id))`

// CatalogueEntry is one shown tournament, and the rankings it is rated in; one with no placed games yet has a zero
// Span.
type CatalogueEntry struct {
	Slug, Name string
	// Parent is the group it sits in, by slug; "" for none.
	Parent string
	// CardShown is whether Every Tournament may show its card.
	CardShown bool
	// Place is its card's place among those in its group, or at the top level: the lowest first.
	Place   int
	Seasons int
	// Bracket is whether its seasons are shown as a bracket.
	Bracket  bool
	Rankings []string
	Span     GameSpan
	Card     Card
}

// Card is how a tournament presents itself on its card and its page's header, as admin writes it; empty fields
// are unset.
type Card struct {
	Icon, Tagline, Summary string
	// Subtitle and Cadence are the page header's line under the name and its cadence figure.
	Subtitle, Cadence string
}

// CGEEntry is a tournament on CGE's site, with which of ours it is (Tournament,
// "" for none) and whether that one is rated. Started falls back to when it was created.
type CGEEntry struct {
	ID                      int
	Name, Status, Organiser string
	Started, Finished       *time.Time
	Tournament              string
	Rated                   bool
	// State, CurrentStage and StagesTotal are CGE's, as the last sync read them; nil when no sync has.
	State                     *string
	CurrentStage, StagesTotal *int
}

// CatalogueView is what the Tournaments page lists: our tournaments with games,
// and CGE's catalogue, newest first.
type CatalogueView struct {
	Tournaments []CatalogueEntry
	// Groups are the groups holding a shown tournament, at any depth.
	Groups []CatalogueGroup
	CGE    []CGEEntry
}

// CatalogueGroup is a group of tournaments, under Parent ("" for the top level), with its card.
type CatalogueGroup struct {
	Slug, Name, Parent string
	// CardShown is whether Every Tournament may show its card.
	CardShown bool
	// Place is its card's place among those in its parent group, or at the top level: the lowest first.
	Place int
	Card  Card
	// Players counts each player of the shown tournaments under it once.
	Players int
}

// CatalogueStage is one stage of a season; Label "" is its only or main stage.
type CatalogueStage struct {
	Label string
	Span  GameSpan
	Note  string
	// Progress is CGE's state for it with its groups' games, nil when no sync has read it.
	Progress *CGEProgress
}

// PodiumPlace is one place on a cup year's recorded podium.
type PodiumPlace struct {
	Place       int
	Name, Final string
	Finished    time.Time
	Source      string
}

// CGELink is a CGE tournament page for a season: the whole tournament
// (Season 0), or one of its seasons when it holds several of ours.
type CGELink struct {
	Tournament, Season int
}

// CatalogueSeason is one season with its stages, podium and CGE pages.
type CatalogueSeason struct {
	Label string
	// InChampions is false for a season whose winner admin leaves out of the champions, such as a play-off.
	InChampions bool
	Span        GameSpan
	Stages      []CatalogueStage
	Podium      []PodiumPlace
	CGE         []CGELink
	Note        string
	// Organiser is who organised it: as admin set it, else its latest CGE tournament's organiser.
	Organiser string
	// Bracket is whether a tournament shown as a bracket has one to draw for it: from its games, or a blitz
	// edition's published knockout rounds.
	Bracket bool
	// Tables is whether the run has standings of its groups (SeasonTables); set by CatalogueTournament only.
	Tables bool
	// Chips is whether the run counted its chips (SeasonChips); set by CatalogueTournament only.
	Chips bool
	// Progress is CGE's state for it with its stages' games, nil when no sync has read it.
	Progress *CGEProgress
	// CurrentStage and StagesTotal are CGE's, of the one CGE tournament that is the season; nil otherwise.
	CurrentStage, StagesTotal *int
}

// leadingNumber is the number a season label starts with.
var leadingNumber = regexp.MustCompile(`^\d+`)

// LadderWin is one player's top-tier wins in a ladder, as its organisers count them.
type LadderWin struct {
	Name   string
	Wins   float64
	Source string
}

// CatalogueTournament is one tournament's seasons, in order of their first
// game. A ladder's champions are its players' top-tier wins, most first.
type CatalogueTournament struct {
	Slug, Name  string
	Seasons     []CatalogueSeason
	Ladder      bool
	TopTierWins []LadderWin
	Players     []string
	Rules       []EditionRules
	// Regulations is the format and regulations written in admin, shown instead of the rules; empty for none.
	Regulations string
	Card        Card
	// Rated is whether the tournament is in a ranking, so its games move ratings.
	Rated bool
	// GameRecords are its ten highest winning scores in played games.
	GameRecords []GameRecord
	Stories     []Story
	// SeasonName and StageName are what it calls its seasons and stages, empty for the defaults.
	SeasonName, StageName string
	// Bracket is whether its seasons are shown as a bracket: stages as rounds of groups, up to the final.
	Bracket bool
}

// Story is one of a tournament's stories, as DANeo's series pages tell them: a player, a badge, a title and the
// story itself, all as admin writes them.
type Story struct {
	Player, Badge, Title, Text string
}

// stories returns a tournament's stories in their order.
func stories(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, slug string) ([]Story, error) {
	rows, err := q.Query(ctx, `SELECT p.name, s.badge, s.title, s.text FROM tournament_stories s JOIN players p USING (player_id)
		WHERE s.tournament = $1 ORDER BY s.position`, slug)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Story])
}

// EditionRules is one CGE tournament's description of a tournament edition
// (or a league's whole run): usually its organiser's format and rules.
type EditionRules struct {
	CGETournament int
	Name          string
	Description   string
}

// Catalogue returns every shown tournament with placed games, by name, with
// the rankings it is in, and CGE's shown tournaments, newest first, for a
// published run. Shown is rated or made visible; the games are counted as the
// run counted them (its catalogue spans), and unplaced games count nowhere.
// A CGE tournament's organiser is its season's as admin set it, else the name held, else its organiser's
// account's. An organiser whose account's player, or whose name's, has a deleted or banned CGE account is named
// DeletedPlayer.
func (r *RatingsReader) Catalogue(ctx context.Context, run int64) (CatalogueView, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return CatalogueView{}, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT t.slug, t.name, coalesce((SELECT p.slug FROM series p WHERE p.series_id = t.parent_id), ''), t.card_shown, t.card_place,
		       (SELECT count(*) FROM catalogue_spans se WHERE se.run_id = $1 AND se.series_id = t.series_id
		          AND se.tournament_id IS NOT NULL AND se.stage_id IS NULL),
		       coalesce(s.games, 0), coalesce(s.players, 0), s.first_game, s.last_game,
		       array(SELECT k.slug FROM ranking_series rt JOIN rankings k USING (ranking_id)
		             WHERE rt.series_id = t.series_id ORDER BY k.slug),
		       coalesce(c.icon, ''), coalesce(c.tagline, ''), coalesce(c.summary, ''),
		       coalesce(c.subtitle, ''), coalesce(c.cadence, ''), `+shownAsBracket+`
		FROM series t LEFT JOIN catalogue_spans s ON s.run_id = $1 AND s.series_id = t.series_id AND s.tournament_id IS NULL
		LEFT JOIN tournament_cards c ON c.tournament = t.slug
		WHERE NOT t.is_group AND `+shownSeries+`
		ORDER BY t.name, t.slug`, run)
	if err != nil {
		return CatalogueView{}, fmt.Errorf("reading the catalogue: %w", err)
	}
	var got CatalogueView
	got.Tournaments, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (CatalogueEntry, error) {
		var e CatalogueEntry
		var first, last *time.Time
		err := row.Scan(&e.Slug, &e.Name, &e.Parent, &e.CardShown, &e.Place, &e.Seasons, &e.Span.Games, &e.Span.Players, &first, &last, &e.Rankings,
			&e.Card.Icon, &e.Card.Tagline, &e.Card.Summary, &e.Card.Subtitle, &e.Card.Cadence, &e.Bracket)
		if first != nil && last != nil {
			e.Span.First, e.Span.Last = *first, *last
		}
		return e, err
	})
	if err != nil {
		return CatalogueView{}, fmt.Errorf("reading the catalogue: %w", err)
	}

	if got.Groups, err = r.catalogueGroups(ctx, run); err != nil {
		return CatalogueView{}, err
	}

	rows, err = r.pool.Query(ctx, `
		SELECT c.cge_tournament, c.name, c.status,
		       CASE WHEN coalesce(se.organiser, '') <> '' THEN se.organiser WHEN `+organiserHidden+` THEN $1 ELSE `+cgeOrganiser+` END,
		       coalesce(c.started, c.created), c.finished,
		       coalesce(t.slug, ''), EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = c.series_id),
		       c.cge_state, c.current_stage, c.stages_total
		FROM cge_tournaments c LEFT JOIN series t ON t.series_id = c.series_id
		LEFT JOIN player_accounts a ON a.cge_user = c.organiser_user LEFT JOIN tournaments se ON se.tournament_id = c.tournament_id
		WHERE c.visible OR `+shownSeries+`
		ORDER BY c.finished DESC NULLS FIRST, coalesce(c.started, c.created) DESC NULLS LAST, c.cge_tournament DESC`, DeletedPlayer)
	if err != nil {
		return CatalogueView{}, fmt.Errorf("reading CGE's catalogue: %w", err)
	}
	got.CGE, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (CGEEntry, error) {
		var c CGEEntry
		return c, row.Scan(&c.ID, &c.Name, &c.Status, &c.Organiser, &c.Started, &c.Finished, &c.Tournament, &c.Rated, &c.State, &c.CurrentStage, &c.StagesTotal)
	})
	if err != nil {
		return CatalogueView{}, fmt.Errorf("reading CGE's catalogue: %w", err)
	}
	organisers := make([]*string, len(got.CGE))
	for i := range got.CGE {
		organisers[i] = &got.CGE[i].Organiser
	}
	if err := r.maskNames(ctx, organisers); err != nil {
		return CatalogueView{}, fmt.Errorf("reading CGE's catalogue: %w", err)
	}
	return got, nil
}

// catalogueGroups returns every group holding a shown tournament at any depth, by name, with its parent, card and
// the players of run's games in the shown tournaments under it.
func (r *RatingsReader) catalogueGroups(ctx context.Context, run int64) ([]CatalogueGroup, error) {
	rows, err := r.pool.Query(ctx, `
		WITH RECURSIVE `+groupsHoldingShown+`,
		down AS (
			SELECT series_id AS top, series_id FROM up
			UNION
			SELECT d.top, c.series_id FROM down d JOIN series c ON c.parent_id = d.series_id),
		counted AS (
			SELECT d.top, count(DISTINCT cp.player_id) AS players
			FROM down d JOIN series t ON t.series_id = d.series_id AND NOT t.is_group AND `+shownSeries+`
			JOIN catalogue_players cp ON cp.run_id = $1 AND cp.series_id = t.series_id
			GROUP BY d.top)
		SELECT g.slug, g.name, coalesce(p.slug, ''), g.card_shown, g.card_place,
		       coalesce(c.icon, ''), coalesce(c.tagline, ''), coalesce(c.summary, ''), coalesce(c.subtitle, ''), coalesce(c.cadence, ''),
		       coalesce(n.players, 0)
		FROM series g JOIN up USING (series_id) LEFT JOIN series p ON p.series_id = g.parent_id
		LEFT JOIN tournament_cards c ON c.tournament = g.slug
		LEFT JOIN counted n ON n.top = g.series_id
		ORDER BY g.name, g.slug`, run)
	if err != nil {
		return nil, fmt.Errorf("reading the catalogue's groups: %w", err)
	}
	groups, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CatalogueGroup, error) {
		var g CatalogueGroup
		return g, row.Scan(&g.Slug, &g.Name, &g.Parent, &g.CardShown, &g.Place, &g.Card.Icon, &g.Card.Tagline, &g.Card.Summary, &g.Card.Subtitle, &g.Card.Cadence,
			&g.Players)
	})
	if err != nil {
		return nil, fmt.Errorf("reading the catalogue's groups: %w", err)
	}
	return groups, nil
}

// RecentPodium is one season's podium, as its tournament's catalogue page gives it.
type RecentPodium struct {
	Slug, Name, Season string
	// SeasonName is what the tournament calls its seasons, empty for the default.
	SeasonName string
	Finished   time.Time
	Podium     []PodiumPlace
}

// RecentPodiums returns, of the played tournaments the catalogue shows that were played most recently, each one's
// latest season with a podium, the shown that finished last first, for a published run. A season finishes on its
// last game, or when its podium does if it has no games.
func (r *RatingsReader) RecentPodiums(ctx context.Context, run int64, played, shown int) ([]RecentPodium, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT t.slug FROM catalogue_spans s JOIN series t USING (series_id)
		WHERE s.run_id = $1 AND s.tournament_id IS NULL
		  AND (t.visible OR EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = t.series_id))
		ORDER BY s.last_game DESC, t.name, t.slug LIMIT $2`, run, played)
	if err != nil {
		return nil, fmt.Errorf("reading the tournaments played last: %w", err)
	}
	slugs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("reading the tournaments played last: %w", err)
	}
	tournaments, _, err := r.seasonsWithPodiums(ctx, run, slugs)
	if err != nil {
		return nil, fmt.Errorf("reading recent podiums: %w", err)
	}
	return latestPodiums(slugs, tournaments, shown), nil
}

// CatalogueTournament returns a tournament's seasons in order of their first
// game, each with its stages (in the same order) and its recorded podium,
// for a published run, counted as the run counted them. A tournament without
// placed games, or hidden, is ErrTournamentNotFound.
func (r *RatingsReader) CatalogueTournament(ctx context.Context, run int64, slug string) (CatalogueTournament, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return CatalogueTournament{}, err
	}
	fail := func(what string, err error) (CatalogueTournament, error) {
		return CatalogueTournament{}, fmt.Errorf("reading %s's %s: %w", slug, what, err)
	}
	tournaments, seasonIDs, err := r.seasonsWithPodiums(ctx, run, []string{slug})
	if err != nil {
		return fail("seasons", err)
	}
	t, ok := tournaments[slug]
	if !ok {
		return CatalogueTournament{}, ErrTournamentNotFound
	}
	got, ids := *t, seasonIDs[slug]
	got.TopTierWins = []LadderWin{}

	rows, err := r.pool.Query(ctx, `SELECT se.label FROM tournaments se JOIN series t USING (series_id)
		WHERE t.slug = $1 AND NOT se.in_champions`, slug)
	if err != nil {
		return fail("champion seasons", err)
	}
	left, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fail("champion seasons", err)
	}

	tabled, err := r.seasonsWithTables(ctx, run, []string{slug})
	if err != nil {
		return fail("seasons with tables", err)
	}
	rows, err = r.pool.Query(ctx, `SELECT se.label FROM tournaments se JOIN series t USING (series_id)
		WHERE t.slug = $1 AND EXISTS (SELECT FROM chip_counts c WHERE c.run_id = $2 AND c.tournament_id = se.tournament_id)`, slug, run)
	if err != nil {
		return fail("seasons played for chips", err)
	}
	chips, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fail("seasons played for chips", err)
	}
	for i, s := range got.Seasons {
		got.Seasons[i].Tables = slices.Contains(tabled[slug], s.Label)
		got.Seasons[i].Chips = slices.Contains(chips, s.Label)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT s.tournament_id, st.label, s.games, s.players, s.first_game, s.last_game
		FROM catalogue_spans s JOIN series t USING (series_id) JOIN stages st ON st.stage_id = s.stage_id
		WHERE s.run_id = $2 AND t.slug = $1
		  AND (t.visible OR EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = t.series_id))
		ORDER BY s.first_game, st.label`, slug, run)
	if err != nil {
		return fail("stages", err)
	}
	stages, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (seasonStage, error) {
		var s seasonStage
		return s, row.Scan(&s.season, &s.stage.Label, &s.stage.Span.Games, &s.stage.Span.Players, &s.stage.Span.First, &s.stage.Span.Last)
	})
	if err != nil {
		return fail("stages", err)
	}

	rows, err = r.pool.Query(ctx, `
		WITH g AS (
			SELECT s.label, gr.cge_tournament AS ct, gr.cge_stage_number AS cs
			FROM groups gr
			JOIN stages st USING (stage_id)
			JOIN tournaments s USING (tournament_id)
			JOIN series t USING (series_id)
			WHERE t.slug = $1 AND gr.cge_tournament IS NOT NULL
			  AND EXISTS (SELECT 1 FROM games m WHERE m.group_id = gr.group_id)
			UNION
			SELECT s.label, st.cge_tournament, st.cge_stage_number
			FROM stages st
			JOIN tournaments s USING (tournament_id)
			JOIN series t USING (series_id)
			WHERE t.slug = $1 AND st.cge_tournament IS NOT NULL),
		spans AS (SELECT ct, count(DISTINCT label) AS seasons FROM g GROUP BY ct)
		SELECT DISTINCT g.label, g.ct, CASE WHEN spans.seasons > 1 THEN g.cs ELSE 0 END AS cs
		FROM g JOIN spans USING (ct) ORDER BY 2, 3`, slug)
	if err != nil {
		return fail("CGE pages", err)
	}
	links, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (labelLink, error) {
		var l labelLink
		return l, row.Scan(&l.label, &l.link.Tournament, &l.link.Season)
	})
	if err != nil {
		return fail("CGE pages", err)
	}

	rows, err = r.pool.Query(ctx, "SELECT season, stage, note FROM tournament_season_notes WHERE tournament = $1", slug)
	if err != nil {
		return fail("season notes", err)
	}
	notes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (labelNote, error) {
		var n labelNote
		return n, row.Scan(&n.label, &n.stage, &n.note)
	})
	if err != nil {
		return fail("season notes", err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT se.label, CASE WHEN se.organiser <> '' THEN se.organiser
		                      ELSE `+seasonCGEOrganiser(`CASE WHEN `+organiserHidden+` THEN $2 ELSE `+cgeOrganiser+` END`)+` END
		FROM tournaments se JOIN series t USING (series_id) WHERE t.slug = $1`, slug, DeletedPlayer)
	if err != nil {
		return fail("season organisers", err)
	}
	organisers, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (labelValue, error) {
		var o labelValue
		return o, row.Scan(&o.label, &o.value)
	})
	if err != nil {
		return fail("season organisers", err)
	}
	set := assembleSeasons(got.Seasons, ids, left, stages, links, notes, organisers)
	if err := r.addProgress(ctx, slug, got.Seasons, ids); err != nil {
		return fail("progress", err)
	}
	if err := r.maskNames(ctx, set); err != nil {
		return fail("season organisers", err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT p.name, w.wins::float8, w.source FROM tournament_ladder_wins w JOIN players p USING (player_id)
		WHERE w.ladder = $1 AND NOT `+hiddenName("p.name")+`
		ORDER BY w.wins DESC, p.name`, slug)
	if err != nil {
		return fail("top-tier wins", err)
	}
	if got.TopTierWins, err = pgx.CollectRows(rows, pgx.RowToStructByPos[LadderWin]); err != nil {
		return fail("top-tier wins", err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT c.cge_tournament, c.name, c.description FROM cge_tournaments c JOIN series t USING (series_id)
		WHERE t.slug = $1 AND c.description <> ''
		ORDER BY coalesce(c.started, c.created, c.finished) DESC NULLS LAST, c.cge_tournament DESC`, slug)
	if err != nil {
		return fail("rules", err)
	}
	if got.Rules, err = pgx.CollectRows(rows, pgx.RowToStructByPos[EditionRules]); err != nil {
		return fail("rules", err)
	}
	if got.Regulations, err = r.regulations(ctx, slug); err != nil {
		return fail("regulations", err)
	}
	if got.Card, err = r.card(ctx, slug); err != nil {
		return fail("card", err)
	}
	err = r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ranking_series rt JOIN series t USING (series_id)
		WHERE t.slug = $1)`, slug).Scan(&got.Rated)
	if err != nil {
		return fail("rated", err)
	}
	games, err := r.readTournamentGames(ctx, run, slug)
	if err != nil {
		return fail("games", err)
	}
	got.GameRecords = make([]GameRecord, len(games.records))
	for i, g := range games.records {
		g.Opponents = slices.Clone(g.Opponents)
		got.GameRecords[i] = g
	}
	if err := r.maskGameRecords(ctx, got.GameRecords); err != nil {
		return fail("game records", err)
	}
	// Named on each read, not kept with the scores: a rename in admin changes no game, so no version.
	if err := r.placeGameRecords(ctx, got.GameRecords); err != nil {
		return fail("game records", err)
	}
	if err := r.markWorldChampions(ctx, run, got.GameRecords); err != nil {
		return fail("game records", err)
	}
	if got.Stories, err = r.shownStories(ctx, slug); err != nil {
		return fail("stories", err)
	}
	if got.Players, err = r.shownPlayers(ctx, games.players); err != nil {
		return fail("players", err)
	}
	return got, nil
}

// tournamentGames is what a tournament's page reads from every one of its games, before any player is
// hidden: its highest winning scores and its players' names, in order. version is the games it was read from.
type tournamentGames struct {
	version gamesVersion
	records []GameRecord
	players []string
}

// gamesVersion tells one state of a tournament's games from another: how many there are, how many are
// played, and the newest.
type gamesVersion struct {
	games, played int
	newest        int64
}

// readTournamentGames returns slug's tournamentGames, kept for run and read again only when its games
// have changed since.
func (r *RatingsReader) readTournamentGames(ctx context.Context, run int64, slug string) (tournamentGames, error) {
	var v gamesVersion
	err := r.pool.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE g.state = 'played'), coalesce(max(g.game_id), 0)
		FROM series t
		JOIN tournaments s ON s.series_id = t.series_id
		JOIN stages st ON st.tournament_id = s.tournament_id
		JOIN groups gr ON gr.stage_id = st.stage_id
		JOIN games g ON g.group_id = gr.group_id
		WHERE t.slug = $1`, slug).Scan(&v.games, &v.played, &v.newest)
	if err != nil {
		return tournamentGames{}, fmt.Errorf("counting %s's games: %w", slug, err)
	}
	fresh := func(kept tournamentGames) bool { return kept.version == v }
	return r.tournamentGames.GetFresh(run, slug, fresh, func() (tournamentGames, error) {
		got := tournamentGames{version: v}
		// The best scores come from the seats; game_lines builds its arrays only for the games shown.
		rows, err := r.pool.Query(ctx, `
			WITH top AS (
			    SELECT g.game_id, max(p.culture) AS best
			    FROM games g JOIN seats p USING (game_id) JOIN groups gr USING (group_id) JOIN stages st USING (stage_id)
			    JOIN tournaments s USING (tournament_id) JOIN series t USING (series_id)
			    WHERE t.slug = $1 AND g.state = 'played'
			    GROUP BY g.game_id ORDER BY best DESC, g.game_id LIMIT $2)
			SELECT m.game_id, m.name, m.date, m.players, m.cultures, m.places
			FROM top JOIN game_lines m USING (game_id) WHERE m.game_id = ANY(ARRAY(SELECT game_id FROM top))
			ORDER BY top.best DESC, top.game_id`, slug, recordsShown)
		if err != nil {
			return got, fmt.Errorf("reading %s's game records: %w", slug, err)
		}
		if got.records, err = pgx.CollectRows(rows, scanGameRecord); err != nil {
			return got, fmt.Errorf("reading %s's game records: %w", slug, err)
		}
		// Every player of the shown tournament, for a search box's suggestions.
		rows, err = r.pool.Query(ctx, `
			SELECT DISTINCT p.name
			FROM games g JOIN seats s USING (game_id) JOIN players p USING (player_id)
			JOIN groups gr USING (group_id) JOIN stages st USING (stage_id)
			JOIN tournaments se USING (tournament_id) JOIN series t USING (series_id)
			WHERE t.slug = $1 AND (t.visible OR EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = t.series_id))
			ORDER BY p.name`, slug)
		if err != nil {
			return got, fmt.Errorf("reading %s's players: %w", slug, err)
		}
		if got.players, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return got, fmt.Errorf("reading %s's players: %w", slug, err)
		}
		return got, nil
	})
}

// shownPlayers returns a copy of names without the players who have a deleted or banned CGE account.
func (r *RatingsReader) shownPlayers(ctx context.Context, names []string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT p.name FROM players p WHERE NOT `+notHiddenPlayer)
	if err != nil {
		return nil, fmt.Errorf("reading hidden players: %w", err)
	}
	hidden, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("reading hidden players: %w", err)
	}
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return slices.Contains(hidden, n) }), nil
}

// regulations returns a tournament's or group's format and regulations as admin writes them, empty for none.
func (r *RatingsReader) regulations(ctx context.Context, slug string) (string, error) {
	var text string
	err := r.pool.QueryRow(ctx, "SELECT coalesce((SELECT text FROM tournament_regulations WHERE tournament = $1), '')", slug).Scan(&text)
	return text, err
}

// card returns a tournament's or group's card as admin writes it, empty for none.
func (r *RatingsReader) card(ctx context.Context, slug string) (Card, error) {
	var c Card
	err := r.pool.QueryRow(ctx, `SELECT coalesce(max(icon), ''), coalesce(max(tagline), ''), coalesce(max(summary), ''),
		coalesce(max(subtitle), ''), coalesce(max(cadence), '')
		FROM tournament_cards WHERE tournament = $1`, slug).Scan(&c.Icon, &c.Tagline, &c.Summary, &c.Subtitle, &c.Cadence)
	return c, err
}

// shownStories returns a tournament's stories in their order, without those about a player with a deleted or
// banned CGE account.
func (r *RatingsReader) shownStories(ctx context.Context, slug string) ([]Story, error) {
	all, err := stories(ctx, r.pool, slug)
	if err != nil {
		return nil, err
	}
	players := make([]string, len(all))
	for i, s := range all {
		players[i] = s.Player
	}
	hidden, err := r.HiddenNames(ctx, players)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(s Story) bool { return hidden[s.Player] }), nil
}

// seasonsWithPodiums returns each of slugs that has a season as a CatalogueTournament with its name, kind, nouns
// and seasons in order (by the sort date admin set, else their first game), each with its span and podium; and
// each one's season ids, in the same order.
func (r *RatingsReader) seasonsWithPodiums(ctx context.Context, run int64, slugs []string) (map[string]*CatalogueTournament, map[string][]int64, error) {
	got := map[string]*CatalogueTournament{}
	ids := map[string][]int64{}
	rows, err := r.pool.Query(ctx, `SELECT t.slug, t.name FROM series t WHERE t.slug = ANY($1) AND NOT t.is_group AND `+shownSeries, slugs)
	if err != nil {
		return nil, nil, fmt.Errorf("reading tournaments: %w", err)
	}
	var slug, name, label string
	_, err = pgx.ForEachRow(rows, []any{&slug, &name}, func() error {
		got[slug] = &CatalogueTournament{Slug: slug, Name: name, Seasons: []CatalogueSeason{}}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("reading tournaments: %w", err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT t.slug, s.tournament_id, se.label, s.games, s.players, s.first_game, s.last_game
		FROM catalogue_spans s JOIN series t USING (series_id) JOIN tournaments se ON se.tournament_id = s.tournament_id
		WHERE s.run_id = $2 AND t.slug = ANY($1) AND s.stage_id IS NULL
		ORDER BY t.slug, coalesce(se.sort_date, s.first_game), se.label`, slugs, run)
	if err != nil {
		return nil, nil, fmt.Errorf("reading seasons: %w", err)
	}
	var id int64
	var span GameSpan
	_, err = pgx.ForEachRow(rows, []any{&slug, &id, &label, &span.Games, &span.Players, &span.First, &span.Last}, func() error {
		t, ok := got[slug]
		if !ok {
			return nil
		}
		t.Seasons = append(t.Seasons, newSeason(label, span))
		ids[slug] = append(ids[slug], id)
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("reading seasons: %w", err)
	}

	// A season with no games yet (admin can add one, to carry its note) goes before the first season with a higher
	// leading number, or last.
	rows, err = r.pool.Query(ctx, `
		SELECT t.slug, se.tournament_id, se.label FROM series t JOIN tournaments se USING (series_id)
		WHERE t.slug = ANY($1) AND NOT EXISTS (
			SELECT 1 FROM stages st JOIN groups gr USING (stage_id) JOIN games m USING (group_id)
			WHERE st.tournament_id = se.tournament_id)
		ORDER BY t.slug, se.tournament_id`, slugs)
	if err != nil {
		return nil, nil, fmt.Errorf("reading seasons without games: %w", err)
	}
	_, err = pgx.ForEachRow(rows, []any{&slug, &id, &label}, func() error {
		t, ok := got[slug]
		if !ok {
			return nil
		}
		at := seasonSlot(t.Seasons, label)
		t.Seasons = slices.Insert(t.Seasons, at, newSeason(label, GameSpan{}))
		ids[slug] = slices.Insert(ids[slug], at, id)
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("reading seasons without games: %w", err)
	}

	rows, err = r.pool.Query(ctx, "SELECT t.slug, t.kind = 'ladder', t.tournament_noun, t.stage_noun, "+shownAsBracket+" FROM series t WHERE t.slug = ANY($1)", slugs)
	if err != nil {
		return nil, nil, fmt.Errorf("reading kinds: %w", err)
	}
	var ladder, bracket bool
	var seasonName, stageName string
	_, err = pgx.ForEachRow(rows, []any{&slug, &ladder, &seasonName, &stageName, &bracket}, func() error {
		if t, ok := got[slug]; ok {
			t.Ladder, t.SeasonName, t.StageName, t.Bracket = ladder, seasonName, stageName, bracket
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("reading kinds: %w", err)
	}
	if err := r.addBrackets(ctx, slugs, got); err != nil {
		return nil, nil, err
	}
	if err := r.addPodiums(ctx, run, slugs, got); err != nil {
		return nil, nil, err
	}
	return got, ids, nil
}

// addBrackets marks each season of a tournament in got shown as a bracket that has one to draw: one with games,
// or a blitz edition with a published knockout round, decided by games or by rulings.
func (r *RatingsReader) addBrackets(ctx context.Context, slugs []string, got map[string]*CatalogueTournament) error {
	knockouts := map[string]map[string]bool{}
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT t.slug, se.label FROM series t JOIN tournaments se USING (series_id)
		JOIN blitz_rounds r ON r.tournament_id = se.tournament_id
		WHERE t.slug = ANY($1) AND t.blitz AND r.kind = 'knockout' AND r.published_at IS NOT NULL`, slugs)
	if err != nil {
		return fmt.Errorf("reading blitz knockouts: %w", err)
	}
	var slug, label string
	_, err = pgx.ForEachRow(rows, []any{&slug, &label}, func() error {
		if knockouts[slug] == nil {
			knockouts[slug] = map[string]bool{}
		}
		knockouts[slug][label] = true
		return nil
	})
	if err != nil {
		return fmt.Errorf("reading blitz knockouts: %w", err)
	}
	markBrackets(got, knockouts)
	return nil
}

// newSeason returns a season with its label and span, before its stages, podium and CGE pages are added.
func newSeason(label string, span GameSpan) CatalogueSeason {
	return CatalogueSeason{Label: label, InChampions: true, Span: span, Stages: []CatalogueStage{}, Podium: []PodiumPlace{}, CGE: []CGELink{}}
}

// addPodiums gives each season in got its podium: the recorded cup podium, else its league's recorded
// top-division placements, else the run's top-division standings of a finished season, else the one the run
// worked out from its games; a podium set in admin replaces any of them.
// A player with a deleted or banned CGE account is named DeletedPlayer.
func (r *RatingsReader) addPodiums(ctx context.Context, run int64, slugs []string, got map[string]*CatalogueTournament) error {
	rows, err := r.pool.Query(ctx, `
		SELECT c.cup, c.season, c.place, p.name, c.final, c.finished, c.source
		FROM tournament_cup_podiums c JOIN players p USING (player_id)
		WHERE c.cup = ANY($1) ORDER BY c.cup, c.season, c.final, c.place`, slugs)
	if err != nil {
		return fmt.Errorf("reading podiums: %w", err)
	}
	cups, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (seasonPodium, error) {
		var x seasonPodium
		return x, row.Scan(&x.slug, &x.label, &x.place.Place, &x.place.Name, &x.place.Final, &x.place.Finished, &x.place.Source)
	})
	if err != nil {
		return fmt.Errorf("reading podiums: %w", err)
	}

	rows, err = r.pool.Query(ctx, `
		WITH official AS (
			SELECT o.series, o.season, o.place, o.player_id, o.source
			FROM tournament_official_placements o JOIN series t ON t.slug = o.series
			WHERE o.series = ANY($1) AND o.division = ANY(t.top_divisions) AND o.place <= 3),
		derived AS (
			SELECT d.series, d.season, d.place, d.player_id, d.division || ' standings' AS source
			FROM tournament_standings d JOIN series t ON t.slug = d.series
			WHERE d.run_id = $2 AND d.series = ANY($1) AND d.division = ANY(t.top_divisions) AND d.place <= 3 AND d.finished
			  AND NOT EXISTS (SELECT 1 FROM official o WHERE o.series = d.series AND o.season = d.season))
		SELECT x.series, x.season::text, x.place, p.name, x.source FROM (SELECT * FROM official UNION ALL SELECT * FROM derived) x
		JOIN players p USING (player_id)
		ORDER BY x.series, x.season, x.place, p.name`, slugs, run)
	if err != nil {
		return fmt.Errorf("reading league podiums: %w", err)
	}
	placements, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (seasonPodium, error) {
		var x seasonPodium
		return x, row.Scan(&x.slug, &x.label, &x.place.Place, &x.place.Name, &x.place.Source)
	})
	if err != nil {
		return fmt.Errorf("reading league podiums: %w", err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT o.tournament, o.season, o.place, p.name, CASE WHEN o.note = '' THEN 'Set in admin' ELSE 'Set in admin: ' || o.note END
		FROM tournament_podium_overrides o JOIN players p USING (player_id)
		WHERE o.tournament = ANY($1) ORDER BY o.tournament, o.season, o.place`, slugs)
	if err != nil {
		return fmt.Errorf("reading admin podiums: %w", err)
	}
	set, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (seasonPodium, error) {
		var x seasonPodium
		return x, row.Scan(&x.slug, &x.label, &x.place.Place, &x.place.Name, &x.place.Source)
	})
	if err != nil {
		return fmt.Errorf("reading admin podiums: %w", err)
	}
	rows, err = r.pool.Query(ctx, `
		SELECT d.series, d.season, d.place, p.name, d.finished, CASE d.source WHEN 'knockout' THEN 'Final and third-place match'
		       WHEN 'top_group' THEN 'Top group''s standings' WHEN 'all_stages' THEN 'Points over every stage' WHEN 'teams' THEN 'The teams'' final' WHEN 'team_points' THEN 'The teams'' points' ELSE 'Final''s standings' END
		FROM tournament_derived_podiums d JOIN players p USING (player_id)
		WHERE d.run_id = $2 AND d.series = ANY($1) AND d.source <> 'edition' ORDER BY d.series, d.season, d.place, p.name`, slugs, run)
	if err != nil {
		return fmt.Errorf("reading worked-out podiums: %w", err)
	}
	worked, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (seasonPodium, error) {
		var x seasonPodium
		return x, row.Scan(&x.slug, &x.label, &x.place.Place, &x.place.Name, &x.place.Finished, &x.place.Source)
	})
	if err != nil {
		return fmt.Errorf("reading worked-out podiums: %w", err)
	}
	applyPodiums(got, cups, placements, worked, set)
	var names []*string
	for _, t := range got {
		for i := range t.Seasons {
			for j := range t.Seasons[i].Podium {
				names = append(names, &t.Seasons[i].Podium[j].Name)
			}
		}
	}
	if err := r.maskNames(ctx, names); err != nil {
		return fmt.Errorf("reading podiums: %w", err)
	}
	return nil
}

// latestPodiums returns, of the tournaments slugs names in order, each one's latest season with a podium, finished
// on its last game or else its podium's, the latest finished first, shown at most.
func latestPodiums(slugs []string, tournaments map[string]*CatalogueTournament, shown int) []RecentPodium {
	got := []RecentPodium{}
	for _, slug := range slugs {
		t, ok := tournaments[slug]
		if !ok {
			continue
		}
		for _, s := range slices.Backward(t.Seasons) {
			if len(s.Podium) == 0 {
				continue
			}
			finished := s.Span.Last
			if s.Span.Games == 0 {
				finished = s.Podium[0].Finished
			}
			got = append(got, RecentPodium{Slug: slug, Name: t.Name, Season: s.Label, SeasonName: t.SeasonName, Finished: finished, Podium: s.Podium})
			break
		}
	}
	slices.SortStableFunc(got, func(a, b RecentPodium) int { return b.Finished.Compare(a.Finished) })
	return got[:min(shown, len(got))]
}

// seasonSlot returns where a season with no games, labelled label, goes among seasons: before the first with a
// higher leading number, or last.
func seasonSlot(seasons []CatalogueSeason, label string) int {
	if n, err := strconv.Atoi(leadingNumber.FindString(label)); err == nil {
		for i, s := range seasons {
			if m, err := strconv.Atoi(leadingNumber.FindString(s.Label)); err == nil && m > n {
				return i
			}
		}
	}
	return len(seasons)
}

// markBrackets marks each season of a tournament in got shown as a bracket that has one to draw: games, or a
// knockout knockouts holds for its label.
func markBrackets(got map[string]*CatalogueTournament, knockouts map[string]map[string]bool) {
	for slug, t := range got {
		for i := range t.Seasons {
			s := &t.Seasons[i]
			s.Bracket = t.Bracket && (s.Span.Games > 0 || knockouts[slug][s.Label])
		}
	}
}

// seasonPodium is one podium place of a tournament's season, by the season's label (or number, for a league's).
type seasonPodium struct {
	slug, label string
	place       PodiumPlace
}

// applyPodiums gives the seasons in got their podiums: each cups place on its season; a league's placements by
// season number (so "2022 (Age A)" is season 2022 and "2023 Play Off" none) where no cup podium is, finished on
// the season's last game; the worked podium where a season has neither; and a podium set in admin over any other.
func applyPodiums(got map[string]*CatalogueTournament, cups, placements, worked, set []seasonPodium) {
	byLabel := map[string]map[string]int{}
	byNumber := map[string]map[string]int{}
	for slug, t := range got {
		byLabel[slug], byNumber[slug] = map[string]int{}, map[string]int{}
		for i, s := range t.Seasons {
			byLabel[slug][s.Label] = i
			if n := leadingNumber.FindString(s.Label); n != "" && (s.Label == n || strings.HasPrefix(s.Label, n+" (")) {
				byNumber[slug][n] = i
			}
		}
	}
	season := func(index map[string]map[string]int, slug, key string) *CatalogueSeason {
		if i, ok := index[slug][key]; ok {
			return &got[slug].Seasons[i]
		}
		return nil
	}
	cup := map[*CatalogueSeason]bool{}
	for _, x := range cups {
		if s := season(byLabel, x.slug, x.label); s != nil {
			s.Podium = append(s.Podium, x.place)
			cup[s] = true
		}
	}
	for _, x := range placements {
		if s := season(byNumber, x.slug, x.label); s != nil && !cup[s] {
			x.place.Final, x.place.Finished = "", s.Span.Last
			s.Podium = append(s.Podium, x.place)
		}
	}
	recorded := map[*CatalogueSeason]bool{}
	for _, t := range got {
		for i := range t.Seasons {
			recorded[&t.Seasons[i]] = len(t.Seasons[i].Podium) > 0
		}
	}
	for _, x := range worked {
		if s := season(byLabel, x.slug, x.label); s != nil && !recorded[s] {
			s.Podium = append(s.Podium, x.place)
		}
	}
	replaced := map[*CatalogueSeason]bool{}
	for _, x := range set {
		s := season(byLabel, x.slug, x.label)
		if s == nil {
			continue
		}
		if !replaced[s] {
			s.Podium, replaced[s] = nil, true
		}
		x.place.Final, x.place.Finished = "", s.Span.Last
		s.Podium = append(s.Podium, x.place)
	}
}

// seasonStage is a stage and the id of its season.
type seasonStage struct {
	season int64
	stage  CatalogueStage
}

// labelLink is a CGE page and the label of its season.
type labelLink struct {
	label string
	link  CGELink
}

// labelNote is a note on a season, or on one of its stages.
type labelNote struct {
	label, stage, note string
}

// labelValue is a value for the season labelled label.
type labelValue struct {
	label, value string
}

// assembleSeasons gives seasons (with ids, in the same order) what was read about them: those left out of the
// champions, their stages by season id, their CGE pages, their notes and their stages' notes, and their organisers
// by label (rows for unknown seasons are dropped). It returns the organisers set, for masking.
func assembleSeasons(seasons []CatalogueSeason, ids []int64, left []string, stages []seasonStage, links []labelLink,
	notes []labelNote, organisers []labelValue) []*string {
	bySeason := make(map[int64]int, len(ids))
	byLabel := make(map[string]int, len(ids))
	for i, id := range ids {
		bySeason[id], byLabel[seasons[i].Label] = i, i
	}
	for _, l := range left {
		if i, ok := byLabel[l]; ok {
			seasons[i].InChampions = false
		}
	}
	for _, st := range stages {
		i := bySeason[st.season]
		seasons[i].Stages = append(seasons[i].Stages, st.stage)
	}
	for _, l := range links {
		if i, ok := byLabel[l.label]; ok {
			seasons[i].CGE = append(seasons[i].CGE, l.link)
		}
	}
	for _, n := range notes {
		i, ok := byLabel[n.label]
		if !ok {
			continue
		}
		if n.stage == "" {
			seasons[i].Note = n.note
			continue
		}
		for j := range seasons[i].Stages {
			if seasons[i].Stages[j].Label == n.stage {
				seasons[i].Stages[j].Note = n.note
			}
		}
	}
	var set []*string
	for _, o := range organisers {
		if i, ok := byLabel[o.label]; ok && o.value != "" {
			seasons[i].Organiser = o.value
			set = append(set, &seasons[i].Organiser)
		}
	}
	return set
}
