-- +goose Up
-- Require every TTA Pulse entrant to confirm the one-account-per-player rule once per season before queuing.
CREATE TABLE public.pulse_season_confirmations (
    season_id bigint NOT NULL REFERENCES public.pulse_seasons(season_id) ON DELETE CASCADE,
    member_id bigint NOT NULL REFERENCES public.members(member_id) ON DELETE CASCADE,
    confirmed_at timestamp with time zone DEFAULT now() NOT NULL,
    PRIMARY KEY (season_id, member_id)
);

REVOKE ALL ON public.pulse_season_confirmations FROM PUBLIC, ratings_read, ratings_admin, ratings_player, ratings_backup;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.pulse_season_confirmations TO ratings_admin;
GRANT SELECT ON TABLE public.pulse_season_confirmations TO ratings_backup;

DROP FUNCTION pulse_join_queue_tiered(bytea, timestamp with time zone, text[], text[], text[], boolean);

-- +goose StatementBegin
CREATE FUNCTION pulse_join_queue_tiered(
    session bytea,
    at timestamp with time zone,
    req_modes text[],
    req_fallback text[],
    req_partners text[],
    req_auto_requeue boolean DEFAULT false,
    req_confirm_one_account boolean DEFAULT false
)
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
    season_seal_lead_days integer;
    season_card_set text;
    block_reason text;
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

    SELECT ps.season_id, ps.starts_at, ps.ends_at, ps.seal_lead_days, ps.card_set
    INTO season_id_val, season_starts_at, season_ends_at, season_seal_lead_days, season_card_set
    FROM pulse_seasons ps
    WHERE ps.starts_at <= next_start AND ps.ends_at > next_start
    ORDER BY ps.starts_at DESC
    LIMIT 1;
    IF NOT FOUND THEN
        RETURN 'no-season';
    END IF;

    block_reason := pulse_cge_block_for(mp.member_id, season_card_set);
    IF block_reason IS NOT NULL THEN
        RETURN 'cge-blocked:' || block_reason;
    END IF;

    IF season_seal_lead_days > 0
       AND (season_ends_at - season_starts_at) > make_interval(days => season_seal_lead_days)
       AND next_start >= season_ends_at - make_interval(days => season_seal_lead_days) THEN
        IF NOT EXISTS (
            SELECT 1
            FROM pulse_matches pm
            JOIN pulse_match_players pmp ON pmp.match_id = pm.match_id
            WHERE pm.season_id = season_id_val
              AND pm.state = 'finished'
              AND pmp.player_id = mp.player_id
        ) THEN
            RETURN 'season-closing:' || season_seal_lead_days;
        END IF;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pulse_season_confirmations
        WHERE season_id = season_id_val AND member_id = mp.member_id
    ) THEN
        IF coalesce(req_confirm_one_account, false) THEN
            INSERT INTO pulse_season_confirmations (season_id, member_id, confirmed_at)
            VALUES (season_id_val, mp.member_id, at)
            ON CONFLICT (season_id, member_id) DO NOTHING;
        ELSE
            RETURN 'one-account-required';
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

