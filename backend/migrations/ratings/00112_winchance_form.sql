-- Recent form for Win Chance: per-player 60-day decayed residuals (observed minus Glicko expected)
-- and per-format/model shrinkage parameters (beta, k) fitted alongside the run.
-- +goose Up
CREATE TABLE winchance_form_params (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    model_type text NOT NULL,
    player_count smallint NOT NULL CHECK (player_count BETWEEN 2 AND 4),
    beta double precision NOT NULL CHECK (beta >= 0),
    k double precision NOT NULL CHECK (k > 0),
    PRIMARY KEY (run_id, model_type, player_count)
) PARTITION BY LIST (run_id);
GRANT SELECT ON winchance_form_params TO ratings_read, ratings_admin;

CREATE TABLE player_winchance_form (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    model_type text NOT NULL,
    player_count smallint NOT NULL CHECK (player_count BETWEEN 2 AND 4),
    player_id bigint NOT NULL REFERENCES players ON DELETE CASCADE,
    form_sum double precision NOT NULL,
    form_weight double precision NOT NULL CHECK (form_weight >= 0),
    PRIMARY KEY (run_id, model_type, player_count, player_id)
) PARTITION BY LIST (run_id);
GRANT SELECT ON player_winchance_form TO ratings_read, ratings_admin;

-- +goose StatementBegin
DO $$
DECLARE
    t text;
    r bigint;
BEGIN
    FOREACH t IN ARRAY ARRAY['winchance_form_params', 'player_winchance_form'] LOOP
        FOR r IN SELECT run_id FROM rating_runs LOOP
            EXECUTE format('CREATE TABLE %I PARTITION OF %I FOR VALUES IN (%s)', t || '_run' || r, t, r);
        END LOOP;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE player_winchance_form;
DROP TABLE winchance_form_params;
