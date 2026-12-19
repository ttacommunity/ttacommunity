-- Push for site news: the members who want news on their devices, when each item was pushed, a member's list of
-- their devices and removing one, and forgetting the choice with the member's other personal data.
-- +goose Up
CREATE TABLE news_push_members (
    member_id bigint PRIMARY KEY REFERENCES members(member_id) ON DELETE CASCADE,
    chosen_at timestamptz NOT NULL
);

ALTER TABLE news ADD COLUMN pushed_at timestamptz;
UPDATE news SET pushed_at = published_at WHERE published_at <= now();

GRANT SELECT ON news_push_members TO ratings_admin, ratings_backup;
GRANT UPDATE (pushed_at) ON news TO ratings_admin;

-- my_news_push says whether the session's member gets news on their devices, or why they cannot.
-- +goose StatementBegin
CREATE FUNCTION my_news_push(session bytea, at timestamptz, OUT refusal text, OUT chosen boolean)
 RETURNS record
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    who record;
BEGIN
    who := nostradamus_member_of(session, at);
    refusal := who.refusal;
    chosen := refusal IS NULL AND EXISTS (SELECT FROM news_push_members WHERE member_id = who.member);
END
$function$;
-- +goose StatementEnd

-- set_my_news_push turns news on the session's member's devices on or off, or says why they cannot.
-- +goose StatementBegin
CREATE FUNCTION set_my_news_push(session bytea, at timestamptz, wanted boolean)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    who record;
BEGIN
    who := nostradamus_member_of(session, at);
    IF who.refusal IS NOT NULL THEN
        RETURN who.refusal;
    END IF;
    IF wanted THEN
        INSERT INTO news_push_members (member_id, chosen_at) VALUES (who.member, at) ON CONFLICT (member_id) DO NOTHING;
    ELSE
        DELETE FROM news_push_members WHERE member_id = who.member;
    END IF;
    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- my_push_devices lists the session's member's devices, newest first, with each one's push address, or one row saying why they cannot have any.
-- +goose StatementBegin
CREATE FUNCTION my_push_devices(session bytea, at timestamptz)
 RETURNS TABLE(refusal text, device bigint, endpoint text, added_at timestamptz)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    who record;
BEGIN
    who := nostradamus_member_of(session, at);
    IF who.refusal IS NOT NULL THEN
        RETURN QUERY SELECT who.refusal::text, NULL::bigint, NULL::text, NULL::timestamptz;
        RETURN;
    END IF;
    RETURN QUERY SELECT NULL::text, d.subscription_id, d.endpoint, d.created_at FROM push_subscriptions d
                 WHERE d.member_id = who.member ORDER BY d.created_at DESC, d.subscription_id DESC;
END
$function$;
-- +goose StatementEnd

-- remove_my_push_device removes one of the session's member's devices: 'ok', 'no-device' when it is not theirs, or why they cannot.
-- +goose StatementBegin
CREATE FUNCTION remove_my_push_device(session bytea, at timestamptz, req_device bigint)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    who record;
BEGIN
    who := nostradamus_member_of(session, at);
    IF who.refusal IS NOT NULL THEN
        RETURN who.refusal;
    END IF;
    DELETE FROM push_subscriptions WHERE subscription_id = req_device AND member_id = who.member;
    RETURN CASE WHEN FOUND THEN 'ok' ELSE 'no-device' END;
