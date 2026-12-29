-- Points tables: every player of each group of a tournament that adds points up over several games, or of a whole
-- season, worked out by each run. series.points_tables says which: groups, season, or null for none.
-- stage_pools are the stages played as one pool in two parts: the first part's points that skip the second, how many
-- go on from the first, how many get through in all, and the time-outs that put a player out. first_part and second_part
-- name the parts, as CGE's names of their games do; points_tables.part is the part a table is of, null for all of it. groups.level is a group's level in a season climbed from round to round,
-- 0 where everyone starts: such a season has a table of its own beside its groups'.
-- +goose Up
ALTER TABLE series ADD COLUMN points_tables text CONSTRAINT series_points_tables_check CHECK (points_tables IN ('groups', 'season'));
GRANT UPDATE (points_tables) ON series TO ratings_admin;
UPDATE series SET points_tables = 'groups' WHERE slug IN ('worlds', 'world_championship_play_off', 'duel_curve',
    'premier_league', 'premier_league_first_edition', 'eiffel_tower', 'slow_burn', 'leaderboard_trophy', 'wimbledon');
UPDATE series SET points_tables = 'season' WHERE slug = 'french_open';

CREATE TABLE stage_pools (
    stage_id bigint PRIMARY KEY REFERENCES stages ON DELETE CASCADE,
    first_part text NOT NULL CHECK (first_part <> ''),
    second_part text NOT NULL CHECK (second_part <> ''),
    skip_points double precision NOT NULL CHECK (skip_points > 0),
    first_places integer NOT NULL CHECK (first_places > 0),
    places integer NOT NULL CHECK (places > 0),
    timeouts integer NOT NULL CHECK (timeouts > 0)
);
GRANT SELECT ON stage_pools TO ratings_read, ratings_admin, ratings_backup;
INSERT INTO stage_pools (stage_id, first_part, second_part, skip_points, first_places, places, timeouts)
SELECT stage_id, 'Stage 1A', 'Stage 1B', 39, 720, 294, 3 FROM stages WHERE cge_tournament = 5982 AND cge_stage_number = 1;

ALTER TABLE groups ADD COLUMN level smallint;
UPDATE groups g SET level = CASE
    WHEN g.name ILIKE 'vertex%' THEN 0
    ELSE coalesce(substring(g.name FROM '(?i)([0-9]+)[- ](?:high|low)')::smallint, 1) * CASE WHEN g.name ILIKE '%low%' THEN -1 ELSE 1 END END
FROM stages st JOIN tournaments t USING (tournament_id) JOIN series se USING (series_id)
WHERE g.stage_id = st.stage_id AND se.slug = 'duel_curve' AND t.label = '2023' AND g.name ~* '^(vertex|.*(high|low))';

CREATE TABLE points_tables (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    tournament_id bigint NOT NULL,
    stage_id bigint,
    group_id bigint,
    part text CHECK (part IS NULL OR stage_id IS NOT NULL),
    player_id bigint NOT NULL,
    place integer NOT NULL CHECK (place > 0),
    points double precision NOT NULL,
    games integer NOT NULL CHECK (games > 0),
    placings integer[] NOT NULL CHECK (cardinality(placings) = 4),
    table_size smallint NOT NULL,
    standing text CHECK (standing IN ('through', 'contending', 'out', 'final', 'rounds')),
    finished boolean NOT NULL,
    CHECK ((stage_id IS NULL) = (group_id IS NULL)),
    UNIQUE NULLS NOT DISTINCT (run_id, tournament_id, stage_id, group_id, part, player_id)
) PARTITION BY LIST (run_id);
GRANT SELECT ON points_tables TO ratings_read, ratings_admin;

-- +goose StatementBegin
DO $$
DECLARE
    r bigint;
BEGIN
    FOR r IN SELECT run_id FROM rating_runs LOOP
        EXECUTE format('CREATE TABLE %I PARTITION OF points_tables FOR VALUES IN (%s)', 'points_tables_run' || r, r);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE points_tables;
DROP TABLE stage_pools;
ALTER TABLE groups DROP COLUMN level;
ALTER TABLE series DROP COLUMN points_tables;
