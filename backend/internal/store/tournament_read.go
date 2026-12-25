package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// TrophyRow is one player on a series' board: medals and a title for leagues
// and the World Championship, medals and honours for the cups, or ladder
// games, wins and win rate. Fields a board does not show are nil.
type TrophyRow struct {
	Name                 string
	WorldChampion        bool
	Title                *string
	Gold, Silver, Bronze *int
	Details              *string
	Games, Wins          *int
	WinRate              *float64
}

// SeasonRecord is one player's season in a series' top division.
type SeasonRecord struct {
	Name          string
	WorldChampion bool
	Points        float64
	Games         int
	Placings      []int
	Season        int
	Division      string
	LastPlayed    time.Time
}

// GameRecord is a top-division game, by its winner's score.
type GameRecord struct {
	GameID        int64
	Name          string
	WorldChampion bool
	Score         float64
	Opponents     []Seat
	Tournament    string
	Date          time.Time
	Place         GamePlace
}

// Circuit is how a series presents itself on its Hall of Fame page and card: its name and card as admin writes
// them, and the day of the first game in it or its members, nil for none.
type Circuit struct {
	Slug, Name string
	Card       Card
	FirstGame  *time.Time
}

// SeriesMember is a tournament in a group, by its catalogue slug and name, with its format in brief ("" for none).
type SeriesMember struct {
	Slug, Name, Format string
}

// TournamentSeries is what a series' Hall of Fame page shows.
type TournamentSeries struct {
	Circuit
	Games, Seasons int
	Stories        []Story
	// Members are the tournaments in the group that have a page in the run, in the order they were added.
	Members       []SeriesMember
	Board         []TrophyRow
	SeasonRecords []SeasonRecord
	GameRecords   []GameRecord
}

// recordsShown is how many seasons and games the page lists, as upstream's.
const recordsShown = 10

