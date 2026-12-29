package store

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// HallTournament is one tournament's place in the Hall of Fame: its podiums, or its season champions when it
// crowns one a season. One played by teams is its group, each tournament in it an edition.
type HallTournament struct {
	Slug, Name string
	Rated      bool
	// Teams is whether it is played by teams of two.
	Teams bool
	// Group is whether it is a group shown as one panel: each season is named with its tournament.
	Group bool
	Card  Card
	// Seasons counts its seasons; its editions when it is played by teams or run in editions; or its stages when
	// its one season crowns a champion a stage. SeasonName is what one of them is called.
	Seasons     int
	SeasonName  string
	Span        GameSpan
	Podiums     []HallPodium
	MostPodiums []HallMedals
	Champions   []HallChampion
	MostWins    []HallWins
}

// HallPodium is one season's or edition's podium, by place.
type HallPodium struct {
	Season string
	// InChampions is false for a season whose winner admin leaves out of the champions.
	InChampions bool
	Finished    time.Time
	Places      []HallPlace
	// Tables is the season whose tables SeasonTables has, nil for none.
	Tables *SeasonRef
}

// SeasonRef names a season by its tournament's slug and its label.
type SeasonRef struct{ Slug, Season string }

// HallPlace is a place on a podium: its player, or a team's two with the name they played under, where recorded.
type HallPlace struct {
	Place   int
	Players []string
	Team    string
}

// HallMedals is a player's or team's podiums in one tournament: a team with the name of its latest podium, and
// the other names it took one under, latest first.
type HallMedals struct {
	Players              []string
	Team                 string
	Earlier              []string
	Gold, Silver, Bronze int
}

// HallChampion is the champion of one season, or those sharing it.
type HallChampion struct {
	Season  string
	Decided time.Time
	Players []string
}

// HallWins is a player's seasons won in one tournament, a season shared by n counting 1/n.
type HallWins struct {
	Name string
	Wins float64
}

// hallShown is how many rows a tournament's most-podiums and most-wins tables list.
const hallShown = 5

// hallEntry is a tournament the Hall of Fame shows, before its podiums are read.
type hallEntry struct {
	HallTournament
	// editions is whether its stages run in editions, each with its own podium.
	editions bool
}

