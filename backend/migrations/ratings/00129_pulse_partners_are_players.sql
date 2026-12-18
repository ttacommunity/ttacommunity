-- A fixed 2v2 partner is a rated player, not only a member who has signed in: partner lists hold players, and a
-- refused partner says what is wrong.

-- +goose Up
-- pulse_player_of is a member's player: the one linked to them, else the player of their TTA username; NULL for neither. It reads only.
-- +goose StatementBegin
CREATE FUNCTION pulse_player_of(member bigint) RETURNS bigint
    LANGUAGE sql STABLE
    SET search_path TO 'public', 'pg_temp'
    AS $function$
    SELECT coalesce(m.player_id, (SELECT p.player_id FROM players p WHERE lower(p.name) = lower(m.tta_name) ORDER BY p.player_id LIMIT 1))
    FROM members m WHERE m.member_id = member
$function$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION pulse_player_of(bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_player_of(bigint) TO ratings_admin;

ALTER TABLE pulse_preferences RENAME COLUMN partner_member_ids TO partner_player_ids;
-- +goose StatementBegin
DO $$
DECLARE
    r record;
    ids bigint[];
BEGIN
    FOR r IN SELECT member_id, modes, fallback_modes, partner_player_ids AS old_ids FROM pulse_preferences WHERE cardinality(partner_player_ids) > 0 LOOP
        ids := ARRAY(SELECT k.id FROM (SELECT DISTINCT ON (a.id) a.id, a.n FROM (
                         SELECT pulse_player_of(u.old) AS id, u.n FROM unnest(r.old_ids) WITH ORDINALITY u(old, n)) a
                     WHERE a.id IS NOT NULL ORDER BY a.id, a.n) k ORDER BY k.n);
        IF cardinality(ids) > 0 THEN
            UPDATE pulse_preferences SET partner_player_ids = ids WHERE member_id = r.member_id;
        ELSIF cardinality(array_remove(r.modes, '2v2_fixed')) + cardinality(array_remove(r.fallback_modes, '2v2_fixed')) = 0 THEN
            DELETE FROM pulse_preferences WHERE member_id = r.member_id;
        ELSE
            UPDATE pulse_preferences SET partner_player_ids = '{}', modes = array_remove(modes, '2v2_fixed'), fallback_modes = array_remove(fallback_modes, '2v2_fixed')
            WHERE member_id = r.member_id;
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd
ALTER TABLE pulse_queue_entries RENAME COLUMN partner_member_ids TO partner_player_ids;
-- +goose StatementBegin
DO $$
DECLARE
    r record;
    ids bigint[];
BEGIN
    FOR r IN SELECT slot_id, member_id, modes, fallback_modes, partner_player_ids AS old_ids FROM pulse_queue_entries WHERE cardinality(partner_player_ids) > 0 LOOP
        ids := ARRAY(SELECT k.id FROM (SELECT DISTINCT ON (a.id) a.id, a.n FROM (
                         SELECT pulse_player_of(u.old) AS id, u.n FROM unnest(r.old_ids) WITH ORDINALITY u(old, n)) a
                     WHERE a.id IS NOT NULL ORDER BY a.id, a.n) k ORDER BY k.n);
        IF cardinality(ids) > 0 THEN
            UPDATE pulse_queue_entries SET partner_player_ids = ids WHERE slot_id = r.slot_id AND member_id = r.member_id;
        ELSIF cardinality(array_remove(r.modes, '2v2_fixed')) + cardinality(array_remove(r.fallback_modes, '2v2_fixed')) = 0 THEN
            DELETE FROM pulse_queue_entries WHERE slot_id = r.slot_id AND member_id = r.member_id;
        ELSE
            UPDATE pulse_queue_entries SET partner_player_ids = '{}', modes = array_remove(modes, '2v2_fixed'), fallback_modes = array_remove(fallback_modes, '2v2_fixed')
            WHERE slot_id = r.slot_id AND member_id = r.member_id;
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- pulse_resolve_partners turns the partners a member names, in order, into rated players: at most six, each the player of that name (a member of that name becomes one), never themselves and never twice; a refusal names what is wrong.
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

-- own_pulse_data is what Pulse holds of the session's member, for the page of data we keep.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION own_pulse_data(session bytea, at timestamp with time zone)
 RETURNS TABLE(modes text[], fallback_modes text[], partners text[], stay_queued boolean, discord_alerts boolean, push_alerts boolean, push_devices timestamp with time zone[], queued_for timestamp with time zone[], teams text[])
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT coalesce(pr.modes, '{}'), coalesce(pr.fallback_modes, '{}'),
           ARRAY(SELECT p.name FROM unnest(coalesce(pr.partner_player_ids, '{}')) WITH ORDINALITY u(id, n)
                 JOIN players p ON p.player_id = u.id ORDER BY u.n),
           coalesce(pr.auto_requeue, false), coalesce(pr.notify_discord, false), coalesce(pr.notify_push, false),
           ARRAY(SELECT d.created_at FROM push_subscriptions d WHERE d.member_id = m.member_id ORDER BY 1),
           ARRAY(SELECT sl.starts_at FROM pulse_queue_entries q JOIN pulse_slots sl USING (slot_id)
                 WHERE q.member_id = m.member_id AND sl.state IN ('open', 'ready_check') ORDER BY 1),
           ARRAY(SELECT t.name FROM pulse_teams t WHERE m.player_id IN (t.player_a_id, t.player_b_id) ORDER BY 1)
    FROM player_sessions s
    JOIN logins l USING (login_id)
    JOIN accounts a USING (account_id)
    JOIN members m ON m.member_id = a.member_id
    LEFT JOIN pulse_preferences pr ON pr.member_id = m.member_id
    WHERE s.token_hash = session AND s.expires_at > at
$function$;
-- +goose StatementEnd

-- pulse_forget_member removes what Pulse holds about a member that is personal, and their push devices: preferences, queue entries, their player's place in others' partner lists, and team-name proposals of their teams; matches, ratings and agreed team names stay.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_forget_member(who bigint)
 RETURNS void
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    partners bigint[];
    gone bigint := pulse_player_of(who);
BEGIN
    DELETE FROM push_subscriptions WHERE member_id = who;
    DELETE FROM pulse_queue_entries WHERE member_id = who;
    DELETE FROM pulse_preferences WHERE member_id = who;
    IF gone IS NULL THEN
        RETURN;
    END IF;

    partners := ARRAY(SELECT member_id FROM pulse_preferences WHERE gone = ANY (partner_player_ids));
    UPDATE pulse_preferences
    SET partner_player_ids = array_remove(partner_player_ids, gone),
        modes = CASE WHEN cardinality(array_remove(partner_player_ids, gone)) = 0 THEN array_remove(modes, '2v2_fixed') ELSE modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(partner_player_ids, gone)) = 0 THEN array_remove(fallback_modes, '2v2_fixed') ELSE fallback_modes END
    WHERE member_id = ANY (partners);
    DELETE FROM pulse_preferences WHERE member_id = ANY (partners) AND cardinality(modes) = 0 AND cardinality(fallback_modes) = 0;

    partners := ARRAY(SELECT q.member_id FROM pulse_queue_entries q JOIN pulse_slots s USING (slot_id)
                      WHERE s.state IN ('open', 'ready_check') AND gone = ANY (q.partner_player_ids));
    UPDATE pulse_queue_entries q
    SET partner_player_ids = array_remove(q.partner_player_ids, gone),
        modes = CASE WHEN cardinality(array_remove(q.partner_player_ids, gone)) = 0 THEN array_remove(q.modes, '2v2_fixed') ELSE q.modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(q.partner_player_ids, gone)) = 0 THEN array_remove(q.fallback_modes, '2v2_fixed') ELSE q.fallback_modes END
    FROM pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.member_id = ANY (partners);
    DELETE FROM pulse_queue_entries q USING pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.member_id = ANY (partners)
      AND cardinality(q.modes) = 0 AND cardinality(q.fallback_modes) = 0;

    UPDATE pulse_teams SET proposed_name = NULL, proposed_by = NULL, proposed_at = NULL
    WHERE proposed_name IS NOT NULL AND gone IN (player_a_id, player_b_id);
