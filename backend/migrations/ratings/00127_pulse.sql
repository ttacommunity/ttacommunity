-- +goose Up
-- TTA Pulse: seasons, slots, the queue, matches and their seats, pact reports, members' preferences and push
-- subscriptions, and 2v2 teams. What belongs to a signed-in person hangs off their member; a match's seats, the
-- standings and teams hang off players, and a member becomes a player when a match of theirs is made.

CREATE TABLE public.pulse_match_players (
    match_id bigint NOT NULL,
    seat smallint NOT NULL,
    player_id bigint NOT NULL,
    team smallint,
    is_fixed_pair boolean DEFAULT false NOT NULL,
    result text,
    standing smallint,
    score integer,
    CONSTRAINT pulse_match_players_check CHECK (((NOT is_fixed_pair) OR (team IS NOT NULL))),
    CONSTRAINT pulse_match_players_result_check CHECK (((result IS NULL) OR (result = ANY (ARRAY['finished'::text, 'resigned'::text, 'timed_out'::text])))),
    CONSTRAINT pulse_match_players_seat_check CHECK (((seat >= 1) AND (seat <= 4))),
    CONSTRAINT pulse_match_players_standing_check CHECK (((standing IS NULL) OR ((standing >= 1) AND (standing <= 4)))),
    CONSTRAINT pulse_match_players_team_check CHECK (((team IS NULL) OR (team = ANY (ARRAY[1, 2]))))
);

CREATE TABLE public.pulse_matches (
    match_id bigint NOT NULL,
    season_id bigint NOT NULL,
    slot_id bigint NOT NULL,
    mode text NOT NULL,
    reference text NOT NULL,
    cge_game_code text,
    game_name text NOT NULL,
    state text DEFAULT 'prepared'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    ruling_forfeit_team smallint,
    ruling_forfeit_player_id bigint,
    ruling_note text DEFAULT ''::text NOT NULL,
    ruled_at timestamp with time zone,
    manual boolean DEFAULT false NOT NULL,
    creator_player_id bigint,
    reported_by_player_id bigint,
    CONSTRAINT pulse_matches_cge_game_code_check CHECK (((cge_game_code IS NULL) OR (cge_game_code ~ '^[A-Z0-9]{4,16}$'::text))),
    CONSTRAINT pulse_matches_check CHECK (((ruling_forfeit_team IS NULL) OR (mode = '2v2'::text))),
    CONSTRAINT pulse_matches_check1 CHECK (((ruled_at IS NULL) = ((ruling_forfeit_team IS NULL) AND (ruling_forfeit_player_id IS NULL)))),
    CONSTRAINT pulse_matches_game_name_check CHECK (((length(TRIM(BOTH FROM game_name)) > 0) AND (length(game_name) <= 45))),
    CONSTRAINT pulse_matches_mode_check CHECK ((mode = ANY (ARRAY['1v1'::text, '3p'::text, '4p'::text, '2v2'::text]))),
    CONSTRAINT pulse_matches_reference_check CHECK ((reference ~ '^[A-Za-z0-9._:-]{1,64}$'::text)),
    CONSTRAINT pulse_matches_ruling_forfeit_team_check CHECK (((ruling_forfeit_team IS NULL) OR (ruling_forfeit_team = ANY (ARRAY[1, 2])))),
    CONSTRAINT pulse_matches_state_check CHECK ((state = ANY (ARRAY['prepared'::text, 'running'::text, 'finished'::text, 'cancelled'::text, 'failed'::text])))
);

ALTER TABLE public.pulse_matches ALTER COLUMN match_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.pulse_matches_match_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.pulse_pact_reports (
    report_id bigint NOT NULL,
    match_id bigint NOT NULL,
    reporter_player_id bigint NOT NULL,
    accused_player_id bigint,
    note text DEFAULT ''::text NOT NULL,
    screenshot_key text DEFAULT ''::text NOT NULL,
    state text DEFAULT 'open'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    resolved_at timestamp with time zone,
    resolved_note text DEFAULT ''::text NOT NULL,
    CONSTRAINT pulse_pact_reports_state_check CHECK ((state = ANY (ARRAY['open'::text, 'upheld'::text, 'dismissed'::text])))
);

ALTER TABLE public.pulse_pact_reports ALTER COLUMN report_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.pulse_pact_reports_report_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.pulse_preferences (
    modes text[] CONSTRAINT pulse_player_preferences_modes_not_null NOT NULL,
    updated_at timestamp with time zone DEFAULT now() CONSTRAINT pulse_player_preferences_updated_at_not_null NOT NULL,
    fallback_modes text[] DEFAULT '{}'::text[] CONSTRAINT pulse_player_preferences_fallback_modes_not_null NOT NULL,
    auto_requeue boolean DEFAULT false CONSTRAINT pulse_player_preferences_auto_requeue_not_null NOT NULL,
    notify_discord boolean DEFAULT false CONSTRAINT pulse_player_preferences_notify_discord_not_null NOT NULL,
    member_id bigint NOT NULL,
    partner_member_ids bigint[] DEFAULT '{}'::bigint[] NOT NULL,
    CONSTRAINT pulse_preferences_modes_valid CHECK (((modes <@ ARRAY['1v1'::text, '3p'::text, '4p'::text, '2v2_fixed'::text, '2v2_random'::text]) AND (fallback_modes <@ ARRAY['1v1'::text, '3p'::text, '4p'::text, '2v2_fixed'::text, '2v2_random'::text]) AND ((cardinality(modes) + cardinality(fallback_modes)) >= 1) AND (NOT (modes && fallback_modes)))),
    CONSTRAINT pulse_preferences_partner_fixed CHECK (((('2v2_fixed'::text = ANY (modes)) OR ('2v2_fixed'::text = ANY (fallback_modes))) = (cardinality(partner_member_ids) > 0)))
);

CREATE TABLE public.pulse_push_subscriptions (
    subscription_id bigint NOT NULL,
    endpoint text NOT NULL,
    p256dh text NOT NULL,
    auth text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    member_id bigint NOT NULL
);

ALTER TABLE public.pulse_push_subscriptions ALTER COLUMN subscription_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.pulse_push_subscriptions_subscription_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.pulse_queue_entries (
    slot_id bigint NOT NULL,
    modes text[] NOT NULL,
    ready_at timestamp with time zone,
    joined_at timestamp with time zone DEFAULT now() NOT NULL,
    fallback_modes text[] DEFAULT '{}'::text[] NOT NULL,
    auto_requeue boolean DEFAULT false NOT NULL,
    notified_at timestamp with time zone,
    member_id bigint NOT NULL,
    partner_member_ids bigint[] DEFAULT '{}'::bigint[] NOT NULL,
    CONSTRAINT pulse_queue_entries_modes_valid CHECK (((modes <@ ARRAY['1v1'::text, '3p'::text, '4p'::text, '2v2_fixed'::text, '2v2_random'::text]) AND (fallback_modes <@ ARRAY['1v1'::text, '3p'::text, '4p'::text, '2v2_fixed'::text, '2v2_random'::text]) AND ((cardinality(modes) + cardinality(fallback_modes)) >= 1) AND (NOT (modes && fallback_modes)))),
    CONSTRAINT pulse_queue_entries_partner_fixed CHECK (((('2v2_fixed'::text = ANY (modes)) OR ('2v2_fixed'::text = ANY (fallback_modes))) = (cardinality(partner_member_ids) > 0)))
);

