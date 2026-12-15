-- +goose Up
-- Where a sync with CGE's API is, for admin to show while it runs: its step, how far through it, and what it has
-- written so far. Only the newest sync keeps its log.
ALTER TABLE cge_syncs
    ADD COLUMN step_number integer NOT NULL DEFAULT 0,
    ADD COLUMN steps integer NOT NULL DEFAULT 0,
    ADD COLUMN step text NOT NULL DEFAULT '',
    ADD COLUMN done integer NOT NULL DEFAULT 0,
    ADD COLUMN total integer NOT NULL DEFAULT 0,
    ADD COLUMN log text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE cge_syncs
    DROP COLUMN log,
    DROP COLUMN total,
    DROP COLUMN done,
    DROP COLUMN step,
    DROP COLUMN steps,
    DROP COLUMN step_number;
