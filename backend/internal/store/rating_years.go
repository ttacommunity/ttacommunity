// A player's rating at the end of each year they were rated in, for the account page's stats.
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// StartingRating is the rating the engine gives a player before their first game.
const StartingRating = 1500.0

// RatingYear is a player's rating in one format (0 is every format together) at the end of a year they were rated
// in: the rating and its deviation at the year's last period, the highest that year and its period, and the rating
// they began the year on, nil in their first year. Rank is their place on the year's archive, and RankChange how many
// places they rose (below 0, fell) since the year before among the players on both years' boards; each nil without one.
type RatingYear struct {
	Format, Year int
	Rating, RD   float64
	Highest      float64
	HighestOn    time.Time
	Began        *float64
	Rank         *int
	RankChange   *int
}

// First says the year is the player's first in its format.
func (y RatingYear) First() bool { return y.Began == nil }

// Change returns how far the rating moved over the year: from the rating it began on, or the starting rating in a
// first year.
func (y RatingYear) Change() float64 {
	if y.Began == nil {
		return y.Rating - StartingRating
	}
	return y.Rating - *y.Began
}

// RatingYears returns a player's years in a model of a run, in each format, oldest first: each year's last period
// as the year's archive shows it, its highest rating (the first period with it), and the rating at the end of the
// latest earlier year the player was rated in. Periods after through, the last day of the month's ratings, are left
// out (nil leaves out none), so the current year ends on the month's rating. The ranks are the run's own; a run that kept none gives none.
func (r *RatingsReader) RatingYears(ctx context.Context, run, player int64, model string, through *time.Time) ([]RatingYear, error) {
	rows, err := r.pool.Query(ctx, `
		WITH h AS (
			SELECT player_count, extract(year FROM period_date)::int AS year, period_date, rating, rd
			FROM rating_history WHERE run_id = $1 AND model_type = $2 AND player_id = $3
				AND ($4::date IS NULL OR period_date <= $4)),
		ends AS (
			SELECT DISTINCT ON (player_count, year) player_count, year, rating, rd FROM h
			ORDER BY player_count, year, period_date DESC),
		tops AS (
			SELECT DISTINCT ON (player_count, year) player_count, year, rating AS highest, period_date AS highest_on FROM h
			ORDER BY player_count, year, rating DESC, period_date)
		SELECT e.player_count, e.year, e.rating, e.rd, t.highest, t.highest_on,
			lag(e.rating) OVER (PARTITION BY e.player_count ORDER BY e.year),
			k.rank, k.both_years_rank_before - k.both_years_rank
		FROM ends e JOIN tops t USING (player_count, year)
		LEFT JOIN player_year_ranks k ON k.run_id = $1 AND k.model_type = $2 AND k.player_id = $3
			AND k.player_count = e.player_count AND k.year = e.year
		ORDER BY e.player_count, e.year`, run, model, player, through)
	if err != nil {
		return nil, fmt.Errorf("reading a player's rating years: %w", err)
	}
	years, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (RatingYear, error) {
		var y RatingYear
		err := row.Scan(&y.Format, &y.Year, &y.Rating, &y.RD, &y.Highest, &y.HighestOn, &y.Began, &y.Rank, &y.RankChange)
		return y, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading a player's rating years: %w", err)
	}
	return years, nil
}
