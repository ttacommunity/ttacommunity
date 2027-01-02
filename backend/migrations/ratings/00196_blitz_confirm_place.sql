-- Confirm place: a blitz edition linked to a CGE tournament takes its players from that tournament's first stage on
-- CGE. A player confirms their place on the site, and CGE decides who is in: joined there enters them here, waiting
-- puts them on the waiting list in CGE's order, and the edition's own limit and filling from the waiting list are off.
-- Admin links an edition to one of the CGE tournaments it can take. Also what a player's menu counts of their blitz
-- notices not yet seen.
-- +goose Up

-- blitz_cge_tournament is CGE's id for the tournament linked to edition t, the latest when several are; null for none.
-- +goose StatementBegin
CREATE FUNCTION blitz_cge_tournament(t bigint) RETURNS integer
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT max(c.cge_tournament) FROM cge_tournaments c WHERE c.tournament_id = t
$$;
-- +goose StatementEnd

-- blitz_cge_status is where member stands in the first stage of edition t's CGE tournament, by any CGE sign-in of
-- theirs, as last read: their best status, with when it changed; 'none' when CGE does not list them, 'unread' before
-- the stage's players were read.
-- +goose StatementBegin
CREATE FUNCTION blitz_cge_status(t bigint, member bigint, OUT status text, OUT changed_at timestamptz)
    LANGUAGE plpgsql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM cge_sign_up_stages s WHERE s.cge_tournament = blitz_cge_tournament(t) AND s.stage_number = 1
                   AND s.players_read_at IS NOT NULL) THEN
        status := 'unread';
        RETURN;
    END IF;
    SELECT u.status, u.changed_at INTO status, changed_at
    FROM cge_sign_ups u JOIN logins l ON l.provider = 'cge' AND l.subject = u.cge_id JOIN accounts a USING (account_id)
    WHERE a.member_id = member AND u.cge_tournament = blitz_cge_tournament(t) AND u.stage_number = 1
    ORDER BY array_position(ARRAY['joined', 'waiting', 'requested', 'invited'], u.status) NULLS LAST, u.place
    LIMIT 1;
    status := coalesce(status, 'none');
END
$$;
-- +goose StatementEnd

-- sign_ups_state as before, but an edition linked to a CGE tournament has no limit of its own: CGE's places decide.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sign_ups_state(t bigint, at timestamptz) RETURNS text
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT CASE
        WHEN NOT (tt.sign_ups_open AND s.blitz) THEN 'closed'
        WHEN NOT EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = tt.tournament_id)
             AND at < coalesce(tt.sign_ups_close_at, 'infinity')
             AND (tt.sign_ups_limit IS NULL OR blitz_cge_tournament(tt.tournament_id) IS NOT NULL
                  OR (SELECT count(*) FROM blitz_entries e WHERE e.tournament_id = tt.tournament_id) < tt.sign_ups_limit)
             THEN 'entering'
        WHEN tt.sign_ups_limit IS NULL OR blitz_cge_tournament(tt.tournament_id) IS NOT NULL THEN 'closed'
        WHEN NOT EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = tt.tournament_id) THEN 'waiting'
        WHEN blitz_swaps_open(tt.tournament_id, at) THEN 'waiting'
        ELSE 'closed'
    END
    FROM tournaments tt JOIN series s USING (series_id)
    WHERE tt.tournament_id = t
$$;
-- +goose StatementEnd

-- blitz_join as before; for an edition linked to a CGE tournament, as CGE has the member: joined enters them (from the
-- waiting list too), waiting puts them on the waiting list at their place in CGE's order, and otherwise nothing changes
-- and it answers 'cge-requested', 'cge-invited', 'cge-none' (no place) or 'cge-unread'.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION blitz_join(t bigint, member bigint, at timestamptz) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    state text;
    cge record;
