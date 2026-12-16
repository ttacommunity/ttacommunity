-- A CGE account as a way in: a login keyed by CGE's id for the player (32 lowercase hexadecimal characters), named
-- by the player's CGE login, which CGE vouches for. It links the account to the member of that name at once,
-- adding the member when there is none. Deleting an account now clears its member's email always, whoever
-- recorded it.
-- +goose Up
ALTER TABLE logins
    DROP CONSTRAINT logins_provider_check,
    ADD CONSTRAINT logins_provider_check CHECK (provider IN ('discord', 'email', 'microsoft', 'google', 'cge')),
    ADD CONSTRAINT logins_cge_check CHECK (provider <> 'cge' OR (subject ~ '^[0-9a-f]{32}$' AND char_length(username) <= 100));
ALTER TABLE accounts
    DROP CONSTRAINT accounts_linked_how_check,
    ADD CONSTRAINT accounts_linked_how_check CHECK (linked_how IN ('match', 'approved', 'cge'));

-- link_own_by_cge links the account of a session to the member its CGE login names, and says how that went:
-- 'linked' (now, or to that member before, a link CGE proves from then on), 'other-member' (the account is
-- another member's), 'name-linked' (the member is another account's), 'unlinked' (an admin unlinked the
-- account, and the player did not ask), or 'none' (no session, or no CGE login). asked is whether the player
-- connected the CGE account just now; was the login this CGE account signed in with last time, or empty. A member
-- CGE proved, still named by that last login, takes a changed login as its name unless another member holds it.
-- +goose StatementBegin
CREATE FUNCTION link_own_by_cge(session bytea, asked boolean, was text, at timestamptz) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    acc bigint;
    held bigint;
    auto boolean;
    cge_login text;
    mem bigint;
    renamed boolean;
