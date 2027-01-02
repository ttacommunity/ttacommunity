-- How a player hears of their blitz games, apart from TTA Pulse's: by email and Discord message when they choose
-- (Discord from their Pulse choice), and on their devices until they turn it off. An email's unsubscribe link
-- carries the account's token, which turns its blitz emails off and nothing more.
-- +goose Up
ALTER TABLE accounts
    ADD COLUMN blitz_email boolean NOT NULL DEFAULT false,
    ADD COLUMN blitz_discord boolean NOT NULL DEFAULT false,
    ADD COLUMN blitz_push boolean NOT NULL DEFAULT true,
    ADD COLUMN unsubscribe_token uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE;

UPDATE accounts a SET blitz_discord = true
FROM pulse_preferences p WHERE p.member_id = a.member_id AND p.notify_discord;

-- blitz_unsubscribe turns off the blitz emails of the account whose unsubscribe token is token, and reports whether
-- one has it.
-- +goose StatementBegin
CREATE FUNCTION blitz_unsubscribe(token uuid) RETURNS boolean
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    WITH off AS (UPDATE accounts SET blitz_email = false WHERE unsubscribe_token = token RETURNING 1)
    SELECT EXISTS (SELECT FROM off)
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION blitz_unsubscribe(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION blitz_unsubscribe(uuid) TO ratings_player;

-- +goose Down
DROP FUNCTION blitz_unsubscribe(uuid);
ALTER TABLE accounts
    DROP COLUMN unsubscribe_token,
    DROP COLUMN blitz_push,
    DROP COLUMN blitz_discord,
    DROP COLUMN blitz_email;
