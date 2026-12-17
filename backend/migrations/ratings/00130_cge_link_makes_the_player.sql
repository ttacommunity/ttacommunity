-- Linking an account by CGE makes its member's player when none exists, so a player is anyone with a recorded game or a
-- CGE link; Pulse's partners and queue only look one up.

-- +goose Up
-- link_own_by_cge links the session's account by its CGE login, as before, and gives the linked member their player.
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

-- A member already linked to an account that signs in with CGE gets their player.
SELECT member_player(m.member_id) FROM members m
WHERE m.player_id IS NULL AND EXISTS (SELECT FROM accounts a JOIN logins l USING (account_id) WHERE a.member_id = m.member_id AND l.provider = 'cge');

-- pulse_resolve_partners turns the partners a member names into players: the player of that name, else the player of a member of that name; it makes none.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_resolve_partners(my_member bigint, req_partners text[])
 RETURNS TABLE(refusal text, pids bigint[])
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    raw_name text;
    wanted text;
    pid bigint;
    my_player bigint := pulse_player_of(my_member);
    my_name text := (SELECT tta_name FROM members WHERE member_id = my_member);
    found bigint[] := ARRAY[]::bigint[];
BEGIN
    IF req_partners IS NULL OR cardinality(req_partners) = 0 THEN
        RETURN QUERY SELECT NULL::text, found;
        RETURN;
    END IF;
    IF cardinality(req_partners) > 6 THEN
        RETURN QUERY SELECT 'too-many-partners'::text, NULL::bigint[];
        RETURN;
    END IF;
    FOREACH raw_name IN ARRAY req_partners LOOP
        wanted := trim(coalesce(raw_name, ''));
        IF lower(wanted) = lower(my_name) THEN
            RETURN QUERY SELECT 'self-partner'::text, NULL::bigint[];
            RETURN;
        END IF;
        pid := (SELECT p.player_id FROM players p WHERE lower(p.name) = lower(wanted) ORDER BY p.player_id LIMIT 1);
        IF pid IS NULL THEN
            pid := (SELECT m.player_id FROM members m WHERE lower(m.tta_name) = lower(wanted) AND NOT m.banned ORDER BY m.member_id LIMIT 1);
        END IF;
        IF pid IS NULL OR wanted = '' THEN
            RETURN QUERY SELECT 'unknown-partner:' || wanted, NULL::bigint[];
            RETURN;
        END IF;
        IF pid = my_player THEN
            RETURN QUERY SELECT 'self-partner'::text, NULL::bigint[];
            RETURN;
        END IF;
        IF pid = ANY (found) THEN
            RETURN QUERY SELECT 'twice-partner:' || wanted, NULL::bigint[];
            RETURN;
        END IF;
        found := array_append(found, pid);
    END LOOP;
    RETURN QUERY SELECT NULL::text, found;
END
$function$;
-- +goose StatementEnd

