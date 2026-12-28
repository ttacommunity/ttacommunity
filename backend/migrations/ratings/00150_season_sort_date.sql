-- Admin can give a season a sort date, which places it among its tournament's seasons instead of its first game's
-- date: for a play-off or an edition played out of step. Null keeps the first game's date.
-- +goose Up
ALTER TABLE tournaments ADD COLUMN sort_date date;
GRANT UPDATE (sort_date) ON tournaments TO ratings_admin;

-- +goose Down
REVOKE UPDATE (sort_date) ON tournaments FROM ratings_admin;
ALTER TABLE tournaments DROP COLUMN sort_date;
