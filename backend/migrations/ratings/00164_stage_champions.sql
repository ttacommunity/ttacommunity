-- A stage's champion as its organisers recorded it, which a run names over the one its games give, in a series that
-- keeps a champion a stage. champion_date is the day it was decided, for a stage whose games are not held.
-- +goose Up
ALTER TABLE stages
    ADD COLUMN champion_id bigint REFERENCES players,
    ADD COLUMN champion_date date,
    ADD CONSTRAINT stages_champion_date_check CHECK (champion_date IS NULL OR champion_id IS NOT NULL);

-- +goose Down
ALTER TABLE stages DROP COLUMN champion_date, DROP COLUMN champion_id;
