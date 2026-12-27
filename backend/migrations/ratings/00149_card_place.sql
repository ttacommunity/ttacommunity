-- Admin orders the cards of each list by hand: All tournaments (the top level) and each group's page. A tournament
-- or group's card_place is its place among the others with its parent; it starts by name, as the site showed
-- them, and a new one, or one moved into another group, goes to the bottom of its list. set_card_order writes the
-- order of a list's cards.
-- +goose Up
ALTER TABLE series ADD COLUMN card_place integer NOT NULL DEFAULT 0;
UPDATE series s SET card_place = o.place
FROM (SELECT series_id, row_number() OVER (PARTITION BY parent_id ORDER BY name COLLATE "und-x-icu", slug) AS place FROM series) o
WHERE o.series_id = s.series_id;

-- +goose StatementBegin
CREATE FUNCTION series_card_to_bottom() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' OR NEW.parent_id IS DISTINCT FROM OLD.parent_id THEN
        NEW.card_place := coalesce((SELECT max(card_place) FROM series
            WHERE parent_id IS NOT DISTINCT FROM NEW.parent_id AND series_id <> NEW.series_id), 0) + 1;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER series_card_to_bottom BEFORE INSERT OR UPDATE OF parent_id ON series
    FOR EACH ROW EXECUTE FUNCTION series_card_to_bottom();

-- set_card_order puts the cards slugs, under the group parent ('' for the top level), in that order among the places
-- they hold, so a card the list does not show keeps its own: 'ok', or 'no-group' when parent is no group, or
-- 'not-in-list' when a slug is not directly under parent, or comes twice.
-- +goose StatementBegin
CREATE FUNCTION set_card_order(parent text, slugs text[]) RETURNS text LANGUAGE plpgsql
SET search_path TO 'public', 'pg_temp' AS $$
DECLARE
    pid bigint;
BEGIN
    IF parent <> '' THEN
        SELECT series_id INTO pid FROM series WHERE slug = parent AND is_group;
        IF pid IS NULL THEN
            RETURN 'no-group';
        END IF;
    END IF;
    PERFORM 1 FROM series WHERE parent_id IS NOT DISTINCT FROM pid ORDER BY series_id FOR UPDATE;
    IF cardinality(slugs) <> (SELECT count(DISTINCT s.series_id) FROM series s
                              WHERE s.slug = ANY(slugs) AND s.parent_id IS NOT DISTINCT FROM pid) THEN
        RETURN 'not-in-list';
    END IF;
    WITH given AS (SELECT s.series_id, o.n FROM unnest(slugs) WITH ORDINALITY AS o(slug, n) JOIN series s USING (slug)),
    slots AS (SELECT card_place, row_number() OVER (ORDER BY card_place, series_id) AS n
              FROM series WHERE series_id IN (SELECT series_id FROM given))
    UPDATE series SET card_place = slots.card_place
    FROM given JOIN slots USING (n) WHERE series.series_id = given.series_id;
    RETURN 'ok';
END $$;
-- +goose StatementEnd
GRANT UPDATE (card_place) ON series TO ratings_admin;
GRANT EXECUTE ON FUNCTION set_card_order(text, text[]) TO ratings_admin;

-- +goose Down
REVOKE UPDATE (card_place) ON series FROM ratings_admin;
DROP FUNCTION set_card_order(text, text[]);
DROP TRIGGER series_card_to_bottom ON series;
DROP FUNCTION series_card_to_bottom();
ALTER TABLE series DROP COLUMN card_place;
