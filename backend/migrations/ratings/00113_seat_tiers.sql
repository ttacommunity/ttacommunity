-- The seat analysis' skill tiers in one place: each tier's name, icon and lowest table average, which the run's
-- seat counts and the API read. A tier holds the tables from its lowest average to below the next tier's.
-- +goose Up
CREATE TABLE seat_tiers (
    tier text PRIMARY KEY,
    name text NOT NULL UNIQUE,
    icon text NOT NULL,
    min_rating integer UNIQUE
);
CREATE UNIQUE INDEX seat_tiers_one_bottom ON seat_tiers ((true)) WHERE min_rating IS NULL;
GRANT SELECT ON seat_tiers TO ratings_read, ratings_admin;

INSERT INTO seat_tiers (tier, name, icon, min_rating) VALUES
    ('grandmaster', 'Grandmaster', '👑', 1750),
    ('master', 'Master', '🎖️', 1625),
    ('advanced', 'Advanced', '⚔️', 1500),
    ('intermediate', 'Intermediate', '🛡️', 1375),
    ('beginner', 'Beginner', '🌱', NULL);

ALTER TABLE seat_tier_stats DROP CONSTRAINT seat_tier_stats_tier_check;
ALTER TABLE seat_tier_stats ADD CONSTRAINT seat_tier_stats_tier_fkey FOREIGN KEY (tier) REFERENCES seat_tiers;

CREATE VIEW seat_tier_bands AS
    SELECT tier, name, icon, min_rating, lag(min_rating) OVER (ORDER BY min_rating DESC NULLS LAST) AS below_rating
    FROM seat_tiers;
GRANT SELECT ON seat_tier_bands TO ratings_read, ratings_admin;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION derive_seat_tier_stats(id bigint) RETURNS void LANGUAGE sql AS $$
    INSERT INTO seat_tier_stats (run_id, tier, player_count, seat, place, seats, outright_wins, draws, win_shares)
    WITH games_in_run AS (
        SELECT DISTINCT ON (match_id) match_id AS game_id, date, player_count
        FROM pairwise_matches WHERE run_id = id
    ),
    seat_rows AS (
        SELECT g.player_count, coalesce(s.starting_position + 1, s.seat) AS seat, s.place,
            avg(coalesce(rh.rating, 1500.0)) OVER game AS avg_rating,
            count(*) FILTER (WHERE s.place = 1) OVER game AS winners
        FROM games_in_run g
        JOIN seats s ON s.game_id = g.game_id
        LEFT JOIN LATERAL (
            SELECT rating FROM rating_history h
            WHERE h.run_id = id AND h.model_type = 'glicko2_daneo' AND h.player_count = 0
              AND h.player_id = s.player_id AND h.period_date <= g.date
            ORDER BY h.period_date DESC LIMIT 1
        ) rh ON true
        WINDOW game AS (PARTITION BY s.game_id)
    )
    SELECT id, b.tier,
        player_count, seat, place, count(*),
        count(*) FILTER (WHERE place = 1 AND winners = 1),
        count(*) FILTER (WHERE place = 1 AND winners > 1),
        coalesce(sum(CASE WHEN place = 1 THEN 1.0::float8 / winners ELSE 0 END), 0)::float8
    FROM seat_rows
    JOIN seat_tier_bands b ON avg_rating >= coalesce(b.min_rating::float8, '-infinity')
        AND avg_rating < coalesce(b.below_rating::float8, 'infinity')
    GROUP BY 2, 3, 4, 5
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION derive_seat_tier_stats(id bigint) RETURNS void LANGUAGE sql AS $$
    INSERT INTO seat_tier_stats (run_id, tier, player_count, seat, place, seats, outright_wins, draws, win_shares)
    WITH games_in_run AS (
        SELECT DISTINCT ON (match_id) match_id AS game_id, date, player_count
        FROM pairwise_matches WHERE run_id = id
    ),
    seat_rows AS (
        SELECT g.player_count, coalesce(s.starting_position + 1, s.seat) AS seat, s.place,
            avg(coalesce(rh.rating, 1500.0)) OVER game AS avg_rating,
            count(*) FILTER (WHERE s.place = 1) OVER game AS winners
        FROM games_in_run g
        JOIN seats s ON s.game_id = g.game_id
        LEFT JOIN LATERAL (
            SELECT rating FROM rating_history h
            WHERE h.run_id = id AND h.model_type = 'glicko2_daneo' AND h.player_count = 0
              AND h.player_id = s.player_id AND h.period_date <= g.date
            ORDER BY h.period_date DESC LIMIT 1
        ) rh ON true
        WINDOW game AS (PARTITION BY s.game_id)
    )
    SELECT id,
        CASE
            WHEN avg_rating >= 1750 THEN 'grandmaster'
            WHEN avg_rating >= 1625 THEN 'master'
            WHEN avg_rating >= 1500 THEN 'advanced'
            WHEN avg_rating >= 1375 THEN 'intermediate'
            ELSE 'beginner'
        END,
        player_count, seat, place, count(*),
        count(*) FILTER (WHERE place = 1 AND winners = 1),
        count(*) FILTER (WHERE place = 1 AND winners > 1),
        coalesce(sum(CASE WHEN place = 1 THEN 1.0::float8 / winners ELSE 0 END), 0)::float8
    FROM seat_rows
    GROUP BY 2, 3, 4, 5
$$;
-- +goose StatementEnd
DROP VIEW seat_tier_bands;
ALTER TABLE seat_tier_stats DROP CONSTRAINT seat_tier_stats_tier_fkey;
ALTER TABLE seat_tier_stats ADD CONSTRAINT seat_tier_stats_tier_check
    CHECK (tier IN ('grandmaster', 'master', 'advanced', 'intermediate', 'beginner'));
DROP TABLE seat_tiers;