BEGIN
    SELECT a.account_id, a.member_id, a.auto_link, c.username,
           a.linked_how = 'cge' AND was <> '' AND lower(m.tta_name) = lower(was) AND lower(was) <> lower(c.username)
    INTO acc, held, auto, cge_login, renamed
    FROM player_sessions s JOIN logins l USING (login_id) JOIN accounts a USING (account_id)
    JOIN logins c ON c.account_id = a.account_id AND c.provider = 'cge'
    LEFT JOIN members m ON m.member_id = a.member_id
    WHERE s.token_hash = session AND s.expires_at > at
    FOR UPDATE OF a;
    IF NOT FOUND THEN
        RETURN 'none';
    END IF;
    mem := named_member(cge_login);
    IF renamed AND mem IS NULL THEN
        UPDATE members SET tta_name = cge_login WHERE member_id = held;
        INSERT INTO admin_audit (at, discord_id, action, target, detail)
        VALUES (at, '', 'member.rename.cge', held::text, jsonb_build_object('account', acc));
        RETURN 'linked';
    ELSIF renamed THEN
        INSERT INTO admin_audit (at, discord_id, action, target, detail)
        VALUES (at, '', 'member.rename.cge.refused', held::text, jsonb_build_object('account', acc, 'holder', mem));
    END IF;
    IF held IS DISTINCT FROM mem AND held IS NOT NULL THEN
        RETURN 'other-member';
    END IF;
    IF held IS NOT NULL THEN
        UPDATE accounts SET linked_how = 'cge', linked_at = at WHERE account_id = acc AND linked_how <> 'cge';
        IF FOUND THEN
            INSERT INTO admin_audit (at, discord_id, action, target, detail)
            VALUES (at, '', 'account.link.cge', acc::text, jsonb_build_object('member', mem));
        END IF;
        RETURN 'linked';
    END IF;
    IF NOT (asked OR auto) THEN
        RETURN 'unlinked';
    END IF;
    IF mem IS NULL THEN
        INSERT INTO members (tta_name, cge_user, player_id)
        SELECT coalesce(a.name, p.name, cge_login), a.cge_user, p.player_id
        FROM (SELECT 1) x
        LEFT JOIN LATERAL (SELECT player_id, name FROM players WHERE lower(name) = lower(cge_login) ORDER BY player_id LIMIT 1) p ON true
        LEFT JOIN LATERAL (SELECT cge_user, name FROM player_accounts WHERE lower(name) = lower(cge_login) AND NOT deleted
                           ORDER BY cge_user LIMIT 1) a ON true
        RETURNING member_id INTO mem;
    ELSIF EXISTS (SELECT FROM accounts o WHERE o.member_id = mem) THEN
        RETURN 'name-linked';
    END IF;
    UPDATE accounts SET member_id = mem, linked_how = 'cge', linked_at = at, auto_link = true WHERE account_id = acc;
    UPDATE link_requests SET status = 'approved', decided_at = at WHERE account_id = acc AND status = 'pending';
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', 'account.link.cge', acc::text, jsonb_build_object('member', mem));
    RETURN 'linked';
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION link_own_by_cge(bytea, boolean, text, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION link_own_by_cge(bytea, boolean, text, timestamptz) TO ratings_player;

-- delete_own_account deletes the account of a session, with its ways in, sessions and emailed links, and clears
-- its member's Discord name, email, country and zone. It answers whether there was such a session.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_own_account(session bytea, at timestamptz) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    account bigint;
    member bigint;
BEGIN
    SELECT a.account_id, a.member_id INTO account, member
    FROM player_sessions s JOIN logins l USING (login_id) JOIN accounts a USING (account_id)
    WHERE s.token_hash = session AND s.expires_at > at
    FOR UPDATE OF a;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    UPDATE members SET discord_name = '', email = '', country_code = NULL, zone = 'Unknown' WHERE member_id = member;
    DELETE FROM email_links WHERE account_id = account
       OR address IN (SELECT subject FROM logins WHERE account_id = account AND provider = 'email');
    DELETE FROM accounts WHERE account_id = account;
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', 'account.delete-own', account::text, CASE WHEN member IS NULL THEN '{}' ELSE jsonb_build_object('member', member) END);
    RETURN true;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_own_account(session bytea, at timestamptz) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    account bigint;
    member bigint;
BEGIN
    SELECT a.account_id, a.member_id INTO account, member
    FROM player_sessions s JOIN logins l USING (login_id) JOIN accounts a USING (account_id)
    WHERE s.token_hash = session AND s.expires_at > at
    FOR UPDATE OF a;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    UPDATE members SET discord_name = '', country_code = NULL, zone = 'Unknown',
        email = CASE WHEN lower(btrim(email)) IN (SELECT CASE provider WHEN 'email' THEN subject ELSE email END FROM logins
                                                  WHERE account_id = account AND provider IN ('email', 'microsoft', 'google'))
                     THEN '' ELSE email END
    WHERE member_id = member;
    DELETE FROM email_links WHERE account_id = account
       OR address IN (SELECT subject FROM logins WHERE account_id = account AND provider = 'email');
    DELETE FROM accounts WHERE account_id = account;
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', 'account.delete-own', account::text, CASE WHEN member IS NULL THEN '{}' ELSE jsonb_build_object('member', member) END);
    RETURN true;
END
$$;
-- +goose StatementEnd
DROP FUNCTION link_own_by_cge(bytea, boolean, text, timestamptz);
UPDATE accounts SET linked_how = 'approved' WHERE linked_how = 'cge';
DELETE FROM logins WHERE provider = 'cge';
DELETE FROM accounts a WHERE NOT EXISTS (SELECT FROM logins l WHERE l.account_id = a.account_id);
ALTER TABLE accounts
    DROP CONSTRAINT accounts_linked_how_check,
    ADD CONSTRAINT accounts_linked_how_check CHECK (linked_how IN ('match', 'approved'));
ALTER TABLE logins
    DROP CONSTRAINT logins_cge_check,
    DROP CONSTRAINT logins_provider_check,
    ADD CONSTRAINT logins_provider_check CHECK (provider IN ('discord', 'email', 'microsoft', 'google'));
