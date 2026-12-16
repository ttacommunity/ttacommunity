-- TTA Pulse ready-check notifications: optional Discord Bot DM preference and
-- browser/mobile Web Push (VAPID) subscriptions, plus per-slot notified_at tracking.
-- +goose Up
ALTER TABLE pulse_player_preferences
    ADD COLUMN notify_discord boolean NOT NULL DEFAULT false;

ALTER TABLE pulse_queue_entries
    ADD COLUMN notified_at timestamptz;

CREATE TABLE pulse_push_subscriptions (
    subscription_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    player_id       bigint NOT NULL REFERENCES players (player_id) ON DELETE CASCADE,
    endpoint        text NOT NULL UNIQUE,
    p256dh          text NOT NULL,
    auth            text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX pulse_push_subscriptions_player_idx ON pulse_push_subscriptions (player_id);

REVOKE ALL ON TABLE pulse_push_subscriptions FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE pulse_push_subscriptions TO ratings_admin;
GRANT USAGE, SELECT ON SEQUENCE pulse_push_subscriptions_subscription_id_seq TO ratings_admin;

DROP FUNCTION pulse_my_preferences(bytea, timestamptz);
-- +goose StatementBegin
CREATE FUNCTION pulse_my_preferences(session bytea, at timestamptz)
    RETURNS TABLE (
        refusal text,
        modes text[],
        fallback_modes text[],
        partner_name text,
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
    pname text;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text[], NULL::text[], NULL::text, NULL::timestamptz, false, false;
        RETURN;
    END IF;

    SELECT * INTO pref FROM pulse_player_preferences WHERE player_id = mp.player_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, ARRAY[]::text[], ARRAY[]::text[], NULL::text, NULL::timestamptz, false, false;
        RETURN;
    END IF;

    IF pref.partner_player_id IS NOT NULL THEN
        SELECT p.name INTO pname FROM players p WHERE p.player_id = pref.partner_player_id;
    END IF;

    RETURN QUERY SELECT NULL::text, pref.modes, pref.fallback_modes, pname, pref.updated_at, pref.auto_requeue, pref.notify_discord;
END
$$;
-- +goose StatementEnd

DROP FUNCTION pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean);
-- +goose StatementBegin
CREATE FUNCTION pulse_save_preferences_tiered(
    session bytea,
    at timestamptz,
    req_modes text[],
    req_fallback text[],
    partner_name text,
    req_auto_requeue boolean DEFAULT false,
    req_notify_discord boolean DEFAULT false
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

    INSERT INTO pulse_player_preferences (player_id, modes, fallback_modes, partner_player_id, updated_at, auto_requeue, notify_discord)
    VALUES (mp.player_id, pref, fb, partner_pid, at, coalesce(req_auto_requeue, false), coalesce(req_notify_discord, false))
    ON CONFLICT (player_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_player_id = EXCLUDED.partner_player_id,
        updated_at = EXCLUDED.updated_at,
        auto_requeue = EXCLUDED.auto_requeue,
        notify_discord = EXCLUDED.notify_discord;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_save_push_subscription(
    session bytea,
    at timestamptz,
    req_endpoint text,
    req_p256dh text,
    req_auth text
) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF req_endpoint IS NULL OR left(req_endpoint, 8) <> 'https://' OR length(req_endpoint) > 2048 THEN
        RETURN 'bad-endpoint';
    END IF;
    IF req_p256dh IS NULL OR length(trim(req_p256dh)) = 0 OR req_auth IS NULL OR length(trim(req_auth)) = 0 THEN
        RETURN 'bad-keys';
    END IF;

    INSERT INTO pulse_push_subscriptions (player_id, endpoint, p256dh, auth, created_at)
    VALUES (mp.player_id, req_endpoint, trim(req_p256dh), trim(req_auth), at)
    ON CONFLICT (endpoint) DO UPDATE SET
        player_id = EXCLUDED.player_id,
        p256dh = EXCLUDED.p256dh,
        auth = EXCLUDED.auth,
        created_at = EXCLUDED.created_at;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_delete_push_subscription(
    session bytea,
    at timestamptz,
    req_endpoint text
) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF req_endpoint IS NULL OR length(trim(req_endpoint)) = 0 THEN
        DELETE FROM pulse_push_subscriptions WHERE player_id = mp.player_id;
    ELSE
        DELETE FROM pulse_push_subscriptions WHERE player_id = mp.player_id AND endpoint = req_endpoint;
    END IF;
    RETURN 'ok';
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean, boolean),
    pulse_save_push_subscription(bytea, timestamptz, text, text, text),
    pulse_delete_push_subscription(bytea, timestamptz, text)
    FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean, boolean),
    pulse_save_push_subscription(bytea, timestamptz, text, text, text),
    pulse_delete_push_subscription(bytea, timestamptz, text)
    TO ratings_player;

-- +goose Down
DROP FUNCTION pulse_delete_push_subscription(bytea, timestamptz, text);
DROP FUNCTION pulse_save_push_subscription(bytea, timestamptz, text, text, text);
DROP FUNCTION pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean, boolean);
DROP FUNCTION pulse_my_preferences(bytea, timestamptz);

DROP TABLE pulse_push_subscriptions;
ALTER TABLE pulse_queue_entries DROP COLUMN notified_at;
ALTER TABLE pulse_player_preferences DROP COLUMN notify_discord;

-- +goose StatementBegin
CREATE FUNCTION pulse_my_preferences(session bytea, at timestamptz)
    RETURNS TABLE (refusal text, modes text[], fallback_modes text[], partner_name text, updated_at timestamptz, auto_requeue boolean)
    LANGUAGE plpgsql SECURITY DEFINER SET search_path TO public, pg_temp AS $$
DECLARE mp record; pref pulse_player_preferences%ROWTYPE; pname text;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN RETURN QUERY SELECT mp.refusal, NULL::text[], NULL::text[], NULL::text, NULL::timestamptz, false; RETURN; END IF;
    SELECT * INTO pref FROM pulse_player_preferences WHERE player_id = mp.player_id;
    IF NOT FOUND THEN RETURN QUERY SELECT NULL::text, ARRAY[]::text[], ARRAY[]::text[], NULL::text, NULL::timestamptz, false; RETURN; END IF;
    IF pref.partner_player_id IS NOT NULL THEN SELECT p.name INTO pname FROM players p WHERE p.player_id = pref.partner_player_id; END IF;
    RETURN QUERY SELECT NULL::text, pref.modes, pref.fallback_modes, pname, pref.updated_at, pref.auto_requeue;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pulse_save_preferences_tiered(session bytea, at timestamptz, req_modes text[], req_fallback text[], partner_name text, req_auto_requeue boolean DEFAULT false) RETURNS text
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
    INSERT INTO pulse_player_preferences (player_id, modes, fallback_modes, partner_player_id, updated_at, auto_requeue) VALUES (mp.player_id, pref, fb, partner_pid, at, coalesce(req_auto_requeue, false))
    ON CONFLICT (player_id) DO UPDATE SET modes = EXCLUDED.modes, fallback_modes = EXCLUDED.fallback_modes, partner_player_id = EXCLUDED.partner_player_id, updated_at = EXCLUDED.updated_at, auto_requeue = EXCLUDED.auto_requeue;
    RETURN 'ok';
END $$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean)
    FROM PUBLIC;
GRANT EXECUTE ON FUNCTION
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences_tiered(bytea, timestamptz, text[], text[], text, boolean)
    TO ratings_player;