// TournamentSeries returns a published run's results for a series: how it
// presents itself, its stories and members, its game and edition
// counts, its board in the engine's order, and the ten best top-division
// seasons (points, then wins, then first seen) and games the engine marked for
// records (winner's score, then load order). A player with a deleted or banned
// CGE account is left off the board and the stories, and named DeletedPlayer,
// without a crown, in the records.
func (r *RatingsReader) TournamentSeries(ctx context.Context, run int64, series string) (TournamentSeries, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return TournamentSeries{}, err
	}
	fail := func(what string, err error) (TournamentSeries, error) {
		return TournamentSeries{}, fmt.Errorf("reading run %d's %s %s: %w", run, series, what, err)
	}
	circuit, err := r.circuit(ctx, run, series)
	if err != nil {
		return fail("card", err)
	}
	got := TournamentSeries{Circuit: circuit, Board: []TrophyRow{}, SeasonRecords: []SeasonRecord{}, GameRecords: []GameRecord{}}
	if got.Stories, err = r.shownStories(ctx, series); err != nil {
		return fail("stories", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT m.slug, m.name, m.format_summary FROM series m JOIN series g ON g.series_id = m.parent_id
		WHERE g.slug = $1 AND (m.visible OR EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = m.series_id))
		  AND EXISTS (SELECT 1 FROM catalogue_spans s WHERE s.run_id = $2 AND s.series_id = m.series_id AND s.tournament_id IS NULL)
		ORDER BY m.series_id`, series, run)
	if err != nil {
		return fail("members", err)
	}
	if got.Members, err = pgx.CollectRows(rows, pgx.RowToStructByPos[SeriesMember]); err != nil {
		return fail("members", err)
	}

	err = r.pool.QueryRow(ctx, `
		SELECT coalesce(max(games), 0), coalesce(max(editions), 0) FROM tournament_series WHERE run_id = $1 AND series = $2`,
		run, series).Scan(&got.Games, &got.Seasons)
	if err != nil {
		return fail("counts", err)
	}

	got.Board, err = r.board(ctx, run, series, nil)
	if err != nil {
		return fail("board", err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT n.name, p.player_id IS NOT NULL, s.points, s.games, s.placings, s.season, s.division, s.last_date
		FROM tournament_season_records s
		JOIN players n ON n.player_id = s.player_id
		LEFT JOIN player_peak_titles p ON p.run_id = s.run_id AND p.player_id = s.player_id AND p.peak_title = 'WC'
		WHERE s.run_id = $1 AND s.series = $2
		ORDER BY s.points DESC, s.placings[1] DESC, s.first_match_id, n.name
		LIMIT $3`, run, series, recordsShown)
	if err != nil {
		return fail("season records", err)
	}
	got.SeasonRecords, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (SeasonRecord, error) {
		var s SeasonRecord
		return s, row.Scan(&s.Name, &s.WorldChampion, &s.Points, &s.Games, &s.Placings, &s.Season, &s.Division, &s.LastPlayed)
	})
	if err != nil {
		return fail("season records", err)
	}
	names := make([]*string, len(got.SeasonRecords))
	for i := range got.SeasonRecords {
		names[i] = &got.SeasonRecords[i].Name
	}
	if err := r.maskNames(ctx, names); err != nil {
		return fail("season records", err)
	}
	clearHiddenChampions(got.SeasonRecords)

	rows, err = r.pool.Query(ctx, `
		WITH top AS (
		    SELECT g.match_id AS game_id, (SELECT max(s.culture) FROM seats s WHERE s.game_id = g.match_id) AS best
		    FROM tournament_games g WHERE g.run_id = $1 AND g.series = $2 AND g.in_records
		    ORDER BY best DESC, g.match_id LIMIT $3)
		SELECT l.game_id, l.name, l.date, l.players, l.cultures, l.places
		FROM top JOIN game_lines l USING (game_id) WHERE l.game_id = ANY(ARRAY(SELECT game_id FROM top))
		ORDER BY top.best DESC, top.game_id`, run, series, recordsShown)
	if err != nil {
		return fail("game records", err)
	}
	got.GameRecords, err = pgx.CollectRows(rows, scanGameRecord)
	if err != nil {
		return fail("game records", err)
	}
	if err := r.placeGameRecords(ctx, got.GameRecords); err != nil {
		return fail("game records", err)
	}
	if err := r.maskGameRecords(ctx, got.GameRecords); err != nil {
		return fail("game records", err)
	}
	return got, r.markWorldChampions(ctx, run, got.GameRecords)
}

// circuit returns how the series slug presents itself in a run; one that does not exist has no name, card or first
// game. The first game is the earliest in the series or a tournament in it, of those shown in the catalogue.
func (r *RatingsReader) circuit(ctx context.Context, run int64, slug string) (Circuit, error) {
	c := Circuit{Slug: slug}
	var err error
	if c.Card, err = r.card(ctx, slug); err != nil {
		return Circuit{}, err
	}
	err = r.pool.QueryRow(ctx, `
		SELECT coalesce((SELECT name FROM series WHERE slug = $1), ''),
		       (SELECT min(s.first_game) FROM catalogue_spans s JOIN series t USING (series_id)
		        WHERE s.run_id = $2 AND s.tournament_id IS NULL
		          AND (t.slug = $1 OR t.parent_id = (SELECT series_id FROM series WHERE slug = $1))
		          AND (t.visible OR EXISTS (SELECT 1 FROM ranking_series rt WHERE rt.series_id = t.series_id)))`,
		slug, run).Scan(&c.Name, &c.FirstGame)
	if err != nil {
		return Circuit{}, err
	}
	return c, nil
}

// markWorldChampions sets WorldChampion on each game record whose winner the
// run holds as a World Champion.
func (r *RatingsReader) markWorldChampions(ctx context.Context, run int64, games []GameRecord) error {
	rows, err := r.pool.Query(ctx, "SELECT p.name FROM player_peak_titles k JOIN players p USING (player_id) WHERE k.run_id = $1 AND k.peak_title = 'WC'", run)
	if err != nil {
		return fmt.Errorf("reading run %d's World Champions: %w", run, err)
	}
	champions, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("reading run %d's World Champions: %w", run, err)
	}
	markChampions(games, champions)
	return nil
}