CREATE TABLE public.pulse_seasons (
    season_id bigint NOT NULL,
    slug text NOT NULL,
    name text NOT NULL,
    starts_at timestamp with time zone NOT NULL,
    ends_at timestamp with time zone NOT NULL,
    speed text DEFAULT 'superBlitz'::text NOT NULL,
    card_set text DEFAULT 'mix'::text NOT NULL,
    rules text DEFAULT 'digital'::text NOT NULL,
    custom_reserve_seconds integer,
    seating_2v2 text DEFAULT 'random'::text NOT NULL,
    rating_model text DEFAULT 'glicko2'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    slot_interval_minutes integer DEFAULT 30 NOT NULL,
    CONSTRAINT pulse_seasons_card_set_check CHECK ((card_set = ANY (ARRAY['original'::text, 'rebalanced'::text, 'expansion'::text, 'mix'::text]))),
    CONSTRAINT pulse_seasons_check CHECK ((ends_at > starts_at)),
    CONSTRAINT pulse_seasons_custom_reserve_seconds_check CHECK (((custom_reserve_seconds IS NULL) OR ((custom_reserve_seconds >= 60) AND (custom_reserve_seconds <= 31536000)))),
    CONSTRAINT pulse_seasons_name_check CHECK ((length(TRIM(BOTH FROM name)) > 0)),
    CONSTRAINT pulse_seasons_rating_model_check CHECK ((rating_model = ANY (ARRAY['glicko2'::text, 'elo'::text, 'openskill'::text]))),
    CONSTRAINT pulse_seasons_rules_check CHECK ((rules = ANY (ARRAY['digital'::text, 'boardgame'::text]))),
    CONSTRAINT pulse_seasons_seating_2v2_check CHECK ((seating_2v2 = ANY (ARRAY['random'::text, 'abab'::text, 'abba'::text]))),
    CONSTRAINT pulse_seasons_slot_interval_minutes_check CHECK ((slot_interval_minutes = ANY (ARRAY[5, 10, 15, 20, 30, 60]))),
    CONSTRAINT pulse_seasons_slug_check CHECK ((slug ~ '^[a-z0-9][a-z0-9_-]{0,63}$'::text)),
    CONSTRAINT pulse_seasons_speed_check CHECK ((speed = ANY (ARRAY['superBlitz'::text, 'liveBlitz'::text, 'liveStandard'::text, 'liveRelaxed'::text, 'asyncFaster'::text, 'asyncMedium'::text, 'asyncStandard'::text, 'asyncLong'::text, 'unlimited'::text])))
);

ALTER TABLE public.pulse_seasons ALTER COLUMN season_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.pulse_seasons_season_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.pulse_slots (
    slot_id bigint NOT NULL,
    season_id bigint NOT NULL,
    starts_at timestamp with time zone NOT NULL,
    state text DEFAULT 'open'::text NOT NULL,
    launched_at timestamp with time zone,
    CONSTRAINT pulse_slots_state_check CHECK ((state = ANY (ARRAY['open'::text, 'ready_check'::text, 'launching'::text, 'launched'::text, 'skipped'::text])))
);

ALTER TABLE public.pulse_slots ALTER COLUMN slot_id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.pulse_slots_slot_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.pulse_teams (
    player_a_id bigint NOT NULL,
    player_b_id bigint NOT NULL,
    name text NOT NULL,
    proposed_name text,
    proposed_by bigint,
    proposed_at timestamp with time zone,
    rename_locked boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT pulse_teams_check CHECK ((player_a_id < player_b_id)),
    CONSTRAINT pulse_teams_name_check CHECK (((length(TRIM(BOTH FROM name)) >= 3) AND (length(TRIM(BOTH FROM name)) <= 32))),
    CONSTRAINT pulse_teams_proposed_name_check CHECK (((proposed_name IS NULL) OR ((length(TRIM(BOTH FROM proposed_name)) >= 3) AND (length(TRIM(BOTH FROM proposed_name)) <= 32))))
);

ALTER TABLE ONLY public.pulse_match_players
    ADD CONSTRAINT pulse_match_players_match_id_player_id_key UNIQUE (match_id, player_id);

ALTER TABLE ONLY public.pulse_match_players
    ADD CONSTRAINT pulse_match_players_pkey PRIMARY KEY (match_id, seat);

ALTER TABLE ONLY public.pulse_matches
    ADD CONSTRAINT pulse_matches_cge_game_code_key UNIQUE (cge_game_code);

ALTER TABLE ONLY public.pulse_matches
    ADD CONSTRAINT pulse_matches_pkey PRIMARY KEY (match_id);

ALTER TABLE ONLY public.pulse_matches
    ADD CONSTRAINT pulse_matches_reference_key UNIQUE (reference);

ALTER TABLE ONLY public.pulse_pact_reports
    ADD CONSTRAINT pulse_pact_reports_pkey PRIMARY KEY (report_id);

ALTER TABLE ONLY public.pulse_preferences
    ADD CONSTRAINT pulse_preferences_pkey PRIMARY KEY (member_id);

ALTER TABLE ONLY public.pulse_push_subscriptions
    ADD CONSTRAINT pulse_push_subscriptions_endpoint_key UNIQUE (endpoint);

ALTER TABLE ONLY public.pulse_push_subscriptions
    ADD CONSTRAINT pulse_push_subscriptions_pkey PRIMARY KEY (subscription_id);

ALTER TABLE ONLY public.pulse_queue_entries
    ADD CONSTRAINT pulse_queue_entries_pkey PRIMARY KEY (slot_id, member_id);

ALTER TABLE ONLY public.pulse_seasons
    ADD CONSTRAINT pulse_seasons_pkey PRIMARY KEY (season_id);

ALTER TABLE ONLY public.pulse_seasons
    ADD CONSTRAINT pulse_seasons_slug_key UNIQUE (slug);

ALTER TABLE ONLY public.pulse_slots
    ADD CONSTRAINT pulse_slots_pkey PRIMARY KEY (slot_id);

ALTER TABLE ONLY public.pulse_slots
    ADD CONSTRAINT pulse_slots_starts_at_key UNIQUE (starts_at);

ALTER TABLE ONLY public.pulse_teams
    ADD CONSTRAINT pulse_teams_pkey PRIMARY KEY (player_a_id, player_b_id);

CREATE INDEX pulse_match_players_player_idx ON public.pulse_match_players USING btree (player_id);

CREATE INDEX pulse_matches_active_idx ON public.pulse_matches USING btree (state) WHERE (state = ANY (ARRAY['prepared'::text, 'running'::text]));

CREATE INDEX pulse_matches_season_created_idx ON public.pulse_matches USING btree (season_id, created_at DESC);

CREATE INDEX pulse_pact_reports_open_idx ON public.pulse_pact_reports USING btree (state) WHERE (state = 'open'::text);

CREATE INDEX pulse_push_subscriptions_member_idx ON public.pulse_push_subscriptions USING btree (member_id);

CREATE INDEX pulse_slots_season_starts_idx ON public.pulse_slots USING btree (season_id, starts_at DESC);

CREATE UNIQUE INDEX pulse_teams_name_lower_idx ON public.pulse_teams USING btree (lower(name));

