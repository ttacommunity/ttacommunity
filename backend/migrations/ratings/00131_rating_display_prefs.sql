-- Per-account leaderboard display preferences: number of decimals shown on ratings (0 or 1; deltas stay at 1)
-- and the chosen rating delta window.
-- +goose Up
ALTER TABLE accounts
    ADD COLUMN rating_decimals smallint NOT NULL DEFAULT 0 CHECK (rating_decimals IN (0, 1)),
    ADD COLUMN rating_delta text NOT NULL DEFAULT 'none' CHECK (rating_delta IN ('none', 'last_update', 'month', 'quarter', 'year'));

-- +goose Down
ALTER TABLE accounts
    DROP COLUMN rating_delta,
    DROP COLUMN rating_decimals;
