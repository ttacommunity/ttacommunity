-- How many times a video's frames were tried for its players' starting order, so one whose frames never show
-- the players is not tried for ever.
-- +goose Up
ALTER TABLE video_tagging
    ADD COLUMN frame_tries smallint NOT NULL DEFAULT 0 CHECK (frame_tries >= 0);

-- +goose Down
ALTER TABLE video_tagging DROP COLUMN frame_tries;
