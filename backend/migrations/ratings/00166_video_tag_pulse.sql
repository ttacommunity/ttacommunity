-- A video's game can be a TTA Pulse game: the tag "pulse", beside "tournament game" and "casual game".
-- +goose Up
ALTER TABLE video_tags DROP CONSTRAINT video_tags_tag_check;
ALTER TABLE video_tags ADD CONSTRAINT video_tags_tag_check
    CHECK (tag IN ('commentary', 'review', 'guide', 'tier list', 'history', 'news',
                   'tournament game', 'casual game', 'pulse', '2p', '3p', '4p', 'live', 'series'));

-- +goose Down
-- A Pulse game was a casual game before the tag.
INSERT INTO video_tags (video_id, tag)
SELECT video_id, 'casual game' FROM video_tags WHERE tag = 'pulse'
ON CONFLICT DO NOTHING;
DELETE FROM video_tags WHERE tag = 'pulse';
ALTER TABLE video_tags DROP CONSTRAINT video_tags_tag_check;
ALTER TABLE video_tags ADD CONSTRAINT video_tags_tag_check
    CHECK (tag IN ('commentary', 'review', 'guide', 'tier list', 'history', 'news',
                   'tournament game', 'casual game', '2p', '3p', '4p', 'live', 'series'));
