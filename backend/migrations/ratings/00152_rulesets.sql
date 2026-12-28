-- Rulesets: how the engine works out a tournament's podium, picked in admin for a tournament, or for a season whose
-- rules differ. podium is where it comes from. A final's or top group's players rank by points, or by matches won
-- (rank_by), then by the tiebreakers, by CGE's names: null for those of CGE's stage settings, empty for none. Players still level
-- share a place, or leave it open for a ruling (level_places).
-- Each tournament starts with the ruleset of its podium_source, which nothing reads any more.
-- Players can share a derived podium's place.
-- +goose Up
CREATE TABLE rulesets (
    ruleset_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL UNIQUE CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 60),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 600),
    podium text NOT NULL CHECK (podium IN ('top_divisions', 'final_stage', 'top_group', 'all_stages', 'recorded', 'none')),
    rank_by text NOT NULL DEFAULT 'points' CHECK (rank_by IN ('points', 'matches')),
    tiebreak_2p text CHECK (tiebreak_2p IN ('', 'duelPositionsComparison', 'winnerScore', 'duelPositionsComparison, winnerScore', 'winnerScore, duelPositionsComparison')),
    tiebreak_3p_plus text CHECK (tiebreak_3p_plus IN ('', 'winnerScore')),
    level_places text NOT NULL DEFAULT 'shared' CHECK (level_places IN ('shared', 'open')),
    CONSTRAINT rulesets_tiebreaks_check CHECK ((tiebreak_2p IS NULL) = (tiebreak_3p_plus IS NULL)),
    CONSTRAINT rulesets_group_check CHECK (podium IN ('final_stage', 'top_group') OR (rank_by = 'points' AND tiebreak_2p IS NULL))
);
GRANT SELECT ON rulesets TO ratings_read, ratings_backup;
GRANT SELECT, INSERT, UPDATE, DELETE ON rulesets TO ratings_admin;

INSERT INTO rulesets (name, description, podium, level_places) VALUES
    ('Final', 'The players of the final, ranked by points and then CGE''s tiebreakers.', 'final_stage', 'open'),
    ('Top group', 'The players of the last stage''s top group, ranked by points and then CGE''s tiebreakers.', 'top_group', 'open'),
    ('Points over every stage', 'Every player''s points added up over all the stages.', 'all_stages', 'open'),
    ('Top divisions', 'The final standings of the league''s top divisions.', 'top_divisions', 'open'),
    ('Organisers'' record', 'The podium the organisers recorded.', 'recorded', 'open'),
    ('No podium', 'Nobody is placed.', 'none', 'open');

ALTER TABLE series ADD COLUMN ruleset_id bigint REFERENCES rulesets;
ALTER TABLE tournaments ADD COLUMN ruleset_id bigint REFERENCES rulesets;
UPDATE series s SET ruleset_id = r.ruleset_id FROM rulesets r WHERE r.podium = s.podium_source;
GRANT UPDATE (ruleset_id) ON series, tournaments TO ratings_admin;

ALTER TABLE tournament_derived_podiums DROP CONSTRAINT tournament_derived_podiums_pkey;
ALTER TABLE tournament_derived_podiums ADD PRIMARY KEY (run_id, series, season, place, player_id);

-- +goose Down
DELETE FROM tournament_derived_podiums d USING tournament_derived_podiums o
WHERE (o.run_id, o.series, o.season, o.place) = (d.run_id, d.series, d.season, d.place) AND o.player_id < d.player_id;
ALTER TABLE tournament_derived_podiums DROP CONSTRAINT tournament_derived_podiums_pkey;
ALTER TABLE tournament_derived_podiums ADD PRIMARY KEY (run_id, series, season, place);
UPDATE series s SET podium_source = r.podium FROM rulesets r WHERE r.ruleset_id = s.ruleset_id;
ALTER TABLE tournaments DROP COLUMN ruleset_id;
ALTER TABLE series DROP COLUMN ruleset_id;
DROP TABLE rulesets;
