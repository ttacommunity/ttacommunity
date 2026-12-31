// Who each feature admin can hide is shown to.
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"ttacommunity/backend/internal/features"
)

// FeatureSetting is who a feature is shown to, and since when.
type FeatureSetting struct {
	Setting   features.Setting
	ChangedAt time.Time
}

// FeatureSettings returns each feature's setting by its key; one never set is not in it.
func (r *RatingsReader) FeatureSettings(ctx context.Context) (map[string]FeatureSetting, error) {
	return featureSettings(ctx, r.pool)
}

// FeatureSettings returns each feature's setting by its key; one never set is not in it.
func (a *AdminStore) FeatureSettings(ctx context.Context) (map[string]FeatureSetting, error) {
	return featureSettings(ctx, a.pool)
}

func featureSettings(ctx context.Context, db interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}) (map[string]FeatureSetting, error) {
	rows, err := db.Query(ctx, "SELECT feature, setting, changed_at FROM feature_settings")
	if err != nil {
		return nil, fmt.Errorf("reading the feature settings: %w", err)
	}
	out := map[string]FeatureSetting{}
	var key string
	var s FeatureSetting
	if _, err := pgx.ForEachRow(rows, []any{&key, &s.Setting, &s.ChangedAt}, func() error {
		out[key] = s
		return nil
	}); err != nil {
		return nil, fmt.Errorf("reading the feature settings: %w", err)
	}
	return out, nil
}

// SetFeature sets who the feature is shown to from now.
func (a *AdminStore) SetFeature(ctx context.Context, key string, setting features.Setting, now time.Time) error {
	if _, err := a.pool.Exec(ctx, `INSERT INTO feature_settings (feature, setting, changed_at) VALUES ($1, $2, $3)
		ON CONFLICT (feature) DO UPDATE SET setting = excluded.setting, changed_at = excluded.changed_at`, key, setting, now); err != nil {
		return fmt.Errorf("setting a feature: %w", err)
	}
	return nil
}
