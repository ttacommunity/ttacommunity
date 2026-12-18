-- CGE's standings of each group of a stage, as its API gives them: CGE's position for each of our players, with
-- points, games and games timed out. The CGE sync replaces a stage's rows each time it reads the stage.
-- +goose Up
CREATE TABLE stage_standings (
    stage_id  bigint NOT NULL REFERENCES stages (stage_id) ON DELETE CASCADE,
    group_name text NOT NULL CHECK (group_name <> ''),
    position  integer NOT NULL CHECK (position > 0),
    player_id bigint NOT NULL REFERENCES players (player_id),
    points    double precision NOT NULL,
    games     integer NOT NULL CHECK (games >= 0),
    timed_out integer NOT NULL CHECK (timed_out >= 0),
    batch_id  bigint NOT NULL REFERENCES import_batches (batch_id),
    PRIMARY KEY (stage_id, group_name, player_id)
);
CREATE INDEX stage_standings_player ON stage_standings (player_id);

GRANT SELECT ON stage_standings TO ratings_admin, ratings_backup;

-- +goose Down
DROP TABLE stage_standings;