-- pulse_join_queue_tiered queues the session's member, as before, and refuses one with no player ('no-player').
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_join_queue_tiered(session bytea, at timestamp with time zone, req_modes text[], req_fallback text[], req_partners text[], req_auto_requeue boolean DEFAULT false)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    resolved record;
    next_start timestamptz := pulse_next_slot_start(at);
    phase text := pulse_slot_phase(at, next_start);
    sid bigint;
    slot_state text;
    season_id_val bigint;
    season_starts_at timestamptz;
    season_ends_at timestamptz;
    pref text[] := coalesce(req_modes, ARRAY[]::text[]);
    fb text[] := coalesce(req_fallback, ARRAY[]::text[]);
    all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF pulse_player_of(mp.member_id) IS NULL THEN
        RETURN 'no-player';
    END IF;
    IF phase = 'launching' THEN
        RETURN 'slot-locked';
    END IF;
    IF cardinality(all_modes) = 0 OR NOT (all_modes <@ ARRAY['1v1', '3p', '4p', '2v2_fixed', '2v2_random']) THEN
        RETURN 'bad-modes';
    END IF;
    IF (SELECT count(DISTINCT x) FROM unnest(all_modes) AS x) <> cardinality(all_modes) THEN
        RETURN 'bad-modes';
    END IF;

    IF '2v2_fixed' = ANY(all_modes) AND coalesce(cardinality(req_partners), 0) = 0 THEN
        RETURN 'fixed-needs-partner';
    ELSIF NOT ('2v2_fixed' = ANY(all_modes)) AND coalesce(cardinality(req_partners), 0) > 0 THEN
        RETURN 'partner-needs-fixed';
    END IF;
    SELECT * INTO resolved FROM pulse_resolve_partners(mp.member_id, req_partners);
    IF resolved.refusal IS NOT NULL THEN
        RETURN resolved.refusal;
    END IF;

    SELECT ps.season_id, ps.starts_at, ps.ends_at
    INTO season_id_val, season_starts_at, season_ends_at
    FROM pulse_seasons ps
    WHERE ps.starts_at <= next_start AND ps.ends_at > next_start
    ORDER BY ps.starts_at DESC
    LIMIT 1;
    IF NOT FOUND THEN
        RETURN 'no-season';
    END IF;

    IF (season_ends_at - season_starts_at) > interval '14 days'
       AND next_start >= season_ends_at - interval '14 days' THEN
        IF NOT EXISTS (
            SELECT 1
            FROM pulse_matches pm
            JOIN pulse_match_players pmp ON pmp.match_id = pm.match_id
            WHERE pm.season_id = season_id_val
              AND pm.state = 'finished'
              AND pmp.player_id = mp.player_id
        ) THEN
            RETURN 'season-closing';
        END IF;
    END IF;

    INSERT INTO pulse_slots (season_id, starts_at, state)
    VALUES (season_id_val, next_start, phase)
    ON CONFLICT (starts_at) DO UPDATE
        SET state = CASE WHEN pulse_slots.state IN ('open', 'ready_check') THEN EXCLUDED.state ELSE pulse_slots.state END
    RETURNING slot_id, state INTO sid, slot_state;
    IF slot_state NOT IN ('open', 'ready_check') THEN
        RETURN 'slot-locked';
    END IF;

    INSERT INTO pulse_queue_entries (slot_id, member_id, modes, fallback_modes, partner_player_ids, joined_at, auto_requeue)
    VALUES (sid, mp.member_id, pref, fb, resolved.pids, at, coalesce(req_auto_requeue, false))
    ON CONFLICT (slot_id, member_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_player_ids = EXCLUDED.partner_player_ids,
        auto_requeue = EXCLUDED.auto_requeue;

    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- +goose Down
-- The players made for members stay: they are players now.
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
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', 'account.link.cge', acc::text, jsonb_build_object('member', mem));
    RETURN 'linked';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_resolve_partners(my_member bigint, req_partners text[])
 RETURNS TABLE(refusal text, pids bigint[])
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    raw_name text;
    wanted text;
    pid bigint;
    mid bigint;
    my_player bigint := pulse_player_of(my_member);
    my_name text := (SELECT tta_name FROM members WHERE member_id = my_member);
    found bigint[] := ARRAY[]::bigint[];
BEGIN
    IF req_partners IS NULL OR cardinality(req_partners) = 0 THEN
        RETURN QUERY SELECT NULL::text, found;
        RETURN;
    END IF;
    IF cardinality(req_partners) > 6 THEN
        RETURN QUERY SELECT 'too-many-partners'::text, NULL::bigint[];
        RETURN;
    END IF;
    FOREACH raw_name IN ARRAY req_partners LOOP
        wanted := trim(coalesce(raw_name, ''));
        IF lower(wanted) = lower(my_name) THEN
            RETURN QUERY SELECT 'self-partner'::text, NULL::bigint[];
            RETURN;
        END IF;
        pid := (SELECT p.player_id FROM players p WHERE lower(p.name) = lower(wanted) ORDER BY p.player_id LIMIT 1);
        IF pid IS NULL THEN
            mid := (SELECT m.member_id FROM members m WHERE lower(m.tta_name) = lower(wanted) AND NOT m.banned ORDER BY m.member_id LIMIT 1);
            IF mid IS NOT NULL THEN
                pid := member_player(mid);
            END IF;
        END IF;
        IF pid IS NULL OR wanted = '' THEN
            RETURN QUERY SELECT 'unknown-partner:' || wanted, NULL::bigint[];
            RETURN;
        END IF;
        IF pid = my_player THEN
            RETURN QUERY SELECT 'self-partner'::text, NULL::bigint[];
            RETURN;
        END IF;
        IF pid = ANY (found) THEN
            RETURN QUERY SELECT 'twice-partner:' || wanted, NULL::bigint[];
            RETURN;
        END IF;
        found := array_append(found, pid);
    END LOOP;
    RETURN QUERY SELECT NULL::text, found;
END
$function$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_join_queue_tiered(session bytea, at timestamp with time zone, req_modes text[], req_fallback text[], req_partners text[], req_auto_requeue boolean DEFAULT false)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    resolved record;
    next_start timestamptz := pulse_next_slot_start(at);
    phase text := pulse_slot_phase(at, next_start);
    sid bigint;
    slot_state text;
    season_id_val bigint;
    season_starts_at timestamptz;
    season_ends_at timestamptz;
    pref text[] := coalesce(req_modes, ARRAY[]::text[]);
    fb text[] := coalesce(req_fallback, ARRAY[]::text[]);
    all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF phase = 'launching' THEN
        RETURN 'slot-locked';
    END IF;
    IF cardinality(all_modes) = 0 OR NOT (all_modes <@ ARRAY['1v1', '3p', '4p', '2v2_fixed', '2v2_random']) THEN
        RETURN 'bad-modes';
    END IF;
    IF (SELECT count(DISTINCT x) FROM unnest(all_modes) AS x) <> cardinality(all_modes) THEN
        RETURN 'bad-modes';
    END IF;

    IF '2v2_fixed' = ANY(all_modes) AND coalesce(cardinality(req_partners), 0) = 0 THEN
        RETURN 'fixed-needs-partner';
    ELSIF NOT ('2v2_fixed' = ANY(all_modes)) AND coalesce(cardinality(req_partners), 0) > 0 THEN
        RETURN 'partner-needs-fixed';
    END IF;
    SELECT * INTO resolved FROM pulse_resolve_partners(mp.member_id, req_partners);
    IF resolved.refusal IS NOT NULL THEN
        RETURN resolved.refusal;
    END IF;

    SELECT ps.season_id, ps.starts_at, ps.ends_at
    INTO season_id_val, season_starts_at, season_ends_at
    FROM pulse_seasons ps
    WHERE ps.starts_at <= next_start AND ps.ends_at > next_start
    ORDER BY ps.starts_at DESC
    LIMIT 1;
    IF NOT FOUND THEN
        RETURN 'no-season';
    END IF;

    IF (season_ends_at - season_starts_at) > interval '14 days'
       AND next_start >= season_ends_at - interval '14 days' THEN
        IF NOT EXISTS (
            SELECT 1
            FROM pulse_matches pm
            JOIN pulse_match_players pmp ON pmp.match_id = pm.match_id
            WHERE pm.season_id = season_id_val
              AND pm.state = 'finished'
              AND pmp.player_id = mp.player_id
        ) THEN
            RETURN 'season-closing';
        END IF;
    END IF;

    INSERT INTO pulse_slots (season_id, starts_at, state)
    VALUES (season_id_val, next_start, phase)
    ON CONFLICT (starts_at) DO UPDATE
        SET state = CASE WHEN pulse_slots.state IN ('open', 'ready_check') THEN EXCLUDED.state ELSE pulse_slots.state END
    RETURNING slot_id, state INTO sid, slot_state;
    IF slot_state NOT IN ('open', 'ready_check') THEN
        RETURN 'slot-locked';
    END IF;

    INSERT INTO pulse_queue_entries (slot_id, member_id, modes, fallback_modes, partner_player_ids, joined_at, auto_requeue)
    VALUES (sid, mp.member_id, pref, fb, resolved.pids, at, coalesce(req_auto_requeue, false))
    ON CONFLICT (slot_id, member_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_player_ids = EXCLUDED.partner_player_ids,
        auto_requeue = EXCLUDED.auto_requeue;

    RETURN 'ok';
END
$function$;
-- +goose StatementEnd
