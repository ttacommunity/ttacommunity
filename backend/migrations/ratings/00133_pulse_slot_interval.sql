-- Configurable timeslot interval per TTA Pulse season (5, 10, 15, 20, 30 or 60 minutes),
-- editable for ongoing seasons so the next slot cadence updates immediately.
-- +goose Up
ALTER TABLE pulse_seasons
    ADD COLUMN slot_interval_minutes integer NOT NULL DEFAULT 30
        CHECK (slot_interval_minutes IN (5, 10, 15, 20, 30, 60));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_next_slot_start_for(at timestamptz, interval_mins integer) RETURNS timestamptz
    LANGUAGE sql IMMUTABLE
    AS $$
    SELECT date_trunc('hour', at)
        + ((floor(extract(minute FROM at) / interval_mins)::integer + 1) * interval_mins) * interval '1 minute'
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_next_slot_start(at timestamptz) RETURNS timestamptz
    LANGUAGE plpgsql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    iv integer;
BEGIN
    SELECT slot_interval_minutes INTO iv
    FROM pulse_seasons
    WHERE starts_at <= pulse_next_slot_start_for(at, slot_interval_minutes)
      AND ends_at > pulse_next_slot_start_for(at, slot_interval_minutes)
    ORDER BY starts_at DESC
    LIMIT 1;
    RETURN pulse_next_slot_start_for(at, coalesce(iv, 30));
END
$$;
-- +goose StatementEnd

DROP FUNCTION pulse_public_state(timestamptz);
-- +goose StatementBegin
CREATE FUNCTION pulse_public_state(at timestamptz)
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
        slot_interval_minutes integer,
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
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_public_state(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_public_state(timestamptz) TO ratings_read, ratings_admin, ratings_player;

-- +goose Down
DROP FUNCTION pulse_public_state(timestamptz);
-- +goose StatementBegin
CREATE FUNCTION pulse_public_state(at timestamptz)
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
        s.slug, s.name, s.starts_at, s.ends_at, s.speed, s.card_set, s.rules,
        s.custom_reserve_seconds, s.seating_2v2,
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
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_public_state(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_public_state(timestamptz) TO ratings_read, ratings_admin, ratings_player;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_next_slot_start(at timestamptz) RETURNS timestamptz
    LANGUAGE sql IMMUTABLE
    AS $$
    SELECT date_trunc('hour', at)
        + CASE WHEN extract(minute FROM at) < 30 THEN interval '30 minutes' ELSE interval '1 hour' END
$$;
-- +goose StatementEnd

DROP FUNCTION pulse_next_slot_start_for(timestamptz, integer);

ALTER TABLE pulse_seasons DROP COLUMN slot_interval_minutes;
