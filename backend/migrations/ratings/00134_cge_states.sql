-- +goose Up
-- What CGE says of a tournament, a stage and a group, as the last sync that read it found it: its state, a
-- tournament's current stage and number of stages, and a group's games by CGE's state. A group no sync has read
-- since has cge_read_at NULL and no state.
ALTER TABLE cge_tournaments
    ADD COLUMN cge_state text,
    ADD COLUMN current_stage integer CHECK (current_stage >= 0),
    ADD COLUMN stages_total integer CHECK (stages_total >= 0),
    ADD COLUMN cge_read_at timestamptz;
ALTER TABLE stages
    ADD COLUMN cge_state text,
    ADD COLUMN cge_read_at timestamptz;
ALTER TABLE groups
    ADD COLUMN cge_state text,
    ADD COLUMN games_prepared integer NOT NULL DEFAULT 0 CHECK (games_prepared >= 0),
    ADD COLUMN games_running integer NOT NULL DEFAULT 0 CHECK (games_running >= 0),
    ADD COLUMN games_cancelled integer NOT NULL DEFAULT 0 CHECK (games_cancelled >= 0),
    ADD COLUMN games_finished integer NOT NULL DEFAULT 0 CHECK (games_finished >= 0),
    ADD COLUMN cge_read_at timestamptz;

-- +goose Down
ALTER TABLE groups
    DROP COLUMN cge_state, DROP COLUMN games_prepared, DROP COLUMN games_running, DROP COLUMN games_cancelled,
    DROP COLUMN games_finished, DROP COLUMN cge_read_at;
ALTER TABLE stages DROP COLUMN cge_state, DROP COLUMN cge_read_at;
ALTER TABLE cge_tournaments DROP COLUMN cge_state, DROP COLUMN current_stage, DROP COLUMN stages_total, DROP COLUMN cge_read_at;
