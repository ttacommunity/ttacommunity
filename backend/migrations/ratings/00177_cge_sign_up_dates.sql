-- +goose Up
-- When CGE says a stage started and finished: null until it has, and for a stage listed before these were kept.
ALTER TABLE cge_sign_up_stages
    ADD COLUMN started_at timestamptz,
    ADD COLUMN finished_at timestamptz;

-- When CGE was last asked of a tournament, whether or not it had changed: read_at moves only when it had.
ALTER TABLE cge_sign_up_tournaments ADD COLUMN asked_at timestamptz;
UPDATE cge_sign_up_tournaments SET asked_at = read_at;
ALTER TABLE cge_sign_up_tournaments ALTER COLUMN asked_at SET NOT NULL;

-- Every tournament counts as changed since it was read, so the next read lists its stages again, with their dates.
UPDATE cge_sign_up_tournaments SET read_at = 'epoch';

-- +goose Down
ALTER TABLE cge_sign_up_tournaments DROP COLUMN asked_at;
ALTER TABLE cge_sign_up_stages
    DROP COLUMN started_at,
    DROP COLUMN finished_at;