END
$function$;
-- +goose StatementEnd

-- pulse_join_queue_tiered queues the session's member for the next slot with their preferred and fallback modes and partners, or says why not.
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

-- pulse_my_preferences is the session's member's saved modes, partners by name and choices.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_my_preferences(session bytea, at timestamp with time zone)
 RETURNS TABLE(refusal text, modes text[], fallback_modes text[], partner_name text, partner_names text[], updated_at timestamp with time zone, auto_requeue boolean, notify_discord boolean, notify_push boolean)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    pref pulse_preferences%ROWTYPE;
    pnames text[] := ARRAY[]::text[];
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text[], NULL::text[], NULL::text, NULL::text[], NULL::timestamptz, false, false, false;
        RETURN;
    END IF;

    SELECT * INTO pref FROM pulse_preferences WHERE member_id = mp.member_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], NULL::timestamptz, false, false, false;
        RETURN;
    END IF;

    IF cardinality(pref.partner_player_ids) > 0 THEN
        SELECT coalesce(array_agg(p.name ORDER BY u.ord), ARRAY[]::text[]) INTO pnames
        FROM unnest(pref.partner_player_ids) WITH ORDINALITY AS u(pid, ord)
        JOIN players p ON p.player_id = u.pid;
    END IF;

    RETURN QUERY SELECT NULL::text, pref.modes, pref.fallback_modes, pnames[1], pnames, pref.updated_at, pref.auto_requeue, pref.notify_discord, pref.notify_push;
