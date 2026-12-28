-- A ruleset can place teams: both partners of a tournament played by teams at their team's place. It can also split
-- level players by games won, then games won against the others level, then fewer time-outs, then the culture between
-- them. Drops series.podium_source, which rulesets replaced.
-- +goose Up
ALTER TABLE rulesets
    DROP CONSTRAINT rulesets_podium_check,
    ADD CONSTRAINT rulesets_podium_check
        CHECK (podium IN ('top_divisions', 'final_stage', 'top_group', 'all_stages', 'teams', 'recorded', 'none')),
    DROP CONSTRAINT rulesets_tiebreak_2p_check,
    ADD CONSTRAINT rulesets_tiebreak_2p_check CHECK (tiebreak_2p IN ('', 'duelPositionsComparison', 'winnerScore',
        'duelPositionsComparison, winnerScore', 'winnerScore, duelPositionsComparison',
        'wins, winsAmongLevel, fewerTimeouts, cultureAmongLevel')),
    DROP CONSTRAINT rulesets_tiebreak_3p_plus_check,
    ADD CONSTRAINT rulesets_tiebreak_3p_plus_check
        CHECK (tiebreak_3p_plus IN ('', 'winnerScore', 'wins, winsAmongLevel, fewerTimeouts, cultureAmongLevel'));
ALTER TABLE tournament_derived_podiums
    DROP CONSTRAINT tournament_derived_podiums_source_check,
    ADD CONSTRAINT tournament_derived_podiums_source_check
        CHECK (source IN ('final', 'knockout', 'top_group', 'all_stages', 'teams', 'edition'));
ALTER TABLE series DROP COLUMN podium_source;

-- +goose Down
ALTER TABLE series ADD COLUMN podium_source text CONSTRAINT series_podium_source_check
    CHECK (podium_source IN ('top_divisions', 'final_stage', 'top_group', 'all_stages', 'recorded', 'none'));
GRANT UPDATE (podium_source) ON series TO ratings_admin;
DELETE FROM tournament_derived_podiums WHERE source = 'teams';
ALTER TABLE tournament_derived_podiums
    DROP CONSTRAINT tournament_derived_podiums_source_check,
    ADD CONSTRAINT tournament_derived_podiums_source_check
        CHECK (source IN ('final', 'knockout', 'top_group', 'all_stages', 'edition'));
UPDATE rulesets SET podium = 'none' WHERE podium = 'teams';
UPDATE rulesets SET tiebreak_2p = '', tiebreak_3p_plus = '' WHERE tiebreak_2p LIKE 'wins,%' OR tiebreak_3p_plus LIKE 'wins,%';
UPDATE series s SET podium_source = r.podium FROM rulesets r WHERE r.ruleset_id = s.ruleset_id;
ALTER TABLE rulesets
    DROP CONSTRAINT rulesets_podium_check,
    ADD CONSTRAINT rulesets_podium_check
        CHECK (podium IN ('top_divisions', 'final_stage', 'top_group', 'all_stages', 'recorded', 'none')),
    DROP CONSTRAINT rulesets_tiebreak_2p_check,
    ADD CONSTRAINT rulesets_tiebreak_2p_check CHECK (tiebreak_2p IN ('', 'duelPositionsComparison', 'winnerScore',
        'duelPositionsComparison, winnerScore', 'winnerScore, duelPositionsComparison')),
    DROP CONSTRAINT rulesets_tiebreak_3p_plus_check,
    ADD CONSTRAINT rulesets_tiebreak_3p_plus_check CHECK (tiebreak_3p_plus IN ('', 'winnerScore'));
