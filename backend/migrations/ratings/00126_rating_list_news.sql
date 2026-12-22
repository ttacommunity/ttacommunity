-- +goose Up
-- News of a month's rating list when it is first published (ratings_list), for the webhooks that take it.
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'link_request', 'blitz_report', 'blitz_flag', 'feed_failing', 'ratings_run',
            'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);
ALTER TABLE notification_outbox
    DROP CONSTRAINT notification_outbox_kind_check,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'link_request', 'blitz_report', 'blitz_flag',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'ratings_list', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups',
        'blitz_thread', 'blitz_deadline', 'blitz_replaced')),
    DROP CONSTRAINT notification_outbox_run_check,
    ADD CONSTRAINT notification_outbox_run_check CHECK (kind IN ('ratings_run', 'ratings_top10', 'ratings_list')
        OR (published_run_id IS NULL AND before_run_id IS NULL));

-- +goose Down
DELETE FROM notification_outbox WHERE kind = 'ratings_list';
ALTER TABLE notification_outbox
    DROP CONSTRAINT notification_outbox_run_check,
    ADD CONSTRAINT notification_outbox_run_check CHECK (kind IN ('ratings_run', 'ratings_top10')
        OR (published_run_id IS NULL AND before_run_id IS NULL));
UPDATE notification_endpoints SET events = array_remove(events, 'ratings_list') WHERE 'ratings_list' = ANY(events);
ALTER TABLE notification_outbox
    DROP CONSTRAINT notification_outbox_kind_check,
    ADD CONSTRAINT notification_outbox_kind_check CHECK (kind IN ('sign_up', 'link_request', 'blitz_report', 'blitz_flag',
        'feed_failed', 'feed_recovered', 'twitch_live', 'twitch_ended', 'rss_item', 'youtube_live', 'youtube_ended',
        'ratings_run', 'ratings_top10', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups', 'blitz_thread',
        'blitz_deadline', 'blitz_replaced'));
ALTER TABLE notification_endpoints
    DROP CONSTRAINT notification_endpoints_events_check,
    ADD CONSTRAINT notification_endpoints_events_check CHECK (CASE kind
        WHEN 'webhook' THEN events <@ ARRAY['sign_up', 'link_request', 'blitz_report', 'blitz_flag', 'feed_failing', 'ratings_run',
            'ratings_top10', 'blitz_round', 'blitz_finished', 'blitz_reminder', 'blitz_sign_ups']
        ELSE events <@ ARRAY['blitz_threads', 'blitz_reminder'] END);
