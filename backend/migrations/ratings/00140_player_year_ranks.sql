-- Each run's rank for every player at the end of each year they were rated in, by model and format, and their ranks
-- in it and in the year before among the players on both years' boards. A run made before this has none.
-- hidden_players is the players with any deleted or banned CGE account, whom the site and these ranks leave out.
-- +goose Up
CREATE VIEW hidden_players AS
    SELECT player_id FROM player_accounts WHERE deleted OR banned
    UNION ALL
    SELECT player_id FROM cge_ids WHERE deleted_at IS NOT NULL;
GRANT SELECT ON hidden_players TO ratings_read, ratings_admin;

CREATE TABLE player_year_ranks (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    model_type text NOT NULL,
    player_count smallint NOT NULL,
    year integer NOT NULL,
    player_id bigint NOT NULL,
    rank integer NOT NULL CHECK (rank > 0),
    both_years_rank_before integer CHECK (both_years_rank_before > 0),
    both_years_rank integer CHECK (both_years_rank > 0),
    PRIMARY KEY (run_id, player_id, model_type, player_count, year),
    CHECK ((both_years_rank_before IS NULL) = (both_years_rank IS NULL))
) PARTITION BY LIST (run_id);
GRANT SELECT ON player_year_ranks TO ratings_read, ratings_admin;

-- +goose StatementBegin
DO $$
DECLARE
    r bigint;
BEGIN
    FOR r IN SELECT run_id FROM rating_runs LOOP
        EXECUTE format('CREATE TABLE %I PARTITION OF player_year_ranks FOR VALUES IN (%s)', 'player_year_ranks_run' || r, r);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE player_year_ranks;
DROP VIEW hidden_players;
