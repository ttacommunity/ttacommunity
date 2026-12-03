package store

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/round"
)

// CalibrationRow is how well one model predicted games in one format, over
// every period together: Mode is "standard" or "walk_forward".
type CalibrationRow struct {
	Mode              string
	Model             string
	Format            int
	Matches           int
	Brier, ECE        float64
	LogLoss, Accuracy *float64
	Bins              []byte
}

// ModelRating is one player's rating and rank in one page model.
type ModelRating struct {
	Player    string
	Model     string
	Rating    float64
	Rank      *int
	Opponents int
}

// Calibration returns a published run's aggregated calibration, standard and
// walk-forward, for every model and format.
func (r *RatingsReader) Calibration(ctx context.Context, run int64) ([]CalibrationRow, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT 'standard', model_type, player_count, matches_evaluated, brier_score, ece, log_loss, accuracy, bin_data
		FROM standard_calibration WHERE run_id = $1 AND period_month = 'AGGREGATED'
		UNION ALL
		SELECT 'walk_forward', model_type, player_count, matches_evaluated, brier_score, ece, log_loss, accuracy, bin_data
		FROM walk_forward_calibration WHERE run_id = $1 AND period_month = 'AGGREGATED'
		ORDER BY 1, 2, 3`, run)
	if err != nil {
		return nil, fmt.Errorf("reading run %d's calibration: %w", run, err)
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CalibrationRow, error) {
		var c CalibrationRow
		err := row.Scan(&c.Mode, &c.Model, &c.Format, &c.Matches, &c.Brier, &c.ECE, &c.LogLoss, &c.Accuracy, &c.Bins)
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading run %d's calibration: %w", run, err)
	}
	return got, nil
}

// AnalysisRatings returns a published run's ratings in PlayerPageModels for a format.
func (r *RatingsReader) AnalysisRatings(ctx context.Context, run int64, format int) ([]ModelRating, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT p.name, r.model_type, r.rating, r.rank, r.opponents_count FROM player_ratings r JOIN players p USING (player_id)
		WHERE r.run_id = $1 AND r.player_count = $2 AND r.model_type = ANY($3)
		ORDER BY p.name, r.model_type`, run, format, PlayerPageModels)
	if err != nil {
		return nil, fmt.Errorf("reading run %d's ratings: %w", run, err)
	}
	ratings, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ModelRating, error) {
		var m ModelRating
		err := row.Scan(&m.Player, &m.Model, &m.Rating, &m.Rank, &m.Opponents)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading run %d's ratings: %w", run, err)
	}
	return ratings, nil
}

