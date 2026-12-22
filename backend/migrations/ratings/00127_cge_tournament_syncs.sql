-- +goose Up
-- When each of CGE's tournaments was last loaded by a sync: when that sync began reading CGE's API. The next sync
-- reads the tournament's stages not finished before then, and every stage of a tournament with no row here.
CREATE TABLE cge_tournament_syncs (
    cge_tournament integer PRIMARY KEY CHECK (cge_tournament > 0),
    synced_at timestamptz NOT NULL
);
GRANT SELECT ON cge_tournament_syncs TO ratings_admin, ratings_backup;

-- +goose Down
DROP TABLE cge_tournament_syncs;
