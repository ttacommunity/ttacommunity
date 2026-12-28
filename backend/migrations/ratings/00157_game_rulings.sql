-- Organisers' rulings on a game: a fourth game change that sets each player's tournament points and leaves the game,
-- and so the ratings, as it was played. Its points count wherever game_lines gives a game's points.
-- +goose Up
ALTER TABLE game_changes DROP CONSTRAINT game_changes_action_check, DROP CONSTRAINT game_changes_check1,
    ADD CONSTRAINT game_changes_action_check CHECK (action IN ('add', 'remove', 'replace', 'ruling')),
    ADD CONSTRAINT game_changes_added_check CHECK ((added_game_id IS NULL) = (action IN ('remove', 'ruling')));
CREATE TABLE game_ruling_points (
    game_id bigint NOT NULL REFERENCES game_changes (game_id) ON DELETE CASCADE,
    player_id bigint NOT NULL REFERENCES players,
    points double precision NOT NULL CHECK (points BETWEEN -100 AND 100),
    PRIMARY KEY (game_id, player_id)
);
GRANT SELECT, INSERT ON game_ruling_points TO ratings_admin;
GRANT SELECT ON game_ruling_points TO ratings_backup;

-- The site shows a ruling's reason; the reasons of the other changes stay in admin.
CREATE VIEW game_rulings AS SELECT game_id, reason FROM game_changes WHERE action = 'ruling';
GRANT SELECT ON game_rulings TO ratings_read, ratings_admin;

CREATE OR REPLACE VIEW game_lines AS
SELECT g.game_id, g.name, g.date, g.state, g.share_code, g.glicko_eligible, g.game_number, g.cge_finished,
       g.batch_id, g.group_id, gr.name AS group_name, gr.stage_id, st.tournament_id, t.series_id,
       gr.cge_tournament, gr.cge_stage_number, s.player_count, s.players, s.cultures, s.places, s.outcomes, s.scores,
       s.game_points, g.finished_at, s.player_ids
FROM games g
LEFT JOIN groups gr USING (group_id)
LEFT JOIN stages st USING (stage_id)
LEFT JOIN tournaments t USING (tournament_id)
LEFT JOIN stage_settings ss ON ss.stage_id = gr.stage_id
CROSS JOIN LATERAL (
    SELECT count(*)::smallint AS player_count,
           array_agg(name ORDER BY coalesce(starting_position, seat - 1), seat) AS players,
           array_agg(culture ORDER BY coalesce(starting_position, seat - 1), seat) AS cultures,
           array_agg(place ORDER BY coalesce(starting_position, seat - 1), seat) AS places,
           array_agg(outcome ORDER BY coalesce(starting_position, seat - 1), seat) AS outcomes,
           array_agg(coalesce(recorded_score, CASE WHEN outcome = 'finished' THEN culture ELSE -place END)
                     ORDER BY coalesce(starting_position, seat - 1), seat) AS scores,
           array_agg(CASE WHEN ruled IS NOT NULL THEN ruled
                          WHEN tb IS NULL THEN NULL
                          WHEN outcome = 'timed_out' THEN coalesce(ss.timeout_penalty, 0)
                          ELSE (SELECT avg(coalesce(tb[k], 0)) FROM generate_series(place, place + ties - 1) AS k)
                     END ORDER BY coalesce(starting_position, seat - 1), seat) AS game_points,
           array_agg(player_id ORDER BY coalesce(starting_position, seat - 1), seat) AS player_ids
    FROM (SELECT x.*, p.name, r.points AS ruled, count(*) OVER (PARTITION BY x.place) AS ties,
                 coalesce(nullif(CASE count(*) OVER () WHEN 2 THEN ss.points_2p WHEN 3 THEN ss.points_3p WHEN 4 THEN ss.points_4p END, '{}'),
                          (CASE WHEN cardinality(ss.points_2p) > 0 THEN ss.points_2p
                                WHEN cardinality(ss.points_3p) > 0 THEN ss.points_3p
                                WHEN cardinality(ss.points_4p) > 0 THEN ss.points_4p END)[1:count(*) OVER ()]) AS tb
          FROM seats x JOIN players p USING (player_id)
          LEFT JOIN game_ruling_points r ON r.game_id = x.game_id AND r.player_id = x.player_id WHERE x.game_id = g.game_id) seat_rows) s;

-- +goose Down
-- The rulings go: the games count their own points again.
CREATE OR REPLACE VIEW game_lines AS
SELECT g.game_id, g.name, g.date, g.state, g.share_code, g.glicko_eligible, g.game_number, g.cge_finished,
       g.batch_id, g.group_id, gr.name AS group_name, gr.stage_id, st.tournament_id, t.series_id,
       gr.cge_tournament, gr.cge_stage_number, s.player_count, s.players, s.cultures, s.places, s.outcomes, s.scores,
       s.game_points, g.finished_at, s.player_ids
FROM games g
LEFT JOIN groups gr USING (group_id)
LEFT JOIN stages st USING (stage_id)
LEFT JOIN tournaments t USING (tournament_id)
LEFT JOIN stage_settings ss ON ss.stage_id = gr.stage_id
CROSS JOIN LATERAL (
    SELECT count(*)::smallint AS player_count,
           array_agg(name ORDER BY coalesce(starting_position, seat - 1), seat) AS players,
           array_agg(culture ORDER BY coalesce(starting_position, seat - 1), seat) AS cultures,
           array_agg(place ORDER BY coalesce(starting_position, seat - 1), seat) AS places,
           array_agg(outcome ORDER BY coalesce(starting_position, seat - 1), seat) AS outcomes,
           array_agg(coalesce(recorded_score, CASE WHEN outcome = 'finished' THEN culture ELSE -place END)
                     ORDER BY coalesce(starting_position, seat - 1), seat) AS scores,
           array_agg(CASE WHEN tb IS NULL THEN NULL
                          WHEN outcome = 'timed_out' THEN coalesce(ss.timeout_penalty, 0)
                          ELSE (SELECT avg(coalesce(tb[k], 0)) FROM generate_series(place, place + ties - 1) AS k)
                     END ORDER BY coalesce(starting_position, seat - 1), seat) AS game_points,
           array_agg(player_id ORDER BY coalesce(starting_position, seat - 1), seat) AS player_ids
    FROM (SELECT x.*, p.name, count(*) OVER (PARTITION BY x.place) AS ties,
                 coalesce(nullif(CASE count(*) OVER () WHEN 2 THEN ss.points_2p WHEN 3 THEN ss.points_3p WHEN 4 THEN ss.points_4p END, '{}'),
                          (CASE WHEN cardinality(ss.points_2p) > 0 THEN ss.points_2p
                                WHEN cardinality(ss.points_3p) > 0 THEN ss.points_3p
                                WHEN cardinality(ss.points_4p) > 0 THEN ss.points_4p END)[1:count(*) OVER ()]) AS tb
          FROM seats x JOIN players p USING (player_id) WHERE x.game_id = g.game_id) seat_rows) s;
DROP VIEW game_rulings;
DROP TABLE game_ruling_points;
DELETE FROM game_changes WHERE action = 'ruling';
ALTER TABLE game_changes DROP CONSTRAINT game_changes_action_check, DROP CONSTRAINT game_changes_added_check,
    ADD CONSTRAINT game_changes_action_check CHECK (action IN ('add', 'remove', 'replace')),
    ADD CONSTRAINT game_changes_check1 CHECK ((added_game_id IS NULL) = (action = 'remove'));