BEGIN
    PERFORM 1 FROM tournaments WHERE tournament_id = t FOR UPDATE;
    IF EXISTS (SELECT 1 FROM blitz_entries e WHERE e.tournament_id = t AND e.member_id = member) THEN
        RETURN 'entered';
    END IF;
    IF blitz_cge_tournament(t) IS NULL AND EXISTS (SELECT 1 FROM blitz_waiting_list w WHERE w.tournament_id = t AND w.member_id = member) THEN
        RETURN 'waiting';
    END IF;
    IF NOT member_signs_in_with_cge(member) THEN
        RETURN 'no-cge';
    END IF;
    state := sign_ups_state(t, at);
    IF blitz_cge_tournament(t) IS NOT NULL THEN
        IF state = 'closed' THEN
            RETURN 'closed';
        END IF;
        SELECT * INTO cge FROM blitz_cge_status(t, member);
        IF cge.status = 'joined' THEN
            DELETE FROM blitz_waiting_list WHERE tournament_id = t AND member_id = member;
            INSERT INTO blitz_entries (tournament_id, member_id, joined_at) VALUES (t, member, at);
            RETURN 'entered';
        ELSIF cge.status = 'waiting' THEN
            INSERT INTO blitz_waiting_list (tournament_id, member_id, joined_at) VALUES (t, member, cge.changed_at)
            ON CONFLICT (tournament_id, member_id) DO UPDATE SET joined_at = excluded.joined_at;
            RETURN 'waiting';
        ELSIF cge.status IN ('requested', 'invited', 'unread') THEN
            RETURN 'cge-' || cge.status;
        END IF;
        RETURN 'cge-none';
    END IF;
    IF state = 'entering' THEN
        INSERT INTO blitz_entries (tournament_id, member_id, joined_at) VALUES (t, member, at);
        RETURN 'entered';
    ELSIF state = 'waiting' THEN
        INSERT INTO blitz_waiting_list (tournament_id, member_id, joined_at) VALUES (t, member, at);
        RETURN 'waiting';
    END IF;
    RETURN 'closed';
END
$$;
-- +goose StatementEnd

-- blitz_fill as before, but it moves nobody in for an edition linked to a CGE tournament: CGE gives its places.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION blitz_fill(t bigint, at timestamptz) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    n integer := 0;
    w record;
BEGIN
    PERFORM 1 FROM tournaments WHERE tournament_id = t FOR UPDATE;
    IF blitz_cge_tournament(t) IS NOT NULL OR EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = t) THEN
        RETURN 0;
    END IF;
    FOR w IN SELECT wl.member_id FROM blitz_waiting_list wl JOIN members m USING (member_id)
             WHERE wl.tournament_id = t AND NOT m.banned AND member_signs_in_with_cge(wl.member_id)
             ORDER BY wl.joined_at, wl.member_id LOOP
        EXIT WHEN (SELECT tt.sign_ups_limit FROM tournaments tt WHERE tt.tournament_id = t)
                  <= (SELECT count(*) FROM blitz_entries e WHERE e.tournament_id = t);
        DELETE FROM blitz_waiting_list WHERE tournament_id = t AND member_id = w.member_id;
        INSERT INTO blitz_entries (tournament_id, member_id, joined_at) VALUES (t, w.member_id, at) ON CONFLICT DO NOTHING;
        n := n + 1;
    END LOOP;
    RETURN n;
END
$$;
-- +goose StatementEnd

-- blitz_follow_cge moves the confirmed players of each edition linked to CGE's tournament as its first stage's
-- players were last read, until the edition's round 1 is paired: those joined stay, waiting ones CGE gave a place are
-- entered at at, entrants CGE moved back wait at their place in CGE's order, and the others are taken out, quietly. It
-- returns how many it moved or took out.
-- +goose StatementBegin
CREATE FUNCTION blitz_follow_cge(tournament integer, at timestamptz) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    n integer := 0;
    t bigint;
    p record;
    cge record;
BEGIN
    FOR t IN SELECT c.tournament_id FROM cge_tournaments c
             WHERE c.cge_tournament = tournament AND blitz_cge_tournament(c.tournament_id) = tournament
               AND NOT EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = c.tournament_id) LOOP
        PERFORM 1 FROM tournaments WHERE tournament_id = t FOR UPDATE;
        FOR p IN SELECT e.member_id, true AS entered FROM blitz_entries e WHERE e.tournament_id = t
                 UNION ALL SELECT w.member_id, false FROM blitz_waiting_list w WHERE w.tournament_id = t LOOP
            SELECT * INTO cge FROM blitz_cge_status(t, p.member_id);
            CONTINUE WHEN cge.status = 'unread' OR (p.entered AND cge.status = 'joined');
            IF p.entered THEN
                DELETE FROM blitz_entries WHERE tournament_id = t AND member_id = p.member_id;
            ELSE
                DELETE FROM blitz_waiting_list WHERE tournament_id = t AND member_id = p.member_id;
            END IF;
            IF cge.status = 'joined' THEN
                INSERT INTO blitz_entries (tournament_id, member_id, joined_at) VALUES (t, p.member_id, at);
            ELSIF cge.status = 'waiting' THEN
                INSERT INTO blitz_waiting_list (tournament_id, member_id, joined_at) VALUES (t, p.member_id, cge.changed_at);
                CONTINUE WHEN NOT p.entered;
            END IF;
            n := n + 1;
        END LOOP;
    END LOOP;
    RETURN n;
