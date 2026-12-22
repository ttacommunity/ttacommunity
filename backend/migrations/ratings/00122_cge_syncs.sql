-- +goose Up
-- Each sync with CGE's API: the next one asks for what changed since the last that completed started.
CREATE TABLE cge_syncs (
    sync_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    started_at timestamptz NOT NULL,
    finished_at timestamptz,
    status text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'complete', 'failed')),
    CHECK ((status = 'running') = (finished_at IS NULL))
);
GRANT SELECT ON cge_syncs TO ratings_admin, ratings_backup;

-- +goose Down
DROP TABLE cge_syncs;
