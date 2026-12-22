-- Each run's season champions, named from the top group (the lowest CGE group of each stage) of the series that
-- keep them, shared when its results leave several level; and each run's podiums worked out from the games:
-- a cup's final, a blitz knockout's final and third-place match, or a top_group league's top group.
-- +goose Up
ALTER TABLE series ADD COLUMN season_champions boolean NOT NULL DEFAULT false;
UPDATE series SET season_champions = true
WHERE slug IN ('mercurial_ladder', 'sodium_ladder', 'transcontinental_ladder', 'duel_curve');

ALTER TABLE series DROP CONSTRAINT series_podium_source_check;
ALTER TABLE series ADD CONSTRAINT series_podium_source_check
    CHECK (podium_source IN ('top_divisions', 'final_stage', 'top_group', 'recorded', 'none'));
UPDATE series SET podium_source = 'top_group' WHERE slug = 'eiffel_tower';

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

CREATE TABLE tournament_derived_podiums (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    series text NOT NULL,
    season text NOT NULL,
    place integer NOT NULL CHECK (place BETWEEN 1 AND 3),
    player_id bigint NOT NULL,
    finished date NOT NULL,
    source text NOT NULL CHECK (source IN ('final', 'knockout', 'top_group')),
    PRIMARY KEY (run_id, series, season, place)
) PARTITION BY LIST (run_id);
GRANT SELECT ON tournament_derived_podiums TO ratings_read, ratings_admin;

-- +goose StatementBegin
DO $$
DECLARE
    r bigint;
    t text;
BEGIN
    FOR r IN SELECT run_id FROM rating_runs LOOP
        FOREACH t IN ARRAY ARRAY['tournament_season_champions', 'tournament_derived_podiums'] LOOP
            EXECUTE format('CREATE TABLE %I PARTITION OF %I FOR VALUES IN (%s)', t || '_run' || r, t, r);
        END LOOP;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE tournament_derived_podiums;
DROP TABLE tournament_season_champions;
UPDATE series SET podium_source = 'top_divisions' WHERE podium_source = 'top_group';
ALTER TABLE series DROP CONSTRAINT series_podium_source_check;
ALTER TABLE series ADD CONSTRAINT series_podium_source_check
    CHECK (podium_source IN ('top_divisions', 'final_stage', 'recorded', 'none'));
ALTER TABLE series DROP COLUMN season_champions;