END
$$;
-- +goose StatementEnd

-- A player's withdrawal on the site from an edition linked to CGE is posted to the organisers (blitz_withdrawal), who
-- take them out on CGE if they are still there.
ALTER TABLE notification_outbox
    ADD COLUMN member_id bigint REFERENCES members ON DELETE CASCADE,
    DROP CONSTRAINT notification_outbox_check,
    DROP CONSTRAINT notification_outbox_kind_check,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'blitz_report',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced', 'feedback', 'pulse_pact_report', 'blitz_game_failed', 'blitz_withdrawal')),
    ADD CONSTRAINT notification_outbox_check CHECK ((kind = 'sign_up') = (account_id IS NOT NULL)
        AND (kind IN ('blitz_report', 'blitz_thread', 'blitz_deadline', 'blitz_game_failed')) = (match_id IS NOT NULL)
        AND (kind IN ('feed_failed', 'feed_recovered')) = (feed_id IS NOT NULL) AND (kind = 'rss_item') = (rss_item_id IS NOT NULL)
        AND (kind = 'feedback') = (feedback_id IS NOT NULL) AND (kind = 'pulse_pact_report') = (pact_report_id IS NOT NULL)
        AND (kind = 'blitz_game_failed') = (failure IS NOT NULL AND game_number IS NOT NULL)
        AND (kind = 'blitz_withdrawal') = (member_id IS NOT NULL)),
    DROP CONSTRAINT notification_outbox_blitz_check,
    ADD CONSTRAINT notification_outbox_blitz_check CHECK ((kind IN ('blitz_round', 'blitz_reminder', 'blitz_replaced')) = (round_id IS NOT NULL)
        AND (kind = 'blitz_round') = (round_pairs IS NOT NULL) AND (kind IN ('blitz_finished', 'blitz_sign_ups', 'blitz_withdrawal')) = (edition_id IS NOT NULL)
        AND (kind = 'blitz_reminder') = (endpoint_id IS NOT NULL));
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'blitz_report', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups', 'feedback',
            'pulse_pact_report', 'blitz_game_failed', 'blitz_withdrawal']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);

-- withdraw_sign_up as before, and a withdrawal from an edition linked to CGE queues its post to the organisers.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION withdraw_sign_up(session bytea, at timestamptz, slug text, edition text) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    t record;
BEGIN
    SELECT * INTO t FROM sign_up_target(session, at, slug, edition);
    IF t.status NOT IN ('ok', 'closed') THEN
        RETURN t.status;
    END IF;
    DELETE FROM blitz_waiting_list WHERE tournament_id = t.tournament AND member_id = t.member;
    IF FOUND THEN
        IF blitz_cge_tournament(t.tournament) IS NOT NULL THEN
            INSERT INTO notification_outbox (kind, edition_id, member_id, created_at, next_at) VALUES ('blitz_withdrawal', t.tournament, t.member, at, at);
        END IF;
        RETURN 'withdrawn';
    END IF;
    IF t.status = 'closed' THEN
        RETURN 'closed';
    END IF;
    IF EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = t.tournament)
       AND EXISTS (SELECT 1 FROM blitz_entries e WHERE e.tournament_id = t.tournament AND e.member_id = t.member) THEN
        RETURN 'paired';
    END IF;
    DELETE FROM blitz_entries WHERE tournament_id = t.tournament AND member_id = t.member;
    IF FOUND AND blitz_cge_tournament(t.tournament) IS NOT NULL THEN
        INSERT INTO notification_outbox (kind, edition_id, member_id, created_at, next_at) VALUES ('blitz_withdrawal', t.tournament, t.member, at, at);
    END IF;
    DELETE FROM tournament_sign_ups WHERE tournament_id = t.tournament AND account_id = t.account;
    PERFORM blitz_fill(t.tournament, at);
    RETURN 'withdrawn';
END
$$;
-- +goose StatementEnd

-- save_cge_stage_players replaces the players held of stage number of CGE's tournament with those read at at, in
-- CGE's order, as the sync writes them, and for stage 1 moves the confirmed players as blitz_follow_cge does; false,
-- and nothing written, for a stage no read listed.
-- +goose StatementBegin
CREATE FUNCTION save_cge_stage_players(tournament integer, number integer, at timestamptz,
                                       ids text[], logins text[], statuses text[], changed timestamptz[]) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
