-- The names CGE gives a group and a game lose the white space around them, as the sync now reads them: five groups
-- are named with a single space, and one game's CGE name ends with one. The games the sync added before they had a
-- share code (prepared, running or cancelled) are removed: the sync now loads a game once it has its code, which
-- is how it tells the game, and would otherwise add each beside its unfinished copy.

-- +goose Up
UPDATE groups SET name = btrim(name, E' \t\n\r') WHERE name <> btrim(name, E' \t\n\r');
UPDATE games SET cge_name = btrim(cge_name, E' \t\n\r') WHERE cge_name <> btrim(cge_name, E' \t\n\r');
UPDATE games SET state = 'removed', cge_name = NULL
WHERE source_file = 'cge-api' AND share_code IS NULL AND state IN ('prepared', 'running', 'never_played');

-- +goose Down
-- irreversible: the white space taken off is not kept, and a removed game's state before is not recorded.
