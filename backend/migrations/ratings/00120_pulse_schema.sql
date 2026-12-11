-- TTA Pulse: seasons, half-hour matchmaking slots, preference-ordered queue
-- entries, CGE-launched matches with per-seat results/rulings, and pact reports.
-- +goose Up
CREATE TABLE pulse_seasons (
    season_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9][a-z0-9_-]{0,63}$'),
    name text NOT NULL CHECK (length(trim(name)) > 0),
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    speed text NOT NULL DEFAULT 'superBlitz' CHECK (speed IN (
        'superBlitz', 'liveBlitz', 'liveStandard', 'liveRelaxed',
        'asyncFaster', 'asyncMedium', 'asyncStandard', 'asyncLong', 'unlimited'
    )),
    card_set text NOT NULL DEFAULT 'mix' CHECK (card_set IN ('original', 'rebalanced', 'expansion', 'mix')),
    rules text NOT NULL DEFAULT 'digital' CHECK (rules IN ('digital', 'boardgame')),
    custom_reserve_seconds integer CHECK (custom_reserve_seconds IS NULL OR custom_reserve_seconds BETWEEN 60 AND 31536000),
    seating_2v2 text NOT NULL DEFAULT 'random' CHECK (seating_2v2 IN ('random', 'abab', 'abba')),
    rating_model text NOT NULL DEFAULT 'glicko2' CHECK (rating_model IN ('glicko2', 'elo', 'openskill')),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);

CREATE TABLE pulse_slots (
    slot_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    season_id bigint NOT NULL REFERENCES pulse_seasons ON DELETE CASCADE,
    starts_at timestamptz NOT NULL UNIQUE,
    state text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'ready_check', 'launching', 'launched', 'skipped')),
    launched_at timestamptz
);
CREATE INDEX pulse_slots_season_starts_idx ON pulse_slots (season_id, starts_at DESC);

CREATE TABLE pulse_queue_entries (
    slot_id bigint NOT NULL REFERENCES pulse_slots ON DELETE CASCADE,
    player_id bigint NOT NULL REFERENCES players ON DELETE CASCADE,
    cge_login text NOT NULL CHECK (length(trim(cge_login)) > 0),
    modes text[] NOT NULL CHECK (
        cardinality(modes) >= 1
        AND modes <@ ARRAY['1v1', '3p', '4p', '2v2_fixed', '2v2_random']
    ),
    partner_player_id bigint REFERENCES players ON DELETE SET NULL,
    ready_at timestamptz,
    joined_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (slot_id, player_id),
    CHECK (partner_player_id IS NULL OR partner_player_id <> player_id),
    CHECK (('2v2_fixed' = ANY(modes)) = (partner_player_id IS NOT NULL))
);

CREATE TABLE pulse_matches (
    match_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    season_id bigint NOT NULL REFERENCES pulse_seasons ON DELETE RESTRICT,
    slot_id bigint NOT NULL REFERENCES pulse_slots ON DELETE RESTRICT,
    mode text NOT NULL CHECK (mode IN ('1v1', '3p', '4p', '2v2')),
    reference text NOT NULL UNIQUE CHECK (reference ~ '^[A-Za-z0-9._:-]{1,64}$'),
    cge_game_code text UNIQUE CHECK (cge_game_code IS NULL OR cge_game_code ~ '^[A-Z0-9]{4,16}$'),
    game_name text NOT NULL CHECK (length(trim(game_name)) > 0 AND length(game_name) <= 45),
    state text NOT NULL DEFAULT 'prepared' CHECK (state IN ('prepared', 'running', 'finished', 'cancelled', 'failed')),
    created_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    finished_at timestamptz,
    ruling_forfeit_team smallint CHECK (ruling_forfeit_team IS NULL OR ruling_forfeit_team IN (1, 2)),
    ruling_forfeit_player_id bigint REFERENCES players ON DELETE RESTRICT,
    ruling_note text NOT NULL DEFAULT '',
    ruled_at timestamptz,
    CHECK (ruling_forfeit_team IS NULL OR mode = '2v2'),
    CHECK ((ruled_at IS NULL) = (ruling_forfeit_team IS NULL AND ruling_forfeit_player_id IS NULL))
);
CREATE INDEX pulse_matches_season_created_idx ON pulse_matches (season_id, created_at DESC);
CREATE INDEX pulse_matches_active_idx ON pulse_matches (state) WHERE state IN ('prepared', 'running');

CREATE TABLE pulse_match_players (
    match_id bigint NOT NULL REFERENCES pulse_matches ON DELETE CASCADE,
    seat smallint NOT NULL CHECK (seat BETWEEN 1 AND 4),
    player_id bigint NOT NULL REFERENCES players ON DELETE RESTRICT,
    cge_login text NOT NULL CHECK (length(trim(cge_login)) > 0),
    team smallint CHECK (team IS NULL OR team IN (1, 2)),
    is_fixed_pair boolean NOT NULL DEFAULT false,
    result text CHECK (result IS NULL OR result IN ('finished', 'resigned', 'timed_out')),
    standing smallint CHECK (standing IS NULL OR standing BETWEEN 1 AND 4),
    score integer,
    PRIMARY KEY (match_id, seat),
    UNIQUE (match_id, player_id),
    CHECK (NOT is_fixed_pair OR team IS NOT NULL)
);
CREATE INDEX pulse_match_players_player_idx ON pulse_match_players (player_id);

CREATE TABLE pulse_pact_reports (
    report_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    match_id bigint NOT NULL REFERENCES pulse_matches ON DELETE CASCADE,
    reporter_player_id bigint NOT NULL REFERENCES players ON DELETE RESTRICT,
    accused_player_id bigint REFERENCES players ON DELETE RESTRICT,
    note text NOT NULL DEFAULT '',
    screenshot_key text NOT NULL DEFAULT '',
    state text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'upheld', 'dismissed')),
    created_at timestamptz NOT NULL DEFAULT now(),
    resolved_at timestamptz,
    resolved_note text NOT NULL DEFAULT ''
);
CREATE INDEX pulse_pact_reports_open_idx ON pulse_pact_reports (state) WHERE state = 'open';

GRANT SELECT ON pulse_seasons, pulse_slots, pulse_matches, pulse_match_players TO ratings_read, ratings_backup;
REVOKE SELECT ON pulse_queue_entries, pulse_pact_reports FROM ratings_read;
GRANT SELECT ON pulse_queue_entries, pulse_pact_reports TO ratings_backup;
GRANT SELECT, INSERT, UPDATE, DELETE ON
    pulse_seasons, pulse_slots, pulse_queue_entries, pulse_matches, pulse_match_players, pulse_pact_reports
    TO ratings_admin;

-- +goose Down
DROP TABLE pulse_pact_reports;
DROP TABLE pulse_match_players;
DROP TABLE pulse_matches;
DROP TABLE pulse_queue_entries;
DROP TABLE pulse_slots;
DROP TABLE pulse_seasons;
