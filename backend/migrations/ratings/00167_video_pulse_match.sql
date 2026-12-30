-- A Movies video's link to the TTA Pulse match it shows, which is never one of the ratings' games.

-- +goose Up
ALTER TABLE video_tagging
    ADD COLUMN pulse_match_id bigint REFERENCES pulse_matches (match_id) ON DELETE SET NULL,
    ADD CONSTRAINT video_tagging_one_game CHECK (game_id IS NULL OR pulse_match_id IS NULL);

-- +goose Down
ALTER TABLE video_tagging DROP COLUMN pulse_match_id;
