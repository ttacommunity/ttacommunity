-- Blitz games through CGE's API: an edition given a speed has its games made on CGE once both players of a match
-- say they are ready, and recorded from CGE's answer when they finish. A player's ready lasts the edition's ready
-- window; once both are ready, the game starts a minute later.
-- +goose Up
ALTER TABLE blitz_editions
    ADD COLUMN cge_speed text CHECK (cge_speed IN ('superBlitz', 'liveBlitz', 'liveStandard', 'liveRelaxed')),
    ADD COLUMN cge_card_set text NOT NULL DEFAULT 'mix' CHECK (cge_card_set IN ('original', 'rebalanced', 'expansion', 'mix')),
    ADD COLUMN cge_rules text NOT NULL DEFAULT 'digital' CHECK (cge_rules IN ('digital', 'boardgame')),
    ADD COLUMN cge_reserve_seconds integer CHECK (cge_reserve_seconds BETWEEN 60 AND 86400),
    ADD COLUMN ready_minutes integer NOT NULL DEFAULT 5 CHECK (ready_minutes BETWEEN 1 AND 60);

-- One row per game of a match made, or to be made, on CGE. A game CGE could not make or cancelled is failed, and
-- its players start it again with a new attempt (CGE's reference names the attempt).
CREATE TABLE blitz_cge_games (
    match_id bigint NOT NULL REFERENCES blitz_matches ON DELETE CASCADE,
    number integer NOT NULL CHECK (number BETWEEN 1 AND 3),
    attempt integer NOT NULL DEFAULT 1 CHECK (attempt >= 1),
    ready_a timestamptz,
    ready_b timestamptz,
    state text NOT NULL DEFAULT 'ready' CHECK (state IN ('ready', 'counting', 'prepared', 'running', 'finished', 'failed')),
    starts_at timestamptz,
    first text CHECK (first IN ('a', 'b')),
    code text UNIQUE,
    started_at timestamptz,
    finished_at timestamptz,
    age text CHECK (age IN ('A', 'I', 'II', 'III', 'IV')),
    told_at timestamptz,
    nudged_at timestamptz,
    PRIMARY KEY (match_id, number),
    CONSTRAINT blitz_cge_games_starts_check CHECK ((state = 'ready') = (starts_at IS NULL)),
    CONSTRAINT blitz_cge_games_code_check CHECK (state IN ('ready', 'counting', 'failed') OR (code IS NOT NULL AND first IS NOT NULL))
);
GRANT SELECT, INSERT, UPDATE ON blitz_cge_games TO ratings_admin;
GRANT SELECT ON blitz_cge_games TO ratings_read, ratings_backup;

-- +goose StatementBegin
CREATE FUNCTION blitz_ready(session bytea, at timestamptz, slug text, edition text, id bigint) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    -- The signed-in player is ready for their match's next game: 'ready' while the opponent is not (or their ready
    -- has lapsed, which clears it), 'starting' when both are, which starts the game a minute later.
DECLARE
    t record;
    m record;
    g record;
    n integer;
    side text;
    other timestamptz;
BEGIN
    SELECT * INTO t FROM blitz_report_target(session, at, slug, edition, id);
    IF t.status <> 'ok' THEN
        RETURN t.status;
    END IF;
    SELECT bm.entry_a, bm.games, bm.ruling, bm.result, e.cge_speed, e.ready_minutes INTO m
    FROM blitz_matches bm JOIN blitz_rounds r USING (round_id) JOIN blitz_editions e ON e.tournament_id = r.tournament_id
    WHERE bm.match_id = id;
    IF m.cge_speed IS NULL THEN
        RETURN 'no-cge-games';
    END IF;
    IF m.ruling <> '' OR m.result IS NOT NULL THEN
        RETURN 'not-needed';
    END IF;
    n := coalesce((SELECT max(x.number) FROM blitz_match_games x WHERE x.match_id = id), 0) + 1;
    IF n > m.games THEN
        RETURN 'not-needed';
    END IF;
    side := CASE WHEN t.entry = m.entry_a THEN 'a' ELSE 'b' END;
    INSERT INTO blitz_cge_games (match_id, number) VALUES (id, n) ON CONFLICT DO NOTHING;
    SELECT * INTO g FROM blitz_cge_games x WHERE x.match_id = id AND x.number = n FOR UPDATE;
    IF g.state = 'failed' THEN
        UPDATE blitz_cge_games x
        SET attempt = g.attempt + 1, state = 'ready', ready_a = NULL, ready_b = NULL, starts_at = NULL, first = NULL,
            code = NULL, started_at = NULL, finished_at = NULL, age = NULL, told_at = NULL, nudged_at = NULL
        WHERE x.match_id = id AND x.number = n;
    ELSIF g.state <> 'ready' THEN
        RETURN 'started';
    END IF;
    other := CASE WHEN g.state = 'failed' THEN NULL WHEN side = 'a' THEN g.ready_b ELSE g.ready_a END;
    IF other IS NOT NULL AND other > at - make_interval(mins => m.ready_minutes) THEN
        UPDATE blitz_cge_games x
        SET ready_a = CASE WHEN side = 'a' THEN at ELSE x.ready_a END,
            ready_b = CASE WHEN side = 'b' THEN at ELSE x.ready_b END,
            state = 'counting', starts_at = at + interval '1 minute'
        WHERE x.match_id = id AND x.number = n;
        RETURN 'starting';
    END IF;
    -- A fresh ready, not one repeated inside the player's own window, alerts the opponent again.
    UPDATE blitz_cge_games x
    SET ready_a = CASE WHEN side = 'a' THEN at END,
        ready_b = CASE WHEN side = 'b' THEN at END,
        nudged_at = CASE WHEN coalesce(CASE WHEN side = 'a' THEN x.ready_a ELSE x.ready_b END, '-infinity') > at - make_interval(mins => m.ready_minutes)
                         THEN x.nudged_at END
    WHERE x.match_id = id AND x.number = n;
    RETURN 'ready';
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION blitz_ready(bytea, timestamptz, text, text, bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION blitz_ready(bytea, timestamptz, text, text, bigint) TO ratings_player;

-- +goose Down
DROP FUNCTION blitz_ready(bytea, timestamptz, text, text, bigint);
DROP TABLE blitz_cge_games;
ALTER TABLE blitz_editions
    DROP COLUMN cge_speed, DROP COLUMN cge_card_set, DROP COLUMN cge_rules, DROP COLUMN cge_reserve_seconds, DROP COLUMN ready_minutes;
