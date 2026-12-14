-- Optional "stay queued if unmatched" carry-over for TTA Pulse:
-- when a player confirms ready for a slot and no match forms, their queue entry
-- rolls over to the next slot (with ready_at reset to NULL so they must ready up again).
-- +goose Up
ALTER TABLE pulse_player_preferences
    ADD COLUMN auto_requeue boolean NOT NULL DEFAULT false;

ALTER TABLE pulse_queue_entries
    ADD COLUMN auto_requeue boolean NOT NULL DEFAULT false;

DROP FUNCTION pulse_my_queue(bytea, timestamptz);
-- +goose StatementBegin
CREATE FUNCTION pulse_my_queue(session bytea, at timestamptz)
    RETURNS TABLE (
        refusal text,
        cge_login text,
        slot_starts_at timestamptz,
        queued boolean,
        modes text[],
        fallback_modes text[],
        partner_name text,
        partner_mutual boolean,
        ready_at timestamptz,
        auto_requeue boolean
    )
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
    q pulse_queue_entries%ROWTYPE;
    pname text;
    mutual boolean := false;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text, next_start, false, NULL::text[], NULL::text[], NULL::text, false, NULL::timestamptz, false;
        RETURN;
    END IF;

    SELECT e.* INTO q
    FROM pulse_queue_entries e
    JOIN pulse_slots sl USING (slot_id)
    WHERE sl.starts_at = next_start AND e.player_id = mp.player_id;

    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, false, NULL::timestamptz, false;
        RETURN;
    END IF;

    IF q.partner_player_id IS NOT NULL THEN
        SELECT p.name INTO pname FROM players p WHERE p.player_id = q.partner_player_id;
        SELECT EXISTS (
            SELECT 1 FROM pulse_queue_entries o
            WHERE o.slot_id = q.slot_id
              AND o.player_id = q.partner_player_id
              AND o.partner_player_id = mp.player_id
              AND ('2v2_fixed' = ANY(o.modes) OR '2v2_fixed' = ANY(o.fallback_modes))
        ) INTO mutual;
    END IF;

    RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, true, q.modes, q.fallback_modes, pname, mutual, q.ready_at, q.auto_requeue;
END
$$;
-- +goose StatementEnd

DROP FUNCTION pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text);
-- +goose StatementBegin
CREATE FUNCTION pulse_join_queue_tiered(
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

DROP FUNCTION pulse_my_preferences(bytea, timestamptz);
-- +goose StatementBegin
CREATE FUNCTION pulse_my_preferences(session bytea, at timestamptz)
    RETURNS TABLE (
        refusal text,
        modes text[],
        fallback_modes text[],
        partner_name text,
        updated_at timestamptz,
        auto_requeue boolean
    )
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    pref pulse_player_preferences%ROWTYPE;
    pname text;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text[], NULL::text[], NULL::text, NULL::timestamptz, false;
        RETURN;
    END IF;

    SELECT * INTO pref FROM pulse_player_preferences WHERE player_id = mp.player_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, ARRAY[]::text[], ARRAY[]::text[], NULL::text, NULL::timestamptz, false;
        RETURN;
    END IF;

    IF pref.partner_player_id IS NOT NULL THEN
        SELECT p.name INTO pname FROM players p WHERE p.player_id = pref.partner_player_id;
    END IF;

    RETURN QUERY SELECT NULL::text, pref.modes, pref.fallback_modes, pname, pref.updated_at, pref.auto_requeue;
END
$$;
-- +goose StatementEnd

DROP FUNCTION pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text);
-- +goose StatementBegin
CREATE FUNCTION pulse_save_preferences_tiered(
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
    partner_pid bigint;
    pref text[] := coalesce(req_modes, ARRAY[]::text[]);
    fb text[] := coalesce(req_fallback, ARRAY[]::text[]);
    all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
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

    INSERT INTO pulse_player_preferences (player_id, modes, fallback_modes, partner_player_id, updated_at, auto_requeue)
    VALUES (mp.player_id, pref, fb, partner_pid, at, coalesce(req_auto_requeue, false))
    ON CONFLICT (player_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_player_id = EXCLUDED.partner_player_id,
        updated_at = EXCLUDED.updated_at,
        auto_requeue = EXCLUDED.auto_requeue;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION
    pulse_my_queue(bytea, timestamptz),
    pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text, boolean),
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean)
    FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
    pulse_my_queue(bytea, timestamptz),
    pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text, boolean),
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean)
    TO ratings_player;

