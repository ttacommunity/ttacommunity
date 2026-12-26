-- Blitz games are always made on CGE, at Pulse's settings, so an edition no longer has game settings of its own. A
-- player's ready lasts five minutes, the one window blitz_ready and the api's reads share.
-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION blitz_ready_window() RETURNS interval
    LANGUAGE sql IMMUTABLE
    AS $$ SELECT interval '5 minutes' $$;
-- +goose StatementEnd
GRANT EXECUTE ON FUNCTION blitz_ready_window() TO ratings_read, ratings_admin, ratings_player;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION blitz_ready(session bytea, at timestamptz, slug text, edition text, id bigint) RETURNS text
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
    SELECT bm.entry_a, bm.games, bm.ruling, bm.result INTO m FROM blitz_matches bm WHERE bm.match_id = id;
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
    IF other IS NOT NULL AND other > at - blitz_ready_window() THEN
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
        nudged_at = CASE WHEN coalesce(CASE WHEN side = 'a' THEN x.ready_a ELSE x.ready_b END, '-infinity') > at - blitz_ready_window()
                         THEN x.nudged_at END
    WHERE x.match_id = id AND x.number = n;
    RETURN 'ready';
END
$$;
-- +goose StatementEnd

ALTER TABLE blitz_editions
    DROP COLUMN cge_speed, DROP COLUMN cge_card_set, DROP COLUMN cge_rules, DROP COLUMN cge_reserve_seconds, DROP COLUMN ready_minutes;

-- +goose Down
ALTER TABLE blitz_editions
    ADD COLUMN cge_speed text CHECK (cge_speed IN ('superBlitz', 'liveBlitz', 'liveStandard', 'liveRelaxed')),
    ADD COLUMN cge_card_set text NOT NULL DEFAULT 'mix' CHECK (cge_card_set IN ('original', 'rebalanced', 'expansion', 'mix')),
    ADD COLUMN cge_rules text NOT NULL DEFAULT 'digital' CHECK (cge_rules IN ('digital', 'boardgame')),
    ADD COLUMN cge_reserve_seconds integer CHECK (cge_reserve_seconds BETWEEN 60 AND 86400),
    ADD COLUMN ready_minutes integer NOT NULL DEFAULT 5 CHECK (ready_minutes BETWEEN 1 AND 60);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION blitz_ready(session bytea, at timestamptz, slug text, edition text, id bigint) RETURNS text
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

DROP FUNCTION blitz_ready_window();