// hallTournaments returns every shown tournament of a published run with its podiums or season champions: the
// rated ones first (the four major circuits, then those in a group by group and name, then the others by name,
// then the ladders, then those played by teams), then those not rated, by name. A tournament under a group played by teams is an edition of
// that group's entry, and a group marked hall_panel is one entry, where the first of its tournaments would be.
// A player with a deleted or banned CGE account is named DeletedPlayer on a podium and left
// out of the most-podiums and most-wins tables.
func (r *RatingsReader) hallTournaments(ctx context.Context, run int64) ([]HallTournament, error) {
	entries, err := r.hallEntries(ctx, run)
	if err != nil {
		return nil, err
	}
	teams, err := r.hallTeams(ctx, run)
	if err != nil {
		return nil, err
	}
	var slugs []string
	for _, e := range entries {
		slugs = append(slugs, e.Slug)
	}
	seasons, _, err := r.seasonsWithPodiums(ctx, run, slugs)
	if err != nil {
		return nil, err
	}
	editions, err := r.editionPodiums(ctx, run, slugs)
	if err != nil {
		return nil, err
	}
	champions, err := r.seasonChampions(ctx, run, slugs)
	if err != nil {
		return nil, err
	}
	tabled, err := r.seasonsWithTables(ctx, run, slugs)
	if err != nil {
		return nil, err
	}
	got := make([]HallTournament, 0, len(entries)+len(teams))
	for _, e := range entries {
		t := e.HallTournament
		if s, ok := seasons[t.Slug]; ok {
			t.Podiums = hallPodiums(s.Seasons)
		}
		for i, p := range t.Podiums {
			if slices.Contains(tabled[t.Slug], p.Season) {
				t.Podiums[i].Tables = &SeasonRef{t.Slug, p.Season}
			}
		}
		if e.editions {
			t.Podiums = editions[t.Slug]
			t.Seasons, t.SeasonName = len(t.Podiums), "Edition"
		}
		t.Champions = champions[t.Slug]
		got = append(got, t)
	}
	got = append(got, teams...)
	panels, err := r.hallPanels(ctx, run)
	if err != nil {
		return nil, err
	}
	for _, p := range panels {
		got = asOnePanel(got, p)
	}
	slices.SortStableFunc(got, func(a, b HallTournament) int {
		if a.Rated != b.Rated {
			return cmp.Compare(btoi(b.Rated), btoi(a.Rated))
		}
		if !a.Rated {
			return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Slug, b.Slug))
		}
		return 0
	})
	var names []*string
	for i := range got {
		for j := range got[i].Podiums {
			for k := range got[i].Podiums[j].Places {
				for l := range got[i].Podiums[j].Places[k].Players {
					names = append(names, &got[i].Podiums[j].Places[k].Players[l])
				}
			}
		}
		for j := range got[i].Champions {
			for k := range got[i].Champions[j].Players {
				names = append(names, &got[i].Champions[j].Players[k])
			}
		}
	}
	if err := r.maskNames(ctx, names); err != nil {
		return nil, fmt.Errorf("reading the Hall of Fame's tournaments: %w", err)
	}
	for i := range got {
		t := &got[i]
		if t.Podiums == nil {
			t.Podiums = []HallPodium{}
		}
		if t.Champions == nil {
			t.Champions = []HallChampion{}
		}
		t.MostPodiums, t.MostWins = mostPodiums(t.Podiums, hallShown), mostWins(seasonsWon(*t), hallShown)
	}
	return got, nil
}

// btoi is 1 for true and 0 for false, to order by.
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// underGroup is the SQL that is true for a series t with a group above it, at any depth, whose column mark is true.
func underGroup(mark string) string {
	return `EXISTS (
	WITH RECURSIVE up AS (
		SELECT g.parent_id, g.` + mark + ` AS marked FROM series g WHERE g.series_id = t.parent_id
		UNION ALL
		SELECT g.parent_id, g.` + mark + ` FROM series g JOIN up ON g.series_id = up.parent_id)
	SELECT 1 FROM up WHERE up.marked)`
}

// inTeams is true for a series t with a group played by teams above it.
var inTeams = underGroup("teams")

// inEditions is true for a series t whose stages run in editions: it, or a group above it, is marked so.
var inEditions = `(t.stage_editions OR ` + underGroup("stage_editions") + `)`

// hallPanel is a group shown as one panel, with the slugs of the tournaments in it.
type hallPanel struct {
	HallTournament
	tournaments []string
}

// hallPanels returns each group marked hall_panel, but for one inside another, with the shown tournaments under
// it and the players of their games, each counted once. Those played by teams, and the World Championship, which
// has a panel of its own on the page, stay out.
func (r *RatingsReader) hallPanels(ctx context.Context, run int64) ([]hallPanel, error) {
	rows, err := r.pool.Query(ctx, `
		WITH RECURSIVE part AS (
			SELECT t.series_id AS top, t.series_id FROM series t WHERE t.is_group AND t.hall_panel AND NOT `+underGroup("hall_panel")+`
			UNION ALL
			SELECT part.top, c.series_id FROM part JOIN series c ON c.parent_id = part.series_id),
		shown AS (
			SELECT part.top, t.series_id, t.slug FROM part JOIN series t ON t.series_id = part.series_id
			WHERE NOT t.is_group AND t.slug <> 'worlds' AND `+shownSeries+` AND NOT `+inTeams+`)
		SELECT g.slug, g.name, coalesce(c.icon, ''), coalesce(c.tagline, ''), coalesce(c.summary, ''), coalesce(c.subtitle, ''), coalesce(c.cadence, ''),
		       (SELECT array_agg(x.slug) FROM shown x WHERE x.top = g.series_id),
		       (SELECT count(DISTINCT cp.player_id) FROM shown x JOIN catalogue_players cp ON cp.run_id = $1 AND cp.series_id = x.series_id
		        WHERE x.top = g.series_id)
		FROM series g LEFT JOIN tournament_cards c ON c.tournament = g.slug
		WHERE g.series_id IN (SELECT top FROM shown)
		ORDER BY g.name, g.slug`, run)
	if err != nil {
		return nil, fmt.Errorf("reading the groups shown as one panel: %w", err)
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (hallPanel, error) {
		p := hallPanel{HallTournament: HallTournament{Group: true}}
		return p, row.Scan(&p.Slug, &p.Name, &p.Card.Icon, &p.Card.Tagline, &p.Card.Summary, &p.Card.Subtitle, &p.Card.Cadence, &p.tournaments, &p.Span.Players)
	})
	if err != nil {
		return nil, fmt.Errorf("reading the groups shown as one panel: %w", err)
	}
	return got, nil
}

