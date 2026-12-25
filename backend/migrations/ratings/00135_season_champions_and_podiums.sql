-- Each run's season champions, named from the top group (the lowest CGE group of each stage) of the series that
-- keep them, shared when its results leave several level; and each run's podiums worked out from the games:
-- a cup's final, a blitz knockout's final and third-place match, a top_group league's top group, or an all_stages
-- tournament's points over every stage, where a season may give a player points for each stage before their first
-- game (missed_round_points). A series
-- marked teams is played by teams of two: each run keeps its teams with their records and podium places. The
-- tournaments under a series marked stage_editions run in editions, each with a podium from its last round.
-- +goose Up
ALTER TABLE series ADD COLUMN season_champions boolean NOT NULL DEFAULT false;
UPDATE series SET season_champions = true
WHERE slug IN ('mercurial_ladder', 'sodium_ladder', 'transcontinental_ladder', 'duel_curve');

ALTER TABLE series DROP CONSTRAINT series_podium_source_check;
ALTER TABLE series ADD CONSTRAINT series_podium_source_check
    CHECK (podium_source IN ('top_divisions', 'final_stage', 'top_group', 'all_stages', 'recorded', 'none'));
UPDATE series SET podium_source = 'top_group' WHERE slug = 'eiffel_tower';
UPDATE series SET podium_source = 'all_stages' WHERE slug = 'french_open';
ALTER TABLE settings ADD COLUMN missed_round_points double precision CHECK (missed_round_points >= 0);
INSERT INTO settings (tournament_id, missed_round_points, source)
SELECT t.tournament_id, 4, 'admin' FROM series se JOIN tournaments t USING (series_id) WHERE se.slug = 'french_open' AND t.label = '2026'
ON CONFLICT (tournament_id) DO UPDATE SET missed_round_points = excluded.missed_round_points;

ALTER TABLE series ADD COLUMN teams boolean NOT NULL DEFAULT false;
UPDATE series SET teams = true WHERE slug = 'team_championship';

ALTER TABLE series ADD COLUMN stage_editions boolean NOT NULL DEFAULT false;
UPDATE series SET stage_editions = true WHERE slug = 'quick_and_dirty';

CREATE TABLE tournament_teams (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    series text NOT NULL,
    player_a bigint NOT NULL,
    player_b bigint NOT NULL,
    played integer NOT NULL CHECK (played > 0),
    won integer NOT NULL CHECK (won >= 0),
    drawn integer NOT NULL CHECK (drawn >= 0),
    lost integer NOT NULL CHECK (lost >= 0),
    place integer CHECK (place BETWEEN 1 AND 3),
    finished date,
    PRIMARY KEY (run_id, series, player_a, player_b),
    CHECK ((place IS NULL) = (finished IS NULL))
) PARTITION BY LIST (run_id);
GRANT SELECT ON tournament_teams TO ratings_read, ratings_admin;

CREATE TABLE tournament_team_names (
    series text NOT NULL,
    player_a bigint NOT NULL REFERENCES players,
    player_b bigint NOT NULL REFERENCES players,
    name text NOT NULL CHECK (name <> ''),
    source text NOT NULL,
    PRIMARY KEY (series, player_a, player_b),
    CHECK (player_a < player_b)
);
GRANT SELECT ON tournament_team_names TO ratings_read, ratings_admin, ratings_backup;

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
    source text NOT NULL CHECK (source IN ('final', 'knockout', 'top_group', 'all_stages', 'edition')),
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
        FOREACH t IN ARRAY ARRAY['tournament_season_champions', 'tournament_derived_podiums', 'tournament_teams'] LOOP
            EXECUTE format('CREATE TABLE %I PARTITION OF %I FOR VALUES IN (%s)', t || '_run' || r, t, r);
        END LOOP;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE tournament_team_names;
DROP TABLE tournament_teams;
ALTER TABLE series DROP COLUMN teams;
ALTER TABLE series DROP COLUMN stage_editions;
DROP TABLE tournament_derived_podiums;
DROP TABLE tournament_season_champions;
UPDATE series SET podium_source = 'top_divisions' WHERE podium_source = 'top_group';
UPDATE series SET podium_source = 'final_stage' WHERE podium_source = 'all_stages';
ALTER TABLE settings DROP COLUMN missed_round_points;
ALTER TABLE series DROP CONSTRAINT series_podium_source_check;
ALTER TABLE series ADD CONSTRAINT series_podium_source_check
    CHECK (podium_source IN ('top_divisions', 'final_stage', 'recorded', 'none'));
ALTER TABLE series DROP COLUMN season_champions;