// ActivePlayers returns the players active in a published run as upstream's
// analysis counts them: more than 10 games in the 365 days up to its newest game.
func (r *RatingsReader) ActivePlayers(ctx context.Context, run int64) (map[string]bool, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	// Only the last year's pairs are read, through the (run_id, date) index; a pair's date is its game's.
	rows, err := r.pool.Query(ctx, `
		WITH recent AS (
			SELECT DISTINCT match_id FROM pairwise_matches
			WHERE run_id = $1 AND date >= (SELECT max(date) FROM pairwise_matches WHERE run_id = $1) - 365)
		SELECT p.name FROM recent r JOIN seats s ON s.game_id = r.match_id JOIN players p USING (player_id)
		GROUP BY p.player_id HAVING count(*) > 10`, run)
	if err != nil {
		return nil, fmt.Errorf("reading run %d's active players: %w", run, err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("reading run %d's active players: %w", run, err)
	}
	active := make(map[string]bool, len(names))
	for _, n := range names {
		active[n] = true
	}
	return active, nil
}

// CompareModels are the models the player comparison shows, in its order: the ones the engine computes.
var CompareModels = []string{"glicko2_daneo", "glicko2_daneo_softer", "glicko2_std"}

// DefaultCompared are the players upstream compares when nothing is searched, in the order its page shows them.
var DefaultCompared = []string{"Genghisip", "Martin_Pecheur", "Weidenbaum", "a440", "pv4", "saru"}

// ComparedPlayer is one player's ratings in CompareModels, for one format.
type ComparedPlayer struct {
	Name           string
	Country, Title *string
	Ratings        []ComparedRating
}

// ComparedRating is a player's standing in one model.
type ComparedRating struct {
	Model               string
	Rank                *int
	Rating, RD, CRating float64
	Opponents           int
	WinRate             float64
}

// PlayerNamesLike returns up to limit names containing term, ignoring case, strongest first by GlickoD's all-format
// C rating: the Discord bot's suggestions. Players with a deleted or banned CGE account are left out.
func (r *RatingsReader) PlayerNamesLike(ctx context.Context, run int64, term string, limit int) ([]string, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT p.name FROM players p
		LEFT JOIN player_ratings g ON g.run_id = $1 AND g.player_id = p.player_id AND g.model_type = 'glicko2_daneo' AND g.player_count = 0
		WHERE strpos(lower(p.name), lower($2)) > 0 AND `+notHiddenPlayer+`
		ORDER BY g.c_rating DESC NULLS LAST, p.name LIMIT $3`, run, term, limit)
	if err != nil {
		return nil, fmt.Errorf("finding player names in run %d: %w", run, err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("finding player names in run %d: %w", run, err)
	}
	return names, nil
}

// ComparedPlayers returns up to 15 players whose name contains a term or
// whose country is one, ignoring case, strongest first by GlickoD's all-format
// C rating; with no terms, the DefaultCompared players who exist, in order.
// Players with a deleted or banned CGE account are left out.
func (r *RatingsReader) ComparedPlayers(ctx context.Context, run int64, format int, terms []string) ([]ComparedPlayer, error) {
	if err := r.requirePublished(ctx, run); err != nil {
		return nil, err
	}
	query := `
		SELECT p.name, m.country_code, t.title FROM players p
		LEFT JOIN members m ON m.player_id = p.player_id
		LEFT JOIN player_titles t ON t.run_id = $1 AND t.player_id = p.player_id
		LEFT JOIN player_ratings g ON g.run_id = $1 AND g.player_id = p.player_id AND g.model_type = 'glicko2_daneo' AND g.player_count = 0
		WHERE EXISTS (SELECT 1 FROM unnest($2::text[]) term
			WHERE strpos(lower(p.name), lower(term)) > 0 OR lower(m.country_code) = lower(term))
		  AND ` + notHiddenPlayer + `
		ORDER BY g.c_rating DESC NULLS LAST, p.name LIMIT 15`
	args := []any{run, terms}
	if len(terms) == 0 {
		query = `
			SELECT p.name, m.country_code, t.title FROM players p
			LEFT JOIN members m ON m.player_id = p.player_id
			LEFT JOIN player_titles t ON t.run_id = $1 AND t.player_id = p.player_id
			WHERE p.name = ANY($2) AND ` + notHiddenPlayer + ` ORDER BY array_position($2, p.name)`
		args = []any{run, DefaultCompared}
	}
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("finding players to compare in run %d: %w", run, err)
	}
	players, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ComparedPlayer, error) {
		var p ComparedPlayer
		err := row.Scan(&p.Name, &p.Country, &p.Title)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("finding players to compare in run %d: %w", run, err)
	}
	if len(players) == 0 {
		return players, nil
	}

	names := make([]string, len(players))
	for i, p := range players {
		names[i] = p.Name
	}
	rows, err = r.pool.Query(ctx, `
		SELECT p.name, r.model_type, r.rank, r.rating, r.rd, r.c_rating, r.opponents_count, r.win_rate
		FROM player_ratings r JOIN players p USING (player_id)
		WHERE r.run_id = $1 AND r.player_count = $2 AND p.name = ANY($3) AND r.model_type = ANY($4)
		ORDER BY array_position($4, r.model_type)`, run, format, names, CompareModels)
	if err != nil {
		return nil, fmt.Errorf("reading compared ratings in run %d: %w", run, err)
	}
	byName := map[string][]ComparedRating{}
	var name string
	var c ComparedRating
	_, err = pgx.ForEachRow(rows, []any{&name, &c.Model, &c.Rank, &c.Rating, &c.RD, &c.CRating, &c.Opponents, &c.WinRate}, func() error {
		byName[name] = append(byName[name], c)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading compared ratings in run %d: %w", run, err)
	}
	for i := range players {
		players[i].Ratings = byName[players[i].Name]
	}
	return players, nil
}

// Activity is who plays and where, as upstream's activity page counts them.
type Activity struct {
	Active, Inactive int
	Formats          []FormatCount
	Titles           []TitleCount
	Countries        []CountryRatings
}

// FormatCount is how many of a run's games had Format players, and the
// one-to-one pairs the engine rated from them.
type FormatCount struct{ Format, Games, Pairs int }

// TitleCount is how many players hold Title.
type TitleCount struct {
	Title   string
	Players int
}

// CountryRatings is a country's rated players and their mean Glicko-2
// Standard all-format rating: by title (nil with none) and overall.
type CountryRatings struct {
	Country          string
	Players          int
	GM, MPlus, PPlus *float64
	All              float64
}

// Activity returns a published run's active and inactive players (active: a
// last game after inactiveOnOrBefore, in any model or format), its games per
// format and their pairs, players per title, and the 15 countries with most rated players.
// Ties are in reverse code order, as upstream's SQLite returns them.
func (r *RatingsReader) Activity(ctx context.Context, run int64, inactiveOnOrBefore time.Time) (Activity, error) {
	var a Activity
	if err := r.requirePublished(ctx, run); err != nil {
		return a, err
	}
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE last > $2), count(*) FILTER (WHERE last IS NULL OR last <= $2) FROM players p
		LEFT JOIN (SELECT player_id, max(last_played) AS last FROM player_ratings WHERE run_id = $1 GROUP BY player_id) r
			ON r.player_id = p.player_id`, run, inactiveOnOrBefore).Scan(&a.Active, &a.Inactive)
	if err != nil {
		return a, fmt.Errorf("counting run %d's active players: %w", run, err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT player_count, games, pairs FROM run_format_counts WHERE run_id = $1 ORDER BY player_count`, run)
	if err == nil {
		a.Formats, err = pgx.CollectRows(rows, pgx.RowToStructByPos[FormatCount])
	}
	if err != nil {
		return a, fmt.Errorf("counting run %d's games per format: %w", run, err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT title, count(*) FROM player_titles WHERE run_id = $1 GROUP BY title ORDER BY 2 DESC, title DESC`, run)
	if err == nil {
		a.Titles, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TitleCount])
	}
	if err != nil {
		return a, fmt.Errorf("counting run %d's titles: %w", run, err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT m.country_code, count(DISTINCT p.name),
			avg(s.rating) FILTER (WHERE t.title = 'GM'),
			avg(s.rating) FILTER (WHERE t.title IN ('GM', 'M')),
			avg(s.rating) FILTER (WHERE t.title IN ('GM', 'M', 'P')),
			avg(s.rating)
		FROM members m
		JOIN players p ON p.player_id = m.player_id
		JOIN player_ratings s ON s.run_id = $1 AND s.player_id = p.player_id AND s.model_type = 'glicko2_std' AND s.player_count = 0
		LEFT JOIN player_titles t ON t.run_id = $1 AND t.player_id = p.player_id
		WHERE m.country_code IS NOT NULL
		GROUP BY m.country_code ORDER BY 2 DESC, 1 DESC LIMIT 15`, run)
	if err == nil {
		a.Countries, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CountryRatings])
	}
	if err != nil {
		return a, fmt.Errorf("reading run %d's countries: %w", run, err)
	}
	return a, nil
}

// SeatStatsGroup is seat statistics for one player count (2, 3, 4).
type SeatStatsGroup struct {
	PlayerCount int
	TotalGames  int
	Seats       []SeatWinrateRow
}

// SeatWinrateRow is performance for one starting seat.
type SeatWinrateRow struct {
	Seat    int
	Games   int
	Wins    int
	Draws   int
	WinRate float64
	Places  []SeatPlaceRate
}

// SeatPlaceRate is placement rate for one finish position.
type SeatPlaceRate struct {
	Place int
	Count int
	Rate  float64
}

// SeatTierBand is one of the seat analysis' skill tiers: its id, name and icon, and the table averages it holds,
// from MinRating (none for the lowest tier) to below BelowRating (none for the highest).
type SeatTierBand struct {
	Tier, Name, Icon       string
	MinRating, BelowRating *int
}

// SeatStats is a run's seat statistics for one tier and format, with every tier, highest first.
type SeatStats struct {
	Tiers  []SeatTierBand
	Groups []SeatStatsGroup
}

// seatCounts is one tier's games by player count, seat and place, its outright wins and draws, and its fractional win shares.
type seatCounts struct {
	places      map[[3]int]int
	wins, draws map[[2]int]int
	winShares   map[[2]int]float64
}

// SeatAnalysis returns every skill tier, and seat statistics grouped by player count (2P, 3P, 4P) for tier ("all"
// for every tier). It returns ErrUnknownTier for a tier there is none of.
func (r *RatingsReader) SeatAnalysis(ctx context.Context, run int64, format int, tier string) (SeatStats, error) {
	bands, err := r.seatTiers(ctx)
	if err != nil {
		return SeatStats{}, err
	}
	if tier != "all" && !slices.ContainsFunc(bands, func(b SeatTierBand) bool { return b.Tier == tier }) {
		return SeatStats{}, ErrUnknownTier
	}
	if err := r.requirePublished(ctx, run); err != nil {
		return SeatStats{}, err
	}
	tiers, err := r.readSeatCounts(ctx, run, bands)
	if err != nil {
		return SeatStats{}, err
	}
	return SeatStats{Tiers: bands, Groups: seatGroups(tiers[tier], format)}, nil
}

// seatTiers reads the skill tiers, highest first, each to below the lowest rating of the one above.
func (r *RatingsReader) seatTiers(ctx context.Context) ([]SeatTierBand, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT tier, name, icon, min_rating, below_rating FROM seat_tier_bands ORDER BY min_rating DESC NULLS LAST`)
	if err != nil {
		return nil, fmt.Errorf("reading the seat tiers: %w", err)
	}
	bands, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SeatTierBand, error) {
		var b SeatTierBand
		return b, row.Scan(&b.Tier, &b.Name, &b.Icon, &b.MinRating, &b.BelowRating)
	})
	if err != nil {
		return nil, fmt.Errorf("reading the seat tiers: %w", err)
	}
	return bands, nil
}

