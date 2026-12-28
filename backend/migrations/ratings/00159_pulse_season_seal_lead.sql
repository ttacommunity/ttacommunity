-- Let each Pulse season set how many days before its end calibration seals and new entries close
-- (default 14 days, 0 to disable), and set the initial short Christmas season to 2 days.
-- +goose Up
ALTER TABLE public.pulse_seasons
    ADD COLUMN seal_lead_days integer NOT NULL DEFAULT 14
    CONSTRAINT pulse_seasons_seal_lead_days_check CHECK (seal_lead_days >= 0 AND seal_lead_days <= 90);

UPDATE public.pulse_seasons
SET seal_lead_days = 2
WHERE (lower(slug) LIKE '%christmas%' OR lower(name) LIKE '%christmas%')
  AND (ends_at - starts_at) <= interval '14 days';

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
    season_seal_lead_days integer;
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

    SELECT ps.season_id, ps.starts_at, ps.ends_at, ps.seal_lead_days
    INTO season_id_val, season_starts_at, season_ends_at, season_seal_lead_days
    FROM pulse_seasons ps
    WHERE ps.starts_at <= next_start AND ps.ends_at > next_start
    ORDER BY ps.starts_at DESC
    LIMIT 1;
    IF NOT FOUND THEN
        RETURN 'no-season';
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

DROP FUNCTION pulse_public_state(timestamp with time zone);

-- +goose StatementBegin
CREATE FUNCTION pulse_public_state(at timestamp with time zone)
 RETURNS TABLE(season_slug text, season_name text, season_starts_at timestamp with time zone, season_ends_at timestamp with time zone, speed text, card_set text, rules text, custom_reserve_seconds integer, seating_2v2 text, slot_interval_minutes integer, seal_lead_days integer, slot_starts_at timestamp with time zone, ready_check_at timestamp with time zone, lock_at timestamp with time zone, phase text, queued_total integer, ready_total integer, count_1v1 integer, count_3p integer, count_4p integer, count_2v2_fixed integer, count_2v2_random integer)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    s pulse_seasons%ROWTYPE;
    next_start timestamptz := pulse_next_slot_start(at);
    sid bigint;
BEGIN
    SELECT * INTO s
    FROM pulse_seasons
    WHERE starts_at <= next_start AND ends_at > next_start
    ORDER BY starts_at DESC
    LIMIT 1;
    IF NOT FOUND THEN
        RETURN;
    END IF;

    SELECT slot_id INTO sid FROM pulse_slots WHERE starts_at = next_start;

    RETURN QUERY
    SELECT
        s.slug, s.name, s.starts_at, s.ends_at, s.speed, s.card_set, s.rules,
        s.custom_reserve_seconds, s.seating_2v2, s.slot_interval_minutes, s.seal_lead_days,
        next_start, next_start - interval '2 minutes 30 seconds', next_start - interval '30 seconds',
        pulse_slot_phase(at, next_start),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND q.ready_at IS NOT NULL), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('1v1' = ANY(q.modes) OR '1v1' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('3p' = ANY(q.modes) OR '3p' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('4p' = ANY(q.modes) OR '4p' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('2v2_fixed' = ANY(q.modes) OR '2v2_fixed' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('2v2_random' = ANY(q.modes) OR '2v2_random' = ANY(q.fallback_modes))), 0);
END
$function$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_public_state(timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_public_state(timestamp with time zone) TO ratings_read, ratings_admin, ratings_player;

-- +goose Down
DROP FUNCTION pulse_public_state(timestamp with time zone);

-- +goose StatementBegin
CREATE FUNCTION pulse_public_state(at timestamp with time zone)
 RETURNS TABLE(season_slug text, season_name text, season_starts_at timestamp with time zone, season_ends_at timestamp with time zone, speed text, card_set text, rules text, custom_reserve_seconds integer, seating_2v2 text, slot_interval_minutes integer, slot_starts_at timestamp with time zone, ready_check_at timestamp with time zone, lock_at timestamp with time zone, phase text, queued_total integer, ready_total integer, count_1v1 integer, count_3p integer, count_4p integer, count_2v2_fixed integer, count_2v2_random integer)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    s pulse_seasons%ROWTYPE;
    next_start timestamptz := pulse_next_slot_start(at);
    sid bigint;
BEGIN
    SELECT * INTO s
    FROM pulse_seasons
    WHERE starts_at <= next_start AND ends_at > next_start
    ORDER BY starts_at DESC
    LIMIT 1;
    IF NOT FOUND THEN
        RETURN;
    END IF;

    SELECT slot_id INTO sid FROM pulse_slots WHERE starts_at = next_start;

    RETURN QUERY
    SELECT
        s.slug, s.name, s.starts_at, s.ends_at, s.speed, s.card_set, s.rules,
        s.custom_reserve_seconds, s.seating_2v2, s.slot_interval_minutes,
        next_start, next_start - interval '2 minutes 30 seconds', next_start - interval '30 seconds',
        pulse_slot_phase(at, next_start),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND q.ready_at IS NOT NULL), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('1v1' = ANY(q.modes) OR '1v1' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('3p' = ANY(q.modes) OR '3p' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('4p' = ANY(q.modes) OR '4p' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('2v2_fixed' = ANY(q.modes) OR '2v2_fixed' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('2v2_random' = ANY(q.modes) OR '2v2_random' = ANY(q.fallback_modes))), 0);
END
$function$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_public_state(timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_public_state(timestamp with time zone) TO ratings_read, ratings_admin, ratings_player;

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

ALTER TABLE public.pulse_seasons DROP COLUMN seal_lead_days;
