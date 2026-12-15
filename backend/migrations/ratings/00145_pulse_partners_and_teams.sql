-- TTA Pulse ordered 2v2 partner priority lists (up to 6 mutual friends) and
-- persistent TTA-themed 2v2 teams with mutually-approved custom renaming.
-- +goose Up

ALTER TABLE pulse_player_preferences
    ADD COLUMN partner_player_ids bigint[] NOT NULL DEFAULT '{}';

UPDATE pulse_player_preferences
SET partner_player_ids = ARRAY[partner_player_id]
WHERE partner_player_id IS NOT NULL;

ALTER TABLE pulse_queue_entries
    ADD COLUMN partner_player_ids bigint[] NOT NULL DEFAULT '{}';

UPDATE pulse_queue_entries
SET partner_player_ids = ARRAY[partner_player_id]
WHERE partner_player_id IS NOT NULL;

CREATE TABLE pulse_teams (
    player_a_id   bigint NOT NULL REFERENCES players (player_id),
    player_b_id   bigint NOT NULL REFERENCES players (player_id),
    name          text NOT NULL,
    proposed_name text,
    proposed_by   bigint REFERENCES players (player_id),
    proposed_at   timestamptz,
    rename_locked boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (player_a_id, player_b_id),
    CHECK (player_a_id < player_b_id),
    CHECK (length(trim(name)) BETWEEN 3 AND 32),
    CHECK (proposed_name IS NULL OR length(trim(proposed_name)) BETWEEN 3 AND 32)
);

CREATE UNIQUE INDEX pulse_teams_name_lower_idx ON pulse_teams (lower(name));

REVOKE ALL ON TABLE pulse_teams FROM PUBLIC;
GRANT SELECT ON TABLE pulse_teams TO ratings_read, ratings_backup;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE pulse_teams TO ratings_admin;

-- +goose StatementBegin
CREATE FUNCTION pulse_resolve_partners(my_pid bigint, req_partners text[])
    RETURNS TABLE (refusal text, pids bigint[])
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    raw_name text;
    pid bigint;
    out_pids bigint[] := ARRAY[]::bigint[];
BEGIN
    IF req_partners IS NULL OR cardinality(req_partners) = 0 THEN
        RETURN QUERY SELECT NULL::text, out_pids;
        RETURN;
    END IF;
    IF cardinality(req_partners) > 6 THEN
        RETURN QUERY SELECT 'bad-partner'::text, NULL::bigint[];
        RETURN;
    END IF;
    FOREACH raw_name IN ARRAY req_partners LOOP
        IF raw_name IS NULL OR length(trim(raw_name)) = 0 THEN
            RETURN QUERY SELECT 'bad-partner'::text, NULL::bigint[];
            RETURN;
        END IF;
        SELECT p.player_id INTO pid
        FROM players p
        WHERE lower(p.name) = lower(trim(raw_name))
        ORDER BY p.player_id
        LIMIT 1;
        IF pid IS NULL OR pid = my_pid OR pid = ANY(out_pids) THEN
            RETURN QUERY SELECT 'bad-partner'::text, NULL::bigint[];
            RETURN;
        END IF;
        out_pids := array_append(out_pids, pid);
    END LOOP;
    RETURN QUERY SELECT NULL::text, out_pids;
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
        partner_names text[],
        updated_at timestamptz,
        auto_requeue boolean,
        notify_discord boolean
    )
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    pref pulse_player_preferences%ROWTYPE;
    pnames text[] := ARRAY[]::text[];
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text[], NULL::text[], NULL::text, NULL::text[], NULL::timestamptz, false, false;
        RETURN;
    END IF;

    SELECT * INTO pref FROM pulse_player_preferences WHERE player_id = mp.player_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], NULL::timestamptz, false, false;
        RETURN;
    END IF;

    IF cardinality(pref.partner_player_ids) > 0 THEN
        SELECT coalesce(array_agg(p.name ORDER BY u.ord), ARRAY[]::text[]) INTO pnames
        FROM unnest(pref.partner_player_ids) WITH ORDINALITY AS u(pid, ord)
        JOIN players p ON p.player_id = u.pid;
    END IF;

    RETURN QUERY SELECT NULL::text, pref.modes, pref.fallback_modes, pnames[1], pnames, pref.updated_at, pref.auto_requeue, pref.notify_discord;
