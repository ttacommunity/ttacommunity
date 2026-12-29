-- Team tables: seasons played by named teams, such as national ones, whose points are their players' added up.
-- teams and team_players are a season's teams. stages.team_scorers is how many of a team's players count in a stage,
-- its best ones, null for a stage not played by teams. A ruleset's podium team_points places the players of the last
-- stage's top teams; its team_tiebreaks split teams level on points: weakerPlayer (the least points of a team's
-- players who count), lastBoard (the best place in the four-player games of the last of the groups a team is spread
-- over), headToHead (games finished ahead of each other) and cultureShare (of all the culture in its games).
-- team_rulings put level teams in the organisers' order. team_tables is what a run works out: group_id is the first
-- of the groups a table is over, and player_points go with player_ids.
-- +goose Up
CREATE TABLE teams (
    team_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tournament_id bigint NOT NULL REFERENCES tournaments ON DELETE CASCADE,
    name text NOT NULL CHECK (name = btrim(name) AND name <> ''),
    UNIQUE (tournament_id, name),
    UNIQUE (team_id, tournament_id)
);
CREATE TABLE team_players (
    team_id bigint NOT NULL,
    tournament_id bigint NOT NULL,
    player_id bigint NOT NULL REFERENCES players,
    PRIMARY KEY (tournament_id, player_id),
    FOREIGN KEY (team_id, tournament_id) REFERENCES teams (team_id, tournament_id) ON DELETE CASCADE
);
CREATE INDEX team_players_team ON team_players (team_id);
CREATE TABLE team_rulings (
    team_id bigint NOT NULL REFERENCES teams ON DELETE CASCADE,
    stage_id bigint NOT NULL REFERENCES stages ON DELETE CASCADE,
    place integer NOT NULL CHECK (place > 0),
    reason text NOT NULL CHECK (reason <> ''),
    PRIMARY KEY (team_id, stage_id)
);
GRANT SELECT ON teams, team_players, team_rulings TO ratings_read, ratings_admin, ratings_backup;

ALTER TABLE stages ADD COLUMN team_scorers smallint CHECK (team_scorers > 0);

ALTER TABLE rulesets
    DROP CONSTRAINT rulesets_podium_check,
    ADD CONSTRAINT rulesets_podium_check
        CHECK (podium IN ('top_divisions', 'final_stage', 'top_group', 'all_stages', 'teams', 'team_points', 'recorded', 'none')),
    ADD COLUMN team_tiebreaks text CONSTRAINT rulesets_team_tiebreaks_check
        CHECK (team_tiebreaks IN ('', 'weakerPlayer, lastBoard', 'weakerPlayer, headToHead, cultureShare')),
    ADD CONSTRAINT rulesets_team_points_check CHECK ((podium = 'team_points') = (team_tiebreaks IS NOT NULL));
ALTER TABLE tournament_derived_podiums
    DROP CONSTRAINT tournament_derived_podiums_source_check,
    ADD CONSTRAINT tournament_derived_podiums_source_check
        CHECK (source IN ('final', 'knockout', 'top_group', 'all_stages', 'teams', 'team_points', 'edition'));

CREATE TABLE team_tables (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    tournament_id bigint NOT NULL,
    stage_id bigint NOT NULL,
    group_id bigint NOT NULL,
    name text NOT NULL,
    team_id bigint NOT NULL,
    place integer NOT NULL CHECK (place > 0),
    points double precision NOT NULL,
    player_ids bigint[] NOT NULL,
    player_points double precision[] NOT NULL,
    finished boolean NOT NULL,
    CHECK (cardinality(player_ids) = cardinality(player_points)),
    PRIMARY KEY (run_id, stage_id, group_id, team_id)
) PARTITION BY LIST (run_id);
GRANT SELECT ON team_tables TO ratings_read, ratings_admin;

-- +goose StatementBegin
DO $$
DECLARE
    r bigint;
BEGIN
    FOR r IN SELECT run_id FROM rating_runs LOOP
        EXECUTE format('CREATE TABLE %I PARTITION OF team_tables FOR VALUES IN (%s)', 'team_tables_run' || r, r);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE team_tables;
DELETE FROM tournament_derived_podiums WHERE source = 'team_points';
ALTER TABLE tournament_derived_podiums
    DROP CONSTRAINT tournament_derived_podiums_source_check,
    ADD CONSTRAINT tournament_derived_podiums_source_check
        CHECK (source IN ('final', 'knockout', 'top_group', 'all_stages', 'teams', 'edition'));
ALTER TABLE rulesets DROP CONSTRAINT rulesets_team_points_check, DROP COLUMN team_tiebreaks;
UPDATE rulesets SET podium = 'none' WHERE podium = 'team_points';
ALTER TABLE rulesets
    DROP CONSTRAINT rulesets_podium_check,
    ADD CONSTRAINT rulesets_podium_check
        CHECK (podium IN ('top_divisions', 'final_stage', 'top_group', 'all_stages', 'teams', 'recorded', 'none'));
ALTER TABLE stages DROP COLUMN team_scorers;
DROP TABLE team_rulings;
DROP TABLE team_players;
DROP TABLE teams;
