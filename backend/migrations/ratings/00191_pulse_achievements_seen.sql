-- Track when a signed-in player last checked their TTA Pulse achievements, for unseen achievement notifications.
-- +goose Up
ALTER TABLE accounts ADD COLUMN pulse_achievements_seen_at timestamptz;

-- +goose Down
ALTER TABLE accounts DROP COLUMN pulse_achievements_seen_at;
