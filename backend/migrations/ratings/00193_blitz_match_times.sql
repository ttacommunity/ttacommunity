-- The time the players of a blitz match agree for it: the latest proposal, with its message, until the opponent
-- accepts it. Anyone sees an agreed time; only the two players and the organisers see a proposal's message.
-- told_at is when the other player was told of the latest proposal or acceptance: null until then.
-- +goose Up
CREATE TABLE blitz_match_times (
    match_id bigint PRIMARY KEY REFERENCES blitz_matches ON DELETE CASCADE,
    proposed_by bigint NOT NULL REFERENCES blitz_entries ON DELETE CASCADE,
    starts_at timestamptz NOT NULL,
    message text NOT NULL DEFAULT '' CHECK (char_length(message) <= 280),
    proposed_at timestamptz NOT NULL,
    agreed_at timestamptz CHECK (agreed_at >= proposed_at),
    told_at timestamptz
);
REVOKE SELECT ON blitz_match_times FROM ratings_read;
GRANT SELECT (match_id, starts_at, agreed_at) ON blitz_match_times TO ratings_read;
GRANT SELECT, DELETE, UPDATE (told_at) ON blitz_match_times TO ratings_admin;
GRANT SELECT ON blitz_match_times TO ratings_backup;

-- set_blitz_match_time answers for the player of session, at at, about the time of their match id: 'propose' a time
-- starts with a message, which reopens an agreed one, or 'accept' the opponent's proposal of starts. It answers
-- 'proposed' or 'agreed', a refusal of blitz_report_target's, 'decided' once the match has a result, 'past' for a
-- time not after at, 'changed' when the proposal is no longer for starts, or 'bad-time' for anything else.
-- +goose StatementBegin
CREATE FUNCTION set_blitz_match_time(session bytea, at timestamptz, slug text, edition text, id bigint, answer text,
                                     starts timestamptz, message text) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    t record;
    p record;
BEGIN
    IF answer NOT IN ('propose', 'accept') OR starts IS NULL OR message IS NULL OR char_length(message) > 280
       OR (answer = 'accept' AND message <> '') THEN
        RETURN 'bad-time';
    END IF;
    SELECT * INTO t FROM blitz_report_target(session, at, slug, edition, id);
    IF t.status <> 'ok' THEN
        RETURN t.status;
    END IF;
    IF (SELECT m.result FROM blitz_matches m WHERE m.match_id = id) IS NOT NULL THEN
        RETURN 'decided';
    END IF;
    IF starts <= at THEN
        RETURN 'past';
    END IF;
    IF answer = 'propose' THEN
        INSERT INTO blitz_match_times (match_id, proposed_by, starts_at, message, proposed_at)
        VALUES (id, t.entry, starts, set_blitz_match_time.message, at)
        ON CONFLICT (match_id) DO UPDATE SET proposed_by = EXCLUDED.proposed_by, starts_at = EXCLUDED.starts_at,
            message = EXCLUDED.message, proposed_at = EXCLUDED.proposed_at, agreed_at = NULL, told_at = NULL;
    ELSE
        SELECT * INTO p FROM blitz_match_times mt WHERE mt.match_id = id;
        IF NOT FOUND OR p.proposed_by = t.entry OR p.agreed_at IS NOT NULL THEN
            RETURN 'bad-time';
        END IF;
        IF p.starts_at <> starts THEN
            RETURN 'changed';
        END IF;
        UPDATE blitz_match_times SET agreed_at = at, told_at = NULL WHERE match_id = id;
    END IF;
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', 'blitz.match.time', id::text, jsonb_build_object('account', t.account, 'answer', answer, 'starts', starts));
    RETURN CASE answer WHEN 'propose' THEN 'proposed' ELSE 'agreed' END;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION set_blitz_match_time(bytea, timestamptz, text, text, bigint, text, timestamptz, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION set_blitz_match_time(bytea, timestamptz, text, text, bigint, text, timestamptz, text) TO ratings_player;

-- blitz_match_time is the time of match id as a player of it, signed in with session at at, sees it: who proposed it
-- (their entry), when, its message, and when it was agreed (null while it waits). No row for anyone else.
-- +goose StatementBegin
CREATE FUNCTION blitz_match_time(session bytea, at timestamptz, id bigint,
                                 OUT proposed_by bigint, OUT starts_at timestamptz, OUT message text, OUT agreed_at timestamptz)
    RETURNS SETOF record
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT mt.proposed_by, mt.starts_at, mt.message, mt.agreed_at
    FROM blitz_match_times mt JOIN blitz_matches m USING (match_id)
    JOIN blitz_entries x ON x.entry_id IN (m.entry_a, m.entry_b)
    JOIN accounts a ON a.member_id = x.member_id JOIN logins l ON l.account_id = a.account_id
    JOIN player_sessions s ON s.login_id = l.login_id
    WHERE mt.match_id = id AND s.token_hash = session AND s.expires_at > at
    LIMIT 1
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION blitz_match_time(bytea, timestamptz, bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION blitz_match_time(bytea, timestamptz, bigint) TO ratings_player;

-- +goose Down
DROP FUNCTION blitz_match_time(bytea, timestamptz, bigint);
DROP FUNCTION set_blitz_match_time(bytea, timestamptz, text, text, bigint, text, timestamptz, text);
DROP TABLE blitz_match_times;