// panelSeason names season of tournament t in a group's panel: the tournament and the season, or the tournament
// alone when its only season is numbered 1, which says nothing more.
func panelSeason(t HallTournament, season string) string {
	if t.Seasons == 1 && season == "1" {
		return t.Name
	}
	return t.Name + " " + season
}

// asOnePanel returns tournaments with those in p as one entry, where the first of them was: their podiums and
// champions in the order finished, each season named with its tournament, their seasons and games added up, and
// rated when one of them is. Its seasons keep their word when all share it.
func asOnePanel(tournaments []HallTournament, p hallPanel) []HallTournament {
	one, at := p.HallTournament, -1
	var got []HallTournament
	for _, t := range tournaments {
		if !slices.Contains(p.tournaments, t.Slug) {
			got = append(got, t)
			continue
		}
		if at < 0 {
			at, one.SeasonName = len(got), t.SeasonName
		} else if one.SeasonName != t.SeasonName {
			one.SeasonName = "Season"
		}
		one.Rated = one.Rated || t.Rated
		one.Seasons += t.Seasons
		one.Span.Games += t.Span.Games
		if !t.Span.First.IsZero() && (one.Span.First.IsZero() || t.Span.First.Before(one.Span.First)) {
			one.Span.First = t.Span.First
		}
		if t.Span.Last.After(one.Span.Last) {
			one.Span.Last = t.Span.Last
		}
		for _, podium := range t.Podiums {
			podium.Season = panelSeason(t, podium.Season)
			one.Podiums = append(one.Podiums, podium)
		}
		for _, champion := range t.Champions {
			champion.Season = panelSeason(t, champion.Season)
			one.Champions = append(one.Champions, champion)
		}
	}
	if at < 0 {
		return got
	}
	slices.SortStableFunc(one.Podiums, func(a, b HallPodium) int { return a.Finished.Compare(b.Finished) })
	slices.SortStableFunc(one.Champions, func(a, b HallChampion) int { return a.Decided.Compare(b.Decided) })
	return slices.Insert(got, at, one)
}