-- +goose Down
DROP FUNCTION pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean);
DROP FUNCTION pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text, boolean);
DROP FUNCTION pulse_my_preferences(bytea, timestamptz);
DROP FUNCTION pulse_my_queue(bytea, timestamptz);

ALTER TABLE pulse_queue_entries DROP COLUMN auto_requeue;
ALTER TABLE pulse_player_preferences DROP COLUMN auto_requeue;

-- +goose StatementBegin
CREATE FUNCTION pulse_my_queue(session bytea, at timestamptz)
    RETURNS TABLE (refusal text, cge_login text, slot_starts_at timestamptz, queued boolean, modes text[], fallback_modes text[], partner_name text, partner_mutual boolean, ready_at timestamptz)
    LANGUAGE plpgsql SECURITY DEFINER SET search_path TO public, pg_temp AS $$
DECLARE mp record; next_start timestamptz := pulse_next_slot_start(at); q pulse_queue_entries%ROWTYPE; pname text; mutual boolean := false;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN RETURN QUERY SELECT mp.refusal, NULL::text, next_start, false, NULL::text[], NULL::text[], NULL::text, false, NULL::timestamptz; RETURN; END IF;
    SELECT e.* INTO q FROM pulse_queue_entries e JOIN pulse_slots sl USING (slot_id) WHERE sl.starts_at = next_start AND e.player_id = mp.player_id;
    IF NOT FOUND THEN RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, false, NULL::timestamptz; RETURN; END IF;
    IF q.partner_player_id IS NOT NULL THEN
        SELECT p.name INTO pname FROM players p WHERE p.player_id = q.partner_player_id;
        SELECT EXISTS (SELECT 1 FROM pulse_queue_entries o WHERE o.slot_id = q.slot_id AND o.player_id = q.partner_player_id AND o.partner_player_id = mp.player_id AND ('2v2_fixed' = ANY(o.modes) OR '2v2_fixed' = ANY(o.fallback_modes))) INTO mutual;
    END IF;
    RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, true, q.modes, q.fallback_modes, pname, mutual, q.ready_at;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_join_queue_tiered(session bytea, at timestamptz, req_modes text[], req_fallback text[], partner_name text) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER SET search_path TO public, pg_temp AS $$
DECLARE mp record; next_start timestamptz := pulse_next_slot_start(at); phase text := pulse_slot_phase(at, next_start); sid bigint; season_id_val bigint; partner_pid bigint; pref text[] := coalesce(req_modes, ARRAY[]::text[]); fb text[] := coalesce(req_fallback, ARRAY[]::text[]); all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN RETURN mp.refusal; END IF;
    IF phase = 'launching' THEN RETURN 'slot-locked'; END IF;
    IF cardinality(all_modes) = 0 OR NOT (all_modes <@ ARRAY['1v1', '3p', '4p', '2v2_fixed', '2v2_random']) THEN RETURN 'bad-modes'; END IF;
    IF (SELECT count(DISTINCT x) FROM unnest(all_modes) AS x) <> cardinality(all_modes) THEN RETURN 'bad-modes'; END IF;
    IF '2v2_fixed' = ANY(all_modes) THEN
        IF partner_name IS NULL OR length(trim(partner_name)) = 0 THEN RETURN 'bad-partner'; END IF;
        SELECT p.player_id INTO partner_pid FROM players p WHERE lower(p.name) = lower(trim(partner_name)) ORDER BY p.player_id LIMIT 1;
        IF partner_pid IS NULL OR partner_pid = mp.player_id THEN RETURN 'bad-partner'; END IF;
    ELSIF partner_name IS NOT NULL AND length(trim(partner_name)) > 0 THEN RETURN 'bad-partner'; END IF;
    SELECT ps.season_id INTO season_id_val FROM pulse_seasons ps WHERE ps.starts_at <= next_start AND ps.ends_at > next_start ORDER BY ps.starts_at DESC LIMIT 1;
    IF NOT FOUND THEN RETURN 'no-season'; END IF;
    INSERT INTO pulse_slots (season_id, starts_at, state) VALUES (season_id_val, next_start, phase) ON CONFLICT (starts_at) DO UPDATE SET state = EXCLUDED.state RETURNING slot_id INTO sid;
    INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes, fallback_modes, partner_player_id, joined_at) VALUES (sid, mp.player_id, mp.cge_login, pref, fb, partner_pid, at)
    ON CONFLICT (slot_id, player_id) DO UPDATE SET cge_login = EXCLUDED.cge_login, modes = EXCLUDED.modes, fallback_modes = EXCLUDED.fallback_modes, partner_player_id = EXCLUDED.partner_player_id;
    RETURN 'ok';
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_my_preferences(session bytea, at timestamptz)
    RETURNS TABLE (refusal text, modes text[], fallback_modes text[], partner_name text, updated_at timestamptz)
    LANGUAGE plpgsql SECURITY DEFINER SET search_path TO public, pg_temp AS $$
