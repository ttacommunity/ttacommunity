-- TTA Pulse player-facing SECURITY DEFINER functions and public lobby aggregate
-- reader. Keeps pulse_queue_entries private from ratings_read while letting
-- signed-in linked members join, update, ready-up and leave the next :00/:30 slot.
-- +goose Up

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_next_slot_start(at timestamptz) RETURNS timestamptz
    LANGUAGE sql IMMUTABLE
    AS $$
    SELECT date_trunc('hour', at)
        + CASE WHEN extract(minute FROM at) < 30 THEN interval '30 minutes' ELSE interval '1 hour' END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_slot_phase(at timestamptz, slot_starts timestamptz) RETURNS text
    LANGUAGE sql IMMUTABLE
    AS $$
    SELECT CASE
        WHEN at >= slot_starts - interval '30 seconds' THEN 'launching'
        WHEN at >= slot_starts - interval '2 minutes 30 seconds' THEN 'ready_check'
        ELSE 'open'
    END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_public_state(at timestamptz)
    RETURNS TABLE (
        season_slug text,
        season_name text,
        season_starts_at timestamptz,
        season_ends_at timestamptz,
        speed text,
        card_set text,
        rules text,
        custom_reserve_seconds integer,
        seating_2v2 text,
        slot_starts_at timestamptz,
        ready_check_at timestamptz,
        lock_at timestamptz,
        phase text,
        queued_total integer,
        ready_total integer,
        count_1v1 integer,
        count_3p integer,
        count_4p integer,
        count_2v2_fixed integer,
        count_2v2_random integer
    )
    LANGUAGE plpgsql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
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
        s.slug,
        s.name,
        s.starts_at,
        s.ends_at,
        s.speed,
        s.card_set,
        s.rules,
        s.custom_reserve_seconds,
        s.seating_2v2,
        next_start,
        next_start - interval '2 minutes 30 seconds',
        next_start - interval '30 seconds',
        pulse_slot_phase(at, next_start),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND q.ready_at IS NOT NULL), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND '1v1' = ANY(q.modes)), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND '3p' = ANY(q.modes)), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND '4p' = ANY(q.modes)), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND '2v2_fixed' = ANY(q.modes)), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND '2v2_random' = ANY(q.modes)), 0);
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_member_player(session bytea, at timestamptz,
    OUT player_id bigint, OUT cge_login text, OUT refusal text)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    who record;
    m members%ROWTYPE;
    pid bigint;
