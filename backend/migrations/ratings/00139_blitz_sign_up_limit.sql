-- Blitz sign-up limits and waiting lists: an edition may limit how many players enter. Once that many have, sign-ups
-- join its waiting list, in the order they come, until three days before round 1's deadline (until round 2 is paired
-- when round 1 has none). Before round 1 is paired a place given up goes to the first on the list; after, an
-- organiser swaps a waiting player in. Nobody enters without a CGE sign-in, since their games are made on CGE.
-- +goose Up
ALTER TABLE tournaments ADD COLUMN sign_ups_limit integer CHECK (sign_ups_limit BETWEEN 2 AND 1000);
GRANT UPDATE (sign_ups_limit) ON tournaments TO ratings_admin;
-- A game's Discord thread outlives an entrant removed or swapped out, so the bot can close it.
ALTER TABLE blitz_discord_threads DROP CONSTRAINT blitz_discord_threads_entry_low_fkey, DROP CONSTRAINT blitz_discord_threads_entry_high_fkey;

CREATE TABLE blitz_waiting_list (
    tournament_id bigint NOT NULL REFERENCES blitz_editions ON DELETE CASCADE,
    member_id bigint NOT NULL REFERENCES members,
    joined_at timestamptz NOT NULL,
    PRIMARY KEY (tournament_id, member_id)
);
REVOKE SELECT ON blitz_waiting_list FROM ratings_read;
GRANT SELECT, INSERT, DELETE ON blitz_waiting_list TO ratings_admin;
GRANT SELECT ON blitz_waiting_list TO ratings_backup;

-- member_signs_in_with_cge says whether one of member's accounts signs in with CGE.
-- +goose StatementBegin
CREATE FUNCTION member_signs_in_with_cge(member bigint) RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT EXISTS (SELECT 1 FROM accounts a JOIN logins l USING (account_id) WHERE a.member_id = member AND l.provider = 'cge')
$$;
-- +goose StatementEnd

-- blitz_swaps_open says whether tournament t's waiting list still serves at at once round 1 is paired: before round 2
-- is, and more than three days before round 1's deadline when it has one.
-- +goose StatementBegin
CREATE FUNCTION blitz_swaps_open(t bigint, at timestamptz) RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = t AND r.number = 1
                   AND (r.deadline IS NULL OR at < r.deadline - interval '3 days'))
           AND NOT EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = t AND r.number > 1)
$$;
-- +goose StatementEnd

-- sign_ups_state is where tournament t's sign-ups stand at at: 'entering' while they are open, before their closing
-- time and round 1, and below the limit; 'waiting' once an edition with a limit stops entering, while its waiting list
-- takes players; else 'closed'.
-- +goose StatementBegin
CREATE FUNCTION sign_ups_state(t bigint, at timestamptz) RETURNS text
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
CREATE OR REPLACE FUNCTION sign_ups_taking(t bigint, at timestamptz) RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT sign_ups_state(t, at) = 'entering'
$$;
-- +goose StatementEnd

-- blitz_waiting_count counts tournament t's waiting list; the site shows the count, never who is on it.
-- +goose StatementBegin
CREATE FUNCTION blitz_waiting_count(t bigint) RETURNS integer
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT count(*)::integer FROM blitz_waiting_list w WHERE w.tournament_id = t
$$;
-- +goose StatementEnd

-- blitz_join enters member in tournament t at at, or puts them on its waiting list, as its sign-ups stand: 'entered'
-- or 'waiting' (also when they already were), 'no-cge' for a member without a CGE sign-in, 'closed' otherwise.
-- +goose StatementBegin
CREATE FUNCTION blitz_join(t bigint, member bigint, at timestamptz) RETURNS text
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

-- blitz_fill moves tournament t's waiting players in at at, first come first, while round 1 is not paired and the
-- limit (none: everyone) leaves room, passing over a banned member or one without a CGE sign-in. It returns how many.
-- +goose StatementBegin
CREATE FUNCTION blitz_fill(t bigint, at timestamptz) RETURNS integer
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

