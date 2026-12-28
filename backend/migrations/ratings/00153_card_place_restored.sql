-- A new tournament's or group's card goes to the bottom of its list only when it comes with no place, so restoring
-- a backup or an export keeps the order admin set.
-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION series_card_to_bottom() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF (TG_OP = 'INSERT' AND NEW.card_place = 0) OR (TG_OP = 'UPDATE' AND NEW.parent_id IS DISTINCT FROM OLD.parent_id) THEN
        NEW.card_place := coalesce((SELECT max(card_place) FROM series
            WHERE parent_id IS NOT DISTINCT FROM NEW.parent_id AND series_id <> NEW.series_id), 0) + 1;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION series_card_to_bottom() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' OR NEW.parent_id IS DISTINCT FROM OLD.parent_id THEN
        NEW.card_place := coalesce((SELECT max(card_place) FROM series
            WHERE parent_id IS NOT DISTINCT FROM NEW.parent_id AND series_id <> NEW.series_id), 0) + 1;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
