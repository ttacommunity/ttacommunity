-- What a run's win chances are computed from: each format's seat offsets, from its seat win rates, and for 3 and
-- 4 players each model's per-place exponents, fitted on the run's recent rated games. Runs already held get empty
-- partitions.
-- +goose Up
CREATE TABLE winchance_seats (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    player_count smallint NOT NULL CHECK (player_count BETWEEN 2 AND 4),
    seat_offsets double precision[] NOT NULL CHECK (cardinality(seat_offsets) = player_count),
    PRIMARY KEY (run_id, player_count)
) PARTITION BY LIST (run_id);
GRANT SELECT ON winchance_seats TO ratings_read, ratings_admin;

CREATE TABLE winchance_exponents (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    model_type text NOT NULL,
    player_count smallint NOT NULL CHECK (player_count IN (3, 4)),
    form text NOT NULL CHECK (form IN ('plain', 'free', 'winner_fixed')),
    exponents double precision[] NOT NULL CHECK (cardinality(exponents) = player_count - 1 AND 0 < ALL (exponents)),
    fit_games integer NOT NULL CHECK (fit_games >= 0),
    held_out_games integer NOT NULL CHECK (held_out_games >= 0),
    loss_plain double precision,
    loss_free double precision,
    loss_winner_fixed double precision,
    PRIMARY KEY (run_id, model_type, player_count)
) PARTITION BY LIST (run_id);
GRANT SELECT ON winchance_exponents TO ratings_read, ratings_admin;

-- +goose StatementBegin
DO $$
DECLARE
    t text;
    r bigint;
BEGIN
    FOREACH t IN ARRAY ARRAY['winchance_seats', 'winchance_exponents'] LOOP
        FOR r IN SELECT run_id FROM rating_runs LOOP
            EXECUTE format('CREATE TABLE %I PARTITION OF %I FOR VALUES IN (%s)', t || '_run' || r, t, r);
        END LOOP;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE winchance_exponents;
DROP TABLE winchance_seats;
