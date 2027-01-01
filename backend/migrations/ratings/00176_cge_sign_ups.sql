-- +goose Up
-- The stages of CGE's tournaments and their players, as CGE's API last gave them. Each read of a stage's
-- players replaces those held; a stage whose players were never read holds none.

-- A tournament of CGE's whose stages were listed, with its name and CGE's state for it then, and when.
CREATE TABLE cge_sign_up_tournaments (
    cge_tournament integer PRIMARY KEY CHECK (cge_tournament > 0),
    name text NOT NULL CHECK (name <> ''),
    cge_state text NOT NULL CHECK (cge_state IN ('preparing', 'ready', 'running', 'between_stages', 'finished')),
    read_at timestamptz NOT NULL
);

-- A stage CGE listed, with its state then, and when its players were read: null when they never were.
CREATE TABLE cge_sign_up_stages (
    cge_tournament integer NOT NULL REFERENCES cge_sign_up_tournaments ON DELETE CASCADE,
    stage_number integer NOT NULL CHECK (stage_number > 0),
    cge_state text NOT NULL CHECK (cge_state IN ('planned', 'preparing', 'running', 'finished')),
    players_read_at timestamptz,
    PRIMARY KEY (cge_tournament, stage_number)
);

-- A stage's player: CGE's id and login for them (the login empty for a deleted account), where they stand and
-- since when. place is CGE's order, which is the order waiting players get a free slot in.
CREATE TABLE cge_sign_ups (
    cge_tournament integer NOT NULL,
    stage_number integer NOT NULL,
    place integer NOT NULL CHECK (place > 0),
    cge_id text NOT NULL CHECK (cge_id <> ''),
    login text NOT NULL,
    status text NOT NULL CHECK (status IN ('invited', 'requested', 'joined', 'waiting', 'declined', 'blocked', 'not_participating')),
    changed_at timestamptz NOT NULL,
    PRIMARY KEY (cge_tournament, stage_number, cge_id),
    UNIQUE (cge_tournament, stage_number, place),
    FOREIGN KEY (cge_tournament, stage_number) REFERENCES cge_sign_up_stages ON DELETE CASCADE
);
GRANT SELECT ON cge_sign_up_tournaments, cge_sign_up_stages, cge_sign_ups TO ratings_admin, ratings_backup;

-- +goose Down
DROP TABLE cge_sign_ups;
DROP TABLE cge_sign_up_stages;
DROP TABLE cge_sign_up_tournaments;
