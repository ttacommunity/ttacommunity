-- Movies videos' tags and the game each video shows, set by the tagger or corrected in admin.
-- +goose Up
CREATE TABLE video_tagging (
    video_id text PRIMARY KEY REFERENCES videos(video_id) ON DELETE CASCADE,
    game_id bigint REFERENCES games(game_id) ON DELETE SET NULL,
    set_by text NOT NULL CHECK (set_by IN ('tagger', 'admin')),
    note text NOT NULL DEFAULT '' CHECK (length(note) <= 500),
    set_at timestamptz NOT NULL
);

CREATE INDEX video_tagging_game ON video_tagging (game_id) WHERE game_id IS NOT NULL;

CREATE TABLE video_tags (
    video_id text NOT NULL REFERENCES video_tagging(video_id) ON DELETE CASCADE,
    tag text NOT NULL CHECK (tag IN ('own game', 'cast', 'review', 'guide', 'tier list', 'history', 'news',
                                     'tournament game', 'casual game', '2p', '3p', '4p', 'live', 'series')),
    PRIMARY KEY (video_id, tag)
);

CREATE INDEX video_tags_tag ON video_tags (tag);

GRANT SELECT ON video_tagging, video_tags TO ratings_read, ratings_backup;
GRANT SELECT, INSERT, UPDATE, DELETE ON video_tagging, video_tags TO ratings_admin;

-- +goose Down
DROP TABLE video_tags;
DROP TABLE video_tagging;