REVOKE ALL ON FUNCTION pulse_join_queue_tiered(bytea, timestamp with time zone, text[], text[], text[], boolean, boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_join_queue_tiered(bytea, timestamp with time zone, text[], text[], text[], boolean, boolean) TO ratings_player;

DROP FUNCTION pulse_my_queue(bytea, timestamp with time zone);

-- +goose StatementBegin
CREATE FUNCTION pulse_my_queue(session bytea, at timestamp with time zone)
 RETURNS TABLE(refusal text, cge_login text, slot_starts_at timestamp with time zone, queued boolean, modes text[], fallback_modes text[], partner_name text, partner_names text[], partner_mutual boolean, ready_at timestamp with time zone, auto_requeue boolean, cge_block_reason text, one_account_confirmed boolean)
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
    active_season_id bigint;
    season_card_set text;
    block_reason text;
    confirmed boolean := false;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text, next_start, false, NULL::text[], NULL::text[], NULL::text, NULL::text[], false, NULL::timestamptz, false, NULL::text, false;
        RETURN;
    END IF;

    SELECT season_id, card_set INTO active_season_id, season_card_set
    FROM pulse_seasons
    WHERE starts_at <= next_start AND ends_at > next_start
    ORDER BY starts_at DESC
    LIMIT 1;
    block_reason := pulse_cge_block_for(mp.member_id, coalesce(season_card_set, ''));
    IF active_season_id IS NOT NULL THEN
        SELECT EXISTS (
            SELECT 1 FROM pulse_season_confirmations
            WHERE season_id = active_season_id AND member_id = mp.member_id
        ) INTO confirmed;
    END IF;

    SELECT s.slot_id INTO sid FROM pulse_slots s WHERE s.starts_at = next_start;
    IF sid IS NULL THEN
        RETURN QUERY SELECT NULL::text, mp.name, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false, block_reason, coalesce(confirmed, false);
        RETURN;
    END IF;

    SELECT * INTO q FROM pulse_queue_entries WHERE slot_id = sid AND member_id = mp.member_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, mp.name, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false, block_reason, coalesce(confirmed, false);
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

    RETURN QUERY SELECT NULL::text, mp.name, next_start, true, q.modes, q.fallback_modes, pnames[1], pnames, mutual, q.ready_at, q.auto_requeue, block_reason, coalesce(confirmed, false);
END
$function$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_my_queue(bytea, timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_my_queue(bytea, timestamp with time zone) TO ratings_player;

-- +goose Down
DROP FUNCTION pulse_my_queue(bytea, timestamp with time zone);

-- +goose StatementBegin
CREATE FUNCTION pulse_my_queue(session bytea, at timestamp with time zone)
 RETURNS TABLE(refusal text, cge_login text, slot_starts_at timestamp with time zone, queued boolean, modes text[], fallback_modes text[], partner_name text, partner_names text[], partner_mutual boolean, ready_at timestamp with time zone, auto_requeue boolean, cge_block_reason text)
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
    season_card_set text;
    block_reason text;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text, next_start, false, NULL::text[], NULL::text[], NULL::text, NULL::text[], false, NULL::timestamptz, false, NULL::text;
        RETURN;
    END IF;

    SELECT card_set INTO season_card_set
    FROM pulse_seasons
    WHERE starts_at <= next_start AND ends_at > next_start
    ORDER BY starts_at DESC
    LIMIT 1;
    block_reason := pulse_cge_block_for(mp.member_id, coalesce(season_card_set, ''));

    SELECT s.slot_id INTO sid FROM pulse_slots s WHERE s.starts_at = next_start;
    IF sid IS NULL THEN
        RETURN QUERY SELECT NULL::text, mp.name, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false, block_reason;
        RETURN;
    END IF;

    SELECT * INTO q FROM pulse_queue_entries WHERE slot_id = sid AND member_id = mp.member_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, mp.name, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false, block_reason;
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

    RETURN QUERY SELECT NULL::text, mp.name, next_start, true, q.modes, q.fallback_modes, pnames[1], pnames, mutual, q.ready_at, q.auto_requeue, block_reason;
END
$function$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_my_queue(bytea, timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_my_queue(bytea, timestamp with time zone) TO ratings_player;

DROP FUNCTION pulse_join_queue_tiered(bytea, timestamp with time zone, text[], text[], text[], boolean, boolean);

-- +goose StatementBegin
CREATE FUNCTION pulse_join_queue_tiered(session bytea, at timestamp with time zone, req_modes text[], req_fallback text[], req_partners text[], req_auto_requeue boolean DEFAULT false)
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
    season_seal_lead_days integer;
    season_card_set text;
    block_reason text;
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

    SELECT ps.season_id, ps.starts_at, ps.ends_at, ps.seal_lead_days, ps.card_set
    INTO season_id_val, season_starts_at, season_ends_at, season_seal_lead_days, season_card_set
    FROM pulse_seasons ps
    WHERE ps.starts_at <= next_start AND ps.ends_at > next_start
    ORDER BY ps.starts_at DESC
    LIMIT 1;
    IF NOT FOUND THEN
        RETURN 'no-season';
    END IF;

    block_reason := pulse_cge_block_for(mp.member_id, season_card_set);
    IF block_reason IS NOT NULL THEN
        RETURN 'cge-blocked:' || block_reason;
    END IF;

    IF season_seal_lead_days > 0
       AND (season_ends_at - season_starts_at) > make_interval(days => season_seal_lead_days)
       AND next_start >= season_ends_at - make_interval(days => season_seal_lead_days) THEN
        IF NOT EXISTS (
            SELECT 1
            FROM pulse_matches pm
            JOIN pulse_match_players pmp ON pmp.match_id = pm.match_id
            WHERE pm.season_id = season_id_val
              AND pm.state = 'finished'
              AND pmp.player_id = mp.player_id
        ) THEN
            RETURN 'season-closing:' || season_seal_lead_days;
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

REVOKE ALL ON FUNCTION pulse_join_queue_tiered(bytea, timestamp with time zone, text[], text[], text[], boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_join_queue_tiered(bytea, timestamp with time zone, text[], text[], text[], boolean) TO ratings_player;

DROP TABLE public.pulse_season_confirmations;