// maskGameRecords replaces the names of winners and opponents whose players are deleted or banned with DeletedPlayer.
func (r *RatingsReader) maskGameRecords(ctx context.Context, games []GameRecord) error {
	hidden, err := r.HiddenNames(ctx, gameRecordNames(games))
	if err != nil {
		return err
	}
	maskRecords(games, hidden)
	return nil
}

// board returns a series' board in the engine's order, its first limit rows
// if limit is not nil, without players who have a deleted or banned CGE account.
func (r *RatingsReader) board(ctx context.Context, run int64, series string, limit *int) ([]TrophyRow, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT n.name, p.player_id IS NOT NULL, b.title, b.gold, b.silver, b.bronze,
		       b.details, b.games, b.wins, b.win_rate
		FROM tournament_boards b
		JOIN players n ON n.player_id = b.player_id
		LEFT JOIN player_peak_titles p ON p.run_id = b.run_id AND p.player_id = b.player_id AND p.peak_title = 'WC'
		WHERE b.run_id = $1 AND b.series = $2 AND NOT `+hiddenName("n.name")+`
		ORDER BY b.position
		LIMIT $3`, run, series, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TrophyRow, error) {
		var b TrophyRow
		return b, row.Scan(&b.Name, &b.WorldChampion, &b.Title, &b.Gold, &b.Silver, &b.Bronze,
			&b.Details, &b.Games, &b.Wins, &b.WinRate)
	})
}

// SeriesCount is a series' game and edition counts, as its page states them.
type SeriesCount struct {
	Series         string
	Games, Seasons int
}

// Legend is one player in the Hall of Fame's all-time major circuits table.
type Legend struct {
	Name                                                                  string
	WorldChampion                                                         bool
	WorldTitles, InternationalTitles, IntermezzoTitles, RoyalLeagueTitles int
	Gold, Silver, Bronze                                                  int
}

// HallOfFame is what the Hall of Fame overview shows.
type HallOfFame struct {
	Series              []SeriesCount
	Legends             []Legend
	GrandSlams, Ladders []TrophyRow
	Circuits            []Circuit
	// Tournaments are the shown tournaments with their podiums or season champions, the rated ones first.
	Tournaments []HallTournament
}

// circuits are the series of several tournaments the overview shows a card for, in its order.
var circuits = []string{"grand_slams", "ladders"}

// hubBoardRows is how many rows of the cups and ladders boards the overview lists, as upstream's.
const hubBoardRows = 10

// HallOfFame returns a published run's Hall of Fame overview: every series'
// counts, the all-time major circuits table in the engine's order, and the
// first ten rows of the Grand Slams and Ladders boards, all without players
// who have a deleted or banned CGE account, how each circuit presents itself,
// and every shown tournament with its podiums or season champions.
func (r *RatingsReader) HallOfFame(ctx context.Context, run int64) (HallOfFame, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return HallOfFame{}, err
	}
	fail := func(what string, err error) (HallOfFame, error) {
		return HallOfFame{}, fmt.Errorf("reading run %d's Hall of Fame %s: %w", run, what, err)
	}
	rows, err := r.pool.Query(ctx, "SELECT series, games, editions FROM tournament_series WHERE run_id = $1 ORDER BY series", run)
	if err != nil {
		return fail("counts", err)
	}
	got := HallOfFame{}
	got.Series, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (SeriesCount, error) {
		var s SeriesCount
		return s, row.Scan(&s.Series, &s.Games, &s.Seasons)
	})
	if err != nil {
		return fail("counts", err)
	}
	rows, err = r.pool.Query(ctx, `
		SELECT n.name, p.player_id IS NOT NULL, l.world_titles, l.international_titles,
		       l.intermezzo_titles, l.royal_league_titles, l.gold, l.silver, l.bronze
		FROM tournament_legends l
		JOIN players n ON n.player_id = l.player_id
		LEFT JOIN player_peak_titles p ON p.run_id = l.run_id AND p.player_id = l.player_id AND p.peak_title = 'WC'
		WHERE l.run_id = $1 AND NOT `+hiddenName("n.name")+`
		ORDER BY l.position`, run)
	if err != nil {
		return fail("legends", err)
	}
	got.Legends, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Legend, error) {
		var l Legend
		return l, row.Scan(&l.Name, &l.WorldChampion, &l.WorldTitles, &l.InternationalTitles,
			&l.IntermezzoTitles, &l.RoyalLeagueTitles, &l.Gold, &l.Silver, &l.Bronze)
	})
	if err != nil {
		return fail("legends", err)
	}
	shown := hubBoardRows
	if got.GrandSlams, err = r.board(ctx, run, "grand_slams", &shown); err != nil {
		return fail("grand slams", err)
	}
	if got.Ladders, err = r.board(ctx, run, "ladders", &shown); err != nil {
		return fail("ladders", err)
	}
	for _, slug := range circuits {
		c, err := r.circuit(ctx, run, slug)
		if err != nil {
			return fail(slug+" card", err)
		}
		got.Circuits = append(got.Circuits, c)
	}
	if got.Tournaments, err = r.hallTournaments(ctx, run); err != nil {
		return fail("tournaments", err)
	}
	return got, nil
}

// AchievementSummary is a player's titles and medals across the four major
// circuits, and the accolades their page features.
type AchievementSummary struct {
	WorldTitles         int
	InternationalTitles int
	IntermezzoTitles    int
	RoyalLeagueTitles   int
	Gold                int
	Silver              int
	Bronze              int
	Accolades           []string
}

// TournamentRecord is one row of a player's tournament records: a season, a
// campaign or a career total, as the engine wrote it for the page.
type TournamentRecord struct {
	Tournament string
	Season     string
	Division   string
	Placement  string
	Points     string
	Medal      *string
	Details    string
	FinishDate string
	Career     bool
}

// PlayerAchievements returns the stored name, a player's achievement summary
// (nil without a medal) and their records in a published run: latest finish
// first, by byte order, so a career total's label sorts after every date.
func (r *RatingsReader) PlayerAchievements(ctx context.Context, run int64, asked string) (string, *AchievementSummary, []TournamentRecord, error) {
	who, err := r.resolve(ctx, run, asked)
	if err != nil {
		return "", nil, nil, err
	}
	fail := func(what string, err error) (string, *AchievementSummary, []TournamentRecord, error) {
		return "", nil, nil, fmt.Errorf("reading run %d's %s: %w", run, what, err)
	}
	var s AchievementSummary
	err = r.pool.QueryRow(ctx, `
		SELECT world_titles, international_titles, intermezzo_titles, royal_league_titles, gold, silver, bronze, accolades
		FROM tournament_achievements WHERE run_id = $1 AND player_id = $2`, run, who.ID).
		Scan(&s.WorldTitles, &s.InternationalTitles, &s.IntermezzoTitles, &s.RoyalLeagueTitles, &s.Gold, &s.Silver, &s.Bronze, &s.Accolades)
	summary := &s
	if errors.Is(err, pgx.ErrNoRows) {
		summary = nil
	} else if err != nil {
		return fail("achievements", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT tournament, season, division, placement, points, medal, details, finish_date, career
		FROM tournament_records WHERE run_id = $1 AND player_id = $2
		ORDER BY finish_date COLLATE "C" DESC, position DESC`, run, who.ID)
	if err != nil {
		return fail("tournament records", err)
	}
	recs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (TournamentRecord, error) {
		var t TournamentRecord
		return t, row.Scan(&t.Tournament, &t.Season, &t.Division, &t.Placement, &t.Points, &t.Medal, &t.Details, &t.FinishDate, &t.Career)
	})
	if err != nil {
		return fail("tournament records", err)
	}
	return who.Name, summary, recs, nil
}

