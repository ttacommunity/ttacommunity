-- +goose Up
-- The public read login sees no push subscription, no team-name proposal and no seat's CGE login; and a player's
-- personal Pulse data goes when they delete their account.

REVOKE SELECT ON pulse_push_subscriptions FROM ratings_read;
REVOKE SELECT ON pulse_teams FROM ratings_read;
GRANT SELECT (player_a_id, player_b_id, name, rename_locked, created_at, updated_at) ON pulse_teams TO ratings_read;
REVOKE SELECT ON pulse_match_players FROM ratings_read;
GRANT SELECT (match_id, seat, player_id, team, is_fixed_pair, result, standing, score) ON pulse_match_players TO ratings_read;

-- pulse_forget_player removes what Pulse holds about player who that is personal: their push subscriptions,
-- preferences and queue entries, their place in other players' partner lists (a list left empty loses the fixed
-- 2v2 mode, and preferences or an entry left with no mode go), and any team-name proposal of a team of theirs.
-- Their matches, ratings and agreed team names stay.
-- +goose StatementBegin
CREATE FUNCTION pulse_forget_player(who bigint) RETURNS void
    LANGUAGE plpgsql
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    partners bigint[];
BEGIN
    DELETE FROM pulse_push_subscriptions WHERE player_id = who;
    DELETE FROM pulse_queue_entries WHERE player_id = who;
    DELETE FROM pulse_player_preferences WHERE player_id = who;

    partners := ARRAY(SELECT player_id FROM pulse_player_preferences WHERE who = ANY (partner_player_ids) OR partner_player_id = who);
    UPDATE pulse_player_preferences
    SET partner_player_ids = array_remove(partner_player_ids, who),
        partner_player_id = (array_remove(partner_player_ids, who))[1],
        modes = CASE WHEN cardinality(array_remove(partner_player_ids, who)) = 0 THEN array_remove(modes, '2v2_fixed') ELSE modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(partner_player_ids, who)) = 0 THEN array_remove(fallback_modes, '2v2_fixed') ELSE fallback_modes END
    WHERE player_id = ANY (partners);
    DELETE FROM pulse_player_preferences WHERE player_id = ANY (partners) AND cardinality(modes) = 0 AND cardinality(fallback_modes) = 0;

    partners := ARRAY(SELECT q.player_id FROM pulse_queue_entries q JOIN pulse_slots s USING (slot_id)
                      WHERE s.state IN ('open', 'ready_check') AND (who = ANY (q.partner_player_ids) OR q.partner_player_id = who));
    UPDATE pulse_queue_entries q
    SET partner_player_ids = array_remove(q.partner_player_ids, who),
        partner_player_id = (array_remove(q.partner_player_ids, who))[1],
        modes = CASE WHEN cardinality(array_remove(q.partner_player_ids, who)) = 0 THEN array_remove(q.modes, '2v2_fixed') ELSE q.modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(q.partner_player_ids, who)) = 0 THEN array_remove(q.fallback_modes, '2v2_fixed') ELSE q.fallback_modes END
    FROM pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.player_id = ANY (partners);
    DELETE FROM pulse_queue_entries q USING pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.player_id = ANY (partners)
      AND cardinality(q.modes) = 0 AND cardinality(q.fallback_modes) = 0;

    UPDATE pulse_teams SET proposed_name = NULL, proposed_by = NULL, proposed_at = NULL
    WHERE proposed_name IS NOT NULL AND who IN (player_a_id, player_b_id);
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_forget_player(bigint) FROM PUBLIC;

-- delete_own_account deletes the account of a session, with its ways in, sessions and emailed links, clears its
-- member's Discord name, email, country and zone, and forgets its player in Pulse. It answers whether there was
-- such a session.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_own_account(session bytea, at timestamptz) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    account bigint;
    member bigint;
    player bigint;
BEGIN
    SELECT a.account_id, a.member_id INTO account, member
    FROM player_sessions s JOIN logins l USING (login_id) JOIN accounts a USING (account_id)
    WHERE s.token_hash = session AND s.expires_at > at
    FOR UPDATE OF a;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    UPDATE members SET discord_name = '', email = '', country_code = NULL, zone = 'Unknown' WHERE member_id = member
    RETURNING player_id INTO player;
    IF player IS NOT NULL THEN
        PERFORM pulse_forget_player(player);
    END IF;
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
DROP FUNCTION pulse_forget_player(bigint);
REVOKE SELECT (match_id, seat, player_id, team, is_fixed_pair, result, standing, score) ON pulse_match_players FROM ratings_read;
GRANT SELECT ON pulse_match_players TO ratings_read;
REVOKE SELECT (player_a_id, player_b_id, name, rename_locked, created_at, updated_at) ON pulse_teams FROM ratings_read;
GRANT SELECT ON pulse_teams TO ratings_read;
GRANT SELECT ON pulse_push_subscriptions TO ratings_read;
