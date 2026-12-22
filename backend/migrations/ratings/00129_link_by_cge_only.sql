-- Accounts link to their player by CGE sign-in only: a first sign-in with CGE joins the account its member is
-- already linked to when that has no CGE login, and requests to be linked, their notice and their history go.

-- +goose Up
-- +goose StatementBegin
-- cge_sign_in_account is the account, locked, that the member named by the CGE login cge_login is linked to, if it
-- has no CGE login yet; else NULL.
CREATE FUNCTION cge_sign_in_account(cge_login text) RETURNS bigint
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    acc bigint;
BEGIN
    SELECT a.account_id INTO acc FROM accounts a
    WHERE a.member_id = named_member(cge_login)
      AND NOT EXISTS (SELECT FROM logins l WHERE l.account_id = a.account_id AND l.provider = 'cge')
    FOR UPDATE;
    RETURN acc;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cge_sign_in_account(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cge_sign_in_account(text) TO ratings_player;

DELETE FROM notification_outbox WHERE kind = 'link_request';
ALTER TABLE notification_outbox
    DROP CONSTRAINT notification_outbox_check,
    DROP CONSTRAINT notification_outbox_kind_check,
    DROP COLUMN request_id,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'blitz_report', 'blitz_flag',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced')),
    ADD CONSTRAINT notification_outbox_check CHECK ((kind = 'sign_up') = (account_id IS NOT NULL)
        AND (kind IN ('blitz_report', 'blitz_flag', 'blitz_thread', 'blitz_deadline')) = (match_id IS NOT NULL)
        AND (kind IN ('feed_failed', 'feed_recovered')) = (feed_id IS NOT NULL) AND (kind = 'rss_item') = (rss_item_id IS NOT NULL));
UPDATE notification_endpoints SET events = array_remove(events, 'link_request') WHERE 'link_request' = ANY(events);
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'blitz_report', 'blitz_flag', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);
-- link_own_by_cge links the session's account by its CGE login and gives the linked member their player, making one when they have none.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION link_own_by_cge(session bytea, asked boolean, was text, at timestamptz) RETURNS text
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
        PERFORM member_player(held);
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
        PERFORM member_player(held);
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
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', 'account.link.cge', acc::text, jsonb_build_object('member', mem));
    PERFORM member_player(mem);
    RETURN 'linked';
END
$$;
-- +goose StatementEnd
DROP TABLE link_requests;

-- A member already linked to an account that signs in with CGE gets their player.
SELECT member_player(m.member_id) FROM members m
WHERE m.player_id IS NULL AND EXISTS (SELECT FROM accounts a JOIN logins l USING (account_id) WHERE a.member_id = m.member_id AND l.provider = 'cge');

-- +goose Down
CREATE TABLE link_requests (
    request_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tta_name text NOT NULL CHECK (tta_name <> '' AND char_length(tta_name) <= 100),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'refused')),
    reason text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 500),
    requested_at timestamptz NOT NULL,
    decided_at timestamptz,
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    CHECK ((status = 'pending') = (decided_at IS NULL))
);
CREATE UNIQUE INDEX link_requests_one_pending ON link_requests (account_id) WHERE status = 'pending';
CREATE INDEX link_requests_account ON link_requests (account_id, request_id);
REVOKE ALL ON link_requests FROM ratings_read;
GRANT SELECT, INSERT, UPDATE ON link_requests TO ratings_player;
GRANT SELECT, UPDATE ON link_requests TO ratings_admin;
GRANT SELECT ON link_requests TO ratings_backup;
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'link_request', 'blitz_report', 'blitz_flag', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);
ALTER TABLE notification_outbox
    DROP CONSTRAINT notification_outbox_check,
    DROP CONSTRAINT notification_outbox_kind_check,
    ADD COLUMN request_id bigint REFERENCES link_requests ON DELETE CASCADE,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'link_request', 'blitz_report', 'blitz_flag',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced')),
    ADD CONSTRAINT notification_outbox_check CHECK ((kind = 'sign_up') = (account_id IS NOT NULL)
        AND (kind = 'link_request') = (request_id IS NOT NULL)
        AND (kind IN ('blitz_report', 'blitz_flag', 'blitz_thread', 'blitz_deadline')) = (match_id IS NOT NULL)
        AND (kind IN ('feed_failed', 'feed_recovered')) = (feed_id IS NOT NULL) AND (kind = 'rss_item') = (rss_item_id IS NOT NULL));
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION link_own_by_cge(session bytea, asked boolean, was text, at timestamptz) RETURNS text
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

DROP FUNCTION cge_sign_in_account(text);