END
$function$;
-- +goose StatementEnd

-- pulse_my_queue is the session's member's entry for the next slot, with their partners by name and whether one of them queues with them.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_my_queue(session bytea, at timestamp with time zone)
 RETURNS TABLE(refusal text, cge_login text, slot_starts_at timestamp with time zone, queued boolean, modes text[], fallback_modes text[], partner_name text, partner_names text[], partner_mutual boolean, ready_at timestamp with time zone, auto_requeue boolean)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
    sid bigint;
    q pulse_queue_entries%ROWTYPE;
    pnames text[] := ARRAY[]::text[];
    mutual boolean := false;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text, next_start, false, NULL::text[], NULL::text[], NULL::text, NULL::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    SELECT s.slot_id INTO sid FROM pulse_slots s WHERE s.starts_at = next_start;
    IF sid IS NULL THEN
        RETURN QUERY SELECT NULL::text, mp.name, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    SELECT * INTO q FROM pulse_queue_entries WHERE slot_id = sid AND member_id = mp.member_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, mp.name, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    IF cardinality(q.partner_player_ids) > 0 THEN
        SELECT coalesce(array_agg(p.name ORDER BY u.ord), ARRAY[]::text[]) INTO pnames
        FROM unnest(q.partner_player_ids) WITH ORDINALITY AS u(pid, ord)
        JOIN players p ON p.player_id = u.pid;

        SELECT EXISTS (
            SELECT 1 FROM pulse_queue_entries q2
            WHERE q2.slot_id = sid
              AND pulse_player_of(q2.member_id) = ANY(q.partner_player_ids)
              AND pulse_player_of(mp.member_id) = ANY(q2.partner_player_ids)
        ) INTO mutual;
    END IF;

    RETURN QUERY SELECT NULL::text, mp.name, next_start, true, q.modes, q.fallback_modes, pnames[1], pnames, mutual, q.ready_at, q.auto_requeue;
END
$function$;
-- +goose StatementEnd

