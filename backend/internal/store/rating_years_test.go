//go:build integration

package store

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestRatingYearsAreEachYearsEndItsHighestAndTheRatingItBeganOn(t *testing.T) {
	pool := shared(t)
	b := build(pool, "rating years")
	run := publishedRun(t, pool)
	ann := b.n("Ann")
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, ann, "2020-03-01", 1600, 80)
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, ann, "2020-06-01", 1700, 70)
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, ann, "2020-12-01", 1650, 60)
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, ann, "2022-05-01", 1620, 50)
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 2, ann, "2022-02-01", 1550, 90)
	addHistoryWithRD(t, pool, run, "glicko2_std", 0, ann, "2023-01-01", 1800, 40)

	got, err := NewRatingsReader(asReader(t, pool)).RatingYears(context.Background(), run, playerID(t, pool, ann), "glicko2_daneo", nil)
	if err != nil {
		t.Fatalf("RatingYears: %v", err)
	}
	type key struct{ format, year int }
	years := map[key]RatingYear{}
	for _, y := range got {
		years[key{y.Format, y.Year}] = y
	}
	if len(years) != 3 {
		t.Fatalf("RatingYears = %+v, want 2020 and 2022 in every format together and 2022 in 2 players, the other model's left out", got)
	}
	for _, tt := range []struct {
		name             string
		format, year     int
		rating, rd, high float64
		highOn           string
		began            *float64
	}{
		{"a first year began on nothing, at its last period, with its highest", 0, 2020, 1650, 60, 1700, "2020-06-01", nil},
		{"after a year without games, the year began on the latest earlier rating", 0, 2022, 1620, 50, 1620, "2022-05-01", ptr(1650.0)},
		{"each format has its own years", 2, 2022, 1550, 90, 1550, "2022-02-01", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			y, ok := years[key{tt.format, tt.year}]
			if !ok {
				t.Fatalf("no %d in format %d among %+v", tt.year, tt.format, got)
			}
			if y.Rating != tt.rating || y.RD != tt.rd || y.Highest != tt.high || y.HighestOn.Format("2006-01-02") != tt.highOn {
				t.Errorf("%d = rating %v ±%v, highest %v on %s, want %v ±%v, %v on %s", tt.year, y.Rating, y.RD, y.Highest,
					y.HighestOn.Format("2006-01-02"), tt.rating, tt.rd, tt.high, tt.highOn)
			}
			if (y.Began == nil) != (tt.began == nil) || y.Began != nil && *y.Began != *tt.began {
				t.Errorf("%d began on %v, want %v", tt.year, y.Began, tt.began)
			}
		})
	}
}

func TestRatingYearsStopAtTheMonthsRatings(t *testing.T) {
	pool := shared(t)
	b := build(pool, "rating years through")
	run := publishedRun(t, pool)
	ann, bob := b.n("Ann"), b.n("Bob")
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, ann, "2025-06-01", 1600, 50)
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, ann, "2026-11-30", 1620, 40)
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, ann, "2026-12-01", 1700, 30)
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, bob, "2026-12-01", 1550, 90)
	closed := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	for _, tt := range []struct {
		name, player string
		through      *time.Time
		want         []float64
	}{
		{"the year's rating and highest are the month's", ann, &closed, []float64{1600, 1600, 1620, 1620}},
		{"a run with no monthly ratings gives every period", ann, nil, []float64{1600, 1600, 1700, 1700}},
		{"no year yet for a player first rated since", bob, &closed, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			years, err := NewRatingsReader(asReader(t, pool)).RatingYears(context.Background(), run, playerID(t, pool, tt.player), "glicko2_daneo", tt.through)
			if err != nil {
				t.Fatalf("RatingYears: %v", err)
			}
			var got []float64
			for _, y := range years {
				got = append(got, y.Rating, y.Highest)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("each year's rating and highest = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRatingYearsCarryTheRunsRanks(t *testing.T) {
	pool := shared(t)
	b := build(pool, "rating year ranks")
	run := publishedRun(t, pool)
	ann, bob := b.n("Ann"), b.n("Bob")
	for _, day := range []string{"2022-06-01", "2023-06-01", "2024-06-01"} {
		addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, ann, day, 1600, 50)
	}
	addHistoryWithRD(t, pool, run, "glicko2_daneo", 0, bob, "2023-06-01", 1500, 50)
	exec(t, pool, "adding year ranks", `
		INSERT INTO player_year_ranks (run_id, model_type, player_count, year, player_id, rank, both_years_rank_before, both_years_rank)
		SELECT $1, v.model, v.format, v.year, p.player_id, v.rank, v.before, v.now
		FROM (VALUES ($2, 'glicko2_daneo', 0, 2023, 67, NULL::int, NULL::int), ($2, 'glicko2_daneo', 0, 2024, 110, 61, 91),
			($2, 'glicko2_std', 0, 2023, 5, 1, 1), ($2, 'glicko2_daneo', 2, 2023, 6, 1, 1), ($3, 'glicko2_daneo', 0, 2023, 7, 1, 1)
		) v(name, model, format, year, rank, before, now) JOIN players p ON p.name = v.name`, run, ann, bob)

	years, err := NewRatingsReader(asReader(t, pool)).RatingYears(context.Background(), run, playerID(t, pool, ann), "glicko2_daneo", nil)
	if err != nil {
		t.Fatalf("RatingYears: %v", err)
	}
	for i, tt := range []struct {
		name         string
		year         int
		rank, change *int
	}{
		{"a year the run kept no rank for", 2022, nil, nil},
		{"a year not compared with the one before", 2023, ptr(67), nil},
		{"a fall among the players of both years", 2024, ptr(110), ptr(-30)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if len(years) != 3 {
				t.Fatalf("RatingYears = %+v, want 3 years", years)
			}
			if y := years[i]; y.Year != tt.year || !samePtr(y.Rank, tt.rank) || !samePtr(y.RankChange, tt.change) {
				t.Errorf("year %d = %d, rank %v, change %v; want %d, %v, %v", i, y.Year, ptrText(y.Rank), ptrText(y.RankChange), tt.year, ptrText(tt.rank), ptrText(tt.change))
			}
		})
	}
}
