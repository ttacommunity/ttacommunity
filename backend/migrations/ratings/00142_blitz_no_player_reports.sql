-- Players no longer report their blitz games: a game made on CGE records itself, and organisers enter the rest.
-- Who reported each game, and the opponents' confirmations and flags, go with the report functions and the
-- blitz_flag notification.
-- +goose Up
DROP FUNCTION report_blitz_game(bytea, timestamptz, text, text, bigint, integer, text, timestamptz, text, jsonb);
DROP FUNCTION answer_blitz_report(bytea, timestamptz, text, text, bigint, integer, text, text);
ALTER TABLE blitz_match_games DROP COLUMN reported_by, DROP COLUMN report, DROP COLUMN flag_reason;
DELETE FROM notification_outbox WHERE kind = 'blitz_flag';
ALTER TABLE notification_outbox
    DROP CONSTRAINT notification_outbox_check,
    DROP CONSTRAINT notification_outbox_kind_check,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'blitz_report',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced')),
    ADD CONSTRAINT notification_outbox_check CHECK ((kind = 'sign_up') = (account_id IS NOT NULL)
        AND (kind IN ('blitz_report', 'blitz_thread', 'blitz_deadline')) = (match_id IS NOT NULL)
        AND (kind IN ('feed_failed', 'feed_recovered')) = (feed_id IS NOT NULL) AND (kind = 'rss_item') = (rss_item_id IS NOT NULL));
UPDATE notification_endpoints SET events = array_remove(events, 'blitz_flag') WHERE 'blitz_flag' = ANY(events);
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'blitz_report', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);

-- +goose Down
-- The reports are gone by design: going down brings back the columns empty, the functions and the event.
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'blitz_report', 'blitz_flag', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);
ALTER TABLE notification_outbox
    DROP CONSTRAINT notification_outbox_check,
    DROP CONSTRAINT notification_outbox_kind_check,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'blitz_report', 'blitz_flag',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced')),
    ADD CONSTRAINT notification_outbox_check CHECK ((kind = 'sign_up') = (account_id IS NOT NULL)
        AND (kind IN ('blitz_report', 'blitz_flag', 'blitz_thread', 'blitz_deadline')) = (match_id IS NOT NULL)
        AND (kind IN ('feed_failed', 'feed_recovered')) = (feed_id IS NOT NULL) AND (kind = 'rss_item') = (rss_item_id IS NOT NULL));
ALTER TABLE blitz_match_games
    ADD COLUMN reported_by bigint REFERENCES blitz_entries,
    ADD COLUMN report text CHECK (report IN ('reported', 'confirmed', 'flagged', 'resolved')),
    ADD COLUMN flag_reason text NOT NULL DEFAULT '' CHECK (char_length(flag_reason) <= 500),
    ADD CONSTRAINT blitz_match_games_reported_check CHECK ((report IS NULL) = (reported_by IS NULL)),
    ADD CONSTRAINT blitz_match_games_flag_check CHECK (CASE report WHEN 'flagged' THEN flag_reason <> '' WHEN 'resolved' THEN true ELSE flag_reason = '' END);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.report_blitz_game(session bytea, at timestamp with time zone, slug text, edition text, id bigint, game_number integer, code text, finished timestamp with time zone, result text, sides jsonb)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    t record;
    m record;
    g record;
    w record;
    open text;
