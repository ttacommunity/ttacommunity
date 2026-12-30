-- CGE says at each sign-in there whether the player owns the New Leaders & Wonders expansion. Pulse refuses a
-- player CGE says lacks it in a season that needs it, and an earlier refusal ends once CGE says they own it.

-- +goose Up
ALTER TABLE logins
    ADD COLUMN owns_expansion boolean,
    ADD CONSTRAINT logins_owns_expansion_check CHECK (provider = 'cge' OR owns_expansion IS NULL);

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
    ) reasons
    ORDER BY rank
    LIMIT 1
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
    SELECT b.reason
    FROM pulse_cge_blocks b
    WHERE b.member_id = who
      AND (
          b.card_set = ''
          OR (b.reason = 'expansion_missing' AND season_card_set IN ('expansion', 'mix'))
          OR b.card_set = season_card_set
      )
    LIMIT 1
$function$;
-- +goose StatementEnd

ALTER TABLE logins DROP COLUMN owns_expansion;