BEGIN
    UPDATE cge_sign_up_stages SET players_read_at = at WHERE cge_tournament = tournament AND stage_number = number;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    DELETE FROM cge_sign_ups WHERE cge_tournament = tournament AND stage_number = number;
    INSERT INTO cge_sign_ups (cge_tournament, stage_number, place, cge_id, login, status, changed_at)
    SELECT tournament, number, p.place, p.cge_id, p.login, p.status, p.changed_at
    FROM unnest(ids, logins, statuses, changed) WITH ORDINALITY AS p (cge_id, login, status, changed_at, place);
    IF number = 1 THEN
        PERFORM blitz_follow_cge(tournament, at);
    END IF;
    RETURN true;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION blitz_cge_tournament(bigint), blitz_cge_status(bigint, bigint), blitz_follow_cge(integer, timestamptz),
    save_cge_stage_players(integer, integer, timestamptz, text[], text[], text[], timestamptz[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION blitz_cge_tournament(bigint) TO ratings_read, ratings_admin, ratings_player;
GRANT EXECUTE ON FUNCTION save_cge_stage_players(integer, integer, timestamptz, text[], text[], text[], timestamptz[]) TO ratings_admin;

-- blitz_cge_choices are the CGE tournaments edition t may be linked to, by name: those whose sign-ups were read and
-- that CGE has not finished, neither linked to another tournament of ours nor filed under another series (as a
-- tournament of several seasons is), and the one it is linked to.
-- +goose StatementBegin
CREATE FUNCTION blitz_cge_choices(t bigint) RETURNS TABLE (cge_tournament integer, name text)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT s.cge_tournament, s.name FROM cge_sign_up_tournaments s LEFT JOIN cge_tournaments c USING (cge_tournament)
    WHERE (s.cge_state <> 'finished' AND c.tournament_id IS NULL
           AND (c.series_id IS NULL OR c.series_id = (SELECT tt.series_id FROM tournaments tt WHERE tt.tournament_id = t)))
       OR c.tournament_id = t
    ORDER BY s.name, s.cge_tournament
$$;
-- +goose StatementEnd

-- link_blitz_cge links blitz edition t to CGE tournament cge, one of its choices, and no other; null unlinks it. It is
-- refused once the edition has a round. A tournament the catalogue lacks yet is added to it, as the sync would.
-- +goose StatementBegin
CREATE FUNCTION link_blitz_cge(t bigint, cge integer) RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    series bigint;
BEGIN
    SELECT tt.series_id INTO series FROM blitz_editions e JOIN tournaments tt USING (tournament_id) WHERE e.tournament_id = t FOR UPDATE OF e;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'no such blitz edition' USING ERRCODE = 'no_data_found';
    END IF;
    IF EXISTS (SELECT FROM blitz_rounds r WHERE r.tournament_id = t) THEN
        RAISE EXCEPTION 'the edition has a round' USING ERRCODE = 'object_not_in_prerequisite_state';
    END IF;
    IF cge IS NOT NULL AND NOT EXISTS (SELECT FROM blitz_cge_choices(t) c WHERE c.cge_tournament = cge) THEN
        RAISE EXCEPTION 'not a CGE tournament the edition can take' USING ERRCODE = 'invalid_parameter_value';
    END IF;
    UPDATE cge_tournaments c SET tournament_id = NULL WHERE c.tournament_id = t AND c.cge_tournament IS DISTINCT FROM cge;
    IF cge IS NOT NULL THEN
        INSERT INTO cge_tournaments (cge_tournament, name, status, series_id, tournament_id)
        SELECT s.cge_tournament, s.name, 'running', series, t FROM cge_sign_up_tournaments s WHERE s.cge_tournament = cge
        ON CONFLICT (cge_tournament) DO UPDATE SET series_id = excluded.series_id, tournament_id = excluded.tournament_id;
    END IF;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION blitz_cge_choices(bigint), link_blitz_cge(bigint, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION blitz_cge_choices(bigint), link_blitz_cge(bigint, integer) TO ratings_admin;

-- What a player's menu shows them of their blitz games: when they last saw their game, and what they were told since.
ALTER TABLE accounts ADD COLUMN blitz_seen_at timestamptz;

-- my_blitz_unseen counts what the player signed in by session was told of their open blitz games since they last
-- saw one: an opponent's proposed time, their own time accepted, and their turn to choose an opponent while still
-- theirs. slug and edition are of the newest, null for none.
-- +goose StatementBegin
CREATE FUNCTION my_blitz_unseen(session bytea, at timestamptz, OUT unseen integer, OUT slug text, OUT edition text)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    WITH me AS (
        SELECT ac.member_id, coalesce(ac.blitz_seen_at, '-infinity') AS seen
        FROM player_sessions ps JOIN logins l USING (login_id) JOIN accounts ac USING (account_id)
        WHERE ps.token_hash = session AND ps.expires_at > at AND ac.member_id IS NOT NULL
    ), told AS (
        SELECT r.tournament_id, mt.told_at AS told
        FROM me JOIN blitz_entries e ON e.member_id = me.member_id
        JOIN blitz_matches m ON e.entry_id IN (m.entry_a, m.entry_b)
        JOIN blitz_match_times mt ON mt.match_id = m.match_id
        JOIN blitz_rounds r ON r.round_id = m.round_id
        WHERE m.result IS NULL AND mt.told_at > me.seen AND (mt.agreed_at IS NULL) = (mt.proposed_by <> e.entry_id)
        UNION ALL
        SELECT r.tournament_id, m.choice_told_at
        FROM me JOIN blitz_entries e ON e.member_id = me.member_id
        JOIN blitz_matches m ON m.entry_a = e.entry_id AND m.entry_b IS NULL
        JOIN blitz_rounds r ON r.round_id = m.round_id
        WHERE m.choice_told_at > me.seen AND m.chosen IS NULL
    )
    SELECT (SELECT count(*)::integer FROM told),
           (SELECT s.slug FROM told JOIN tournaments t USING (tournament_id) JOIN series s USING (series_id) ORDER BY told.told DESC LIMIT 1),
           (SELECT t.label FROM told JOIN tournaments t USING (tournament_id) ORDER BY told.told DESC LIMIT 1);
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION my_blitz_unseen(bytea, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION my_blitz_unseen(bytea, timestamptz) TO ratings_player;

-- +goose Down
DROP FUNCTION my_blitz_unseen(bytea, timestamptz);
DROP FUNCTION link_blitz_cge(bigint, integer);
DROP FUNCTION blitz_cge_choices(bigint);
ALTER TABLE accounts DROP COLUMN blitz_seen_at;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION withdraw_sign_up(session bytea, at timestamptz, slug text, edition text) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    t record;
BEGIN
    SELECT * INTO t FROM sign_up_target(session, at, slug, edition);
    IF t.status NOT IN ('ok', 'closed') THEN
        RETURN t.status;
    END IF;
    DELETE FROM blitz_waiting_list WHERE tournament_id = t.tournament AND member_id = t.member;
    IF FOUND THEN
        RETURN 'withdrawn';
    END IF;
    IF t.status = 'closed' THEN
        RETURN 'closed';
    END IF;
    IF EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = t.tournament)
       AND EXISTS (SELECT 1 FROM blitz_entries e WHERE e.tournament_id = t.tournament AND e.member_id = t.member) THEN
        RETURN 'paired';
    END IF;
    DELETE FROM blitz_entries WHERE tournament_id = t.tournament AND member_id = t.member;
    DELETE FROM tournament_sign_ups WHERE tournament_id = t.tournament AND account_id = t.account;
    PERFORM blitz_fill(t.tournament, at);
    RETURN 'withdrawn';
END
$$;
-- +goose StatementEnd

DELETE FROM notification_outbox WHERE kind = 'blitz_withdrawal';
UPDATE notification_endpoints SET events = array_remove(events, 'blitz_withdrawal') WHERE 'blitz_withdrawal' = ANY(events);
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'blitz_report', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups', 'feedback',
            'pulse_pact_report', 'blitz_game_failed']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);
ALTER TABLE notification_outbox
    DROP CONSTRAINT notification_outbox_check,
    DROP CONSTRAINT notification_outbox_kind_check,
    DROP CONSTRAINT notification_outbox_blitz_check,
    DROP COLUMN member_id,
    ADD CONSTRAINT notification_outbox_blitz_check CHECK ((kind IN ('blitz_round', 'blitz_reminder', 'blitz_replaced')) = (round_id IS NOT NULL)
        AND (kind = 'blitz_round') = (round_pairs IS NOT NULL) AND (kind IN ('blitz_finished', 'blitz_sign_ups')) = (edition_id IS NOT NULL)
        AND (kind = 'blitz_reminder') = (endpoint_id IS NOT NULL)),
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'blitz_report',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced', 'feedback', 'pulse_pact_report', 'blitz_game_failed')),
    ADD CONSTRAINT notification_outbox_check CHECK ((kind = 'sign_up') = (account_id IS NOT NULL)
        AND (kind IN ('blitz_report', 'blitz_thread', 'blitz_deadline', 'blitz_game_failed')) = (match_id IS NOT NULL)
        AND (kind IN ('feed_failed', 'feed_recovered')) = (feed_id IS NOT NULL) AND (kind = 'rss_item') = (rss_item_id IS NOT NULL)
        AND (kind = 'feedback') = (feedback_id IS NOT NULL) AND (kind = 'pulse_pact_report') = (pact_report_id IS NOT NULL)
        AND (kind = 'blitz_game_failed') = (failure IS NOT NULL AND game_number IS NOT NULL));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sign_ups_state(t bigint, at timestamptz) RETURNS text
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT CASE
        WHEN NOT (tt.sign_ups_open AND s.blitz) THEN 'closed'
        WHEN NOT EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = tt.tournament_id)
             AND at < coalesce(tt.sign_ups_close_at, 'infinity')
             AND (tt.sign_ups_limit IS NULL OR (SELECT count(*) FROM blitz_entries e WHERE e.tournament_id = tt.tournament_id) < tt.sign_ups_limit)
             THEN 'entering'
        WHEN tt.sign_ups_limit IS NULL THEN 'closed'
        WHEN NOT EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = tt.tournament_id) THEN 'waiting'
        WHEN blitz_swaps_open(tt.tournament_id, at) THEN 'waiting'
        ELSE 'closed'
    END
    FROM tournaments tt JOIN series s USING (series_id)
    WHERE tt.tournament_id = t
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION blitz_join(t bigint, member bigint, at timestamptz) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    state text;
BEGIN
    PERFORM 1 FROM tournaments WHERE tournament_id = t FOR UPDATE;
    IF EXISTS (SELECT 1 FROM blitz_entries e WHERE e.tournament_id = t AND e.member_id = member) THEN
        RETURN 'entered';
    END IF;
    IF EXISTS (SELECT 1 FROM blitz_waiting_list w WHERE w.tournament_id = t AND w.member_id = member) THEN
        RETURN 'waiting';
    END IF;
    IF NOT member_signs_in_with_cge(member) THEN
        RETURN 'no-cge';
    END IF;
    state := sign_ups_state(t, at);
    IF state = 'entering' THEN
        INSERT INTO blitz_entries (tournament_id, member_id, joined_at) VALUES (t, member, at);
        RETURN 'entered';
    ELSIF state = 'waiting' THEN
        INSERT INTO blitz_waiting_list (tournament_id, member_id, joined_at) VALUES (t, member, at);
        RETURN 'waiting';
    END IF;
    RETURN 'closed';
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION blitz_fill(t bigint, at timestamptz) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    n integer := 0;
    w record;