-- sign_up_target as before, its edition open while its sign-ups are not closed (entering or taking a waiting list).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sign_up_target(session bytea, at timestamptz, slug text, edition text,
                               OUT status text, OUT account bigint, OUT member bigint, OUT tournament bigint)
    LANGUAGE plpgsql
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    banned boolean;
BEGIN
    SELECT a.account_id, a.member_id INTO account, member
    FROM player_sessions s JOIN logins l USING (login_id) JOIN accounts a USING (account_id)
    WHERE s.token_hash = session AND s.expires_at > at;
    IF NOT FOUND THEN
        status := 'signed-out';
        RETURN;
    END IF;
    SELECT mm.banned INTO banned FROM members mm WHERE mm.member_id = member;
    IF banned THEN
        status := 'banned';
        RETURN;
    END IF;
    SELECT t.tournament_id INTO tournament
    FROM tournaments t JOIN series s USING (series_id)
    WHERE s.slug = sign_up_target.slug AND t.label = edition AND s.blitz AND s.visible
    FOR UPDATE OF t;
    IF NOT FOUND THEN
        status := 'no-edition';
        RETURN;
    END IF;
    status := CASE WHEN sign_ups_state(tournament, at) = 'closed' THEN 'closed' ELSE 'ok' END;
END
$$;
-- +goose StatementEnd

-- sign_up signs the session's player up at at: an account without a CGE sign-in is refused ('no-cge'); a linked
-- player is entered ('entered') or put on the waiting list ('waiting'); an unlinked one gives name, kept as their
-- pending sign-up ('pending'), or 'name-needed' without one. Signing up again is the same. It returns
-- sign_up_target's refusals, and the account.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sign_up(session bytea, at timestamptz, slug text, edition text, name text, OUT status text, OUT account bigint)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    t record;
BEGIN
    SELECT * INTO t FROM sign_up_target(session, at, slug, edition);
    account := t.account;
    IF t.status <> 'ok' THEN
        status := t.status;
        RETURN;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM logins l WHERE l.account_id = t.account AND l.provider = 'cge') THEN
        status := 'no-cge';
        RETURN;
    END IF;
    IF t.member IS NOT NULL THEN
        status := blitz_join(t.tournament, t.member, at);
        DELETE FROM tournament_sign_ups WHERE tournament_id = t.tournament AND account_id = t.account;
        RETURN;
    END IF;
    IF coalesce(btrim(name), '') = '' OR char_length(btrim(name)) > 100 THEN
        status := 'name-needed';
        RETURN;
    END IF;
    INSERT INTO tournament_sign_ups (tournament_id, account_id, tta_name, signed_up_at) VALUES (t.tournament, t.account, btrim(name), at)
    ON CONFLICT (tournament_id, account_id) DO UPDATE SET tta_name = excluded.tta_name;
    status := 'pending';
END
$$;
-- +goose StatementEnd

-- withdraw_sign_up takes the session's player out of the edition at at: off its waiting list at any time, and, while
-- its sign-ups are not closed and round 1 is not paired, their entry, whose place goes to the first waiting player,
-- and their pending sign-up. An entrant once round 1 is paired is 'closed': an organiser takes them out. It returns
-- 'withdrawn' or sign_up_target's refusals.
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

-- enter_pending_sign_ups enters account's member, or puts them on the waiting list, in each tournament it signed up
-- for, unlinked, whose sign-ups are not closed at at, and returns how many. Nothing for an unlinked account, a banned
-- member, or an account without a CGE sign-in; the other sign-ups stay pending.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION enter_pending_sign_ups(account bigint, at timestamptz) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    member bigint;
    n integer := 0;
    u record;