DECLARE mp record; pref pulse_player_preferences%ROWTYPE; pname text;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN RETURN QUERY SELECT mp.refusal, NULL::text[], NULL::text[], NULL::text, NULL::timestamptz; RETURN; END IF;
    SELECT * INTO pref FROM pulse_player_preferences WHERE player_id = mp.player_id;
    IF NOT FOUND THEN RETURN QUERY SELECT NULL::text, ARRAY[]::text[], ARRAY[]::text[], NULL::text, NULL::timestamptz; RETURN; END IF;
    IF pref.partner_player_id IS NOT NULL THEN SELECT p.name INTO pname FROM players p WHERE p.player_id = pref.partner_player_id; END IF;
    RETURN QUERY SELECT NULL::text, pref.modes, pref.fallback_modes, pname, pref.updated_at;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_save_preferences_tiered(session bytea, at timestamptz, req_modes text[], req_fallback text[], partner_name text) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER SET search_path TO public, pg_temp AS $$
DECLARE mp record; partner_pid bigint; pref text[] := coalesce(req_modes, ARRAY[]::text[]); fb text[] := coalesce(req_fallback, ARRAY[]::text[]); all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN RETURN mp.refusal; END IF;
    IF cardinality(all_modes) = 0 OR NOT (all_modes <@ ARRAY['1v1', '3p', '4p', '2v2_fixed', '2v2_random']) THEN RETURN 'bad-modes'; END IF;
    IF (SELECT count(DISTINCT x) FROM unnest(all_modes) AS x) <> cardinality(all_modes) THEN RETURN 'bad-modes'; END IF;
    IF '2v2_fixed' = ANY(all_modes) THEN
        IF partner_name IS NULL OR length(trim(partner_name)) = 0 THEN RETURN 'bad-partner'; END IF;
        SELECT p.player_id INTO partner_pid FROM players p WHERE lower(p.name) = lower(trim(partner_name)) ORDER BY p.player_id LIMIT 1;
        IF partner_pid IS NULL OR partner_pid = mp.player_id THEN RETURN 'bad-partner'; END IF;
    ELSIF partner_name IS NOT NULL AND length(trim(partner_name)) > 0 THEN RETURN 'bad-partner'; END IF;
    INSERT INTO pulse_player_preferences (player_id, modes, fallback_modes, partner_player_id, updated_at) VALUES (mp.player_id, pref, fb, partner_pid, at)
    ON CONFLICT (player_id) DO UPDATE SET modes = EXCLUDED.modes, fallback_modes = EXCLUDED.fallback_modes, partner_player_id = EXCLUDED.partner_player_id, updated_at = EXCLUDED.updated_at;
    RETURN 'ok';
END $$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION
    pulse_my_queue(bytea, timestamptz),
    pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text),
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text)
    FROM PUBLIC;
GRANT EXECUTE ON FUNCTION
    pulse_my_queue(bytea, timestamptz),
    pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text),
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text)
    TO ratings_player;
