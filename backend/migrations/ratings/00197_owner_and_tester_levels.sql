-- Two more levels: owner above admin, and tester below organiser. An owner logs any game's cards as an admin does.
-- +goose Up
ALTER TABLE admins DROP CONSTRAINT admins_role_check;
ALTER TABLE admins ADD CONSTRAINT admins_role_check CHECK (role IN ('owner', 'admin', 'organiser', 'tester'));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION card_admin(session bytea, at timestamptz) RETURNS bigint
    LANGUAGE sql STABLE
    SET search_path TO public, pg_temp
    AS $$
    SELECT l.account_id
    FROM player_sessions s JOIN logins l USING (login_id)
    JOIN logins d ON d.account_id = l.account_id AND d.provider = 'discord'
    JOIN admins a ON a.discord_id = d.subject AND a.role IN ('owner', 'admin')
    WHERE s.token_hash = session AND s.expires_at > at
$$;
-- +goose StatementEnd

-- +goose Down
-- The old levels hold an owner as an admin; a tester had no level.
UPDATE admins SET role = 'admin' WHERE role = 'owner';
DELETE FROM admins WHERE role = 'tester';
ALTER TABLE admins DROP CONSTRAINT admins_role_check;
ALTER TABLE admins ADD CONSTRAINT admins_role_check CHECK (role IN ('admin', 'organiser'));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION card_admin(session bytea, at timestamptz) RETURNS bigint
    LANGUAGE sql STABLE
    SET search_path TO public, pg_temp
    AS $$
    SELECT l.account_id
    FROM player_sessions s JOIN logins l USING (login_id)
    JOIN logins d ON d.account_id = l.account_id AND d.provider = 'discord'
    JOIN admins a ON a.discord_id = d.subject AND a.role = 'admin'
    WHERE s.token_hash = session AND s.expires_at > at
$$;
-- +goose StatementEnd