BEGIN
    who := nostradamus_member_of(session, at);
    IF who.refusal IS NOT NULL THEN
        refusal := who.refusal;
        RETURN;
    END IF;
    SELECT * INTO m FROM members WHERE member_id = who.member;
    pid := m.player_id;
    IF pid IS NULL THEN
        SELECT p.player_id INTO pid FROM players p WHERE lower(p.name) = lower(m.tta_name) ORDER BY p.player_id LIMIT 1;
        IF pid IS NULL THEN
            INSERT INTO players (name) VALUES (m.tta_name) RETURNING players.player_id INTO pid;
        END IF;
        UPDATE members SET player_id = pid WHERE member_id = m.member_id AND members.player_id IS NULL;
    END IF;
    player_id := pid;
    cge_login := m.tta_name;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_my_queue(session bytea, at timestamptz)
    RETURNS TABLE (
        refusal text,
        cge_login text,
        slot_starts_at timestamptz,
        queued boolean,
        modes text[],
        partner_name text,
        partner_mutual boolean,
        ready_at timestamptz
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
        RETURN QUERY SELECT mp.refusal, NULL::text, next_start, false, NULL::text[], NULL::text, false, NULL::timestamptz;
        RETURN;
    END IF;

    SELECT e.* INTO q
    FROM pulse_queue_entries e
    JOIN pulse_slots sl USING (slot_id)
    WHERE sl.starts_at = next_start AND e.player_id = mp.player_id;

    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, false, NULL::text[], NULL::text, false, NULL::timestamptz;
        RETURN;
    END IF;

    IF q.partner_player_id IS NOT NULL THEN
        SELECT p.name INTO pname FROM players p WHERE p.player_id = q.partner_player_id;
        SELECT EXISTS (
            SELECT 1 FROM pulse_queue_entries o
            WHERE o.slot_id = q.slot_id
              AND o.player_id = q.partner_player_id
              AND o.partner_player_id = mp.player_id
              AND '2v2_fixed' = ANY(o.modes)
        ) INTO mutual;
    END IF;

    RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, true, q.modes, pname, mutual, q.ready_at;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_join_queue(session bytea, at timestamptz, req_modes text[], partner_name text) RETURNS text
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
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF phase = 'launching' THEN
        RETURN 'slot-locked';
    END IF;
    IF req_modes IS NULL OR cardinality(req_modes) = 0 OR NOT (req_modes <@ ARRAY['1v1', '3p', '4p', '2v2_fixed', '2v2_random']) THEN
        RETURN 'bad-modes';
    END IF;
    IF (SELECT count(DISTINCT x) FROM unnest(req_modes) AS x) <> cardinality(req_modes) THEN
        RETURN 'bad-modes';
    END IF;

    IF '2v2_fixed' = ANY(req_modes) THEN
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

    INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes, partner_player_id, joined_at)
    VALUES (sid, mp.player_id, mp.cge_login, req_modes, partner_pid, at)
    ON CONFLICT (slot_id, player_id) DO UPDATE SET
        cge_login = EXCLUDED.cge_login,
        modes = EXCLUDED.modes,
        partner_player_id = EXCLUDED.partner_player_id;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_leave_queue(session bytea, at timestamptz) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF pulse_slot_phase(at, next_start) = 'launching' THEN
        RETURN 'slot-locked';
    END IF;
    DELETE FROM pulse_queue_entries e
    USING pulse_slots sl
    WHERE e.slot_id = sl.slot_id AND sl.starts_at = next_start AND e.player_id = mp.player_id;
    RETURN 'ok';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_mark_ready(session bytea, at timestamptz) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
    phase text := pulse_slot_phase(at, next_start);
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF phase <> 'ready_check' THEN
        RETURN 'not-ready-window';
    END IF;
    UPDATE pulse_queue_entries e
    SET ready_at = at
    FROM pulse_slots sl
    WHERE e.slot_id = sl.slot_id AND sl.starts_at = next_start AND e.player_id = mp.player_id;
    IF NOT FOUND THEN
        RETURN 'not-queued';
    END IF;
    RETURN 'ok';
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION
    pulse_member_player(bytea, timestamptz),
    pulse_my_queue(bytea, timestamptz),
    pulse_join_queue(bytea, timestamptz, text[], text),
    pulse_leave_queue(bytea, timestamptz),
    pulse_mark_ready(bytea, timestamptz),
    pulse_public_state(timestamptz)
    FROM PUBLIC;

GRANT EXECUTE ON FUNCTION pulse_public_state(timestamptz) TO ratings_read, ratings_admin, ratings_player;
GRANT EXECUTE ON FUNCTION
    pulse_my_queue(bytea, timestamptz),
    pulse_join_queue(bytea, timestamptz, text[], text),
    pulse_leave_queue(bytea, timestamptz),
    pulse_mark_ready(bytea, timestamptz)
    TO ratings_player;

-- +goose Down
DROP FUNCTION pulse_mark_ready(bytea, timestamptz);
DROP FUNCTION pulse_leave_queue(bytea, timestamptz);
DROP FUNCTION pulse_join_queue(bytea, timestamptz, text[], text);
DROP FUNCTION pulse_my_queue(bytea, timestamptz);
DROP FUNCTION pulse_member_player(bytea, timestamptz);
DROP FUNCTION pulse_public_state(timestamptz);
DROP FUNCTION pulse_slot_phase(timestamptz, timestamptz);
DROP FUNCTION pulse_next_slot_start(timestamptz);