BEGIN
    PERFORM 1 FROM tournaments WHERE tournament_id = t FOR UPDATE;
    IF EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = t) THEN
        RETURN 0;
    END IF;
    FOR w IN SELECT wl.member_id FROM blitz_waiting_list wl JOIN members m USING (member_id)
             WHERE wl.tournament_id = t AND NOT m.banned AND member_signs_in_with_cge(wl.member_id)
             ORDER BY wl.joined_at, wl.member_id LOOP
        EXIT WHEN (SELECT tt.sign_ups_limit FROM tournaments tt WHERE tt.tournament_id = t)
                  <= (SELECT count(*) FROM blitz_entries e WHERE e.tournament_id = t);
        DELETE FROM blitz_waiting_list WHERE tournament_id = t AND member_id = w.member_id;
        INSERT INTO blitz_entries (tournament_id, member_id, joined_at) VALUES (t, w.member_id, at) ON CONFLICT DO NOTHING;
        n := n + 1;
    END LOOP;
    RETURN n;
END
$$;
-- +goose StatementEnd

DROP FUNCTION save_cge_stage_players(integer, integer, timestamptz, text[], text[], text[], timestamptz[]);
DROP FUNCTION blitz_follow_cge(integer, timestamptz);
DROP FUNCTION blitz_cge_status(bigint, bigint);
DROP FUNCTION blitz_cge_tournament(bigint);