ALTER TABLE ONLY public.pulse_match_players
    ADD CONSTRAINT pulse_match_players_match_id_fkey FOREIGN KEY (match_id) REFERENCES public.pulse_matches(match_id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pulse_match_players
    ADD CONSTRAINT pulse_match_players_player_id_fkey FOREIGN KEY (player_id) REFERENCES public.players(player_id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pulse_matches
    ADD CONSTRAINT pulse_matches_creator_player_id_fkey FOREIGN KEY (creator_player_id) REFERENCES public.players(player_id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pulse_matches
    ADD CONSTRAINT pulse_matches_reported_by_player_id_fkey FOREIGN KEY (reported_by_player_id) REFERENCES public.players(player_id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pulse_matches
    ADD CONSTRAINT pulse_matches_ruling_forfeit_player_id_fkey FOREIGN KEY (ruling_forfeit_player_id) REFERENCES public.players(player_id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pulse_matches
    ADD CONSTRAINT pulse_matches_season_id_fkey FOREIGN KEY (season_id) REFERENCES public.pulse_seasons(season_id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pulse_matches
    ADD CONSTRAINT pulse_matches_slot_id_fkey FOREIGN KEY (slot_id) REFERENCES public.pulse_slots(slot_id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pulse_pact_reports
    ADD CONSTRAINT pulse_pact_reports_accused_player_id_fkey FOREIGN KEY (accused_player_id) REFERENCES public.players(player_id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pulse_pact_reports
    ADD CONSTRAINT pulse_pact_reports_match_id_fkey FOREIGN KEY (match_id) REFERENCES public.pulse_matches(match_id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pulse_pact_reports
    ADD CONSTRAINT pulse_pact_reports_reporter_player_id_fkey FOREIGN KEY (reporter_player_id) REFERENCES public.players(player_id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pulse_preferences
    ADD CONSTRAINT pulse_preferences_member_id_fkey FOREIGN KEY (member_id) REFERENCES public.members(member_id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pulse_push_subscriptions
    ADD CONSTRAINT pulse_push_subscriptions_member_id_fkey FOREIGN KEY (member_id) REFERENCES public.members(member_id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pulse_queue_entries
    ADD CONSTRAINT pulse_queue_entries_member_id_fkey FOREIGN KEY (member_id) REFERENCES public.members(member_id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pulse_queue_entries
    ADD CONSTRAINT pulse_queue_entries_slot_id_fkey FOREIGN KEY (slot_id) REFERENCES public.pulse_slots(slot_id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pulse_slots
    ADD CONSTRAINT pulse_slots_season_id_fkey FOREIGN KEY (season_id) REFERENCES public.pulse_seasons(season_id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pulse_teams
    ADD CONSTRAINT pulse_teams_player_a_id_fkey FOREIGN KEY (player_a_id) REFERENCES public.players(player_id);

ALTER TABLE ONLY public.pulse_teams
    ADD CONSTRAINT pulse_teams_player_b_id_fkey FOREIGN KEY (player_b_id) REFERENCES public.players(player_id);

ALTER TABLE ONLY public.pulse_teams
    ADD CONSTRAINT pulse_teams_proposed_by_fkey FOREIGN KEY (proposed_by) REFERENCES public.players(player_id);

REVOKE ALL ON pulse_match_players, pulse_matches, pulse_pact_reports, pulse_preferences, pulse_push_subscriptions, pulse_queue_entries, pulse_seasons, pulse_slots, pulse_teams FROM ratings_read, ratings_admin, ratings_player, ratings_backup;
GRANT SELECT ON TABLE public.pulse_match_players TO ratings_backup;
GRANT SELECT,INSERT,DELETE,UPDATE ON TABLE public.pulse_match_players TO ratings_admin;
GRANT SELECT(match_id) ON TABLE public.pulse_match_players TO ratings_read;
GRANT SELECT(seat) ON TABLE public.pulse_match_players TO ratings_read;
GRANT SELECT(player_id) ON TABLE public.pulse_match_players TO ratings_read;
GRANT SELECT(team) ON TABLE public.pulse_match_players TO ratings_read;
GRANT SELECT(is_fixed_pair) ON TABLE public.pulse_match_players TO ratings_read;
GRANT SELECT(result) ON TABLE public.pulse_match_players TO ratings_read;
GRANT SELECT(standing) ON TABLE public.pulse_match_players TO ratings_read;
GRANT SELECT(score) ON TABLE public.pulse_match_players TO ratings_read;
GRANT SELECT ON TABLE public.pulse_matches TO ratings_read;
GRANT SELECT ON TABLE public.pulse_matches TO ratings_backup;
GRANT SELECT,INSERT,DELETE,UPDATE ON TABLE public.pulse_matches TO ratings_admin;
GRANT SELECT ON TABLE public.pulse_pact_reports TO ratings_backup;
GRANT SELECT,INSERT,DELETE,UPDATE ON TABLE public.pulse_pact_reports TO ratings_admin;
GRANT SELECT ON TABLE public.pulse_preferences TO ratings_backup;
GRANT SELECT,INSERT,DELETE,UPDATE ON TABLE public.pulse_preferences TO ratings_admin;
GRANT SELECT,INSERT,DELETE,UPDATE ON TABLE public.pulse_push_subscriptions TO ratings_admin;
GRANT SELECT ON TABLE public.pulse_push_subscriptions TO ratings_backup;
GRANT SELECT,USAGE ON SEQUENCE public.pulse_push_subscriptions_subscription_id_seq TO ratings_admin;
GRANT SELECT ON TABLE public.pulse_queue_entries TO ratings_backup;
GRANT SELECT,INSERT,DELETE,UPDATE ON TABLE public.pulse_queue_entries TO ratings_admin;
GRANT SELECT ON TABLE public.pulse_seasons TO ratings_read;
GRANT SELECT ON TABLE public.pulse_seasons TO ratings_backup;
GRANT SELECT,INSERT,DELETE,UPDATE ON TABLE public.pulse_seasons TO ratings_admin;
GRANT SELECT ON TABLE public.pulse_slots TO ratings_read;
GRANT SELECT ON TABLE public.pulse_slots TO ratings_backup;
GRANT SELECT,INSERT,DELETE,UPDATE ON TABLE public.pulse_slots TO ratings_admin;
GRANT SELECT ON TABLE public.pulse_teams TO ratings_backup;
GRANT SELECT,INSERT,DELETE,UPDATE ON TABLE public.pulse_teams TO ratings_admin;
GRANT SELECT(player_a_id) ON TABLE public.pulse_teams TO ratings_read;
GRANT SELECT(player_b_id) ON TABLE public.pulse_teams TO ratings_read;
GRANT SELECT(name) ON TABLE public.pulse_teams TO ratings_read;
GRANT SELECT(rename_locked) ON TABLE public.pulse_teams TO ratings_read;
GRANT SELECT(created_at) ON TABLE public.pulse_teams TO ratings_read;
GRANT SELECT(updated_at) ON TABLE public.pulse_teams TO ratings_read;

-- pulse_slot_phase is a slot's phase at a time: open, ready_check in its last two minutes, launching in its last thirty seconds.
-- +goose StatementBegin
CREATE FUNCTION pulse_slot_phase(at timestamp with time zone, slot_starts timestamp with time zone)
 RETURNS text
 LANGUAGE sql
 IMMUTABLE
AS $function$
    SELECT CASE
        WHEN at >= slot_starts - interval '30 seconds' THEN 'launching'
        WHEN at >= slot_starts - interval '2 minutes 30 seconds' THEN 'ready_check'
        ELSE 'open'
    END
$function$;
-- +goose StatementEnd

-- pulse_next_slot_start_for is the start of the next slot after a time, for slots a number of minutes apart.
-- +goose StatementBegin
CREATE FUNCTION pulse_next_slot_start_for(at timestamp with time zone, interval_mins integer)
 RETURNS timestamp with time zone
 LANGUAGE sql
 IMMUTABLE
AS $function$
    SELECT date_trunc('hour', at)
        + ((floor(extract(minute FROM at) / interval_mins)::integer + 1) * interval_mins) * interval '1 minute'
$function$;
-- +goose StatementEnd

-- pulse_next_slot_start is the start of the next slot after a time, by the interval of the season then running.
-- +goose StatementBegin
CREATE FUNCTION pulse_next_slot_start(at timestamp with time zone)
 RETURNS timestamp with time zone
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    iv integer;
BEGIN
    SELECT slot_interval_minutes INTO iv
    FROM pulse_seasons
    WHERE starts_at <= pulse_next_slot_start_for(at, slot_interval_minutes)
      AND ends_at > pulse_next_slot_start_for(at, slot_interval_minutes)
    ORDER BY starts_at DESC
    LIMIT 1;
    RETURN pulse_next_slot_start_for(at, coalesce(iv, 30));
END
$function$;
-- +goose StatementEnd

-- pulse_member is the member of a session, with their player when they have one and their TTA username, or why they may not use Pulse; it reads only.
-- +goose StatementBegin
CREATE FUNCTION pulse_member(session bytea, at timestamp with time zone, OUT member_id bigint, OUT player_id bigint, OUT name text, OUT refusal text)
 RETURNS record
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    who record;
BEGIN
    who := nostradamus_member_of(session, at);
    IF who.refusal IS NOT NULL THEN
        refusal := who.refusal;
        RETURN;
    END IF;
    SELECT m.member_id, m.player_id, m.tta_name INTO member_id, player_id, name FROM members m WHERE m.member_id = who.member;
END
$function$;
-- +goose StatementEnd

-- member_player is the player of a member, added when they have none (the player of their TTA username, else a new one of that name): how a member first becomes a player, when a game of theirs is made.
-- +goose StatementBegin
CREATE FUNCTION member_player(who bigint)
 RETURNS bigint
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    m members%ROWTYPE;
    pid bigint;
BEGIN
    SELECT * INTO m FROM members WHERE member_id = who FOR UPDATE;
    IF NOT FOUND OR m.player_id IS NOT NULL THEN
        RETURN m.player_id;
    END IF;
    SELECT p.player_id INTO pid FROM players p WHERE lower(p.name) = lower(m.tta_name) ORDER BY p.player_id LIMIT 1;
    IF pid IS NULL THEN
        INSERT INTO players (name) VALUES (m.tta_name) RETURNING players.player_id INTO pid;
    END IF;
    UPDATE members SET player_id = pid WHERE member_id = who;
    RETURN pid;
END
$function$;
-- +goose StatementEnd

-- pulse_resolve_partners turns the partners a member names, in order, into members: at most six, each a member by their TTA username, never themselves and never twice.
-- +goose StatementBegin
CREATE FUNCTION pulse_resolve_partners(my_member bigint, req_partners text[])
 RETURNS TABLE(refusal text, pids bigint[])
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    raw_name text;
    mid bigint;
    found bigint[] := ARRAY[]::bigint[];
BEGIN
    IF req_partners IS NULL OR cardinality(req_partners) = 0 THEN
        RETURN QUERY SELECT NULL::text, found;
        RETURN;
    END IF;
    IF cardinality(req_partners) > 6 THEN
        RETURN QUERY SELECT 'bad-partner'::text, NULL::bigint[];
        RETURN;
    END IF;
    FOREACH raw_name IN ARRAY req_partners LOOP
        SELECT m.member_id INTO mid FROM members m WHERE lower(m.tta_name) = lower(trim(raw_name)) AND NOT m.banned
        ORDER BY m.member_id LIMIT 1;
        IF raw_name IS NULL OR mid IS NULL OR mid = my_member OR mid = ANY (found) THEN
            RETURN QUERY SELECT 'bad-partner'::text, NULL::bigint[];
            RETURN;
        END IF;
        found := array_append(found, mid);
    END LOOP;
    RETURN QUERY SELECT NULL::text, found;
END
$function$;
-- +goose StatementEnd

-- own_pulse_data is what Pulse holds of the session's member, for the page of data we keep.
-- +goose StatementBegin
CREATE FUNCTION own_pulse_data(session bytea, at timestamp with time zone)
 RETURNS TABLE(modes text[], fallback_modes text[], partners text[], stay_queued boolean, discord_alerts boolean, push_devices timestamp with time zone[], queued_for timestamp with time zone[], teams text[])
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT coalesce(pr.modes, '{}'), coalesce(pr.fallback_modes, '{}'),
           ARRAY(SELECT p.tta_name FROM unnest(coalesce(pr.partner_member_ids, '{}')) WITH ORDINALITY u(id, n)
                 JOIN members p ON p.member_id = u.id ORDER BY u.n),
           coalesce(pr.auto_requeue, false), coalesce(pr.notify_discord, false),
           ARRAY(SELECT d.created_at FROM pulse_push_subscriptions d WHERE d.member_id = m.member_id ORDER BY 1),
           ARRAY(SELECT sl.starts_at FROM pulse_queue_entries q JOIN pulse_slots sl USING (slot_id)
                 WHERE q.member_id = m.member_id AND sl.state IN ('open', 'ready_check') ORDER BY 1),
           ARRAY(SELECT t.name FROM pulse_teams t WHERE m.player_id IN (t.player_a_id, t.player_b_id) ORDER BY 1)
    FROM player_sessions s
    JOIN logins l USING (login_id)
    JOIN accounts a USING (account_id)
    JOIN members m ON m.member_id = a.member_id
    LEFT JOIN pulse_preferences pr ON pr.member_id = m.member_id
    WHERE s.token_hash = session AND s.expires_at > at
$function$;
-- +goose StatementEnd

-- pulse_clear_preferences deletes the session's member's saved preferences.
-- +goose StatementBegin
CREATE FUNCTION pulse_clear_preferences(session bytea, at timestamp with time zone)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    DELETE FROM pulse_preferences WHERE member_id = mp.member_id;
    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- pulse_delete_push_subscription removes the push subscription at an endpoint of the session's member; an endpoint must be named.
-- +goose StatementBegin
CREATE FUNCTION pulse_delete_push_subscription(session bytea, at timestamp with time zone, req_endpoint text)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF req_endpoint IS NULL OR length(trim(req_endpoint)) = 0 THEN
        RETURN 'bad-endpoint';
    END IF;
    DELETE FROM pulse_push_subscriptions WHERE member_id = mp.member_id AND endpoint = req_endpoint;
    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- pulse_forget_member removes what Pulse holds about a member that is personal: push subscriptions, preferences, queue entries, their place in others' partner lists, and team-name proposals of their teams; matches, ratings and agreed team names stay.
-- +goose StatementBegin
CREATE FUNCTION pulse_forget_member(who bigint)
 RETURNS void
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    partners bigint[];
BEGIN
    DELETE FROM pulse_push_subscriptions WHERE member_id = who;
    DELETE FROM pulse_queue_entries WHERE member_id = who;
    DELETE FROM pulse_preferences WHERE member_id = who;

    partners := ARRAY(SELECT member_id FROM pulse_preferences WHERE who = ANY (partner_member_ids));
    UPDATE pulse_preferences
    SET partner_member_ids = array_remove(partner_member_ids, who),
        modes = CASE WHEN cardinality(array_remove(partner_member_ids, who)) = 0 THEN array_remove(modes, '2v2_fixed') ELSE modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(partner_member_ids, who)) = 0 THEN array_remove(fallback_modes, '2v2_fixed') ELSE fallback_modes END
    WHERE member_id = ANY (partners);
    DELETE FROM pulse_preferences WHERE member_id = ANY (partners) AND cardinality(modes) = 0 AND cardinality(fallback_modes) = 0;

    partners := ARRAY(SELECT q.member_id FROM pulse_queue_entries q JOIN pulse_slots s USING (slot_id)
                      WHERE s.state IN ('open', 'ready_check') AND who = ANY (q.partner_member_ids));
    UPDATE pulse_queue_entries q
    SET partner_member_ids = array_remove(q.partner_member_ids, who),
        modes = CASE WHEN cardinality(array_remove(q.partner_member_ids, who)) = 0 THEN array_remove(q.modes, '2v2_fixed') ELSE q.modes END,
        fallback_modes = CASE WHEN cardinality(array_remove(q.partner_member_ids, who)) = 0 THEN array_remove(q.fallback_modes, '2v2_fixed') ELSE q.fallback_modes END
    FROM pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.member_id = ANY (partners);
    DELETE FROM pulse_queue_entries q USING pulse_slots s
    WHERE s.slot_id = q.slot_id AND s.state IN ('open', 'ready_check') AND q.member_id = ANY (partners)
      AND cardinality(q.modes) = 0 AND cardinality(q.fallback_modes) = 0;

    UPDATE pulse_teams SET proposed_name = NULL, proposed_by = NULL, proposed_at = NULL
    WHERE proposed_name IS NOT NULL AND (SELECT player_id FROM members WHERE member_id = who) IN (player_a_id, player_b_id);
END
$function$;
-- +goose StatementEnd

-- pulse_join_queue_tiered queues the session's member for the next slot with their preferred and fallback modes and partners, or says why not.
-- +goose StatementBegin
CREATE FUNCTION pulse_join_queue_tiered(session bytea, at timestamp with time zone, req_modes text[], req_fallback text[], req_partners text[], req_auto_requeue boolean DEFAULT false)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    resolved record;
    next_start timestamptz := pulse_next_slot_start(at);
    phase text := pulse_slot_phase(at, next_start);
    sid bigint;
    season_id_val bigint;
    season_starts_at timestamptz;
    season_ends_at timestamptz;
    pref text[] := coalesce(req_modes, ARRAY[]::text[]);
    fb text[] := coalesce(req_fallback, ARRAY[]::text[]);
    all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF phase = 'launching' THEN
        RETURN 'slot-locked';
    END IF;
    IF cardinality(all_modes) = 0 OR NOT (all_modes <@ ARRAY['1v1', '3p', '4p', '2v2_fixed', '2v2_random']) THEN
        RETURN 'bad-modes';
    END IF;
    IF (SELECT count(DISTINCT x) FROM unnest(all_modes) AS x) <> cardinality(all_modes) THEN
        RETURN 'bad-modes';
    END IF;

    SELECT * INTO resolved FROM pulse_resolve_partners(mp.member_id, req_partners);
    IF resolved.refusal IS NOT NULL THEN
        RETURN resolved.refusal;
    END IF;

    IF '2v2_fixed' = ANY(all_modes) THEN
        IF cardinality(resolved.pids) = 0 THEN
            RETURN 'bad-partner';
        END IF;
    ELSIF cardinality(resolved.pids) > 0 THEN
        RETURN 'bad-partner';
    END IF;

    SELECT ps.season_id, ps.starts_at, ps.ends_at
    INTO season_id_val, season_starts_at, season_ends_at
    FROM pulse_seasons ps
    WHERE ps.starts_at <= next_start AND ps.ends_at > next_start
    ORDER BY ps.starts_at DESC
    LIMIT 1;
    IF NOT FOUND THEN
        RETURN 'no-season';
    END IF;

    IF (season_ends_at - season_starts_at) > interval '14 days'
       AND next_start >= season_ends_at - interval '14 days' THEN
        IF NOT EXISTS (
            SELECT 1
            FROM pulse_matches pm
            JOIN pulse_match_players pmp ON pmp.match_id = pm.match_id
            WHERE pm.season_id = season_id_val
              AND pm.state = 'finished'
              AND pmp.player_id = mp.player_id
        ) THEN
            RETURN 'season-closing';
        END IF;
    END IF;

    INSERT INTO pulse_slots (season_id, starts_at, state)
    VALUES (season_id_val, next_start, phase)
    ON CONFLICT (starts_at) DO UPDATE SET state = EXCLUDED.state
    RETURNING slot_id INTO sid;

    INSERT INTO pulse_queue_entries (slot_id, member_id, modes, fallback_modes, partner_member_ids, joined_at, auto_requeue)
    VALUES (sid, mp.member_id, pref, fb, resolved.pids, at, coalesce(req_auto_requeue, false))
    ON CONFLICT (slot_id, member_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_member_ids = EXCLUDED.partner_member_ids,
        auto_requeue = EXCLUDED.auto_requeue;

    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- pulse_leave_queue takes the session's member out of the next slot's queue.
-- +goose StatementBegin
CREATE FUNCTION pulse_leave_queue(session bytea, at timestamp with time zone)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF pulse_slot_phase(at, next_start) = 'launching' THEN
        RETURN 'slot-locked';
    END IF;
    DELETE FROM pulse_queue_entries e
    USING pulse_slots sl
    WHERE e.slot_id = sl.slot_id AND sl.starts_at = next_start AND e.member_id = mp.member_id;
    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- pulse_mark_ready marks the session's member ready in the next slot's ready check.
-- +goose StatementBegin
CREATE FUNCTION pulse_mark_ready(session bytea, at timestamp with time zone)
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

-- pulse_my_preferences is the session's member's saved modes, partners by name and choices.
-- +goose StatementBegin
CREATE FUNCTION pulse_my_preferences(session bytea, at timestamp with time zone)
 RETURNS TABLE(refusal text, modes text[], fallback_modes text[], partner_name text, partner_names text[], updated_at timestamp with time zone, auto_requeue boolean, notify_discord boolean)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    pref pulse_preferences%ROWTYPE;
    pnames text[] := ARRAY[]::text[];
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text[], NULL::text[], NULL::text, NULL::text[], NULL::timestamptz, false, false;
        RETURN;
    END IF;

    SELECT * INTO pref FROM pulse_preferences WHERE member_id = mp.member_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], NULL::timestamptz, false, false;
        RETURN;
    END IF;

    IF cardinality(pref.partner_member_ids) > 0 THEN
        SELECT coalesce(array_agg(p.tta_name ORDER BY u.ord), ARRAY[]::text[]) INTO pnames
        FROM unnest(pref.partner_member_ids) WITH ORDINALITY AS u(pid, ord)
        JOIN members p ON p.member_id = u.pid;
    END IF;

    RETURN QUERY SELECT NULL::text, pref.modes, pref.fallback_modes, pnames[1], pnames, pref.updated_at, pref.auto_requeue, pref.notify_discord;
END
$function$;
-- +goose StatementEnd

-- pulse_my_queue is the session's member's entry for the next slot, with their partners by name and whether one of them queues with them.
-- +goose StatementBegin
CREATE FUNCTION pulse_my_queue(session bytea, at timestamp with time zone)
 RETURNS TABLE(refusal text, cge_login text, slot_starts_at timestamp with time zone, queued boolean, modes text[], fallback_modes text[], partner_name text, partner_names text[], partner_mutual boolean, ready_at timestamp with time zone, auto_requeue boolean)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    next_start timestamptz := pulse_next_slot_start(at);
    sid bigint;
    q pulse_queue_entries%ROWTYPE;
    pnames text[] := ARRAY[]::text[];
    mutual boolean := false;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text, next_start, false, NULL::text[], NULL::text[], NULL::text, NULL::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    SELECT s.slot_id INTO sid FROM pulse_slots s WHERE s.starts_at = next_start;
    IF sid IS NULL THEN
        RETURN QUERY SELECT NULL::text, mp.name, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    SELECT * INTO q FROM pulse_queue_entries WHERE slot_id = sid AND member_id = mp.member_id;
    IF NOT FOUND THEN
        RETURN QUERY SELECT NULL::text, mp.name, next_start, false, ARRAY[]::text[], ARRAY[]::text[], NULL::text, ARRAY[]::text[], false, NULL::timestamptz, false;
        RETURN;
    END IF;

    IF cardinality(q.partner_member_ids) > 0 THEN
        SELECT coalesce(array_agg(p.tta_name ORDER BY u.ord), ARRAY[]::text[]) INTO pnames
        FROM unnest(q.partner_member_ids) WITH ORDINALITY AS u(pid, ord)
        JOIN members p ON p.member_id = u.pid;

        SELECT EXISTS (
            SELECT 1 FROM pulse_queue_entries q2
            WHERE q2.slot_id = sid
              AND q2.member_id = ANY(q.partner_member_ids)
              AND mp.member_id = ANY(q2.partner_member_ids)
        ) INTO mutual;
    END IF;

    RETURN QUERY SELECT NULL::text, mp.name, next_start, true, q.modes, q.fallback_modes, pnames[1], pnames, mutual, q.ready_at, q.auto_requeue;
END
$function$;
-- +goose StatementEnd

-- pulse_my_teams lists the 2v2 teams of the session's member's player, with any name proposed.
-- +goose StatementBegin
CREATE FUNCTION pulse_my_teams(session bytea, at timestamp with time zone)
 RETURNS TABLE(refusal text, partner_name text, team_name text, proposed_name text, proposed_by_me boolean, rename_locked boolean)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::text, NULL::text, NULL::text, false, false;
        RETURN;
    END IF;

    RETURN QUERY
    SELECT
        NULL::text,
        CASE WHEN t.player_a_id = mp.player_id THEN pb.name ELSE pa.name END,
        t.name,
        t.proposed_name,
        coalesce(t.proposed_by = mp.player_id, false),
        t.rename_locked
    FROM pulse_teams t
    JOIN players pa ON pa.player_id = t.player_a_id
    JOIN players pb ON pb.player_id = t.player_b_id
    WHERE t.player_a_id = mp.player_id OR t.player_b_id = mp.player_id
    ORDER BY t.updated_at DESC, t.name ASC;
END
$function$;
-- +goose StatementEnd

-- pulse_propose_team_name proposes a name for the team of the session's member's player and a partner.
-- +goose StatementBegin
CREATE FUNCTION pulse_propose_team_name(session bytea, at timestamp with time zone, req_partner text, req_name text)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    partner_pid bigint;
    lo bigint;
    hi bigint;
    cleaned text := trim(coalesce(req_name, ''));
    t pulse_teams%ROWTYPE;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF length(cleaned) < 3 OR length(cleaned) > 32 THEN
        RETURN 'bad-team-name';
    END IF;

    SELECT p.player_id INTO partner_pid
    FROM players p
    WHERE lower(p.name) = lower(trim(coalesce(req_partner, '')))
    ORDER BY p.player_id
    LIMIT 1;
    IF partner_pid IS NULL OR partner_pid = mp.player_id THEN
        RETURN 'team-not-found';
    END IF;

    lo := least(mp.player_id, partner_pid);
    hi := greatest(mp.player_id, partner_pid);

    SELECT * INTO t FROM pulse_teams WHERE player_a_id = lo AND player_b_id = hi;
    IF NOT FOUND THEN
        RETURN 'team-not-found';
    END IF;
    IF t.rename_locked THEN
        RETURN 'team-locked';
    END IF;
    IF EXISTS (
        SELECT 1 FROM pulse_teams o
        WHERE lower(o.name) = lower(cleaned)
          AND NOT (o.player_a_id = lo AND o.player_b_id = hi)
    ) THEN
        RETURN 'team-name-taken';
    END IF;

    UPDATE pulse_teams
    SET proposed_name = cleaned,
        proposed_by = mp.player_id,
        proposed_at = at,
        updated_at = at
    WHERE player_a_id = lo AND player_b_id = hi;

    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- pulse_public_state is the lobby everyone sees: the season, the next slot and how many queue for each mode.
-- +goose StatementBegin
CREATE FUNCTION pulse_public_state(at timestamp with time zone)
 RETURNS TABLE(season_slug text, season_name text, season_starts_at timestamp with time zone, season_ends_at timestamp with time zone, speed text, card_set text, rules text, custom_reserve_seconds integer, seating_2v2 text, slot_interval_minutes integer, slot_starts_at timestamp with time zone, ready_check_at timestamp with time zone, lock_at timestamp with time zone, phase text, queued_total integer, ready_total integer, count_1v1 integer, count_3p integer, count_4p integer, count_2v2_fixed integer, count_2v2_random integer)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    s pulse_seasons%ROWTYPE;
    next_start timestamptz := pulse_next_slot_start(at);
    sid bigint;
BEGIN
    SELECT * INTO s
    FROM pulse_seasons
    WHERE starts_at <= next_start AND ends_at > next_start
    ORDER BY starts_at DESC
    LIMIT 1;
    IF NOT FOUND THEN
        RETURN;
    END IF;

    SELECT slot_id INTO sid FROM pulse_slots WHERE starts_at = next_start;

    RETURN QUERY
    SELECT
        s.slug, s.name, s.starts_at, s.ends_at, s.speed, s.card_set, s.rules,
        s.custom_reserve_seconds, s.seating_2v2, s.slot_interval_minutes,
        next_start, next_start - interval '2 minutes 30 seconds', next_start - interval '30 seconds',
        pulse_slot_phase(at, next_start),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND q.ready_at IS NOT NULL), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('1v1' = ANY(q.modes) OR '1v1' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('3p' = ANY(q.modes) OR '3p' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('4p' = ANY(q.modes) OR '4p' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('2v2_fixed' = ANY(q.modes) OR '2v2_fixed' = ANY(q.fallback_modes))), 0),
        coalesce((SELECT count(*)::integer FROM pulse_queue_entries q WHERE q.slot_id = sid AND ('2v2_random' = ANY(q.modes) OR '2v2_random' = ANY(q.fallback_modes))), 0);
END
$function$;
-- +goose StatementEnd

-- pulse_report_manual_result records the result of a match started by hand, reported by one of its players.
-- +goose StatementBegin
CREATE FUNCTION pulse_report_manual_result(session bytea, at timestamp with time zone, p_match_id bigint, p_game_code text, p_results jsonb)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    m pulse_matches%ROWTYPE;
    clean_code text;
    seat_count integer;
    given_count integer;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;

    SELECT * INTO m FROM pulse_matches WHERE match_id = p_match_id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not-found';
    END IF;
    IF NOT m.manual THEN
        RETURN 'not-manual';
    END IF;
    IF m.state NOT IN ('prepared', 'running') THEN
        RETURN 'already-finished';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pulse_match_players p
        WHERE p.match_id = p_match_id AND p.player_id = mp.player_id
    ) THEN
        RETURN 'not-participant';
    END IF;

    clean_code := upper(trim(coalesce(p_game_code, '')));
    IF clean_code = '' THEN
        clean_code := NULL;
    ELSIF clean_code !~ '^[A-Z0-9]{4,16}$' THEN
        RETURN 'bad-code';
    END IF;

    IF p_results IS NULL OR jsonb_typeof(p_results) <> 'array' THEN
        RETURN 'bad-results';
    END IF;

    SELECT count(*) INTO seat_count FROM pulse_match_players WHERE match_id = p_match_id;
    SELECT count(*) INTO given_count
    FROM jsonb_to_recordset(p_results) AS x(seat integer, result text, score integer);
    IF given_count <> seat_count THEN
        RETURN 'bad-results';
    END IF;

    IF EXISTS (
        SELECT 1
        FROM jsonb_to_recordset(p_results) AS x(seat integer, result text, score integer)
        WHERE x.seat IS NULL
           OR x.result NOT IN ('finished', 'resigned', 'timed_out')
           OR (x.result <> 'timed_out' AND x.score IS NULL)
    ) THEN
        RETURN 'bad-results';
    END IF;

    -- Verify every seat of the match is present exactly once.
    IF (
        SELECT count(DISTINCT x.seat)
        FROM jsonb_to_recordset(p_results) AS x(seat integer, result text, score integer)
        JOIN pulse_match_players p ON p.match_id = p_match_id AND p.seat = x.seat
    ) <> seat_count THEN
        RETURN 'bad-results';
    END IF;

    -- Update per-seat results and compute standings (timed_out gets NULL standing & NULL score).
    WITH parsed AS (
        SELECT
            x.seat,
            x.result,
            CASE WHEN x.result = 'timed_out' THEN NULL ELSE x.score END AS eff_score
        FROM jsonb_to_recordset(p_results) AS x(seat integer, result text, score integer)
    ),
    ranked AS (
        SELECT
            seat,
            result,
            eff_score,
            CASE
                WHEN result = 'timed_out' THEN NULL
                ELSE rank() OVER (
                    PARTITION BY (result = 'timed_out')
                    ORDER BY eff_score DESC
                )::smallint
            END AS calc_standing
        FROM parsed
    )
    UPDATE pulse_match_players p
    SET result = r.result,
        score = r.eff_score,
        standing = r.calc_standing
    FROM ranked r
    WHERE p.match_id = p_match_id AND p.seat = r.seat;

    UPDATE pulse_matches
    SET state = 'finished',
        finished_at = at,
        cge_game_code = coalesce(clean_code, cge_game_code),
        reported_by_player_id = mp.player_id
    WHERE match_id = p_match_id;

    RETURN 'ok';
EXCEPTION
    WHEN unique_violation THEN
        RETURN 'duplicate-code';
END
$function$;
-- +goose StatementEnd

-- pulse_report_pact files a pact report on a match by one of its players.
-- +goose StatementBegin
CREATE FUNCTION pulse_report_pact(session bytea, at timestamp with time zone, p_match_id bigint, p_accused_name text, p_note text)
 RETURNS TABLE(status text, report_id bigint)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    accused_pid bigint;
    rid bigint;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN QUERY SELECT mp.refusal, NULL::bigint;
        RETURN;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pulse_matches m WHERE m.match_id = p_match_id) THEN
        RETURN QUERY SELECT 'not-found'::text, NULL::bigint;
        RETURN;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pulse_match_players p
        WHERE p.match_id = p_match_id AND p.player_id = mp.player_id
    ) THEN
        RETURN QUERY SELECT 'not-participant'::text, NULL::bigint;
        RETURN;
    END IF;

    IF p_accused_name IS NOT NULL AND length(trim(p_accused_name)) > 0 THEN
        SELECT pl.player_id INTO accused_pid
        FROM pulse_match_players mp2
        JOIN players pl USING (player_id)
        WHERE mp2.match_id = p_match_id
          AND lower(pl.name) = lower(trim(p_accused_name))
        LIMIT 1;
        IF accused_pid IS NULL OR accused_pid = mp.player_id THEN
            RETURN QUERY SELECT 'bad-accused'::text, NULL::bigint;
            RETURN;
        END IF;
    END IF;

    IF EXISTS (
        SELECT 1 FROM pulse_pact_reports r
        WHERE r.match_id = p_match_id
          AND r.reporter_player_id = mp.player_id
          AND r.state = 'open'
    ) THEN
        RETURN QUERY SELECT 'already-reported'::text, NULL::bigint;
        RETURN;
    END IF;

    INSERT INTO pulse_pact_reports (match_id, reporter_player_id, accused_player_id, note, created_at)
    VALUES (p_match_id, mp.player_id, accused_pid, left(coalesce(trim(p_note), ''), 1000), at)
    RETURNING pulse_pact_reports.report_id INTO rid;

    RETURN QUERY SELECT 'ok'::text, rid;
END
$function$;
-- +goose StatementEnd

-- pulse_respond_team_name accepts or declines a team name the partner proposed.
-- +goose StatementBegin
CREATE FUNCTION pulse_respond_team_name(session bytea, at timestamp with time zone, req_partner text, accept boolean)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    partner_pid bigint;
    lo bigint;
    hi bigint;
    t pulse_teams%ROWTYPE;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;

    SELECT p.player_id INTO partner_pid
    FROM players p
    WHERE lower(p.name) = lower(trim(coalesce(req_partner, '')))
    ORDER BY p.player_id
    LIMIT 1;
    IF partner_pid IS NULL OR partner_pid = mp.player_id THEN
        RETURN 'team-not-found';
    END IF;

    lo := least(mp.player_id, partner_pid);
    hi := greatest(mp.player_id, partner_pid);

    SELECT * INTO t FROM pulse_teams WHERE player_a_id = lo AND player_b_id = hi;
    IF NOT FOUND THEN
        RETURN 'team-not-found';
    END IF;
    IF t.proposed_name IS NULL THEN
        RETURN 'no-proposal';
    END IF;
    IF NOT accept THEN
        UPDATE pulse_teams
        SET proposed_name = NULL, proposed_by = NULL, proposed_at = NULL, updated_at = at
        WHERE player_a_id = lo AND player_b_id = hi;
        RETURN 'ok';
    END IF;
    IF t.rename_locked THEN
        RETURN 'team-locked';
    END IF;
    IF t.proposed_by = mp.player_id THEN
        RETURN 'cannot-self-approve';
    END IF;
    IF EXISTS (
        SELECT 1 FROM pulse_teams o
        WHERE lower(o.name) = lower(t.proposed_name)
          AND NOT (o.player_a_id = lo AND o.player_b_id = hi)
    ) THEN
        RETURN 'team-name-taken';
    END IF;

    UPDATE pulse_teams
    SET name = t.proposed_name,
        proposed_name = NULL,
        proposed_by = NULL,
        proposed_at = NULL,
        updated_at = at
    WHERE player_a_id = lo AND player_b_id = hi;

    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- pulse_save_preferences_tiered saves the session's member's preferred and fallback modes, partners and choices.
-- +goose StatementBegin
CREATE FUNCTION pulse_save_preferences_tiered(session bytea, at timestamp with time zone, req_modes text[], req_fallback text[], req_partners text[], req_auto_requeue boolean DEFAULT false, req_notify_discord boolean DEFAULT false)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
    resolved record;
    pref text[] := coalesce(req_modes, ARRAY[]::text[]);
    fb text[] := coalesce(req_fallback, ARRAY[]::text[]);
    all_modes text[] := pref || fb;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF cardinality(all_modes) = 0 OR NOT (all_modes <@ ARRAY['1v1', '3p', '4p', '2v2_fixed', '2v2_random']) THEN
        RETURN 'bad-modes';
    END IF;
    IF (SELECT count(DISTINCT x) FROM unnest(all_modes) AS x) <> cardinality(all_modes) THEN
        RETURN 'bad-modes';
    END IF;

    SELECT * INTO resolved FROM pulse_resolve_partners(mp.member_id, req_partners);
    IF resolved.refusal IS NOT NULL THEN
        RETURN resolved.refusal;
    END IF;

    IF '2v2_fixed' = ANY(all_modes) THEN
        IF cardinality(resolved.pids) = 0 THEN
            RETURN 'bad-partner';
        END IF;
    ELSIF cardinality(resolved.pids) > 0 THEN
        RETURN 'bad-partner';
    END IF;

    INSERT INTO pulse_preferences (member_id, modes, fallback_modes, partner_member_ids, updated_at, auto_requeue, notify_discord)
    VALUES (mp.member_id, pref, fb, resolved.pids, at, coalesce(req_auto_requeue, false), coalesce(req_notify_discord, false))
    ON CONFLICT (member_id) DO UPDATE SET
        modes = EXCLUDED.modes,
        fallback_modes = EXCLUDED.fallback_modes,
        partner_member_ids = EXCLUDED.partner_member_ids,
        updated_at = EXCLUDED.updated_at,
        auto_requeue = EXCLUDED.auto_requeue,
        notify_discord = EXCLUDED.notify_discord;

    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

-- pulse_save_push_subscription saves a push subscription for the session's member, keeping their five newest.
-- +goose StatementBegin
CREATE FUNCTION pulse_save_push_subscription(session bytea, at timestamp with time zone, req_endpoint text, req_p256dh text, req_auth text)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    mp record;
BEGIN
    mp := pulse_member(session, at);
    IF mp.refusal IS NOT NULL THEN
        RETURN mp.refusal;
    END IF;
    IF req_endpoint IS NULL OR left(req_endpoint, 8) <> 'https://' OR length(req_endpoint) > 2048 THEN
        RETURN 'bad-endpoint';
    END IF;
    IF req_p256dh IS NULL OR length(trim(req_p256dh)) NOT BETWEEN 1 AND 200 OR req_auth IS NULL OR length(trim(req_auth)) NOT BETWEEN 1 AND 100 THEN
        RETURN 'bad-keys';
    END IF;

    INSERT INTO pulse_push_subscriptions (member_id, endpoint, p256dh, auth, created_at)
    VALUES (mp.member_id, req_endpoint, trim(req_p256dh), trim(req_auth), at)
    ON CONFLICT (endpoint) DO UPDATE SET
        member_id = EXCLUDED.member_id,
        p256dh = EXCLUDED.p256dh,
        auth = EXCLUDED.auth,
        created_at = EXCLUDED.created_at;
    DELETE FROM pulse_push_subscriptions
    WHERE member_id = mp.member_id
      AND subscription_id NOT IN (SELECT subscription_id FROM pulse_push_subscriptions WHERE member_id = mp.member_id
                                  ORDER BY created_at DESC, subscription_id DESC LIMIT 5);

    RETURN 'ok';
END
$function$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION pulse_member(bytea,timestamp with time zone) FROM PUBLIC;
REVOKE ALL ON FUNCTION member_player(bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION member_player(bigint) TO ratings_admin;
REVOKE ALL ON FUNCTION pulse_resolve_partners(bigint,text[]) FROM PUBLIC;
REVOKE ALL ON FUNCTION own_pulse_data(bytea,timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION own_pulse_data(bytea,timestamp with time zone) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_clear_preferences(bytea,timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_clear_preferences(bytea,timestamp with time zone) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_delete_push_subscription(bytea,timestamp with time zone,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_delete_push_subscription(bytea,timestamp with time zone,text) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_forget_member(bigint) FROM PUBLIC;
REVOKE ALL ON FUNCTION pulse_join_queue_tiered(bytea,timestamp with time zone,text[],text[],text[],boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_join_queue_tiered(bytea,timestamp with time zone,text[],text[],text[],boolean) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_leave_queue(bytea,timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_leave_queue(bytea,timestamp with time zone) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_mark_ready(bytea,timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_mark_ready(bytea,timestamp with time zone) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_my_preferences(bytea,timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_my_preferences(bytea,timestamp with time zone) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_my_queue(bytea,timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_my_queue(bytea,timestamp with time zone) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_my_teams(bytea,timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_my_teams(bytea,timestamp with time zone) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_propose_team_name(bytea,timestamp with time zone,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_propose_team_name(bytea,timestamp with time zone,text,text) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_public_state(timestamp with time zone) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_public_state(timestamp with time zone) TO ratings_read;
GRANT EXECUTE ON FUNCTION pulse_public_state(timestamp with time zone) TO ratings_admin;
GRANT EXECUTE ON FUNCTION pulse_public_state(timestamp with time zone) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_report_manual_result(bytea,timestamp with time zone,bigint,text,jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_report_manual_result(bytea,timestamp with time zone,bigint,text,jsonb) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_report_pact(bytea,timestamp with time zone,bigint,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_report_pact(bytea,timestamp with time zone,bigint,text,text) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_respond_team_name(bytea,timestamp with time zone,text,boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_respond_team_name(bytea,timestamp with time zone,text,boolean) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_save_preferences_tiered(bytea,timestamp with time zone,text[],text[],text[],boolean,boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_save_preferences_tiered(bytea,timestamp with time zone,text[],text[],text[],boolean,boolean) TO ratings_player;
REVOKE ALL ON FUNCTION pulse_save_push_subscription(bytea,timestamp with time zone,text,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION pulse_save_push_subscription(bytea,timestamp with time zone,text,text,text) TO ratings_player;

-- delete_own_account deletes the account of a session, with its ways in, sessions and emailed links, clears its
-- member's Discord name, email, country and zone, and forgets the member in Pulse. It answers whether there was
-- such a session.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.delete_own_account(session bytea, at timestamp with time zone)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    account bigint;
    member bigint;
BEGIN
    SELECT a.account_id, a.member_id INTO account, member
    FROM player_sessions s JOIN logins l USING (login_id) JOIN accounts a USING (account_id)
    WHERE s.token_hash = session AND s.expires_at > at
    FOR UPDATE OF a;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    UPDATE members SET discord_name = '', email = '', country_code = NULL, zone = 'Unknown' WHERE member_id = member;
    IF member IS NOT NULL THEN
        PERFORM pulse_forget_member(member);
    END IF;
    DELETE FROM email_links WHERE account_id = account
       OR address IN (SELECT subject FROM logins WHERE account_id = account AND provider = 'email');
    DELETE FROM accounts WHERE account_id = account;
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', 'account.delete-own', account::text, CASE WHEN member IS NULL THEN '{}' ELSE jsonb_build_object('member', member) END);
    RETURN true;
END
$function$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_own_account(session bytea, at timestamptz) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO public, pg_temp
    AS $$
DECLARE
    account bigint;
    member bigint;
BEGIN
    SELECT a.account_id, a.member_id INTO account, member
    FROM player_sessions s JOIN logins l USING (login_id) JOIN accounts a USING (account_id)
    WHERE s.token_hash = session AND s.expires_at > at
    FOR UPDATE OF a;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    UPDATE members SET discord_name = '', email = '', country_code = NULL, zone = 'Unknown' WHERE member_id = member;
    DELETE FROM email_links WHERE account_id = account
       OR address IN (SELECT subject FROM logins WHERE account_id = account AND provider = 'email');
    DELETE FROM accounts WHERE account_id = account;
    INSERT INTO admin_audit (at, discord_id, action, target, detail)
    VALUES (at, '', 'account.delete-own', account::text, CASE WHEN member IS NULL THEN '{}' ELSE jsonb_build_object('member', member) END);
    RETURN true;
END
$$;
-- +goose StatementEnd
DROP FUNCTION pulse_slot_phase(timestamp with time zone,timestamp with time zone);
DROP FUNCTION pulse_next_slot_start_for(timestamp with time zone,integer);
DROP FUNCTION pulse_next_slot_start(timestamp with time zone);
DROP FUNCTION pulse_member(bytea,timestamp with time zone);
DROP FUNCTION member_player(bigint);
DROP FUNCTION pulse_resolve_partners(bigint,text[]);
DROP FUNCTION own_pulse_data(bytea,timestamp with time zone);
DROP FUNCTION pulse_clear_preferences(bytea,timestamp with time zone);
DROP FUNCTION pulse_delete_push_subscription(bytea,timestamp with time zone,text);
DROP FUNCTION pulse_forget_member(bigint);
DROP FUNCTION pulse_join_queue_tiered(bytea,timestamp with time zone,text[],text[],text[],boolean);
DROP FUNCTION pulse_leave_queue(bytea,timestamp with time zone);
DROP FUNCTION pulse_mark_ready(bytea,timestamp with time zone);
DROP FUNCTION pulse_my_preferences(bytea,timestamp with time zone);
DROP FUNCTION pulse_my_queue(bytea,timestamp with time zone);
DROP FUNCTION pulse_my_teams(bytea,timestamp with time zone);
DROP FUNCTION pulse_propose_team_name(bytea,timestamp with time zone,text,text);
DROP FUNCTION pulse_public_state(timestamp with time zone);
DROP FUNCTION pulse_report_manual_result(bytea,timestamp with time zone,bigint,text,jsonb);
DROP FUNCTION pulse_report_pact(bytea,timestamp with time zone,bigint,text,text);
DROP FUNCTION pulse_respond_team_name(bytea,timestamp with time zone,text,boolean);
DROP FUNCTION pulse_save_preferences_tiered(bytea,timestamp with time zone,text[],text[],text[],boolean,boolean);
DROP FUNCTION pulse_save_push_subscription(bytea,timestamp with time zone,text,text,text);
DROP TABLE pulse_pact_reports;
DROP TABLE pulse_match_players;
DROP TABLE pulse_matches;
DROP TABLE pulse_queue_entries;
DROP TABLE pulse_slots;
DROP TABLE pulse_seasons;
DROP TABLE pulse_preferences;
DROP TABLE pulse_push_subscriptions;
DROP TABLE pulse_teams;
