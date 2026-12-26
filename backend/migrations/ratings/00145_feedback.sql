-- Feedback from players: a signed-in player sends feedback or reports a problem with the site, from the page they
-- were on, and sees what they sent with how it stands and the team's note. Admins and organisers read it in admin and
-- mark it backlogged, actioned or denied, with a note to the player; an admin may delete it. It posts to the webhooks
-- taking the feedback event. A player has at most three open (not yet ruled on) at once.
-- +goose Up
CREATE TABLE feedback (
    feedback_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES accounts ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('feedback', 'problem')),
    message text NOT NULL,
    page text NOT NULL DEFAULT '' CHECK (char_length(page) <= 300 AND (page = '' OR page LIKE '/%')),
    state text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'backlogged', 'actioned', 'denied')),
    note text NOT NULL DEFAULT '' CHECK (char_length(note) <= 1000),
    created_at timestamptz NOT NULL,
    resolved_at timestamptz,
    CONSTRAINT feedback_message_check CHECK (char_length(btrim(message, E' \t\r\n')) BETWEEN 1 AND 2000),
    CONSTRAINT feedback_resolved_check CHECK ((state = 'open') = (resolved_at IS NULL))
);
CREATE INDEX feedback_open ON feedback (account_id) WHERE state = 'open';
GRANT SELECT, UPDATE, DELETE ON feedback TO ratings_admin;
GRANT SELECT ON feedback TO ratings_backup;

ALTER TABLE notification_outbox
    ADD COLUMN feedback_id bigint REFERENCES feedback ON DELETE CASCADE,
    DROP CONSTRAINT notification_outbox_check,
    DROP CONSTRAINT notification_outbox_kind_check,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'blitz_report',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced', 'feedback')),
    ADD CONSTRAINT notification_outbox_check CHECK ((kind = 'sign_up') = (account_id IS NOT NULL)
        AND (kind IN ('blitz_report', 'blitz_thread', 'blitz_deadline')) = (match_id IS NOT NULL)
        AND (kind IN ('feed_failed', 'feed_recovered')) = (feed_id IS NOT NULL) AND (kind = 'rss_item') = (rss_item_id IS NOT NULL)
        AND (kind = 'feedback') = (feedback_id IS NOT NULL));
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'blitz_report', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups', 'feedback']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);

-- send_feedback takes feedback from a session's account and queues its notification: 'ok', or why not ('signed-out',
-- 'too-many' with three open already, 'too-long' or 'empty' for the message, 'bad' for a kind or page the table
-- refuses).
-- +goose StatementBegin
CREATE FUNCTION send_feedback(session bytea, at timestamptz, kind text, message text, page text) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    account bigint;
    id bigint;
    failed text;
BEGIN
    SELECT l.account_id INTO account
    FROM player_sessions s JOIN logins l USING (login_id)
    WHERE s.token_hash = session AND s.expires_at > at;
    IF account IS NULL THEN
        RETURN 'signed-out';
    END IF;
    -- One player's open items are counted one send at a time.
    PERFORM 1 FROM accounts a WHERE a.account_id = account FOR UPDATE;
    IF (SELECT count(*) FROM feedback f WHERE f.account_id = account AND f.state = 'open') >= 3 THEN
        RETURN 'too-many';
    END IF;
    BEGIN
        INSERT INTO feedback (account_id, kind, message, page, created_at)
        VALUES (account, send_feedback.kind, btrim(send_feedback.message, E' \t\r\n'), send_feedback.page, at)
        RETURNING feedback_id INTO id;
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS failed = CONSTRAINT_NAME;
        IF failed = 'feedback_message_check' THEN
            RETURN CASE WHEN btrim(send_feedback.message, E' \t\r\n') = '' THEN 'empty' ELSE 'too-long' END;
        END IF;
        RETURN 'bad';
    END;
    INSERT INTO notification_outbox (kind, feedback_id, created_at, next_at) VALUES ('feedback', id, at, at);
    RETURN 'ok';
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION send_feedback(bytea, timestamptz, text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION send_feedback(bytea, timestamptz, text, text, text) TO ratings_player;

-- own_feedback is the feedback a session's account sent, newest first, with how it stands and the team's note.
-- +goose StatementBegin
CREATE FUNCTION own_feedback(session bytea, at timestamptz)
    RETURNS TABLE (feedback_id bigint, kind text, message text, page text, state text, note text, created_at timestamptz,
                   resolved_at timestamptz)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT f.feedback_id, f.kind, f.message, f.page, f.state, f.note, f.created_at, f.resolved_at
    FROM player_sessions s JOIN logins l USING (login_id) JOIN feedback f ON f.account_id = l.account_id
    WHERE s.token_hash = session AND s.expires_at > at
    ORDER BY f.feedback_id DESC
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION own_feedback(bytea, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION own_feedback(bytea, timestamptz) TO ratings_player;

-- +goose Down
DROP FUNCTION own_feedback(bytea, timestamptz);
DROP FUNCTION send_feedback(bytea, timestamptz, text, text, text);
DELETE FROM notification_outbox WHERE kind = 'feedback';
UPDATE notification_endpoints SET events = array_remove(events, 'feedback') WHERE 'feedback' = ANY(events);
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'blitz_report', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);
ALTER TABLE notification_outbox
    DROP CONSTRAINT notification_outbox_check,
    DROP CONSTRAINT notification_outbox_kind_check,
    DROP COLUMN feedback_id,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'blitz_report',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced')),
    ADD CONSTRAINT notification_outbox_check CHECK ((kind = 'sign_up') = (account_id IS NOT NULL)
        AND (kind IN ('blitz_report', 'blitz_thread', 'blitz_deadline')) = (match_id IS NOT NULL)
        AND (kind IN ('feed_failed', 'feed_recovered')) = (feed_id IS NOT NULL) AND (kind = 'rss_item') = (rss_item_id IS NOT NULL));
DROP TABLE feedback;
