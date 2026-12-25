-- A news item's link text: the words its link shows, or none to show the link itself.
-- +goose Up
ALTER TABLE news ADD COLUMN link_text text
    CONSTRAINT news_link_text_check CHECK (link_text IS NULL OR (link_text = btrim(link_text) AND length(link_text) BETWEEN 1 AND 100 AND link IS NOT NULL));

-- +goose Down
ALTER TABLE news DROP COLUMN link_text;