-- pulse_save_preferences_tiered saves the session's member's preferred and fallback modes, partners and choices.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_save_preferences_tiered(session bytea, at timestamp with time zone, req_modes text[], req_fallback text[], req_partners text[], req_auto_requeue boolean DEFAULT false, req_notify_discord boolean DEFAULT false, req_notify_push boolean DEFAULT false)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    resolved record;
    pref text[] := coalesce(req_modes, ARRAY[]::text[]);
    fb text[] := coalesce(req_fallback, ARRAY[]::text[]);
    all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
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

    INSERT INTO pulse_preferences (member_id, modes, fallback_modes, partner_player_ids, updated_at, auto_requeue, notify_discord, notify_push)
    VALUES (mp.member_id, pref, fb, resolved.pids, at, coalesce(req_auto_requeue, false), coalesce(req_notify_discord, false), coalesce(req_notify_push, false))
    ON CONFLICT (member_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_player_ids = EXCLUDED.partner_player_ids,
        updated_at = EXCLUDED.updated_at,
        auto_requeue = EXCLUDED.auto_requeue,
        notify_discord = EXCLUDED.notify_discord,
        notify_push = EXCLUDED.notify_push;

    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE pulse_preferences RENAME COLUMN partner_player_ids TO partner_member_ids;
-- +goose StatementBegin
DO $$
DECLARE
    r record;
    ids bigint[];
BEGIN
    FOR r IN SELECT member_id, modes, fallback_modes, partner_member_ids AS old_ids FROM pulse_preferences WHERE cardinality(partner_member_ids) > 0 LOOP
        ids := ARRAY(SELECT k.id FROM (SELECT DISTINCT ON (a.id) a.id, a.n FROM (
                         SELECT (SELECT m.member_id FROM members m WHERE m.player_id = u.old OR (m.player_id IS NULL AND lower(m.tta_name) = (SELECT lower(p.name) FROM players p WHERE p.player_id = u.old)) ORDER BY m.player_id IS NULL, m.member_id LIMIT 1) AS id, u.n FROM unnest(r.old_ids) WITH ORDINALITY u(old, n)) a
                     WHERE a.id IS NOT NULL ORDER BY a.id, a.n) k ORDER BY k.n);
        IF cardinality(ids) > 0 THEN
            UPDATE pulse_preferences SET partner_member_ids = ids WHERE member_id = r.member_id;
        ELSIF cardinality(array_remove(r.modes, '2v2_fixed')) + cardinality(array_remove(r.fallback_modes, '2v2_fixed')) = 0 THEN
            DELETE FROM pulse_preferences WHERE member_id = r.member_id;
        ELSE
            UPDATE pulse_preferences SET partner_member_ids = '{}', modes = array_remove(modes, '2v2_fixed'), fallback_modes = array_remove(fallback_modes, '2v2_fixed')
            WHERE member_id = r.member_id;
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd
ALTER TABLE pulse_queue_entries RENAME COLUMN partner_player_ids TO partner_member_ids;
-- +goose StatementBegin
DO $$
DECLARE
    r record;
    ids bigint[];
BEGIN
    FOR r IN SELECT slot_id, member_id, modes, fallback_modes, partner_member_ids AS old_ids FROM pulse_queue_entries WHERE cardinality(partner_member_ids) > 0 LOOP
        ids := ARRAY(SELECT k.id FROM (SELECT DISTINCT ON (a.id) a.id, a.n FROM (
                         SELECT (SELECT m.member_id FROM members m WHERE m.player_id = u.old OR (m.player_id IS NULL AND lower(m.tta_name) = (SELECT lower(p.name) FROM players p WHERE p.player_id = u.old)) ORDER BY m.player_id IS NULL, m.member_id LIMIT 1) AS id, u.n FROM unnest(r.old_ids) WITH ORDINALITY u(old, n)) a
                     WHERE a.id IS NOT NULL ORDER BY a.id, a.n) k ORDER BY k.n);
        IF cardinality(ids) > 0 THEN
            UPDATE pulse_queue_entries SET partner_member_ids = ids WHERE slot_id = r.slot_id AND member_id = r.member_id;
        ELSIF cardinality(array_remove(r.modes, '2v2_fixed')) + cardinality(array_remove(r.fallback_modes, '2v2_fixed')) = 0 THEN
            DELETE FROM pulse_queue_entries WHERE slot_id = r.slot_id AND member_id = r.member_id;
        ELSE
            UPDATE pulse_queue_entries SET partner_member_ids = '{}', modes = array_remove(modes, '2v2_fixed'), fallback_modes = array_remove(fallback_modes, '2v2_fixed')
            WHERE slot_id = r.slot_id AND member_id = r.member_id;
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- pulse_resolve_partners turns the partners a member names, in order, into members: at most six, each a member by their TTA username, never themselves and never twice.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_resolve_partners(my_member bigint, req_partners text[])
 RETURNS TABLE(refusal text, pids bigint[])
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    raw_name text;
    mid bigint;
    found bigint[] := ARRAY[]::bigint[];
BEGIN
    IF req_partners IS NULL OR cardinality(req_partners) = 0 THEN
        RETURN QUERY SELECT NULL::text, found;
        RETURN;
    END IF;
    IF cardinality(req_partners) > 6 THEN
        RETURN QUERY SELECT 'bad-partner'::text, NULL::bigint[];
        RETURN;
    END IF;
    FOREACH raw_name IN ARRAY req_partners LOOP
        SELECT m.member_id INTO mid FROM members m WHERE lower(m.tta_name) = lower(trim(raw_name)) AND NOT m.banned
        ORDER BY m.member_id LIMIT 1;
        IF raw_name IS NULL OR mid IS NULL OR mid = my_member OR mid = ANY (found) THEN
            RETURN QUERY SELECT 'bad-partner'::text, NULL::bigint[];
            RETURN;
        END IF;
        found := array_append(found, mid);
    END LOOP;
    RETURN QUERY SELECT NULL::text, found;
END
$function$;
-- +goose StatementEnd

-- own_pulse_data is what Pulse holds of the session's member, for the page of data we keep.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION own_pulse_data(session bytea, at timestamp with time zone)
 RETURNS TABLE(modes text[], fallback_modes text[], partners text[], stay_queued boolean, discord_alerts boolean, push_alerts boolean, push_devices timestamp with time zone[], queued_for timestamp with time zone[], teams text[])
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT coalesce(pr.modes, '{}'), coalesce(pr.fallback_modes, '{}'),
           ARRAY(SELECT p.tta_name FROM unnest(coalesce(pr.partner_member_ids, '{}')) WITH ORDINALITY u(id, n)
                 JOIN members p ON p.member_id = u.id ORDER BY u.n),
           coalesce(pr.auto_requeue, false), coalesce(pr.notify_discord, false), coalesce(pr.notify_push, false),
           ARRAY(SELECT d.created_at FROM push_subscriptions d WHERE d.member_id = m.member_id ORDER BY 1),
           ARRAY(SELECT sl.starts_at FROM pulse_queue_entries q JOIN pulse_slots sl USING (slot_id)
                 WHERE q.member_id = m.member_id AND sl.state IN ('open', 'ready_check') ORDER BY 1),
           ARRAY(SELECT t.name FROM pulse_teams t WHERE m.player_id IN (t.player_a_id, t.player_b_id) ORDER BY 1)
    FROM player_sessions s
    JOIN logins l USING (login_id)
    JOIN accounts a USING (account_id)
    JOIN members m ON m.member_id = a.member_id
    LEFT JOIN pulse_preferences pr ON pr.member_id = m.member_id
    WHERE s.token_hash = session AND s.expires_at > at
$function$;
-- +goose StatementEnd

-- pulse_forget_member removes what Pulse holds about a member that is personal, and their push devices: preferences, queue entries, their place in others' partner lists, and team-name proposals of their teams; matches, ratings and agreed team names stay.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_forget_member(who bigint)
 RETURNS void
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    partners bigint[];
BEGIN
    DELETE FROM push_subscriptions WHERE member_id = who;
    DELETE FROM pulse_queue_entries WHERE member_id = who;
    DELETE FROM pulse_preferences WHERE member_id = who;

    partners := ARRAY(SELECT member_id FROM pulse_preferences WHERE who = ANY (partner_member_ids));
    UPDATE pulse_preferences
    SET partner_member_ids = array_remove(partner_member_ids, who),
        modes = CASE WHEN cardinality(array_remove(partner_member_ids, who)) = 0 THEN array_remove(modes, '2v2_fixed') ELSE modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(partner_member_ids, who)) = 0 THEN array_remove(fallback_modes, '2v2_fixed') ELSE fallback_modes END
    WHERE member_id = ANY (partners);
    DELETE FROM pulse_preferences WHERE member_id = ANY (partners) AND cardinality(modes) = 0 AND cardinality(fallback_modes) = 0;

    partners := ARRAY(SELECT q.member_id FROM pulse_queue_entries q JOIN pulse_slots s USING (slot_id)
                      WHERE s.state IN ('open', 'ready_check') AND who = ANY (q.partner_member_ids));
    UPDATE pulse_queue_entries q
    SET partner_member_ids = array_remove(q.partner_member_ids, who),
        modes = CASE WHEN cardinality(array_remove(q.partner_member_ids, who)) = 0 THEN array_remove(q.modes, '2v2_fixed') ELSE q.modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(q.partner_member_ids, who)) = 0 THEN array_remove(q.fallback_modes, '2v2_fixed') ELSE q.fallback_modes END
    FROM pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.member_id = ANY (partners);
    DELETE FROM pulse_queue_entries q USING pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.member_id = ANY (partners)
      AND cardinality(q.modes) = 0 AND cardinality(q.fallback_modes) = 0;

    UPDATE pulse_teams SET proposed_name = NULL, proposed_by = NULL, proposed_at = NULL
    WHERE proposed_name IS NOT NULL AND (SELECT player_id FROM members WHERE member_id = who) IN (player_a_id, player_b_id);
