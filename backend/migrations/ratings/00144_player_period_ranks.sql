-- Each run's rank for every player at each of its rating dates, from their first rating on: GlickoD over all formats,
-- by the conservative rating they last had, whether or not they played since. A run made before this has none.
-- +goose Up
CREATE TABLE player_period_ranks (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    player_id bigint NOT NULL,
    period_date date NOT NULL,
    rank integer NOT NULL CHECK (rank > 0),
    PRIMARY KEY (run_id, player_id, period_date)
) PARTITION BY LIST (run_id);
GRANT SELECT ON player_period_ranks TO ratings_read, ratings_admin;

-- +goose StatementBegin
DO $$
DECLARE
    r bigint;
BEGIN
    FOR r IN SELECT run_id FROM rating_runs LOOP
        EXECUTE format('CREATE TABLE %I PARTITION OF player_period_ranks FOR VALUES IN (%s)', 'player_period_ranks_run' || r, r);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE player_period_ranks;
