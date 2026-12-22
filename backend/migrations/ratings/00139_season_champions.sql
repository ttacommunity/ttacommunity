-- Which series name a champion for each season from its top group (the lowest CGE group of each stage), and each
-- run's champions: one row a champion, shared when the top group's results leave several level.
-- +goose Up
ALTER TABLE series ADD COLUMN season_champions boolean NOT NULL DEFAULT false;
UPDATE series SET season_champions = true
WHERE slug IN ('mercurial_ladder', 'sodium_ladder', 'transcontinental_ladder', 'duel_curve');

CREATE TABLE tournament_season_champions (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    stage_id bigint NOT NULL,
    player_id bigint NOT NULL,
    series text NOT NULL,
    shared boolean NOT NULL,
    match_points double precision NOT NULL CHECK (match_points >= 0),
    points double precision NOT NULL,
    decided date NOT NULL,
    PRIMARY KEY (run_id, stage_id, player_id)
) PARTITION BY LIST (run_id);
GRANT SELECT ON tournament_season_champions TO ratings_read, ratings_admin;

-- +goose StatementBegin
DO $$
DECLARE
    r bigint;
BEGIN
    FOR r IN SELECT run_id FROM rating_runs LOOP
        EXECUTE format('CREATE TABLE %I PARTITION OF tournament_season_champions FOR VALUES IN (%s)',
                       'tournament_season_champions_run' || r, r);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE tournament_season_champions;
ALTER TABLE series DROP COLUMN season_champions;