END
$$;
-- +goose StatementEnd

DROP FUNCTION pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean, boolean);
-- +goose StatementBegin
CREATE FUNCTION pulse_save_preferences_tiered(
    session bytea,
    at timestamptz,
    req_modes text[],
    req_fallback text[],
    req_partners text[],
    req_auto_requeue boolean DEFAULT false,
    req_notify_discord boolean DEFAULT false
) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    resolved record;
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

    SELECT * INTO resolved FROM pulse_resolve_partners(mp.player_id, req_partners);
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

    INSERT INTO pulse_player_preferences (player_id, modes, fallback_modes, partner_player_id, partner_player_ids, updated_at, auto_requeue, notify_discord)
    VALUES (mp.player_id, pref, fb, resolved.pids[1], resolved.pids, at, coalesce(req_auto_requeue, false), coalesce(req_notify_discord, false))
    ON CONFLICT (player_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_player_id = EXCLUDED.partner_player_id,
        partner_player_ids = EXCLUDED.partner_player_ids,
        updated_at = EXCLUDED.updated_at,
        auto_requeue = EXCLUDED.auto_requeue,
        notify_discord = EXCLUDED.notify_discord;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd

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
        partner_names text[],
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
    sid bigint;
    q pulse_queue_entries%ROWTYPE;
    pnames text[] := ARRAY[]::text[];
    mutual boolean := false;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text, next_start, false, NULL::text[], NULL::text[], NULL::text, NULL::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    SELECT s.slot_id INTO sid FROM pulse_slots s WHERE s.starts_at = next_start;
    IF sid IS NULL THEN
        RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    SELECT * INTO q FROM pulse_queue_entries WHERE slot_id = sid AND player_id = mp.player_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    IF cardinality(q.partner_player_ids) > 0 THEN
        SELECT coalesce(array_agg(p.name ORDER BY u.ord), ARRAY[]::text[]) INTO pnames
        FROM unnest(q.partner_player_ids) WITH ORDINALITY AS u(pid, ord)
        JOIN players p ON p.player_id = u.pid;

        SELECT EXISTS (
            SELECT 1 FROM pulse_queue_entries q2
            WHERE q2.slot_id = sid
              AND q2.player_id = ANY(q.partner_player_ids)
              AND mp.player_id = ANY(q2.partner_player_ids)
        ) INTO mutual;
    END IF;

    RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, true, q.modes, q.fallback_modes, pnames[1], pnames, mutual, q.ready_at, q.auto_requeue;
END
$$;
-- +goose StatementEnd

DROP FUNCTION pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text, boolean);
-- +goose StatementBegin
CREATE FUNCTION pulse_join_queue_tiered(
    session bytea,
    at timestamptz,
    req_modes text[],
    req_fallback text[],
    req_partners text[],
    req_auto_requeue boolean DEFAULT false
) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    resolved record;
    next_start timestamptz := pulse_next_slot_start(at);
    phase text := pulse_slot_phase(at, next_start);
    sid bigint;
    season_id_val bigint;
    season_starts_at timestamptz;
    season_ends_at timestamptz;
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

    SELECT * INTO resolved FROM pulse_resolve_partners(mp.player_id, req_partners);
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
    ON CONFLICT (starts_at) DO UPDATE SET state = EXCLUDED.state
    RETURNING slot_id INTO sid;

    INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes, fallback_modes, partner_player_id, partner_player_ids, joined_at, auto_requeue)
    VALUES (sid, mp.player_id, mp.cge_login, pref, fb, resolved.pids[1], resolved.pids, at, coalesce(req_auto_requeue, false))
    ON CONFLICT (slot_id, player_id) DO UPDATE SET
        cge_login = EXCLUDED.cge_login,
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_player_id = EXCLUDED.partner_player_id,
        partner_player_ids = EXCLUDED.partner_player_ids,
        auto_requeue = EXCLUDED.auto_requeue;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_my_teams(session bytea, at timestamptz)
    RETURNS TABLE (
        refusal text,
        partner_name text,
        team_name text,
        proposed_name text,
        proposed_by_me boolean,
        rename_locked boolean
    )
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text, NULL::text, NULL::text, false, false;
        RETURN;
    END IF;

    RETURN QUERY
    SELECT
        NULL::text,
        CASE WHEN t.player_a_id = mp.player_id THEN pb.name ELSE pa.name END,
        t.name,
        t.proposed_name,
        coalesce(t.proposed_by = mp.player_id, false),
        t.rename_locked
    FROM pulse_teams t
    JOIN players pa ON pa.player_id = t.player_a_id
    JOIN players pb ON pb.player_id = t.player_b_id
    WHERE t.player_a_id = mp.player_id OR t.player_b_id = mp.player_id
    ORDER BY t.updated_at DESC, t.name ASC;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_propose_team_name(session bytea, at timestamptz, req_partner text, req_name text)
    RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    partner_pid bigint;
    lo bigint;
    hi bigint;
    cleaned text := trim(coalesce(req_name, ''));
    t pulse_teams%ROWTYPE;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF length(cleaned) < 3 OR length(cleaned) > 32 THEN
        RETURN 'bad-team-name';
    END IF;

    SELECT p.player_id INTO partner_pid
    FROM players p
    WHERE lower(p.name) = lower(trim(coalesce(req_partner, '')))
    ORDER BY p.player_id
    LIMIT 1;
    IF partner_pid IS NULL OR partner_pid = mp.player_id THEN
        RETURN 'team-not-found';
    END IF;

    lo := least(mp.player_id, partner_pid);
    hi := greatest(mp.player_id, partner_pid);

    SELECT * INTO t FROM pulse_teams WHERE player_a_id = lo AND player_b_id = hi;
    IF NOT FOUND THEN
        RETURN 'team-not-found';
    END IF;
    IF t.rename_locked THEN
        RETURN 'team-locked';
    END IF;
    IF EXISTS (
        SELECT 1 FROM pulse_teams o
        WHERE lower(o.name) = lower(cleaned)
          AND NOT (o.player_a_id = lo AND o.player_b_id = hi)
    ) THEN
        RETURN 'team-name-taken';
    END IF;

    UPDATE pulse_teams
    SET proposed_name = cleaned,
        proposed_by = mp.player_id,
        proposed_at = at,
        updated_at = at
    WHERE player_a_id = lo AND player_b_id = hi;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_respond_team_name(session bytea, at timestamptz, req_partner text, accept boolean)
    RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    partner_pid bigint;
    lo bigint;
    hi bigint;
    t pulse_teams%ROWTYPE;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;

    SELECT p.player_id INTO partner_pid
    FROM players p
    WHERE lower(p.name) = lower(trim(coalesce(req_partner, '')))
    ORDER BY p.player_id
    LIMIT 1;
    IF partner_pid IS NULL OR partner_pid = mp.player_id THEN
        RETURN 'team-not-found';
    END IF;

    lo := least(mp.player_id, partner_pid);
    hi := greatest(mp.player_id, partner_pid);

    SELECT * INTO t FROM pulse_teams WHERE player_a_id = lo AND player_b_id = hi;
    IF NOT FOUND THEN
        RETURN 'team-not-found';
    END IF;
    IF t.proposed_name IS NULL THEN
        RETURN 'no-proposal';
    END IF;
    IF NOT accept THEN
        UPDATE pulse_teams
        SET proposed_name = NULL, proposed_by = NULL, proposed_at = NULL, updated_at = at
        WHERE player_a_id = lo AND player_b_id = hi;
        RETURN 'ok';
    END IF;
    IF t.rename_locked THEN
        RETURN 'team-locked';
    END IF;
    IF t.proposed_by = mp.player_id THEN
        RETURN 'cannot-self-approve';
    END IF;
    IF EXISTS (
        SELECT 1 FROM pulse_teams o
        WHERE lower(o.name) = lower(t.proposed_name)
          AND NOT (o.player_a_id = lo AND o.player_b_id = hi)
    ) THEN
        RETURN 'team-name-taken';
    END IF;

    UPDATE pulse_teams
    SET name = t.proposed_name,
        proposed_name = NULL,
        proposed_by = NULL,
        proposed_at = NULL,
        updated_at = at
    WHERE player_a_id = lo AND player_b_id = hi;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION
    pulse_resolve_partners(bigint, text[]),
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text[], boolean, boolean),
    pulse_my_queue(bytea, timestamptz),
    pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text[], boolean),
    pulse_my_teams(bytea, timestamptz),
    pulse_propose_team_name(bytea, timestamptz, text, text),
    pulse_respond_team_name(bytea, timestamptz, text, boolean)
    FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text[], boolean, boolean),
    pulse_my_queue(bytea, timestamptz),
    pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text[], boolean),
    pulse_my_teams(bytea, timestamptz),
    pulse_propose_team_name(bytea, timestamptz, text, text),
    pulse_respond_team_name(bytea, timestamptz, text, boolean)
    TO ratings_player;

