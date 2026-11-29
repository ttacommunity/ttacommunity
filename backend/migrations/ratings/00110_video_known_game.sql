-- What a video shows of its game before the game is in our data: its players in starting order, and its share code.
-- +goose Up
ALTER TABLE video_tagging
    ADD COLUMN players text[] NOT NULL DEFAULT '{}'
        CHECK (cardinality(players) <= 4 AND array_position(players, NULL) IS NULL),
    ADD COLUMN share_code text CHECK (share_code ~ '^[A-Z]{8,10}$');

CREATE INDEX video_tagging_waiting ON video_tagging (video_id) WHERE game_id IS NULL;

-- +goose Down
DROP INDEX video_tagging_waiting;
ALTER TABLE video_tagging DROP COLUMN share_code, DROP COLUMN players;