// hallEntries returns the shown tournaments not played by teams, in the Hall of Fame's order for the rated ones,
// each with its card, seasons and games as run counted them. One that crowns a champion a stage of its only
// season counts its stages, by their name.
func (r *RatingsReader) hallEntries(ctx context.Context, run int64) ([]hallEntry, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.slug, t.name, EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = t.series_id),
		       coalesce(c.icon, ''), coalesce(c.tagline, ''), coalesce(c.summary, ''), coalesce(c.subtitle, ''), coalesce(c.cadence, ''),
		       (SELECT count(*) FROM catalogue_spans se WHERE se.run_id = $1 AND se.series_id = t.series_id
		          AND se.tournament_id IS NOT NULL AND se.stage_id IS NULL),
		       coalesce(s.games, 0), coalesce(s.players, 0), s.first_game, s.last_game, `+inEditions+`,
		       (SELECT count(*) FROM catalogue_spans st WHERE st.run_id = $1 AND st.series_id = t.series_id AND st.stage_id IS NOT NULL),
		       t.season_champions, t.tournament_noun, t.stage_noun
		FROM series t LEFT JOIN series g ON g.series_id = t.parent_id
		LEFT JOIN catalogue_spans s ON s.run_id = $1 AND s.series_id = t.series_id AND s.tournament_id IS NULL
		LEFT JOIN tournament_cards c ON c.tournament = t.slug
		WHERE NOT t.is_group AND `+shownSeries+` AND NOT `+inTeams+`
		ORDER BY array_position(ARRAY['worlds', 'international', 'intermezzo', 'royal_league'], t.results_rules),
		         t.kind = 'ladder', g.name NULLS LAST, t.name, t.slug`, run)
	if err != nil {
		return nil, fmt.Errorf("reading the Hall of Fame's tournaments: %w", err)
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (hallEntry, error) {
		var e hallEntry
		var first, last *time.Time
		var stages int
		var champions bool
		var stageNoun string
		err := row.Scan(&e.Slug, &e.Name, &e.Rated, &e.Card.Icon, &e.Card.Tagline, &e.Card.Summary, &e.Card.Subtitle, &e.Card.Cadence,
			&e.Seasons, &e.Span.Games, &e.Span.Players, &first, &last, &e.editions, &stages, &champions, &e.SeasonName, &stageNoun)
		if first != nil && last != nil {
			e.Span.First, e.Span.Last = *first, *last
		}
		e.SeasonName = cmp.Or(e.SeasonName, "Season")
		if champions && e.Seasons == 1 && stages > 1 {
			e.Seasons, e.SeasonName = stages, cmp.Or(stageNoun, "Stage")
		}
		return e, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading the Hall of Fame's tournaments: %w", err)
	}
	return got, nil
}

// hallTeams returns each group played by teams that holds a shown tournament, as one entry: its editions are the
// tournaments and groups directly in it that hold a shown tournament, in order of their first game, each
// finished one with its teams' podium: the places its games gave, and a team at the place admin recorded both
// its players at. Its games are those of the shown tournaments under it. It is rated when one of them is.
func (r *RatingsReader) hallTeams(ctx context.Context, run int64) ([]HallTournament, error) {
	const part = `
		WITH RECURSIVE part AS (
			SELECT g.series_id AS top, c.series_id AS edition, c.series_id
			FROM series g JOIN series c ON c.parent_id = g.series_id WHERE g.teams
			UNION ALL
			SELECT part.top, part.edition, c.series_id FROM part JOIN series c ON c.parent_id = part.series_id),
		shown AS (
			SELECT part.top, part.edition, t.series_id, EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = t.series_id) AS rated
			FROM part JOIN series t ON t.series_id = part.series_id WHERE NOT t.is_group AND ` + shownSeries + `)`
	rows, err := r.pool.Query(ctx, part+`
		SELECT g.slug, g.name, bool_or(shown.rated),
		       coalesce(c.icon, ''), coalesce(c.tagline, ''), coalesce(c.summary, ''), coalesce(c.subtitle, ''), coalesce(c.cadence, ''),
		       count(DISTINCT shown.edition), coalesce(sum(s.games), 0),
		       (SELECT count(DISTINCT cp.player_id) FROM shown x JOIN catalogue_players cp ON cp.run_id = $1 AND cp.series_id = x.series_id
		        WHERE x.top = g.series_id),
		       min(s.first_game), max(s.last_game)
		FROM shown JOIN series g ON g.series_id = shown.top
		LEFT JOIN catalogue_spans s ON s.run_id = $1 AND s.series_id = shown.series_id AND s.tournament_id IS NULL
		LEFT JOIN tournament_cards c ON c.tournament = g.slug
		GROUP BY g.series_id, g.slug, g.name, c.icon, c.tagline, c.summary, c.subtitle, c.cadence
		ORDER BY g.name, g.slug`, run)
	if err != nil {
		return nil, fmt.Errorf("reading the tournaments played by teams: %w", err)
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (HallTournament, error) {
		t := HallTournament{Teams: true, SeasonName: "Edition"}
		var first, last *time.Time
		err := row.Scan(&t.Slug, &t.Name, &t.Rated, &t.Card.Icon, &t.Card.Tagline, &t.Card.Summary, &t.Card.Subtitle, &t.Card.Cadence,
			&t.Seasons, &t.Span.Games, &t.Span.Players, &first, &last)
		if first != nil && last != nil {
			t.Span.First, t.Span.Last = *first, *last
		}
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading the tournaments played by teams: %w", err)
	}
	if len(got) == 0 {
		return nil, nil
	}
	rows, err = r.pool.Query(ctx, part+`
		, teams AS (
			SELECT tt.*, max(tt.finished) OVER (PARTITION BY tt.series) AS done,
			       (SELECT min(s.place) FROM (SELECT o.place FROM tournament_podium_overrides o
			         WHERE o.tournament = tt.series AND o.player_id IN (tt.player_a, tt.player_b)
			         GROUP BY o.season, o.place HAVING count(*) = 2) s) AS recorded
			FROM tournament_teams tt WHERE tt.run_id = $1)
		SELECT g.slug, e.name, coalesce(tt.place, 0), coalesce(tt.recorded, 0), a.name, b.name, tt.done, coalesce(n.name, '')
		FROM (SELECT DISTINCT top, edition FROM shown) x JOIN series g ON g.series_id = x.top JOIN series e ON e.series_id = x.edition
		JOIN teams tt ON tt.series = e.slug AND tt.done IS NOT NULL AND (tt.place IS NOT NULL OR tt.recorded IS NOT NULL)
		JOIN players a ON a.player_id = tt.player_a JOIN players b ON b.player_id = tt.player_b
		LEFT JOIN tournament_team_names n ON n.series = tt.series AND n.player_a = least(tt.player_a, tt.player_b)
			AND n.player_b = greatest(tt.player_a, tt.player_b)
		ORDER BY g.slug, tt.done, e.slug, a.name, b.name`, run)
	if err != nil {
		return nil, fmt.Errorf("reading the teams' podiums: %w", err)
	}
	type editionTeams struct {
		slug, edition    string
		finished         time.Time
		worked, recorded []HallPlace
	}
	var editions []editionTeams
	var slug, edition, a, b, team string
	var place, recorded int
	var finished time.Time
	_, err = pgx.ForEachRow(rows, []any{&slug, &edition, &place, &recorded, &a, &b, &finished, &team}, func() error {
		if n := len(editions); n == 0 || editions[n-1].slug != slug || editions[n-1].edition != edition {
			editions = append(editions, editionTeams{slug: slug, edition: edition, finished: finished})
		}
		e := &editions[len(editions)-1]
		e.worked = append(e.worked, HallPlace{Place: place, Players: []string{a, b}, Team: team})
		if recorded != 0 {
			e.recorded = append(e.recorded, HallPlace{Place: recorded, Players: []string{a, b}, Team: team})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the teams' podiums: %w", err)
	}
	podiums := map[string][]HallPodium{}
	for _, e := range editions {
		podiums[e.slug] = append(podiums[e.slug],
			HallPodium{Season: e.edition, InChampions: true, Finished: e.finished, Places: teamPlaces(e.worked, e.recorded)})
	}
	for i := range got {
		got[i].Podiums = podiums[got[i].Slug]
	}
	return got, nil
}

// teamPlaces returns an edition's podium, best place first: the places its games gave (worked; 0 for a team
// they gave none), with each team admin recorded at a place (recorded) holding that place instead, and no
// other team beside it.
func teamPlaces(worked, recorded []HallPlace) []HallPlace {
	got := slices.Clone(recorded)
	for _, w := range worked {
		taken := slices.ContainsFunc(recorded, func(r HallPlace) bool {
			return r.Place == w.Place || slices.Equal(r.Players, w.Players)
		})
		if w.Place != 0 && !taken {
			got = append(got, w)
		}
	}
	slices.SortStableFunc(got, func(x, y HallPlace) int { return cmp.Compare(x.Place, y.Place) })
	return got
}

// addPlace adds a place to the last of podiums when that is season's, else to a new podium for season.
func addPlace(podiums []HallPodium, season string, finished time.Time, place HallPlace) []HallPodium {
	if n := len(podiums); n == 0 || podiums[n-1].Season != season {
		podiums = append(podiums, HallPodium{Season: season, InChampions: true, Finished: finished})
	}
	last := &podiums[len(podiums)-1]
	last.Places = append(last.Places, place)
	return podiums
}

// editionPodiums returns the podium of each finished edition of the slugs whose stages run in editions, by slug,
// in the editions' order, each named by its number.
func (r *RatingsReader) editionPodiums(ctx context.Context, run int64, slugs []string) (map[string][]HallPodium, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT d.series, d.season, d.place, p.name, d.finished
		FROM tournament_derived_podiums d JOIN players p USING (player_id)
		WHERE d.run_id = $1 AND d.series = ANY($2) AND d.source = 'edition'
		ORDER BY d.series, d.finished, d.season, d.place`, run, slugs)
	if err != nil {
		return nil, fmt.Errorf("reading edition podiums: %w", err)
	}
	got := map[string][]HallPodium{}
	var slug, season, name string
	var place int
	var finished time.Time
	_, err = pgx.ForEachRow(rows, []any{&slug, &season, &place, &name, &finished}, func() error {
		got[slug] = addPlace(got[slug], season, finished, HallPlace{Place: place, Players: []string{name}})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading edition podiums: %w", err)
	}
	for _, podiums := range got {
		slices.SortStableFunc(podiums, func(a, b HallPodium) int {
			x, _ := strconv.Atoi(a.Season)
			y, _ := strconv.Atoi(b.Season)
			return cmp.Compare(x, y)
		})
	}
	return got, nil
}

