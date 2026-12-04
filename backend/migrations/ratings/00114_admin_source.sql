-- How each admin row came to be: 'list' for a person added in admin or by the load job, whom the row lets in
-- where no Discord server's roles do, and 'role' for a person a Discord server role lets in, recorded so the
-- audit log can name them. A 'role' row lets nobody in.
-- +goose Up
ALTER TABLE admins ADD COLUMN source text NOT NULL DEFAULT 'list' CHECK (source IN ('list', 'role'));

-- +goose Down
-- Without the column every row would let its person in.
DELETE FROM admins WHERE source = 'role';
ALTER TABLE admins DROP COLUMN source;