-- +goose Down
DROP FUNCTION pulse_respond_team_name(bytea, timestamptz, text, boolean);
DROP FUNCTION pulse_propose_team_name(bytea, timestamptz, text, text);
DROP FUNCTION pulse_my_teams(bytea, timestamptz);
DROP FUNCTION pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text[], boolean);
DROP FUNCTION pulse_my_queue(bytea, timestamptz);
DROP FUNCTION pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text[], boolean, boolean);
DROP FUNCTION pulse_my_preferences(bytea, timestamptz);
DROP FUNCTION pulse_resolve_partners(bigint, text[]);
DROP TABLE pulse_teams;
ALTER TABLE pulse_queue_entries DROP COLUMN partner_player_ids;
ALTER TABLE pulse_player_preferences DROP COLUMN partner_player_ids;

-- +goose StatementBegin
CREATE FUNCTION pulse_my_preferences(session bytea, at timestamptz)
    RETURNS TABLE (refusal text, modes text[], fallback_modes text[], partner_name text, updated_at timestamptz, auto_requeue boolean, notify_discord boolean)
    LANGUAGE plpgsql SECURITY DEFINER SET search_path TO public, pg_temp AS $$
DECLARE mp record; pref pulse_player_preferences%ROWTYPE; pname text;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN RETURN QUERY SELECT mp.refusal, NULL::text[], NULL::text[], NULL::text, NULL::timestamptz, false, false; RETURN; END IF;
    SELECT * INTO pref FROM pulse_player_preferences WHERE player_id = mp.player_id;
    IF NOT FOUND THEN RETURN QUERY SELECT NULL::text, ARRAY[]::text[], ARRAY[]::text[], NULL::text, NULL::timestamptz, false, false; RETURN; END IF;
    IF pref.partner_player_id IS NOT NULL THEN SELECT p.name INTO pname FROM players p WHERE p.player_id = pref.partner_player_id; END IF;
    RETURN QUERY SELECT NULL::text, pref.modes, pref.fallback_modes, pname, pref.updated_at, pref.auto_requeue, pref.notify_discord;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_save_preferences_tiered(session bytea, at timestamptz, req_modes text[], req_fallback text[], partner_name text, req_auto_requeue boolean DEFAULT false, req_notify_discord boolean DEFAULT false) RETURNS text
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
    INSERT INTO pulse_player_preferences (player_id, modes, fallback_modes, partner_player_id, updated_at, auto_requeue, notify_discord)
    VALUES (mp.player_id, pref, fb, partner_pid, at, coalesce(req_auto_requeue, false), coalesce(req_notify_discord, false))
    ON CONFLICT (player_id) DO UPDATE SET modes = EXCLUDED.modes, fallback_modes = EXCLUDED.fallback_modes, partner_player_id = EXCLUDED.partner_player_id, updated_at = EXCLUDED.updated_at, auto_requeue = EXCLUDED.auto_requeue, notify_discord = EXCLUDED.notify_discord;
    RETURN 'ok';
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_my_queue(session bytea, at timestamptz)
    RETURNS TABLE (refusal text, cge_login text, slot_starts_at timestamptz, queued boolean, modes text[], fallback_modes text[], partner_name text, partner_mutual boolean, ready_at timestamptz, auto_requeue boolean)
    LANGUAGE plpgsql SECURITY DEFINER SET search_path TO public, pg_temp AS $$
