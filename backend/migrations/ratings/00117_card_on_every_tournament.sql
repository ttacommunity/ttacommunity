-- Whether a tournament or group has a card on Every Tournament: off by default, on for those whose card admin has
-- written by now.
-- +goose Up
ALTER TABLE series ADD COLUMN card_shown boolean NOT NULL DEFAULT false;
UPDATE series SET card_shown = true WHERE slug IN (SELECT tournament FROM tournament_cards);
GRANT UPDATE (card_shown) ON series TO ratings_admin;

-- +goose Down
ALTER TABLE series DROP COLUMN card_shown;
