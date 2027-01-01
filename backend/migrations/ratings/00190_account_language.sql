-- The language a player chose for the site, kept on their account so every device they sign in on shows it, and
-- what we send them is written in it. Empty until they choose.
-- +goose Up
ALTER TABLE accounts
    ADD COLUMN language text CHECK (language IN ('en', 'fr', 'zh-Hans'));

-- +goose Down
ALTER TABLE accounts
    DROP COLUMN language;
