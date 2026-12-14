-- +goose Up
-- Close new Pulse season entries during the final 14 days of a season (matching the 2-week
-- calibration seal): players with 0 finished matches in that season are refused ('season-closing'),
-- while players who already participated may keep queueing. Short test seasons (<= 14 days) stay open.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_join_queue_tiered(
    session bytea,
    at timestamptz,
    req_modes text[],
    req_fallback text[],
    partner_name text,
    req_auto_requeue boolean DEFAULT false
) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
    phase text := pulse_slot_phase(at, next_start);
    sid bigint;
    season_id_val bigint;
    season_starts_at timestamptz;
    season_ends_at timestamptz;
    partner_pid bigint;
    pref text[] := coalesce(req_modes, ARRAY[]::text[]);
    fb text[] := coalesce(req_fallback, ARRAY[]::text[]);
    all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member_player(session, at);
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

    IF '2v2_fixed' = ANY(all_modes) THEN
        IF partner_name IS NULL OR length(trim(partner_name)) = 0 THEN
            RETURN 'bad-partner';
        END IF;
        SELECT p.player_id INTO partner_pid FROM players p WHERE lower(p.name) = lower(trim(partner_name)) ORDER BY p.player_id LIMIT 1;
        IF partner_pid IS NULL OR partner_pid = mp.player_id THEN
            RETURN 'bad-partner';
        END IF;
    ELSIF partner_name IS NOT NULL AND length(trim(partner_name)) > 0 THEN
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
    ON CONFLICT (starts_at) DO UPDATE SET state = EXCLUDED.state
    RETURNING slot_id INTO sid;

    INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes, fallback_modes, partner_player_id, joined_at, auto_requeue)
    VALUES (sid, mp.player_id, mp.cge_login, pref, fb, partner_pid, at, coalesce(req_auto_requeue, false))
    ON CONFLICT (slot_id, player_id) DO UPDATE SET
        cge_login = EXCLUDED.cge_login,
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_player_id = EXCLUDED.partner_player_id,
        auto_requeue = EXCLUDED.auto_requeue;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION
    pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text, boolean)
    FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
    pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text, boolean)
    TO ratings_player;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_join_queue_tiered(
    session bytea,
    at timestamptz,
    req_modes text[],
    req_fallback text[],
    partner_name text,
    req_auto_requeue boolean DEFAULT false
) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
    phase text := pulse_slot_phase(at, next_start);
    sid bigint;
    season_id_val bigint;
    partner_pid bigint;
    pref text[] := coalesce(req_modes, ARRAY[]::text[]);
    fb text[] := coalesce(req_fallback, ARRAY[]::text[]);
    all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member_player(session, at);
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

    IF '2v2_fixed' = ANY(all_modes) THEN
        IF partner_name IS NULL OR length(trim(partner_name)) = 0 THEN
            RETURN 'bad-partner';
        END IF;
        SELECT p.player_id INTO partner_pid FROM players p WHERE lower(p.name) = lower(trim(partner_name)) ORDER BY p.player_id LIMIT 1;
        IF partner_pid IS NULL OR partner_pid = mp.player_id THEN
            RETURN 'bad-partner';
        END IF;
    ELSIF partner_name IS NOT NULL AND length(trim(partner_name)) > 0 THEN
        RETURN 'bad-partner';
    END IF;

    SELECT ps.season_id INTO season_id_val
    FROM pulse_seasons ps
    WHERE ps.starts_at <= next_start AND ps.ends_at > next_start
    ORDER BY ps.starts_at DESC
    LIMIT 1;
    IF NOT FOUND THEN
        RETURN 'no-season';
    END IF;

    INSERT INTO pulse_slots (season_id, starts_at, state)
    VALUES (season_id_val, next_start, phase)
    ON CONFLICT (starts_at) DO UPDATE SET state = EXCLUDED.state
    RETURNING slot_id INTO sid;

    INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes, fallback_modes, partner_player_id, joined_at, auto_requeue)
    VALUES (sid, mp.player_id, mp.cge_login, pref, fb, partner_pid, at, coalesce(req_auto_requeue, false))
    ON CONFLICT (slot_id, player_id) DO UPDATE SET
        cge_login = EXCLUDED.cge_login,
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_player_id = EXCLUDED.partner_player_id,
        auto_requeue = EXCLUDED.auto_requeue;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd
