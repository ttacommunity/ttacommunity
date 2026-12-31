-- Open TTA Pulse queues to newcomers during the sealed window and move the
-- Christmas Season end to the latest midnight of 2026-12-31 on Earth (UTC-12:00).
-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_join_queue_tiered(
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

    SELECT ps.season_id, ps.card_set
    INTO season_id_val, season_card_set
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

UPDATE public.pulse_seasons
SET ends_at = '2027-01-01T12:00:00Z'
WHERE slug = 'christmas-season'
  AND starts_at < '2027-01-01T12:00:00Z'
  AND ends_at > '2027-01-01T12:00:00Z';

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_join_queue_tiered(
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
