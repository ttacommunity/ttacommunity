-- +goose Up
-- Let a signed-in member read their own recent Pulse sit-out priority so the lobby can
-- tell them they were left out and have priority next time.
-- +goose StatementBegin
CREATE FUNCTION pulse_my_sitout_priority(session bytea, at timestamp with time zone)
 RETURNS TABLE(missed_count integer, last_missed_at timestamp with time zone)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN;
    END IF;
    RETURN QUERY
    SELECT sp.missed_count::integer, sp.last_missed_at
    FROM public.pulse_sitout_priority sp
    WHERE sp.member_id = mp.member_id
      AND sp.last_missed_at >= at - interval '48 hours'
      AND sp.missed_count > 0;
END
$function$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_my_sitout_priority(bytea, timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_my_sitout_priority(bytea, timestamp with time zone) TO ratings_player;

-- +goose Down
DROP FUNCTION IF EXISTS pulse_my_sitout_priority(bytea, timestamp with time zone);