DECLARE mp record; next_start timestamptz := pulse_next_slot_start(at); sid bigint; q pulse_queue_entries%ROWTYPE; pname text; mutual boolean := false;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN RETURN QUERY SELECT mp.refusal, NULL::text, next_start, false, NULL::text[], NULL::text[], NULL::text, false, NULL::timestamptz, false; RETURN; END IF;
    SELECT s.slot_id INTO sid FROM pulse_slots s WHERE s.starts_at = next_start;
    IF sid IS NULL THEN RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, false, NULL::timestamptz, false; RETURN; END IF;
    SELECT * INTO q FROM pulse_queue_entries WHERE slot_id = sid AND player_id = mp.player_id;
    IF NOT FOUND THEN RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, false, NULL::timestamptz, false; RETURN; END IF;
    IF q.partner_player_id IS NOT NULL THEN
        SELECT p.name INTO pname FROM players p WHERE p.player_id = q.partner_player_id;
        SELECT EXISTS (SELECT 1 FROM pulse_queue_entries q2 WHERE q2.slot_id = sid AND q2.player_id = q.partner_player_id AND q2.partner_player_id = mp.player_id) INTO mutual;
    END IF;
    RETURN QUERY SELECT NULL::text, mp.cge_login, next_start, true, q.modes, q.fallback_modes, pname, mutual, q.ready_at, q.auto_requeue;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_join_queue_tiered(session bytea, at timestamptz, req_modes text[], req_fallback text[], partner_name text, req_auto_requeue boolean DEFAULT false) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER SET search_path TO public, pg_temp AS $$
