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
// they began the year on, nil in their first year.
type RatingYear struct {
	Format, Year int
	Rating, RD   float64
	Highest      float64
	HighestOn    time.Time
	Began        *float64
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
// latest earlier year the player was rated in.
func (r *RatingsReader) RatingYears(ctx context.Context, run, player int64, model string) ([]RatingYear, error) {
	rows, err := r.pool.Query(ctx, `
		WITH h AS (
			SELECT player_count, extract(year FROM period_date)::int AS year, period_date, rating, rd
			FROM rating_history WHERE run_id = $1 AND model_type = $2 AND player_id = $3),
		ends AS (
			SELECT DISTINCT ON (player_count, year) player_count, year, rating, rd FROM h
			ORDER BY player_count, year, period_date DESC),
		tops AS (
			SELECT DISTINCT ON (player_count, year) player_count, year, rating AS highest, period_date AS highest_on FROM h
			ORDER BY player_count, year, rating DESC, period_date)
		SELECT e.player_count, e.year, e.rating, e.rd, t.highest, t.highest_on,
			lag(e.rating) OVER (PARTITION BY e.player_count ORDER BY e.year)
		FROM ends e JOIN tops t USING (player_count, year)
		ORDER BY e.player_count, e.year`, run, model, player)
	if err != nil {
		return nil, fmt.Errorf("reading a player's rating years: %w", err)
	}
	years, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (RatingYear, error) {
		var y RatingYear
		err := row.Scan(&y.Format, &y.Year, &y.Rating, &y.RD, &y.Highest, &y.HighestOn, &y.Began)
		return y, err
	})
	if err != nil {
		return nil, fmt.Errorf("reading a player's rating years: %w", err)
	}
	return years, nil
}
