-- +goose Up
-- CGE's API names a player by an id of its own for our application, and a game by its name in its group.
-- deleted_at is when the player deleted their CGE account: the id stays as an anonymous key, and the site hides
-- the player.
CREATE TABLE cge_ids (
    cge_id text PRIMARY KEY CHECK (cge_id ~ '^[0-9a-f]{32}$'),
    player_id bigint NOT NULL REFERENCES players (player_id),
    batch_id bigint NOT NULL REFERENCES import_batches (batch_id),
    deleted_at timestamptz
);
CREATE INDEX cge_ids_player ON cge_ids (player_id);
GRANT SELECT ON cge_ids TO ratings_admin, ratings_backup;
GRANT SELECT (player_id, deleted_at) ON cge_ids TO ratings_read;
ALTER TABLE games ADD COLUMN cge_name text CHECK (cge_name <> '');
CREATE UNIQUE INDEX games_group_cge_name ON games (group_id, cge_name);

-- +goose Down
DROP INDEX games_group_cge_name;
ALTER TABLE games DROP COLUMN cge_name;
DROP TABLE cge_ids;
