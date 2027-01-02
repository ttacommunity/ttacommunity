-- When a stepladder's choosing seed was told it is their turn to choose their opponent, on the bye they choose with.
-- Byes made before this are marked told, so no finished choice is announced.
-- +goose Up
ALTER TABLE blitz_matches ADD COLUMN choice_told_at timestamptz;
UPDATE blitz_matches SET choice_told_at = now() WHERE entry_b IS NULL AND slot IS NOT NULL;

-- +goose Down
ALTER TABLE blitz_matches DROP COLUMN choice_told_at;
