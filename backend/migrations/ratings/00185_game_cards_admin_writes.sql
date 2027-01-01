-- A game's leaders and wonders are logged through save_game_cards, by an admin or a player of the game; the player
-- login cannot write the table itself. card_admin says whether a session is an admin's.
-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION card_admin(session bytea, at timestamptz) RETURNS bigint
    LANGUAGE sql STABLE
    SET search_path TO public, pg_temp
    AS $$
    SELECT l.account_id
    FROM player_sessions s JOIN logins l USING (login_id)
    JOIN logins d ON d.account_id = l.account_id AND d.provider = 'discord'
    JOIN admins a ON a.discord_id = d.subject AND a.role = 'admin'
    WHERE s.token_hash = session AND s.expires_at > at
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION card_admin(bytea, timestamptz) FROM PUBLIC;

-- +goose StatementBegin
CREATE FUNCTION card_logger(session bytea, at timestamptz, game bigint) RETURNS bigint
    LANGUAGE sql STABLE
    SET search_path TO public, pg_temp
    AS $$
    SELECT l.account_id
    FROM player_sessions s JOIN logins l USING (login_id)
    WHERE s.token_hash = session AND s.expires_at > at
      AND (card_admin(session, at) IS NOT NULL
           OR EXISTS (SELECT FROM accounts ac JOIN members m ON m.member_id = ac.member_id
                      JOIN seats st ON st.player_id = m.player_id
                      WHERE ac.account_id = l.account_id AND NOT m.banned AND st.game_id = game))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION card_logger(bytea, timestamptz, bigint) FROM PUBLIC;

-- +goose StatementBegin
CREATE FUNCTION save_game_cards(session bytea, at timestamptz, game bigint, cards jsonb) RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    actor bigint := card_logger(session, at, game);
    c jsonb;
BEGIN
    IF actor IS NULL THEN
        RAISE EXCEPTION 'only an admin or a player of the game logs its cards' USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NOT EXISTS (SELECT FROM games g WHERE g.game_id = game AND g.state = 'played') THEN
        RAISE EXCEPTION 'no such played game' USING ERRCODE = 'no_data_found';
    END IF;
    IF EXISTS (SELECT FROM jsonb_array_elements(cards) e
               WHERE NOT EXISTS (SELECT FROM seats s WHERE s.game_id = game AND s.seat = (e->>'seat')::int)) THEN
        RAISE EXCEPTION 'a seat is not in the game' USING ERRCODE = 'invalid_parameter_value';
    END IF;
    FOR c IN SELECT * FROM jsonb_array_elements(cards) LOOP
        IF jsonb_array_length(c->'leaders') = 0 AND jsonb_array_length(c->'wonders') = 0 THEN
            DELETE FROM game_seat_cards g WHERE g.game_id = game AND g.seat = (c->>'seat')::int;
        ELSE
            INSERT INTO game_seat_cards (game_id, seat, leaders, wonders, updated_by, updated_at)
            VALUES (game, (c->>'seat')::int,
                    ARRAY(SELECT jsonb_array_elements_text(c->'leaders')),
                    ARRAY(SELECT jsonb_array_elements_text(c->'wonders')), actor, at)
            ON CONFLICT (game_id, seat) DO UPDATE
            SET leaders = EXCLUDED.leaders, wonders = EXCLUDED.wonders,
                updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at;
        END IF;
    END LOOP;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION save_game_cards(bytea, timestamptz, bigint, jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION save_game_cards(bytea, timestamptz, bigint, jsonb) TO ratings_player;

-- +goose Down
DROP FUNCTION save_game_cards(bytea, timestamptz, bigint, jsonb);
DROP FUNCTION card_logger(bytea, timestamptz, bigint);
DROP FUNCTION card_admin(bytea, timestamptz);
