-- Turn a fresh copy of production's database into the dev site's. scripts/seed-dev-db.sh runs it, having filled
-- dev_cge_ids (cge_id, player_id, name, deleted_at) with the ids the old dev database held; this drops that table.
BEGIN;

-- CGE gives each application its own id for a player. Dev's are kept for the players both databases number and
-- name alike; its sync learns the others again by their names. An account either knows was deleted stays so.
CREATE TEMP TABLE same_player ON COMMIT DROP AS
SELECT d.cge_id, d.player_id, coalesce(d.deleted_at, (SELECT min(deleted_at) FROM cge_ids c WHERE c.player_id = d.player_id)) AS deleted_at
FROM dev_cge_ids d JOIN players p ON p.player_id = d.player_id AND lower(p.name) = lower(d.name);

-- A CGE sign-in becomes dev's where production and dev each hold one id for the player.
CREATE TEMP TABLE translated ON COMMIT DROP AS
SELECT min(c.cge_id) AS production, min(s.cge_id) AS dev
FROM cge_ids c JOIN same_player s USING (player_id) GROUP BY player_id HAVING count(*) = 1;
UPDATE logins l SET subject = t.dev FROM translated t WHERE l.provider = 'cge' AND l.subject = t.production;

-- Any other names nobody on dev: it goes, and an account it was the only way into, so the player can sign in anew.
CREATE TEMP TABLE locked_out ON COMMIT DROP AS
SELECT account_id FROM logins GROUP BY account_id
HAVING bool_and(provider = 'cge' AND subject NOT IN (SELECT dev FROM translated));
DELETE FROM logins WHERE provider = 'cge' AND subject NOT IN (SELECT dev FROM translated);
DELETE FROM accounts WHERE account_id IN (SELECT account_id FROM locked_out);

-- Production's id for a deleted CGE account stays when dev has none, as it hides the player.
DELETE FROM cge_ids WHERE deleted_at IS NULL OR player_id IN (SELECT player_id FROM same_player);
INSERT INTO cge_ids (cge_id, player_id, batch_id, deleted_at)
SELECT cge_id, player_id, (SELECT max(batch_id) FROM import_batches), deleted_at FROM same_player;

-- Sign-ups are read again under dev's ids.
DELETE FROM cge_sign_up_tournaments;

-- Dev holds CGE keys that make real games: nothing waits for one, and no game of production's is followed.
DELETE FROM pulse_queue_entries;
DELETE FROM pulse_slot_ready_pool;
DELETE FROM pulse_matches WHERE state IN ('prepared', 'running');
DELETE FROM blitz_cge_games WHERE state NOT IN ('finished', 'failed');

-- Production's players are signed in, notified and emailed by production alone.
DELETE FROM push_subscriptions;
DELETE FROM player_sessions;
DELETE FROM email_links;

-- Its webhooks post to real channels, its bot channels make threads in its server (their threads go with them),
-- and its Twitch streamers are subscribed by its Twitch app: dev's admin adds its own.
DELETE FROM notification_outbox;
DELETE FROM notification_endpoints;
DELETE FROM feeds WHERE kind = 'twitch';

SELECT 'CGE ids kept from dev: ' || (SELECT count(*) FROM same_player) || ' of ' || (SELECT count(*) FROM dev_cge_ids)
UNION ALL SELECT 'CGE sign-ins: ' || (SELECT count(*) FROM logins WHERE provider = 'cge')
UNION ALL SELECT 'accounts removed, with only a CGE sign-in dev does not know: ' || (SELECT count(*) FROM locked_out);
DROP TABLE dev_cge_ids;
COMMIT;
