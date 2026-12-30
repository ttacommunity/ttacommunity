-- Pulse takes only a player who has connected their CGE account and, in a season that needs the expansion, whom CGE
-- has said owns it. Before, one CGE had said nothing of could join.

-- +goose Up
-- pulse_cge_block_for says why the member who may not play Pulse with season_card_set, or NULL when they may.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_cge_block_for(who bigint, season_card_set text)
 RETURNS text
 LANGUAGE sql
 STABLE
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH said AS (
        SELECT l.owns_expansion, l.signed_in_at
        FROM accounts a JOIN logins l USING (account_id)
        WHERE a.member_id = who AND l.provider = 'cge'
    )
    SELECT reason FROM (
        SELECT 1 AS rank, b.reason
        FROM pulse_cge_blocks b
        WHERE b.member_id = who
          AND (
              b.card_set = ''
              OR (b.reason = 'expansion_missing' AND season_card_set IN ('expansion', 'mix'))
              OR b.card_set = season_card_set
          )
          AND NOT (b.reason = 'expansion_missing'
                   AND EXISTS (SELECT FROM said WHERE said.owns_expansion AND said.signed_in_at > b.blocked_at))
        UNION ALL
        SELECT 2, 'expansion_missing'
        FROM said
        WHERE NOT said.owns_expansion AND season_card_set IN ('expansion', 'mix')
        UNION ALL
        SELECT 3, 'cge_not_connected'
        WHERE NOT EXISTS (SELECT FROM said)
        UNION ALL
        SELECT 4, 'expansion_unchecked'
        FROM said
        WHERE said.owns_expansion IS NULL AND season_card_set IN ('expansion', 'mix')
    ) reasons
    ORDER BY rank
    LIMIT 1
$function$;
-- +goose StatementEnd

-- pulse_mark_ready confirms the session's member for the slot they are queued for, refusing one who may not play it.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_mark_ready(session bytea, at timestamp with time zone)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
    phase text := pulse_slot_phase(at, next_start);
    block_reason text;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF phase <> 'ready_check' THEN
        RETURN 'not-ready-window';
    END IF;
    SELECT pulse_cge_block_for(e.member_id, ps.card_set) INTO block_reason
    FROM pulse_queue_entries e
    JOIN pulse_slots sl USING (slot_id)
    JOIN pulse_seasons ps USING (season_id)
    WHERE sl.starts_at = next_start AND e.member_id = mp.member_id;
    IF block_reason IS NOT NULL THEN
        RETURN 'cge-blocked:' || block_reason;
    END IF;
    UPDATE pulse_queue_entries e
    SET ready_at = at
    FROM pulse_slots sl
    WHERE e.slot_id = sl.slot_id AND sl.starts_at = next_start AND e.member_id = mp.member_id;
    IF NOT FOUND THEN
        RETURN 'not-queued';
    END IF;
    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_cge_block_for(who bigint, season_card_set text)
 RETURNS text
 LANGUAGE sql
 STABLE
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH said AS (
        SELECT l.owns_expansion, l.signed_in_at
        FROM accounts a JOIN logins l USING (account_id)
        WHERE a.member_id = who AND l.provider = 'cge'
    )
    SELECT reason FROM (
        SELECT 1 AS rank, b.reason
        FROM pulse_cge_blocks b
        WHERE b.member_id = who
          AND (
              b.card_set = ''
              OR (b.reason = 'expansion_missing' AND season_card_set IN ('expansion', 'mix'))
              OR b.card_set = season_card_set
          )
          AND NOT (b.reason = 'expansion_missing'
                   AND EXISTS (SELECT FROM said WHERE said.owns_expansion AND said.signed_in_at > b.blocked_at))
        UNION ALL
        SELECT 2, 'expansion_missing'
        FROM said
        WHERE NOT said.owns_expansion AND season_card_set IN ('expansion', 'mix')
    ) reasons
    ORDER BY rank
    LIMIT 1
$function$;
-- +goose StatementEnd

-- pulse_mark_ready confirms the session's member for the slot they are queued for.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION pulse_mark_ready(session bytea, at timestamp with time zone)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
    phase text := pulse_slot_phase(at, next_start);
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF phase <> 'ready_check' THEN
        RETURN 'not-ready-window';
    END IF;
    UPDATE pulse_queue_entries e
    SET ready_at = at
    FROM pulse_slots sl
    WHERE e.slot_id = sl.slot_id AND sl.starts_at = next_start AND e.member_id = mp.member_id;
    IF NOT FOUND THEN
        RETURN 'not-queued';
    END IF;
    RETURN 'ok';
END
$function$;
-- +goose StatementEnd
