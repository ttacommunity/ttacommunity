-- Whether the Hall of Fame shows a group's tournaments as one panel; off until admin turns it on.
-- +goose Up
ALTER TABLE series ADD COLUMN hall_panel boolean NOT NULL DEFAULT false;
GRANT UPDATE (hall_panel) ON series TO ratings_admin;

-- +goose Down
ALTER TABLE series DROP COLUMN hall_panel;
