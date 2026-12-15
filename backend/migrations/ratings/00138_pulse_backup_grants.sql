-- Grant ratings_backup SELECT on pulse_push_subscriptions so nightly backups succeed.
-- +goose Up
GRANT SELECT ON TABLE pulse_push_subscriptions TO ratings_backup;

-- +goose Down
REVOKE SELECT ON TABLE pulse_push_subscriptions FROM ratings_backup;
