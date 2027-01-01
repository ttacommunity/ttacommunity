-- +goose Up
-- Who each feature admin can hide is shown to, as admin last set it. A feature with no row is off.
CREATE TABLE feature_settings (
    feature text PRIMARY KEY CHECK (feature ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    setting text NOT NULL CHECK (setting IN ('off', 'admins', 'on')),
    changed_at timestamptz NOT NULL
);
GRANT SELECT ON feature_settings TO ratings_read, ratings_backup;
GRANT SELECT, INSERT, UPDATE ON feature_settings TO ratings_admin;

-- +goose Down
DROP TABLE feature_settings;