END
$function$;
-- +goose StatementEnd

-- pulse_join_queue_tiered queues the session's member for the next slot with their preferred and fallback modes and partners, or says why not.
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

    SELECT * INTO resolved FROM pulse_resolve_partners(mp.member_id, req_partners);
    IF resolved.refusal IS NOT NULL THEN
        RETURN resolved.refusal;
    END IF;

    IF '2v2_fixed' = ANY(all_modes) THEN
        IF cardinality(resolved.pids) = 0 THEN
            RETURN 'bad-partner';
        END IF;
    ELSIF cardinality(resolved.pids) > 0 THEN
        RETURN 'bad-partner';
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

    INSERT INTO pulse_queue_entries (slot_id, member_id, modes, fallback_modes, partner_member_ids, joined_at, auto_requeue)
    VALUES (sid, mp.member_id, pref, fb, resolved.pids, at, coalesce(req_auto_requeue, false))
    ON CONFLICT (slot_id, member_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_member_ids = EXCLUDED.partner_member_ids,
        auto_requeue = EXCLUDED.auto_requeue;

    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- pulse_my_preferences is the session's member's saved modes, partners by name and choices.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_my_preferences(session bytea, at timestamp with time zone)
 RETURNS TABLE(refusal text, modes text[], fallback_modes text[], partner_name text, partner_names text[], updated_at timestamp with time zone, auto_requeue boolean, notify_discord boolean, notify_push boolean)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    pref pulse_preferences%ROWTYPE;
    pnames text[] := ARRAY[]::text[];
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text[], NULL::text[], NULL::text, NULL::text[], NULL::timestamptz, false, false, false;
        RETURN;
    END IF;

    SELECT * INTO pref FROM pulse_preferences WHERE member_id = mp.member_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], NULL::timestamptz, false, false, false;
        RETURN;
    END IF;

    IF cardinality(pref.partner_member_ids) > 0 THEN
        SELECT coalesce(array_agg(p.tta_name ORDER BY u.ord), ARRAY[]::text[]) INTO pnames
        FROM unnest(pref.partner_member_ids) WITH ORDINALITY AS u(pid, ord)
        JOIN members p ON p.member_id = u.pid;
    END IF;

    RETURN QUERY SELECT NULL::text, pref.modes, pref.fallback_modes, pnames[1], pnames, pref.updated_at, pref.auto_requeue, pref.notify_discord, pref.notify_push;
