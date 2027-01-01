-- Blitz stepladder finals: seeds 5 to 8 play first, 3 and 4 join in the second round and 1 and 2 in the third. A seed
-- sitting a round out has a match with no opponent, and there chooses who they meet when they join.
-- +goose Up
ALTER TABLE blitz_editions
    ADD COLUMN stepladder boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT blitz_editions_stepladder_check CHECK (NOT stepladder OR knockout_size = 8);
ALTER TABLE blitz_matches
    ADD COLUMN chosen bigint REFERENCES blitz_entries,
    ADD CONSTRAINT blitz_matches_chosen_check CHECK (chosen IS NULL OR (entry_b IS NULL AND slot IS NOT NULL)),
    DROP CONSTRAINT blitz_matches_knockout_check,
    ADD CONSTRAINT blitz_matches_knockout_check CHECK ((slot IS NULL) = (seed_a IS NULL) AND (seed_b IS NOT NULL) = (slot IS NOT NULL AND entry_b IS NOT NULL));

-- choose_blitz_opponent records whom the player of session meets next in a stepladder: id is the bye they sat the
-- edition's latest round out with, opponent one of its two winners. It answers 'chosen', a refusal of
-- blitz_report_target's, 'no-choice' when choosing is not theirs, 'undecided' before both winners are known, 'closed'
-- once the next round is paired, or 'bad-choice' for anyone but a winner.
-- +goose StatementBegin
CREATE FUNCTION choose_blitz_opponent(session bytea, at timestamptz, slug text, edition text, id bigint, opponent bigint) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    t record;
    r record;
BEGIN
    SELECT * INTO t FROM blitz_report_target(session, at, slug, edition, id);
    IF t.status = 'ok' THEN
        RETURN 'no-choice';
    ELSIF t.status <> 'bye' THEN
        RETURN t.status;
    END IF;
    SELECT br.round_id, br.number, br.tournament_id, br.kind, e.stepladder INTO r
    FROM blitz_matches m JOIN blitz_rounds br USING (round_id) JOIN blitz_editions e USING (tournament_id) WHERE m.match_id = id;
    -- The lock pairing a round takes.
    PERFORM 1 FROM tournaments tt WHERE tt.tournament_id = r.tournament_id FOR UPDATE;
    IF r.kind <> 'knockout' OR NOT r.stepladder THEN
        RETURN 'no-choice';
    END IF;
    IF EXISTS (SELECT 1 FROM blitz_rounds br WHERE br.tournament_id = r.tournament_id AND br.number > r.number) THEN
        RETURN 'closed';
    END IF;
    -- The two lowest seeds sitting out join next, and the higher of them chooses.
    IF id IS DISTINCT FROM (SELECT m.match_id FROM blitz_matches m WHERE m.round_id = r.round_id AND m.entry_b IS NULL
                            ORDER BY m.seed_a DESC OFFSET 1 LIMIT 1) THEN
        RETURN 'no-choice';
    END IF;
    IF EXISTS (SELECT 1 FROM blitz_matches m WHERE m.round_id = r.round_id AND m.entry_b IS NOT NULL
                                               AND (m.result IS NULL OR m.result NOT IN ('a', 'b'))) THEN
        RETURN 'undecided';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM blitz_matches m WHERE m.round_id = r.round_id AND m.entry_b IS NOT NULL
                   AND opponent = CASE m.result WHEN 'a' THEN m.entry_a ELSE m.entry_b END) THEN
        RETURN 'bad-choice';
    END IF;
    UPDATE blitz_matches SET chosen = opponent WHERE match_id = id;
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', 'blitz.match.opponent', id::text, jsonb_build_object('account', t.account, 'opponent', opponent));
    RETURN 'chosen';
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION choose_blitz_opponent(bytea, timestamptz, text, text, bigint, bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION choose_blitz_opponent(bytea, timestamptz, text, text, bigint, bigint) TO ratings_player;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM blitz_matches WHERE slot IS NOT NULL AND entry_b IS NULL) THEN
        RAISE EXCEPTION 'a blitz knockout has a seed sitting a round out, which the old schema has no place for: delete that knockout first';
    END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION choose_blitz_opponent(bytea, timestamptz, text, text, bigint, bigint);
ALTER TABLE blitz_matches
    DROP COLUMN chosen,
    DROP CONSTRAINT blitz_matches_knockout_check,
    ADD CONSTRAINT blitz_matches_knockout_check CHECK ((slot IS NULL) = (seed_a IS NULL) AND (slot IS NULL) = (seed_b IS NULL));
ALTER TABLE blitz_editions DROP COLUMN stepladder;
