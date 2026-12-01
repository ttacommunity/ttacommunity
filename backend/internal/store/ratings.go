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
