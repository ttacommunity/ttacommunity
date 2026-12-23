-- The sync links by ids: a game by its share code, and a group by CGE's own name for it until CGE's API gives
-- groups an id. A group keeps our name for it and gains CGE's (cge_name), at first its name, which the sync
-- corrects from the games it links by share code. The names CGE gives a group and a game lose the white space
-- around them, as the sync now reads them: five groups are named with a single space, and one game's CGE name ends
-- with one. The games the sync added before they had a share code (prepared, running or cancelled) are removed:
-- the sync now loads a game once it has its code, and would otherwise add each beside its unfinished copy.

-- +goose Up
UPDATE groups SET name = btrim(name, E' \t\n\r') WHERE name <> btrim(name, E' \t\n\r');
UPDATE games SET cge_name = btrim(cge_name, E' \t\n\r') WHERE cge_name <> btrim(cge_name, E' \t\n\r');
UPDATE games SET state = 'removed', cge_name = NULL
WHERE source_file = 'cge-api' AND share_code IS NULL AND state IN ('prepared', 'running', 'never_played');
ALTER TABLE groups ADD COLUMN cge_name text;
UPDATE groups SET cge_name = name WHERE cge_tournament IS NOT NULL;
CREATE INDEX groups_cge_name ON groups (cge_tournament, cge_stage_number, cge_name);

-- +goose Down
-- The white space taken off is not kept, and a removed game's state before is not recorded: both stay.
DROP INDEX groups_cge_name;
ALTER TABLE groups DROP COLUMN cge_name;