// readSeatCounts reads the seat counts run recorded, for each of bands and for "all".
func (r *RatingsReader) readSeatCounts(ctx context.Context, run int64, bands []SeatTierBand) (map[string]seatCounts, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT tier, player_count, seat, place, seats, outright_wins, draws, win_shares
		FROM seat_tier_stats WHERE run_id = $1`, run)
	if err != nil {
		return nil, fmt.Errorf("reading run %d's seat analysis: %w", run, err)
	}

	counted, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (seatCountRow, error) {
		var c seatCountRow
		return c, row.Scan(&c.tier, &c.players, &c.seat, &c.place, &c.count, &c.wins, &c.draws, &c.winShares)
	})
	if err != nil {
		return nil, fmt.Errorf("reading run %d's seat analysis: %w", run, err)
	}
	names := make([]string, 0, len(bands))
	for _, b := range bands {
		names = append(names, b.Tier)
	}
	return tallySeatCounts(names, counted), nil
}

// seatGroups returns counts' groups for format: one per player count, or that format's alone.
func seatGroups(c seatCounts, format int) []SeatStatsGroup {
	counts, seatOutrightWins, seatDraws, seatWinShares := c.places, c.wins, c.draws, c.winShares
	playerCounts := []int{2, 3, 4}
	if format == 2 || format == 3 || format == 4 {
		playerCounts = []int{format}
	}

	groups := make([]SeatStatsGroup, 0, len(playerCounts))
	for _, pc := range playerCounts {
		totalGames := 0
		for p := 1; p <= pc; p++ {
			totalGames += counts[[3]int{pc, 1, p}]
		}
		group := SeatStatsGroup{
			PlayerCount: pc,
			TotalGames:  totalGames,
			Seats:       make([]SeatWinrateRow, 0, pc),
		}
		for s := 1; s <= pc; s++ {
			seatGames := 0
			for p := 1; p <= pc; p++ {
				seatGames += counts[[3]int{pc, s, p}]
			}
			wins := seatOutrightWins[[2]int{pc, s}]
			draws := seatDraws[[2]int{pc, s}]
			winShares := seatWinShares[[2]int{pc, s}]
			winRate := 0.0
			if seatGames > 0 {
				winRate = round.To(winShares/float64(seatGames)*100.0, 2)
			}
			places := make([]SeatPlaceRate, 0, pc)
			for p := 1; p <= pc; p++ {
				placeCount := counts[[3]int{pc, s, p}]
				rate := 0.0
				if seatGames > 0 {
					rate = round.To(float64(placeCount)/float64(seatGames)*100.0, 2)
				}
				places = append(places, SeatPlaceRate{
					Place: p,
					Count: placeCount,
					Rate:  rate,
				})
			}
			group.Seats = append(group.Seats, SeatWinrateRow{
				Seat:    s,
				Games:   seatGames,
				Wins:    wins,
				Draws:   draws,
				WinRate: winRate,
				Places:  places,
			})
		}
		groups = append(groups, group)
	}
	return groups
}

// seatCountRow is one row of a run's seat statistics: in a tier, of games of players players, the games seat ended
// in place, its outright wins, draws and win shares.
type seatCountRow struct {
	tier                                     string
	players, seat, place, count, wins, draws int
	winShares                                float64
}

// tallySeatCounts adds each row's counts to its tier's and to "all"'s, each of names and "all" present even without rows.
func tallySeatCounts(names []string, rows []seatCountRow) map[string]seatCounts {
	tiers := make(map[string]seatCounts, len(names)+1)
	for _, t := range append([]string{"all"}, names...) {
		tiers[t] = seatCounts{
			places:    map[[3]int]int{},
			wins:      map[[2]int]int{},
			draws:     map[[2]int]int{},
			winShares: map[[2]int]float64{},
		}
	}
	for _, r := range rows {
		for _, c := range []seatCounts{tiers[r.tier], tiers["all"]} {
			c.places[[3]int{r.players, r.seat, r.place}] += r.count
			c.wins[[2]int{r.players, r.seat}] += r.wins
			c.draws[[2]int{r.players, r.seat}] += r.draws
			c.winShares[[2]int{r.players, r.seat}] += r.winShares
		}
	}
	return tiers
}