DECLARE mp record; next_start timestamptz := pulse_next_slot_start(at); phase text := pulse_slot_phase(at, next_start); sid bigint; season_id_val bigint; season_starts_at timestamptz; season_ends_at timestamptz; partner_pid bigint; pref text[] := coalesce(req_modes, ARRAY[]::text[]); fb text[] := coalesce(req_fallback, ARRAY[]::text[]); all_modes text[] := pref || fb;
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
    SELECT ps.season_id, ps.starts_at, ps.ends_at INTO season_id_val, season_starts_at, season_ends_at FROM pulse_seasons ps WHERE ps.starts_at <= next_start AND ps.ends_at > next_start ORDER BY ps.starts_at DESC LIMIT 1;
    IF NOT FOUND THEN RETURN 'no-season'; END IF;
    IF (season_ends_at - season_starts_at) > interval '14 days' AND next_start >= season_ends_at - interval '14 days' THEN
        IF NOT EXISTS (SELECT 1 FROM pulse_matches pm JOIN pulse_match_players pmp ON pmp.match_id = pm.match_id WHERE pm.season_id = season_id_val AND pm.state = 'finished' AND pmp.player_id = mp.player_id) THEN RETURN 'season-closing'; END IF;
    END IF;
    INSERT INTO pulse_slots (season_id, starts_at, state) VALUES (season_id_val, next_start, phase) ON CONFLICT (starts_at) DO UPDATE SET state = EXCLUDED.state RETURNING slot_id INTO sid;
    INSERT INTO pulse_queue_entries (slot_id, player_id, cge_login, modes, fallback_modes, partner_player_id, joined_at, auto_requeue) VALUES (sid, mp.player_id, mp.cge_login, pref, fb, partner_pid, at, coalesce(req_auto_requeue, false))
    ON CONFLICT (slot_id, player_id) DO UPDATE SET cge_login = EXCLUDED.cge_login, modes = EXCLUDED.modes, fallback_modes = EXCLUDED.fallback_modes, partner_player_id = EXCLUDED.partner_player_id, auto_requeue = EXCLUDED.auto_requeue;
    RETURN 'ok';
END $$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean, boolean),
    pulse_my_queue(bytea, timestamptz),
    pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text, boolean)
    FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean, boolean),
    pulse_my_queue(bytea, timestamptz),
    pulse_join_queue_tiered(bytea, timestamptz, text[], text[], text, boolean)
    TO ratings_player;