BEGIN
    SELECT a.member_id INTO member FROM accounts a JOIN members m USING (member_id) WHERE a.account_id = account AND NOT m.banned;
    IF member IS NULL OR NOT EXISTS (SELECT 1 FROM logins l WHERE l.account_id = account AND l.provider = 'cge') THEN
        RETURN 0;
    END IF;
    FOR u IN SELECT s.sign_up_id, s.tournament_id FROM tournament_sign_ups s
             WHERE s.account_id = account AND sign_ups_state(s.tournament_id, at) <> 'closed' ORDER BY s.signed_up_at, s.sign_up_id LOOP
        IF blitz_join(u.tournament_id, member, at) IN ('entered', 'waiting') THEN
            DELETE FROM tournament_sign_ups WHERE sign_up_id = u.sign_up_id;
            n := n + 1;
        END IF;
    END LOOP;
    RETURN n;
END
$$;
-- +goose StatementEnd

-- my_blitz_waiting_place is the place, from 1, on the edition's waiting list of the member whose session hashes to
-- session at at; null when they are not on it or are signed out.
-- +goose StatementBegin
CREATE FUNCTION my_blitz_waiting_place(session bytea, at timestamptz, slug text, edition text) RETURNS integer
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT q.place::integer FROM (
        SELECT w.member_id, row_number() OVER (ORDER BY w.joined_at, w.member_id) AS place
        FROM blitz_waiting_list w JOIN tournaments t USING (tournament_id) JOIN series s USING (series_id)
        WHERE s.slug = my_blitz_waiting_place.slug AND t.label = edition) q
    JOIN accounts a ON a.member_id = q.member_id
    JOIN logins l ON l.account_id = a.account_id
    JOIN player_sessions ps ON ps.login_id = l.login_id
    WHERE ps.token_hash = session AND ps.expires_at > at
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION member_signs_in_with_cge(bigint), blitz_swaps_open(bigint, timestamptz), sign_ups_state(bigint, timestamptz),
    blitz_waiting_count(bigint), blitz_join(bigint, bigint, timestamptz), blitz_fill(bigint, timestamptz),
    my_blitz_waiting_place(bytea, timestamptz, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION blitz_swaps_open(bigint, timestamptz), sign_ups_state(bigint, timestamptz), blitz_waiting_count(bigint)
    TO ratings_read, ratings_admin, ratings_player;
GRANT EXECUTE ON FUNCTION member_signs_in_with_cge(bigint), blitz_join(bigint, bigint, timestamptz), blitz_fill(bigint, timestamptz) TO ratings_admin;
GRANT EXECUTE ON FUNCTION my_blitz_waiting_place(bytea, timestamptz, text, text) TO ratings_player;

-- +goose Down
DELETE FROM blitz_discord_threads d
WHERE NOT EXISTS (SELECT 1 FROM blitz_entries e WHERE e.entry_id = d.entry_low)
   OR NOT EXISTS (SELECT 1 FROM blitz_entries e WHERE e.entry_id = d.entry_high);
ALTER TABLE blitz_discord_threads
    ADD CONSTRAINT blitz_discord_threads_entry_low_fkey FOREIGN KEY (entry_low) REFERENCES blitz_entries ON DELETE CASCADE,
    ADD CONSTRAINT blitz_discord_threads_entry_high_fkey FOREIGN KEY (entry_high) REFERENCES blitz_entries ON DELETE CASCADE;
DROP FUNCTION my_blitz_waiting_place(bytea, timestamptz, text, text);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION enter_pending_sign_ups(account bigint, at timestamptz) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    member bigint;
    n integer;
BEGIN
    SELECT a.member_id INTO member FROM accounts a JOIN members m USING (member_id) WHERE a.account_id = account AND NOT m.banned;
    IF member IS NULL THEN
        RETURN 0;
    END IF;
    WITH due AS (
        DELETE FROM tournament_sign_ups u
        WHERE u.account_id = account AND sign_ups_taking(u.tournament_id, at)
        RETURNING u.tournament_id
    ), entered AS (
        INSERT INTO blitz_entries (tournament_id, member_id, joined_at)
        SELECT d.tournament_id, member, at FROM due d
        ON CONFLICT DO NOTHING
        RETURNING 1
    )
    SELECT count(*) INTO n FROM entered;
    RETURN n;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION withdraw_sign_up(session bytea, at timestamptz, slug text, edition text) RETURNS text
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    t record;
BEGIN
    SELECT * INTO t FROM sign_up_target(session, at, slug, edition);
    IF t.status <> 'ok' THEN
        RETURN t.status;
    END IF;
    DELETE FROM blitz_entries WHERE tournament_id = t.tournament AND member_id = t.member;
    DELETE FROM tournament_sign_ups WHERE tournament_id = t.tournament AND account_id = t.account;
    RETURN 'withdrawn';
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sign_up(session bytea, at timestamptz, slug text, edition text, name text, OUT status text, OUT account bigint)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    t record;
BEGIN
    SELECT * INTO t FROM sign_up_target(session, at, slug, edition);
    account := t.account;
    IF t.status <> 'ok' THEN
        status := t.status;
        RETURN;
    END IF;
    IF t.member IS NOT NULL THEN
        INSERT INTO blitz_entries (tournament_id, member_id, joined_at) VALUES (t.tournament, t.member, at) ON CONFLICT DO NOTHING;
        DELETE FROM tournament_sign_ups WHERE tournament_id = t.tournament AND account_id = t.account;
        status := 'entered';
        RETURN;
    END IF;
    IF coalesce(btrim(name), '') = '' OR char_length(btrim(name)) > 100 THEN
        status := 'name-needed';
        RETURN;
    END IF;
    INSERT INTO tournament_sign_ups (tournament_id, account_id, tta_name, signed_up_at) VALUES (t.tournament, t.account, btrim(name), at)
    ON CONFLICT (tournament_id, account_id) DO UPDATE SET tta_name = excluded.tta_name;
    status := 'pending';
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sign_up_target(session bytea, at timestamptz, slug text, edition text,
                               OUT status text, OUT account bigint, OUT member bigint, OUT tournament bigint)
    LANGUAGE plpgsql
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    banned boolean;
BEGIN
    SELECT a.account_id, a.member_id INTO account, member
    FROM player_sessions s JOIN logins l USING (login_id) JOIN accounts a USING (account_id)
    WHERE s.token_hash = session AND s.expires_at > at;
    IF NOT FOUND THEN
        status := 'signed-out';
        RETURN;
    END IF;
    SELECT mm.banned INTO banned FROM members mm WHERE mm.member_id = member;
    IF banned THEN
        status := 'banned';
        RETURN;
    END IF;
    SELECT t.tournament_id INTO tournament
    FROM tournaments t JOIN series s USING (series_id)
    WHERE s.slug = sign_up_target.slug AND t.label = edition AND s.blitz AND s.visible
    FOR UPDATE OF t;
    IF NOT FOUND THEN
        status := 'no-edition';
        RETURN;
    END IF;
    status := CASE WHEN sign_ups_taking(tournament, at) THEN 'ok' ELSE 'closed' END;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sign_ups_taking(t bigint, at timestamptz) RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
    SELECT tt.sign_ups_open AND at < coalesce(tt.sign_ups_close_at, 'infinity')
           AND s.blitz AND NOT EXISTS (SELECT 1 FROM blitz_rounds r WHERE r.tournament_id = tt.tournament_id)
    FROM tournaments tt JOIN series s USING (series_id)
    WHERE tt.tournament_id = t
$$;
-- +goose StatementEnd
DROP FUNCTION blitz_fill(bigint, timestamptz);
DROP FUNCTION blitz_join(bigint, bigint, timestamptz);
DROP FUNCTION blitz_waiting_count(bigint);
DROP FUNCTION sign_ups_state(bigint, timestamptz);
DROP FUNCTION blitz_swaps_open(bigint, timestamptz);
DROP FUNCTION member_signs_in_with_cge(bigint);
DROP TABLE blitz_waiting_list;
ALTER TABLE tournaments DROP COLUMN sign_ups_limit;
