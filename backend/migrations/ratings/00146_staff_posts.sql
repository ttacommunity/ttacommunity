-- Two more posts for staff webhooks: a new Pulse pact report (pulse_pact_report), queued as the report is taken, and a
-- blitz game that failed to start on CGE (blitz_game_failed), with why, queued as it is marked failed.
-- +goose Up
ALTER TABLE notification_outbox
    ADD COLUMN pact_report_id bigint REFERENCES pulse_pact_reports ON DELETE CASCADE,
    ADD COLUMN failure text CHECK (failure IN ('late', 'refused', 'no-cge', 'unrecorded')),
    DROP CONSTRAINT notification_outbox_check,
    DROP CONSTRAINT notification_outbox_kind_check,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'blitz_report',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced', 'feedback', 'pulse_pact_report', 'blitz_game_failed')),
    ADD CONSTRAINT notification_outbox_check CHECK ((kind = 'sign_up') = (account_id IS NOT NULL)
        AND (kind IN ('blitz_report', 'blitz_thread', 'blitz_deadline', 'blitz_game_failed')) = (match_id IS NOT NULL)
        AND (kind IN ('feed_failed', 'feed_recovered')) = (feed_id IS NOT NULL) AND (kind = 'rss_item') = (rss_item_id IS NOT NULL)
        AND (kind = 'feedback') = (feedback_id IS NOT NULL) AND (kind = 'pulse_pact_report') = (pact_report_id IS NOT NULL)
        AND (kind = 'blitz_game_failed') = (failure IS NOT NULL AND game_number IS NOT NULL));
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'blitz_report', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups', 'feedback',
            'pulse_pact_report', 'blitz_game_failed']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);

-- pulse_report_pact files a pact report on a match by one of its players, and queues its post.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_report_pact(session bytea, at timestamp with time zone, p_match_id bigint, p_accused_name text, p_note text)
 RETURNS TABLE(status text, report_id bigint)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    accused_pid bigint;
    rid bigint;
BEGIN
    mp := pulse_member(session, at);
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
          AND lower(pl.name) = lower(trim(p_accused_name))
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
    INSERT INTO notification_outbox (kind, pact_report_id, created_at, next_at) VALUES ('pulse_pact_report', rid, at, at);

    RETURN QUERY SELECT 'ok'::text, rid;
END
$function$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_report_pact(session bytea, at timestamp with time zone, p_match_id bigint, p_accused_name text, p_note text)
 RETURNS TABLE(status text, report_id bigint)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    accused_pid bigint;
    rid bigint;
BEGIN
    mp := pulse_member(session, at);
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
          AND lower(pl.name) = lower(trim(p_accused_name))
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
$function$;
-- +goose StatementEnd
DELETE FROM notification_outbox WHERE kind IN ('pulse_pact_report', 'blitz_game_failed');
UPDATE notification_endpoints SET events = array_remove(array_remove(events, 'pulse_pact_report'), 'blitz_game_failed')
    WHERE events && ARRAY['pulse_pact_report', 'blitz_game_failed'];
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'blitz_report', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups', 'feedback']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);
ALTER TABLE notification_outbox
    DROP CONSTRAINT notification_outbox_check,
    DROP CONSTRAINT notification_outbox_kind_check,
    DROP COLUMN pact_report_id,
    DROP COLUMN failure,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'blitz_report',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced', 'feedback')),
    ADD CONSTRAINT notification_outbox_check CHECK ((kind = 'sign_up') = (account_id IS NOT NULL)
        AND (kind IN ('blitz_report', 'blitz_thread', 'blitz_deadline')) = (match_id IS NOT NULL)
        AND (kind IN ('feed_failed', 'feed_recovered')) = (feed_id IS NOT NULL) AND (kind = 'rss_item') = (rss_item_id IS NOT NULL)
        AND (kind = 'feedback') = (feedback_id IS NOT NULL));
