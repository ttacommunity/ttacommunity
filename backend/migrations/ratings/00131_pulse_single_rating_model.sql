-- Pulse uses Glicko-2 (GlickoD) exclusively; remove unused elo and openskill choices (#561).
-- +goose Up
UPDATE pulse_seasons SET rating_model = 'glicko2' WHERE rating_model <> 'glicko2';

ALTER TABLE pulse_seasons
    DROP CONSTRAINT pulse_seasons_rating_model_check,
    ADD CONSTRAINT pulse_seasons_rating_model_check CHECK (rating_model = 'glicko2');

-- +goose Down
ALTER TABLE pulse_seasons
    DROP CONSTRAINT pulse_seasons_rating_model_check,
    ADD CONSTRAINT pulse_seasons_rating_model_check CHECK (rating_model = ANY (ARRAY['glicko2'::text, 'elo'::text, 'openskill'::text]));
