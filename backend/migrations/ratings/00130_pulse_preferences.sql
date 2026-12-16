-- Saved default TTA Pulse game preferences per player (preferred mode order and
-- optional default fixed 2v2 partner), editable from /account and auto-filled on /pulse.
-- +goose Up
CREATE TABLE pulse_player_preferences (
    player_id bigint PRIMARY KEY REFERENCES players ON DELETE CASCADE,
    modes text[] NOT NULL CHECK (
        cardinality(modes) >= 1
        AND modes <@ ARRAY['1v1', '3p', '4p', '2v2_fixed', '2v2_random']
    ),
    partner_player_id bigint REFERENCES players ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (partner_player_id IS NULL OR partner_player_id <> player_id),
    CHECK (('2v2_fixed' = ANY(modes)) = (partner_player_id IS NOT NULL))
);

REVOKE SELECT ON pulse_player_preferences FROM ratings_read;
GRANT SELECT ON pulse_player_preferences TO ratings_backup;
GRANT SELECT, INSERT, UPDATE, DELETE ON pulse_player_preferences TO ratings_admin;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_my_preferences(session bytea, at timestamptz)
    RETURNS TABLE (
        refusal text,
        modes text[],
        partner_name text,
        updated_at timestamptz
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
        RETURN QUERY SELECT mp.refusal, NULL::text[], NULL::text, NULL::timestamptz;
        RETURN;
    END IF;

    SELECT * INTO pref FROM pulse_player_preferences WHERE player_id = mp.player_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, ARRAY[]::text[], NULL::text, NULL::timestamptz;
        RETURN;
    END IF;

    IF pref.partner_player_id IS NOT NULL THEN
        SELECT p.name INTO pname FROM players p WHERE p.player_id = pref.partner_player_id;
    END IF;

    RETURN QUERY SELECT NULL::text, pref.modes, pname, pref.updated_at;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_save_preferences(session bytea, at timestamptz, req_modes text[], partner_name text) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    partner_pid bigint;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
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

    INSERT INTO pulse_player_preferences (player_id, modes, partner_player_id, updated_at)
    VALUES (mp.player_id, req_modes, partner_pid, at)
    ON CONFLICT (player_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        partner_player_id = EXCLUDED.partner_player_id,
        updated_at = EXCLUDED.updated_at;

    RETURN 'ok';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_clear_preferences(session bytea, at timestamptz) RETURNS text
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
    DELETE FROM pulse_player_preferences WHERE player_id = mp.player_id;
    RETURN 'ok';
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences(bytea, timestamptz, text[], text),
    pulse_clear_preferences(bytea, timestamptz)
    FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
    pulse_my_preferences(bytea, timestamptz),
    pulse_save_preferences(bytea, timestamptz, text[], text),
    pulse_clear_preferences(bytea, timestamptz)
    TO ratings_player;

-- +goose Down
DROP FUNCTION pulse_clear_preferences(bytea, timestamptz);
DROP FUNCTION pulse_save_preferences(bytea, timestamptz, text[], text);
DROP FUNCTION pulse_my_preferences(bytea, timestamptz);
DROP TABLE pulse_player_preferences;