// CommunityRow is one player in an edition of the community leaderboard, with
// their country and the run's title.
type CommunityRow struct {
	Rank    int
	Name    string
	Country *string
	Title   *string
	Points  float64
	Events  int
	Scores  map[string]float64
}

// CommunityLeaderboard returns an edition of the community leaderboard in a
// published run, best rank first. Equal ranks keep the sheet's order.
func (r *RatingsReader) CommunityLeaderboard(ctx context.Context, run int64, edition string) ([]CommunityRow, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT s.rank, p.name, m.country_code, t.title, s.points, s.events,
		       coalesce((SELECT jsonb_object_agg(c.event, c.score) FROM community_scores c
		                 WHERE c.edition = s.edition AND c.player_id = s.player_id), '{}')
		FROM community_standings s
		JOIN players p ON p.player_id = s.player_id
		LEFT JOIN members m ON m.player_id = p.player_id
		LEFT JOIN player_titles t ON t.run_id = $1 AND t.player_id = p.player_id
		WHERE s.edition = $2
		  AND `+notHiddenPlayer+`
		ORDER BY s.rank, s.points DESC, s.sheet_row`, run, edition)
	if err != nil {
		return nil, fmt.Errorf("reading the community leaderboard %s: %w", edition, err)
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CommunityRow, error) {
		var c CommunityRow
		return c, row.Scan(&c.Rank, &c.Name, &c.Country, &c.Title, &c.Points, &c.Events, &c.Scores)
	})
	if err != nil {
		return nil, fmt.Errorf("reading the community leaderboard %s: %w", edition, err)
	}
	return got, nil
}

// scanGameRecord reads a game (tournament, date, then its seats' names, cultures and places) as its winner's
// record: the best place, a tie going to the earlier seat as upstream's sort, the others its opponents.
func scanGameRecord(row pgx.CollectableRow) (GameRecord, error) {
	var id int64
	var tournament string
	var date time.Time
	var names []string
	var cultures []float64
	var places []int16
	err := row.Scan(&id, &tournament, &date, &names, &cultures, &places)
	g := recordBySeats(names, cultures, places)
	g.GameID, g.Tournament, g.Date = id, tournament, date
	return g, err
}

// recordBySeats returns a game's record from its seats: the winner's name and score, and the others by place.
func recordBySeats(names []string, cultures []float64, places []int16) GameRecord {
	var g GameRecord
	var seats []Seat
	for _, p := range byPlace(names, cultures, places, nil) {
		seats = append(seats, Seat{Name: p.Name, Score: p.Score})
	}
	if len(seats) > 0 {
		g.Name, g.Score, g.Opponents = seats[0].Name, seats[0].Score, seats[1:]
	}
	return g
}

// gameRecordNames returns every winner and opponent games name, once each, in order.
func gameRecordNames(games []GameRecord) []string {
	var names []string
	seen := map[string]bool{}
	for _, g := range games {
		if !seen[g.Name] {
			seen[g.Name] = true
			names = append(names, g.Name)
		}
		for _, o := range g.Opponents {
			if !seen[o.Name] {
				seen[o.Name] = true
				names = append(names, o.Name)
			}
		}
	}
	return names
}

// maskRecords names each winner and opponent in hidden DeletedPlayer.
func maskRecords(games []GameRecord, hidden map[string]bool) {
	for i := range games {
		if hidden[games[i].Name] {
			games[i].Name = DeletedPlayer
		}
		for j := range games[i].Opponents {
			if hidden[games[i].Opponents[j].Name] {
				games[i].Opponents[j].Name = DeletedPlayer
			}
		}
	}
}

// markChampions marks each game's winner who is among champions as a World Champion, and no other.
func markChampions(games []GameRecord, champions []string) {
	for i := range games {
		games[i].WorldChampion = slices.Contains(champions, games[i].Name)
	}
}

// clearHiddenChampions takes the World Champion mark off a record whose player is hidden (named DeletedPlayer).
func clearHiddenChampions(records []SeasonRecord) {
	for i := range records {
		records[i].WorldChampion = records[i].WorldChampion && records[i].Name != DeletedPlayer
	}
}