// seasonChampions returns the run's season champions of slugs, by slug, the first decided first: each named by
// its season, or by its stage where its season crowns one a stage (after the season's label when the tournament
// has several seasons).
func (r *RatingsReader) seasonChampions(ctx context.Context, run int64, slugs []string) (map[string][]HallChampion, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT c.series, c.stage_id, se.label, st.label, p.name, c.decided,
		       (SELECT count(*) FROM stages x WHERE x.tournament_id = st.tournament_id) > 1,
		       (SELECT count(*) FROM tournaments x WHERE x.series_id = se.series_id) > 1
		FROM tournament_season_champions c JOIN stages st USING (stage_id) JOIN tournaments se USING (tournament_id)
		JOIN players p USING (player_id)
		WHERE c.run_id = $1 AND c.series = ANY($2)
		ORDER BY c.series, c.decided, c.stage_id, p.name`, run, slugs)
	if err != nil {
		return nil, fmt.Errorf("reading season champions: %w", err)
	}
	got := map[string][]HallChampion{}
	var slug, season, stage, name string
	var id, last int64
	var decided time.Time
	var byStage, severalSeasons bool
	_, err = pgx.ForEachRow(rows, []any{&slug, &id, &season, &stage, &name, &decided, &byStage, &severalSeasons}, func() error {
		if n := len(got[slug]); n == 0 || id != last {
			label := season
			if byStage && severalSeasons {
				label = strings.TrimSpace(season + " " + stage)
			} else if byStage {
				label = stage
			}
			got[slug] = append(got[slug], HallChampion{Season: label, Decided: decided})
		}
		last = id
		c := &got[slug][len(got[slug])-1]
		c.Players = append(c.Players, name)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading season champions: %w", err)
	}
	return got, nil
}

// hallPodiums returns the podium of each of seasons that has one, in their order: finished when its podium says,
// or else on the season's last game.
func hallPodiums(seasons []CatalogueSeason) []HallPodium {
	got := []HallPodium{}
	for _, s := range seasons {
		if len(s.Podium) == 0 {
			continue
		}
		p := HallPodium{Season: s.Label, InChampions: s.InChampions, Finished: s.Podium[0].Finished}
		if p.Finished.IsZero() {
			p.Finished = s.Span.Last
		}
		for _, place := range s.Podium {
			p.Places = append(p.Places, HallPlace{Place: place.Place, Players: []string{place.Name}})
		}
		got = append(got, p)
	}
	return got
}

// mostPodiums returns the shown players or teams with most podiums, from podiums in the order finished: most
// golds, then silvers, then bronzes, then by name. A team is its two players, under the name of its latest podium
// with its other names after. A deleted player, and a team with one, is left out.
func mostPodiums(podiums []HallPodium, shown int) []HallMedals {
	byKey := map[string]*HallMedals{}
	for _, p := range slices.Backward(podiums) {
		for _, place := range p.Places {
			if slices.Contains(place.Players, DeletedPlayer) || place.Place < 1 || place.Place > 3 {
				continue
			}
			key := strings.Join(place.Players, "\x00")
			m, ok := byKey[key]
			if !ok {
				m = &HallMedals{Players: place.Players, Team: place.Team, Earlier: []string{}}
				byKey[key] = m
			}
			switch {
			case m.Team == "":
				m.Team = place.Team
			case place.Team != "" && place.Team != m.Team && !slices.Contains(m.Earlier, place.Team):
				m.Earlier = append(m.Earlier, place.Team)
			}
			switch place.Place {
			case 1:
				m.Gold++
			case 2:
				m.Silver++
			default:
				m.Bronze++
			}
		}
	}
	got := make([]HallMedals, 0, len(byKey))
	for _, m := range byKey {
		got = append(got, *m)
	}
	slices.SortFunc(got, func(a, b HallMedals) int {
		return cmp.Or(cmp.Compare(b.Gold, a.Gold), cmp.Compare(b.Silver, a.Silver), cmp.Compare(b.Bronze, a.Bronze),
			cmp.Compare(strings.ToLower(strings.Join(a.Players, " ")), strings.ToLower(strings.Join(b.Players, " "))))
	})
	return got[:min(shown, len(got))]
}

// seasonsWon returns the seasons a tournament's most wins count: its champions and, for a group that has some, the
// golds of its podiums too, but for a season whose winner admin leaves out of the champions.
func seasonsWon(t HallTournament) []HallChampion {
	if !t.Group || len(t.Champions) == 0 {
		return t.Champions
	}
	got := slices.Clone(t.Champions)
	for _, p := range t.Podiums {
		if !p.InChampions {
			continue
		}
		won := HallChampion{Season: p.Season, Decided: p.Finished}
		for _, place := range p.Places {
			if place.Place == 1 {
				won.Players = append(won.Players, place.Players...)
			}
		}
		got = append(got, won)
	}
	return got
}

// mostWins returns the shown players with most seasons won, a season shared by n counting 1/n each, level ones by
// name. A deleted player is left out.
func mostWins(champions []HallChampion, shown int) []HallWins {
	wins := map[string]float64{}
	for _, c := range champions {
		for _, name := range c.Players {
			if name != DeletedPlayer {
				wins[name] += 1 / float64(len(c.Players))
			}
		}
	}
	got := make([]HallWins, 0, len(wins))
	for name, n := range wins {
		got = append(got, HallWins{Name: name, Wins: n})
	}
	slices.SortFunc(got, func(a, b HallWins) int {
		return cmp.Or(cmp.Compare(b.Wins, a.Wins), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	return got[:min(shown, len(got))]
}
