-- A seat whose game recorded only the order of finish, not culture: outcome placing_only, culture 0, the file's
-- number kept in recorded_score. CGE's loads never touch it, as they fill in only outcomes not recorded.
-- culture_counts says whether a seat's culture is from a full game: it finished, and so did another of the game's
-- finished seats (a game everyone else quit ended early). A run's seat statistics average culture over those games, and say how many.
-- +goose Up
ALTER TABLE seats DROP CONSTRAINT seats_outcome_check;
ALTER TABLE seats ADD CONSTRAINT seats_outcome_check CHECK (outcome IN ('finished', 'resigned', 'timed_out', 'placing_only'));

ALTER TABLE player_seat_stats ADD COLUMN culture_games integer;
UPDATE player_seat_stats SET culture_games = games;
ALTER TABLE player_seat_stats ALTER COLUMN culture_games SET NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION culture_counts(outcome text, finished_in_game bigint) RETURNS boolean LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT coalesce(outcome = 'finished' AND finished_in_game > 1, false)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION derive_player_seat_stats(id bigint) RETURNS void LANGUAGE sql AS $$
    INSERT INTO player_seat_stats (run_id, player_id, player_count, seat, games, culture_games, wins, draws, avg_culture, p1, p2, p3, p4)
    SELECT id, s.player_id, r.player_count, coalesce(s.starting_position + 1, s.seat), count(*),
           count(*) FILTER (WHERE culture_counts(s.outcome, f.finished)),
           count(*) FILTER (WHERE s.place = 1 AND f.firsts = 1), count(*) FILTER (WHERE s.place = 1 AND f.firsts > 1),
           coalesce(round((avg(s.culture) FILTER (WHERE culture_counts(s.outcome, f.finished)))::numeric, 1), 0),
           count(*) FILTER (WHERE s.place = 1), count(*) FILTER (WHERE s.place = 2),
           count(*) FILTER (WHERE s.place = 3), count(*) FILTER (WHERE s.place = 4)
    FROM (SELECT match_id, player_a AS player_id, player_count FROM pairwise_matches WHERE run_id = id
          UNION
          SELECT match_id, player_b, player_count FROM pairwise_matches WHERE run_id = id) r
    JOIN seats s ON s.game_id = r.match_id AND s.player_id = r.player_id
    JOIN (SELECT game_id, count(*) FILTER (WHERE place = 1) AS firsts, count(*) FILTER (WHERE outcome = 'finished') AS finished
          FROM seats GROUP BY game_id) f
      ON f.game_id = s.game_id
    GROUP BY s.player_id, r.player_count, coalesce(s.starting_position + 1, s.seat)
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION derive_player_seat_stats(id bigint) RETURNS void LANGUAGE sql AS $$
    INSERT INTO player_seat_stats (run_id, player_id, player_count, seat, games, wins, draws, avg_culture, p1, p2, p3, p4)
    SELECT id, s.player_id, r.player_count, coalesce(s.starting_position + 1, s.seat), count(*),
           count(*) FILTER (WHERE s.place = 1 AND f.firsts = 1), count(*) FILTER (WHERE s.place = 1 AND f.firsts > 1),
           round(avg(s.culture)::numeric, 1),
           count(*) FILTER (WHERE s.place = 1), count(*) FILTER (WHERE s.place = 2),
           count(*) FILTER (WHERE s.place = 3), count(*) FILTER (WHERE s.place = 4)
    FROM (SELECT match_id, player_a AS player_id, player_count FROM pairwise_matches WHERE run_id = id
          UNION
          SELECT match_id, player_b, player_count FROM pairwise_matches WHERE run_id = id) r
    JOIN seats s ON s.game_id = r.match_id AND s.player_id = r.player_id
    JOIN (SELECT game_id, count(*) FILTER (WHERE place = 1) AS firsts FROM seats GROUP BY game_id) f
      ON f.game_id = s.game_id
    GROUP BY s.player_id, r.player_count, coalesce(s.starting_position + 1, s.seat)
$$;
-- +goose StatementEnd
ALTER TABLE player_seat_stats DROP COLUMN culture_games;
DROP FUNCTION culture_counts(text, bigint);

UPDATE seats SET outcome = 'finished', culture = greatest(coalesce(recorded_score, 0), 0) WHERE outcome = 'placing_only';
ALTER TABLE seats DROP CONSTRAINT seats_outcome_check;
ALTER TABLE seats ADD CONSTRAINT seats_outcome_check CHECK (outcome IN ('finished', 'resigned', 'timed_out'));
