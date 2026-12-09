-- Whether a tournament or group has a card on Every Tournament: off by default, on for those whose card admin has
-- written by now. And each run's players of each series, so a group counts its players once across its tournaments;
-- runs already held are counted here, from today's games.
-- +goose Up
ALTER TABLE series ADD COLUMN card_shown boolean NOT NULL DEFAULT false;
UPDATE series SET card_shown = true WHERE slug IN (SELECT tournament FROM tournament_cards);
GRANT UPDATE (card_shown) ON series TO ratings_admin;

CREATE TABLE catalogue_players (
    run_id bigint NOT NULL REFERENCES rating_runs ON DELETE CASCADE,
    series_id bigint NOT NULL,
    player_id bigint NOT NULL,
    PRIMARY KEY (run_id, series_id, player_id)
) PARTITION BY LIST (run_id);
GRANT SELECT ON catalogue_players TO ratings_read, ratings_admin;

-- +goose StatementBegin
DO $$
DECLARE
    r bigint;
BEGIN
    FOR r IN SELECT run_id FROM rating_runs LOOP
        EXECUTE format('CREATE TABLE %I PARTITION OF catalogue_players FOR VALUES IN (%s)', 'catalogue_players_run' || r, r);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION derive_catalogue_spans(id bigint) RETURNS void LANGUAGE sql AS $$
    INSERT INTO catalogue_spans (run_id, series_id, tournament_id, stage_id, games, players, first_game, last_game)
    SELECT id, s.series_id, s.tournament_id, st.stage_id,
           count(DISTINCT g.game_id), count(DISTINCT p.player_id), min(g.date), max(g.date)
    FROM games g
    JOIN seats p USING (game_id)
    JOIN groups gr USING (group_id)
    JOIN stages st USING (stage_id)
    JOIN tournaments s USING (tournament_id)
    WHERE g.state = 'played'
    GROUP BY GROUPING SETS ((s.series_id), (s.series_id, s.tournament_id), (s.series_id, s.tournament_id, st.stage_id));
    INSERT INTO catalogue_players (run_id, series_id, player_id)
    SELECT DISTINCT id, s.series_id, p.player_id
    FROM games g
    JOIN seats p USING (game_id)
    JOIN groups gr USING (group_id)
    JOIN stages st USING (stage_id)
    JOIN tournaments s USING (tournament_id)
    WHERE g.state = 'played';
$$;
-- +goose StatementEnd

INSERT INTO catalogue_players (run_id, series_id, player_id)
SELECT DISTINCT r.run_id, s.series_id, p.player_id
FROM (SELECT DISTINCT run_id FROM catalogue_spans) r
CROSS JOIN games g
JOIN seats p USING (game_id)
JOIN groups gr USING (group_id)
JOIN stages st USING (stage_id)
JOIN tournaments s USING (tournament_id)
WHERE g.state = 'played';

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION derive_catalogue_spans(id bigint) RETURNS void LANGUAGE sql AS $$
    INSERT INTO catalogue_spans (run_id, series_id, tournament_id, stage_id, games, players, first_game, last_game)
    SELECT id, s.series_id, s.tournament_id, st.stage_id,
           count(DISTINCT g.game_id), count(DISTINCT p.player_id), min(g.date), max(g.date)
    FROM games g
    JOIN seats p USING (game_id)
    JOIN groups gr USING (group_id)
    JOIN stages st USING (stage_id)
    JOIN tournaments s USING (tournament_id)
    WHERE g.state = 'played'
    GROUP BY GROUPING SETS ((s.series_id), (s.series_id, s.tournament_id), (s.series_id, s.tournament_id, st.stage_id))
$$;
-- +goose StatementEnd
DROP TABLE catalogue_players;
ALTER TABLE series DROP COLUMN card_shown;
