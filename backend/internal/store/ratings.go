// Package store reads and writes the databases. Tests that touch shared
// tables live here, so no other package can empty them mid-test.
package store

import (
	"context"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"ttacommunity/backend/migrations"
)

// withRatingsMigrations runs fn with a goose provider for the ratings migrations, holding
// goose's advisory lock so migrations started together (two api pods) run one after another.
func withRatingsMigrations(pool *pgxpool.Pool, fn func(*goose.Provider) error) error {
	dir, err := fs.Sub(migrations.Ratings, "ratings")
	if err != nil {
		return fmt.Errorf("opening the ratings migrations: %w", err)
	}
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(1, 300))
	if err != nil {
		return fmt.Errorf("making the migration lock: %w", err)
	}
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, db, dir, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("reading the ratings migrations: %w", err)
	}
	return fn(p)
}

// MigrateRatings applies every ratings migration not yet applied.
func MigrateRatings(ctx context.Context, pool *pgxpool.Pool) error {
	return withRatingsMigrations(pool, func(p *goose.Provider) error {
		if _, err := p.Up(ctx); err != nil {
			return fmt.Errorf("migrating the ratings database up: %w", err)
		}
		return nil
	})
}

// PendingRatingsMigrations returns the versions of the ratings migrations not yet applied, oldest first, and
// applies none.
func PendingRatingsMigrations(ctx context.Context, pool *pgxpool.Pool) ([]int64, error) {
	var pending []int64
	var held bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('goose_db_version') IS NOT NULL").Scan(&held); err != nil {
		return nil, fmt.Errorf("looking for the ratings migrations' table: %w", err)
	}
	err := withRatingsMigrations(pool, func(p *goose.Provider) error {
		// goose's Status makes its table where there is none; a database without one has every migration pending.
		if !held {
			for _, m := range p.ListSources() {
				pending = append(pending, m.Version)
			}
			return nil
		}
		all, err := p.Status(ctx)
		if err != nil {
			return fmt.Errorf("reading the ratings migrations' status: %w", err)
		}
		for _, m := range all {
			if m.State == goose.StatePending {
				pending = append(pending, m.Source.Version)
			}
		}
		return nil
	})
	return pending, err
}
