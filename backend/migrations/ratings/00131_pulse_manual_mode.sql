-- Manual-mode support for TTA Pulse before CGE games:manage is live:
-- matches can be launched without the CGE API (assigning Seat 1 as game creator),
-- and participants can submit the final game code and per-seat results manually.
-- +goose Up
ALTER TABLE pulse_matches
    ADD COLUMN manual boolean NOT NULL DEFAULT false,
    ADD COLUMN creator_player_id bigint REFERENCES players ON DELETE RESTRICT,
    ADD COLUMN reported_by_player_id bigint REFERENCES players ON DELETE RESTRICT;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_report_manual_result(
    session bytea,
    at timestamptz,
    p_match_id bigint,
    p_game_code text,
    p_results jsonb
) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    mp record;
    m pulse_matches%ROWTYPE;
    clean_code text;
    seat_count integer;
    given_count integer;
BEGIN
    mp := pulse_member_player(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;

    SELECT * INTO m FROM pulse_matches WHERE match_id = p_match_id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not-found';
    END IF;
    IF NOT m.manual THEN
        RETURN 'not-manual';
    END IF;
    IF m.state NOT IN ('prepared', 'running') THEN
        RETURN 'already-finished';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pulse_match_players p
        WHERE p.match_id = p_match_id AND p.player_id = mp.player_id
    ) THEN
        RETURN 'not-participant';
    END IF;

    clean_code := upper(trim(coalesce(p_game_code, '')));
    IF clean_code = '' THEN
        clean_code := NULL;
    ELSIF clean_code !~ '^[A-Z0-9]{4,16}$' THEN
        RETURN 'bad-code';
    END IF;

    IF p_results IS NULL OR jsonb_typeof(p_results) <> 'array' THEN
        RETURN 'bad-results';
    END IF;

    SELECT count(*) INTO seat_count FROM pulse_match_players WHERE match_id = p_match_id;
    SELECT count(*) INTO given_count
    FROM jsonb_to_recordset(p_results) AS x(seat integer, result text, score integer);
    IF given_count <> seat_count THEN
        RETURN 'bad-results';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM jsonb_to_recordset(p_results) AS x(seat integer, result text, score integer)
        WHERE x.seat IS NULL
           OR x.result NOT IN ('finished', 'resigned', 'timed_out')
           OR (x.result <> 'timed_out' AND x.score IS NULL)
    ) THEN
        RETURN 'bad-results';
    END IF;

    -- Verify every seat of the match is present exactly once.
    IF (
        SELECT count(DISTINCT x.seat)
        FROM jsonb_to_recordset(p_results) AS x(seat integer, result text, score integer)
        JOIN pulse_match_players p ON p.match_id = p_match_id AND p.seat = x.seat
    ) <> seat_count THEN
        RETURN 'bad-results';
    END IF;

    -- Update per-seat results and compute standings (timed_out gets NULL standing & NULL score).
    WITH parsed AS (
        SELECT
            x.seat,
            x.result,
            CASE WHEN x.result = 'timed_out' THEN NULL ELSE x.score END AS eff_score
        FROM jsonb_to_recordset(p_results) AS x(seat integer, result text, score integer)
    ),
    ranked AS (
        SELECT
            seat,
            result,
            eff_score,
            CASE
                WHEN result = 'timed_out' THEN NULL
                ELSE rank() OVER (
                    PARTITION BY (result = 'timed_out')
                    ORDER BY eff_score DESC
                )::smallint
            END AS calc_standing
        FROM parsed
    )
    UPDATE pulse_match_players p
    SET result = r.result,
        score = r.eff_score,
        standing = r.calc_standing
    FROM ranked r
    WHERE p.match_id = p_match_id AND p.seat = r.seat;

    UPDATE pulse_matches
    SET state = 'finished',
        finished_at = at,
        cge_game_code = coalesce(clean_code, cge_game_code),
        reported_by_player_id = mp.player_id
    WHERE match_id = p_match_id;

    RETURN 'ok';
EXCEPTION
    WHEN unique_violation THEN
        RETURN 'duplicate-code';
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_report_manual_result(bytea, timestamptz, bigint, text, jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_report_manual_result(bytea, timestamptz, bigint, text, jsonb) TO ratings_player;

-- +goose Down
DROP FUNCTION pulse_report_manual_result(bytea, timestamptz, bigint, text, jsonb);
ALTER TABLE pulse_matches
    DROP COLUMN reported_by_player_id,
    DROP COLUMN creator_player_id,
    DROP COLUMN manual;