END
$function$;
-- +goose StatementEnd

-- pulse_my_queue is the session's member's entry for the next slot, with their partners by name and whether one of them queues with them.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_my_queue(session bytea, at timestamp with time zone)
 RETURNS TABLE(refusal text, cge_login text, slot_starts_at timestamp with time zone, queued boolean, modes text[], fallback_modes text[], partner_name text, partner_names text[], partner_mutual boolean, ready_at timestamp with time zone, auto_requeue boolean)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
    sid bigint;
    q pulse_queue_entries%ROWTYPE;
    pnames text[] := ARRAY[]::text[];
    mutual boolean := false;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text, next_start, false, NULL::text[], NULL::text[], NULL::text, NULL::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    SELECT s.slot_id INTO sid FROM pulse_slots s WHERE s.starts_at = next_start;
    IF sid IS NULL THEN
        RETURN QUERY SELECT NULL::text, mp.name, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    SELECT * INTO q FROM pulse_queue_entries WHERE slot_id = sid AND member_id = mp.member_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, mp.name, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    IF cardinality(q.partner_member_ids) > 0 THEN
        SELECT coalesce(array_agg(p.tta_name ORDER BY u.ord), ARRAY[]::text[]) INTO pnames
        FROM unnest(q.partner_member_ids) WITH ORDINALITY AS u(pid, ord)
        JOIN members p ON p.member_id = u.pid;

        SELECT EXISTS (
            SELECT 1 FROM pulse_queue_entries q2
            WHERE q2.slot_id = sid
              AND q2.member_id = ANY(q.partner_member_ids)
              AND mp.member_id = ANY(q2.partner_member_ids)
        ) INTO mutual;
    END IF;

    RETURN QUERY SELECT NULL::text, mp.name, next_start, true, q.modes, q.fallback_modes, pnames[1], pnames, mutual, q.ready_at, q.auto_requeue;
