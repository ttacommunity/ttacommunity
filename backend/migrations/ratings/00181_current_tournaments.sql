-- +goose Up
-- How many players a stage takes, as CGE last gave it with its players: null for no limit, and until it is read.
ALTER TABLE cge_sign_up_stages ADD COLUMN places integer CHECK (places > 0);

-- The tournaments taking players count as changed since they were read, so the next read brings their places.
UPDATE cge_sign_up_tournaments SET read_at = 'epoch' WHERE cge_state IN ('preparing', 'ready');

-- The site shows them.
GRANT SELECT ON cge_sign_up_tournaments, cge_sign_up_stages, cge_sign_ups TO ratings_read;

-- +goose Down
REVOKE SELECT ON cge_sign_up_tournaments, cge_sign_up_stages, cge_sign_ups FROM ratings_read;
ALTER TABLE cge_sign_up_stages DROP COLUMN places;
