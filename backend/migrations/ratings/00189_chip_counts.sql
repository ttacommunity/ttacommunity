-- Chip counts: a tournament played for chips, such as the Poker Cup, as each run works it out from its games. One row
-- for each player seated in a stage. chips is their total, what they have in play included, and null where a table's
-- stake could not be read; cashback is what waits to be paid. in_play is their buy-in and pot their table's, both null
-- once their game is over. out says why they are not in the next stage, null for a player still in; finished is
-- whether the stage is over. place is within the stage, shared when level, those who timed out last.
-- +goose Up
CREATE TABLE chip_counts (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    tournament_id bigint NOT NULL,
    stage_id bigint NOT NULL,
    player_id bigint NOT NULL,
    place integer CHECK (place > 0),
    chips double precision,
    cashback double precision NOT NULL CHECK (cashback >= 0),
    in_play integer CHECK (in_play > 0),
    pot integer CHECK (pot >= in_play),
    out text CHECK (out IN ('timed_out', 'too_few_chips', 'not_seated')),
    finished boolean NOT NULL,
    CHECK ((place IS NULL) = (chips IS NULL)),
    CHECK ((in_play IS NULL) = (pot IS NULL)),
    PRIMARY KEY (run_id, stage_id, player_id)
) PARTITION BY LIST (run_id);
GRANT SELECT ON chip_counts TO ratings_read, ratings_admin;

-- +goose StatementBegin
DO $$
DECLARE
    r bigint;
BEGIN
    FOR r IN SELECT run_id FROM rating_runs LOOP
        EXECUTE format('CREATE TABLE %I PARTITION OF chip_counts FOR VALUES IN (%s)', 'chip_counts_run' || r, r);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE chip_counts;
