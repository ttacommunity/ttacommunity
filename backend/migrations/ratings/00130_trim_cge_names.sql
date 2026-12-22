-- The names CGE gives a group and a game lose the white space around them, as the sync now reads them: five groups
-- are named with a single space, and one game's CGE name ends with one.

-- +goose Up
UPDATE groups SET name = btrim(name, E' \t\n\r') WHERE name <> btrim(name, E' \t\n\r');
UPDATE games SET cge_name = btrim(cge_name, E' \t\n\r') WHERE cge_name <> btrim(cge_name, E' \t\n\r');

-- +goose Down
-- irreversible: the white space taken off is not kept; the trimmed names stay.