END
$function$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION my_news_push(bytea, timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION set_my_news_push(bytea, timestamptz, boolean) FROM PUBLIC;
REVOKE ALL ON FUNCTION my_push_devices(bytea, timestamptz) FROM PUBLIC;
REVOKE ALL ON FUNCTION remove_my_push_device(bytea, timestamptz, bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION my_news_push(bytea, timestamptz) TO ratings_player;
GRANT EXECUTE ON FUNCTION set_my_news_push(bytea, timestamptz, boolean) TO ratings_player;
GRANT EXECUTE ON FUNCTION my_push_devices(bytea, timestamptz) TO ratings_player;
GRANT EXECUTE ON FUNCTION remove_my_push_device(bytea, timestamptz, bigint) TO ratings_player;

-- pulse_forget_member removes what Pulse holds about a member that is personal, their push devices and their choice of news on them: preferences, queue entries, their player's place in others' partner lists, and team-name proposals of their teams; matches, ratings and agreed team names stay.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_forget_member(who bigint)
 RETURNS void
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    partners bigint[];
    gone bigint := pulse_player_of(who);
BEGIN
    DELETE FROM push_subscriptions WHERE member_id = who;
    DELETE FROM news_push_members WHERE member_id = who;
    DELETE FROM pulse_queue_entries WHERE member_id = who;
    DELETE FROM pulse_preferences WHERE member_id = who;
    IF gone IS NULL THEN
        RETURN;
    END IF;

    partners := ARRAY(SELECT member_id FROM pulse_preferences WHERE gone = ANY (partner_player_ids));
    UPDATE pulse_preferences
    SET partner_player_ids = array_remove(partner_player_ids, gone),
        modes = CASE WHEN cardinality(array_remove(partner_player_ids, gone)) = 0 THEN array_remove(modes, '2v2_fixed') ELSE modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(partner_player_ids, gone)) = 0 THEN array_remove(fallback_modes, '2v2_fixed') ELSE fallback_modes END
    WHERE member_id = ANY (partners);
    DELETE FROM pulse_preferences WHERE member_id = ANY (partners) AND cardinality(modes) = 0 AND cardinality(fallback_modes) = 0;

    partners := ARRAY(SELECT q.member_id FROM pulse_queue_entries q JOIN pulse_slots s USING (slot_id)
                      WHERE s.state IN ('open', 'ready_check') AND gone = ANY (q.partner_player_ids));
    UPDATE pulse_queue_entries q
    SET partner_player_ids = array_remove(q.partner_player_ids, gone),
        modes = CASE WHEN cardinality(array_remove(q.partner_player_ids, gone)) = 0 THEN array_remove(q.modes, '2v2_fixed') ELSE q.modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(q.partner_player_ids, gone)) = 0 THEN array_remove(q.fallback_modes, '2v2_fixed') ELSE q.fallback_modes END
    FROM pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.member_id = ANY (partners);
    DELETE FROM pulse_queue_entries q USING pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.member_id = ANY (partners)
      AND cardinality(q.modes) = 0 AND cardinality(q.fallback_modes) = 0;

    UPDATE pulse_teams SET proposed_name = NULL, proposed_by = NULL, proposed_at = NULL
    WHERE proposed_name IS NOT NULL AND gone IN (player_a_id, player_b_id);
END
$function$;
-- +goose StatementEnd

-- +goose Down
-- pulse_forget_member removes what Pulse holds about a member that is personal, and their push devices: preferences, queue entries, their player's place in others' partner lists, and team-name proposals of their teams; matches, ratings and agreed team names stay.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_forget_member(who bigint)
 RETURNS void
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    partners bigint[];
    gone bigint := pulse_player_of(who);
BEGIN
    DELETE FROM push_subscriptions WHERE member_id = who;
    DELETE FROM pulse_queue_entries WHERE member_id = who;
    DELETE FROM pulse_preferences WHERE member_id = who;
    IF gone IS NULL THEN
        RETURN;
    END IF;

    partners := ARRAY(SELECT member_id FROM pulse_preferences WHERE gone = ANY (partner_player_ids));
    UPDATE pulse_preferences
    SET partner_player_ids = array_remove(partner_player_ids, gone),
        modes = CASE WHEN cardinality(array_remove(partner_player_ids, gone)) = 0 THEN array_remove(modes, '2v2_fixed') ELSE modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(partner_player_ids, gone)) = 0 THEN array_remove(fallback_modes, '2v2_fixed') ELSE fallback_modes END
    WHERE member_id = ANY (partners);
    DELETE FROM pulse_preferences WHERE member_id = ANY (partners) AND cardinality(modes) = 0 AND cardinality(fallback_modes) = 0;

    partners := ARRAY(SELECT q.member_id FROM pulse_queue_entries q JOIN pulse_slots s USING (slot_id)
                      WHERE s.state IN ('open', 'ready_check') AND gone = ANY (q.partner_player_ids));
    UPDATE pulse_queue_entries q
    SET partner_player_ids = array_remove(q.partner_player_ids, gone),
        modes = CASE WHEN cardinality(array_remove(q.partner_player_ids, gone)) = 0 THEN array_remove(q.modes, '2v2_fixed') ELSE q.modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(q.partner_player_ids, gone)) = 0 THEN array_remove(q.fallback_modes, '2v2_fixed') ELSE q.fallback_modes END
    FROM pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.member_id = ANY (partners);
    DELETE FROM pulse_queue_entries q USING pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.member_id = ANY (partners)
      AND cardinality(q.modes) = 0 AND cardinality(q.fallback_modes) = 0;

    UPDATE pulse_teams SET proposed_name = NULL, proposed_by = NULL, proposed_at = NULL
    WHERE proposed_name IS NOT NULL AND gone IN (player_a_id, player_b_id);
END
$function$;
-- +goose StatementEnd

DROP FUNCTION remove_my_push_device(bytea, timestamptz, bigint);
DROP FUNCTION my_push_devices(bytea, timestamptz);
DROP FUNCTION set_my_news_push(bytea, timestamptz, boolean);
DROP FUNCTION my_news_push(bytea, timestamptz);
ALTER TABLE news DROP COLUMN pushed_at;
DROP TABLE news_push_members;