BEGIN
    IF finished > date_trunc('minute', at) THEN
        RETURN 'ahead';
    END IF;
    SELECT * INTO t FROM blitz_report_target(session, at, slug, edition, id);
    IF t.status <> 'ok' THEN
        RETURN t.status;
    END IF;
    open := blitz_game_open(id, game_number);
    IF open <> 'ok' THEN
        RETURN open;
    END IF;
    SELECT bm.*, r.number AS round, r.tournament_id, s.name AS series, ma.tta_name AS name_a, mb.tta_name AS name_b,
           ma.player_id AS player_a, mb.player_id AS player_b, ma.cge_user AS cge_a, mb.cge_user AS cge_b INTO m
    FROM blitz_matches bm JOIN blitz_rounds r USING (round_id) JOIN tournaments tt ON tt.tournament_id = r.tournament_id
    JOIN series s USING (series_id)
    JOIN blitz_entries xa ON xa.entry_id = bm.entry_a JOIN members ma ON ma.member_id = xa.member_id
    JOIN blitz_entries xb ON xb.entry_id = bm.entry_b JOIN members mb ON mb.member_id = xb.member_id
    WHERE bm.match_id = id;
    SELECT * INTO g FROM blitz_match_games bg WHERE bg.match_id = id AND bg.number = game_number;
    IF m.ruling <> '' OR (g.game_id IS NOT NULL AND (g.report IS DISTINCT FROM 'reported' OR g.reported_by <> t.entry)) THEN
        RETURN 'locked';
    END IF;
    SELECT * INTO w FROM write_game(m.tournament_id, 'Round ' || m.round,
        format('%s %s Round %s', m.series, edition, m.round) || CASE WHEN m.games > 1 THEN ' Game ' || game_number ELSE '' END,
        finished, code, 'player', 'blitz match ' || id || CASE WHEN game_number > 1 THEN ' game ' || game_number ELSE '' END,
        jsonb_build_array(sides->0 || jsonb_build_object('player', m.player_a, 'name', m.name_a, 'cge_user', m.cge_a),
                          sides->1 || jsonb_build_object('player', m.player_b, 'name', m.name_b, 'cge_user', m.cge_b)), g.game_id);
    IF w.taken_by IS NOT NULL THEN
        RETURN 'taken:' || w.taken_by;
    END IF;
    INSERT INTO blitz_match_games (match_id, number, game_id, result, reported_by, report)
    VALUES (id, game_number, w.written, report_blitz_game.result, t.entry, 'reported')
    ON CONFLICT (match_id, number) DO UPDATE SET result = excluded.result, reported_by = excluded.reported_by, report = 'reported', flag_reason = '';
    -- A proposal not accepted before game 1 lapses.
    UPDATE blitz_matches SET proposed_by = NULL WHERE match_id = id;
    PERFORM blitz_match_result(id, at);
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', 'blitz.match.report', id::text,
            jsonb_build_object('account', t.account, 'game', game_number, 'share_code', code, 'finished', finished, 'sides', sides));
    RETURN 'reported';
END
$function$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.answer_blitz_report(session bytea, at timestamp with time zone, slug text, edition text, id bigint, game_number integer, answer text, reason text)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    t record;
    g record;
BEGIN
    IF answer NOT IN ('confirmed', 'flagged') OR (answer = 'flagged') = (coalesce(btrim(reason), '') = '')
       OR char_length(btrim(reason)) > 500 THEN
        RETURN 'bad';
    END IF;
    SELECT * INTO t FROM blitz_report_target(session, at, slug, edition, id);
    IF t.status <> 'ok' THEN
        RETURN t.status;
    END IF;
    SELECT bg.report, bg.reported_by INTO g FROM blitz_match_games bg WHERE bg.match_id = id AND bg.number = game_number;
    IF g.report IS DISTINCT FROM 'reported' OR g.reported_by = t.entry THEN
        RETURN 'locked';
    END IF;
    UPDATE blitz_match_games SET report = answer, flag_reason = coalesce(btrim(reason), '') WHERE match_id = id AND number = game_number;
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', CASE answer WHEN 'confirmed' THEN 'blitz.match.confirm' ELSE 'blitz.match.flag' END, id::text,
            jsonb_strip_nulls(jsonb_build_object('account', t.account, 'game', game_number, 'reason', nullif(btrim(reason), ''))));
    RETURN answer;
END
$function$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION report_blitz_game(bytea, timestamptz, text, text, bigint, integer, text, timestamptz, text, jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION report_blitz_game(bytea, timestamptz, text, text, bigint, integer, text, timestamptz, text, jsonb) TO ratings_player;
REVOKE ALL ON FUNCTION answer_blitz_report(bytea, timestamptz, text, text, bigint, integer, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION answer_blitz_report(bytea, timestamptz, text, text, bigint, integer, text, text) TO ratings_player;