END
$function$;
-- +goose StatementEnd

-- pulse_save_preferences_tiered saves the session's member's preferred and fallback modes, partners and choices.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_save_preferences_tiered(session bytea, at timestamp with time zone, req_modes text[], req_fallback text[], req_partners text[], req_auto_requeue boolean DEFAULT false, req_notify_discord boolean DEFAULT false, req_notify_push boolean DEFAULT false)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    resolved record;
    pref text[] := coalesce(req_modes, ARRAY[]::text[]);
    fb text[] := coalesce(req_fallback, ARRAY[]::text[]);
    all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF cardinality(all_modes) = 0 OR NOT (all_modes <@ ARRAY['1v1', '3p', '4p', '2v2_fixed', '2v2_random']) THEN
        RETURN 'bad-modes';
    END IF;
    IF (SELECT count(DISTINCT x) FROM unnest(all_modes) AS x) <> cardinality(all_modes) THEN
        RETURN 'bad-modes';
    END IF;

    SELECT * INTO resolved FROM pulse_resolve_partners(mp.member_id, req_partners);
    IF resolved.refusal IS NOT NULL THEN
        RETURN resolved.refusal;
    END IF;

    IF '2v2_fixed' = ANY(all_modes) THEN
        IF cardinality(resolved.pids) = 0 THEN
            RETURN 'bad-partner';
        END IF;
    ELSIF cardinality(resolved.pids) > 0 THEN
        RETURN 'bad-partner';
    END IF;

    INSERT INTO pulse_preferences (member_id, modes, fallback_modes, partner_member_ids, updated_at, auto_requeue, notify_discord, notify_push)
    VALUES (mp.member_id, pref, fb, resolved.pids, at, coalesce(req_auto_requeue, false), coalesce(req_notify_discord, false), coalesce(req_notify_push, false))
    ON CONFLICT (member_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_member_ids = EXCLUDED.partner_member_ids,
        updated_at = EXCLUDED.updated_at,
        auto_requeue = EXCLUDED.auto_requeue,
        notify_discord = EXCLUDED.notify_discord,
        notify_push = EXCLUDED.notify_push;

    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

DROP FUNCTION pulse_player_of(bigint);
