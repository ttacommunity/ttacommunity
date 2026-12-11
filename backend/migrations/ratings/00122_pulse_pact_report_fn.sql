-- TTA Pulse pact violation reporting SECURITY DEFINER function for ratings_player.
-- Allows a signed-in participant of a Pulse match to flag an accepted pact for moderator review.
-- +goose Up

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_report_pact(
    session bytea,
    at timestamptz,
    p_match_id bigint,
    p_accused_name text,
    p_note text
)
    RETURNS TABLE (status text, report_id bigint)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    accused_pid bigint;
    rid bigint;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::bigint;
        RETURN;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pulse_matches m WHERE m.match_id = p_match_id) THEN
        RETURN QUERY SELECT 'not-found'::text, NULL::bigint;
        RETURN;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pulse_match_players p
        WHERE p.match_id = p_match_id AND p.player_id = mp.player_id
    ) THEN
        RETURN QUERY SELECT 'not-participant'::text, NULL::bigint;
        RETURN;
    END IF;

    IF p_accused_name IS NOT NULL AND length(trim(p_accused_name)) > 0 THEN
        SELECT pl.player_id INTO accused_pid
        FROM pulse_match_players mp2
        JOIN players pl USING (player_id)
        WHERE mp2.match_id = p_match_id
          AND (lower(pl.name) = lower(trim(p_accused_name)) OR lower(mp2.cge_login) = lower(trim(p_accused_name)))
        LIMIT 1;
        IF accused_pid IS NULL OR accused_pid = mp.player_id THEN
            RETURN QUERY SELECT 'bad-accused'::text, NULL::bigint;
            RETURN;
        END IF;
    END IF;

    IF EXISTS (
        SELECT 1 FROM pulse_pact_reports r
        WHERE r.match_id = p_match_id
          AND r.reporter_player_id = mp.player_id
          AND r.state = 'open'
    ) THEN
        RETURN QUERY SELECT 'already-reported'::text, NULL::bigint;
        RETURN;
    END IF;

    INSERT INTO pulse_pact_reports (match_id, reporter_player_id, accused_player_id, note, created_at)
    VALUES (p_match_id, mp.player_id, accused_pid, left(coalesce(trim(p_note), ''), 1000), at)
    RETURNING pulse_pact_reports.report_id INTO rid;

    RETURN QUERY SELECT 'ok'::text, rid;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_report_pact(bytea, timestamptz, bigint, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_report_pact(bytea, timestamptz, bigint, text, text) TO ratings_player;

-- +goose Down
DROP FUNCTION pulse_report_pact(bytea, timestamptz, bigint, text, text);
