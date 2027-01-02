# Secrets in the `ttacommunity` namespace

Every Secret here is created by hand and is never in git. This file lists them
and says how to recreate each one; it never holds a value. Update it in the
same change that adds or removes a Secret.

Pipe values in; never use `--from-literal`, which leaves them in shell history.

| Secret | Keys | Used by | What it is |
|---|---|---|---|
| `ratings-db` | `password` | `ratings-db` | Password of `ratings`, the ratings database's owner |
| `ratings-engine` | `database-url` | `engine`, `sync`, `api`'s `migrate` init container | The engine's connection URL, as `ratings`; the api's init container applies the migrations with it, and the sync with CGE writes with it |
| `ratings-api` | `password`, `database-url` | `api`, `scripts/seed-cluster-db.sh` | The read-only `ratings_api` login |
| `ratings-admin` | `password`, `database-url` | `api`, `movies`, `movie-frames`, `feeds` | The api's admin login `ratings_admin_api`, a member of `ratings_admin` (writes only what admin edits) |
| `ghcr` | `.dockerconfigjson` | `api`, `engine`, `movies`, `movie-frames`, `feeds`, `backup`, `backup-config`, and the dev site's `api-dev`, `engine-dev`, `movies-dev`, `movie-frames-dev`, `feeds-dev` | Pulls the private images from GHCR. A machine account's classic token with `read:packages` only |
| `ratings-dev-engine` | `database-url` | `engine-dev`, `sync-dev`, `api-dev`'s `migrate` init container | The dev engine's connection URL, as `ratings_dev`, owner of `ratings_dev` only; the dev api's init container applies the migrations with it |
| `ratings-dev-api` | `password`, `database-url` | `api-dev`, `scripts/seed-dev-db.sh` | The dev api's read-only `ratings_dev_api` login |
| `ratings-dev-admin` | `password`, `database-url` | `api-dev`, `movies-dev`, `movie-frames-dev`, `feeds-dev` | The dev api's admin login `ratings_dev_admin_api`, a member of `ratings_admin` (writes only what admin edits) |
| `ratings-player` | `password`, `database-url` | `api` | The api's player login `ratings_player_api`, a member of `ratings_player` (sign-ins, sessions, a member's own country and zone) |
| `ratings-dev-player` | `password`, `database-url` | `api-dev` | The dev api's player login `ratings_dev_player_api`, a member of `ratings_player` |
| `discord-signin` | `client-secret` | `api`, `api-dev` | The client secret of the players' Discord application, whose id is `DISCORD_CLIENT_ID` in `api.yaml` (not the Access sign-in Worker's app) |
| `discord-bot` | `token` | `api` | The bot token of the Discord app "TTA Community Hub" (`DISCORD_APP_ID` in `api.yaml`), with which the api registers the bot's slash commands as it starts and the bot makes blitz games' private threads (admin's bot channels). Optional: without it the api registers nothing, and a bot channel's threads fail |
| `discord-roles` | `token` | `api`, `api-dev` | The bot token of the Access sign-in Worker's Discord app (`CLIENT_ID` in `infra/access-oidc/wrangler.jsonc`), with which the api asks Discord what role a person holds in the server `DISCORD_ROLES_SERVER`, and who holds the roles. The bot needs no permission there; its application's Server Members intent is on (its Bot page), or the Admins tab cannot list anyone. The same token is the Worker's secret `DISCORD_TOKEN`, and `api-dev`'s `DISCORD_BOT_TOKEN`: on dev this bot messages players and makes blitz games' private threads (it needs Create Private Threads and Send Messages in Threads in a bot channel) |
| `microsoft-signin` | `client-secret` | `api`, `api-dev` | The client secret of the players' Microsoft app "TTA Community" (Entra tenant "TTA Community", owned by accounts@ttacommunity.org), whose id is `MICROSOFT_CLIENT_ID` in `api.yaml`. **Expires 2028-10-20**: issue the next one before then |
| `google-signin` | `client-secret` | `api`, `api-dev` | The client secret of the players' Google Web client, in the Google Cloud project "TTA Community" (`tta-community`, no organisation, owned by accounts@ttacommunity.org), whose id is `GOOGLE_CLIENT_ID` in `api.yaml`. It does not expire, but **Google deletes a client after 6 months without a sign-in** (restorable for 30 days from the project's deleted credentials) |
| `cge-signin` | `client-id`, `client-secret` | `api`, `sync` | The application CGE registered for production at account.czechgames.com: its client id and secret, with which players sign in with and connect their CGE accounts, and the sync reads CGE's API. Optional for the api: without it both are off, and the site's CGE sign-in button answers 503. The sync's Job does not start without it |
| `cge-signin-dev` | as `cge-signin` | `api-dev`, `sync-dev` | As `cge-signin`, for the dev site: the application CGE registered for dev, with its own id and secret |
| `web-push`, `web-push-dev` | `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` | `api`, `api-dev` | The key pair that signs the site's push notifications (a P-256 pair, base64url), one pair per site. Optional: without it push is off; with one key and not the other the api refuses to start (below, "Push notifications") |
| `email-signin` | `resend-api-key` | `api`, `api-dev` | Resend's API key for the sign-in emails: sending access, restricted to ttacommunity.org |
| `turnstile-signin` | `secret` | `api`, `api-dev` | The secret of the Turnstile widget "ttacommunity email sign-in", whose sitekey is the site's `PUBLIC_TURNSTILE_SITEKEY` (README) |
| `ratings-backup` | `password`, `database-url` | `backup`'s `backup` init container | The backup job's login `ratings_backup_job`, a member of `ratings_backup` (reads the backed-up tables, writes nothing) |
| `backup-r2` | `endpoint`, `access-key-id`, `secret-access-key` | `backup`'s `upload` container (rclone) | The R2 bucket `ttacommunity-backup` (EU jurisdiction): the account's EU S3 endpoint, and an R2 token that can write objects in that bucket only |
| `backup-config-r2` | `endpoint`, `access-key-id`, `secret-access-key` | `backup-config`'s `upload` container (rclone) | The R2 bucket `ttacommunity-config-backup` (EU): the EU endpoint and an R2 token that can write objects in that bucket only. The database backup's token cannot reach this bucket, nor this one its |
| `cloudflare-readonly` | `token` | `backup-config`'s `export` init container | A Cloudflare API token that can only read the settings the configuration backup exports (below, "Backups": its permissions). It can change nothing |
| `cloudflare-analytics` | `token`, `account-id` | `api`, `api-dev` | The site's visit count: a Cloudflare API token that can only read the account's analytics (below, "The visit count"), and the account's id. Optional: without it the api counts no visits |
| `images-r2` | `account-id`, `access-key-id`, `secret-access-key`, `bucket`, `public-url` | `api` | Images (below, "Images"): the account's id, an R2 token that can read and write objects in the bucket `ttacommunity-assets` alone, that bucket's name, and the address it is served at (`https://assets.ttacommunity.org`). Optional: without it images are off; with only some keys the api refuses to start |
| `images-r2-dev` | as `images-r2` | `api-dev` | As `images-r2`, for the dev site: the bucket `ttacommunity-assets-dev` at `https://assets-dev.ttacommunity.org`, with a token for that bucket alone |
| `movies` | `hub-secret`, `youtube-api-key`, `gemini-api-key` | `api`, `movies`, `movie-frames` (not its `frames` container, which holds no secret) | Movies (below, "Movies"): the secret YouTube's hub signs its pushes to the api with (32 bytes or more), a Google Cloud API key limited to the YouTube Data API v3, and a Gemini API key, which Gemini tags new videos with. Optional for the api: without it the hub's callback is off; the `movies` job needs the first two. `gemini-api-key` is optional for both: without it no video is tagged |
| `movies-dev` | `hub-secret`, `youtube-api-key`, `gemini-api-key` | `api-dev`, `movies-dev`, `movie-frames-dev` | As `movies`, for the dev site, with a hub secret of its own |
| `gemini-api` | `api-key` | `api` | A Gemini API key that reads the leaders and wonders in an admin's game screenshot, separate from the `movies` one. Optional: without it, screenshots the api cannot match itself need the key an admin saves on the Account page |
| `gemini-api-dev` | `api-key` | `api-dev` | As `gemini-api`, for the dev site |
| `twitch` | `client-id`, `client-secret`, `eventsub-secret` | `api` | Twitch (below, "Twitch"): the id and secret of the Twitch app, and the secret EventSub signs its pushes to the api with (10 to 100 characters). Optional: without it Twitch is off; with only some keys the api refuses to start |
| `twitch-dev` | `client-id`, `client-secret`, `eventsub-secret` | `api-dev` | As `twitch`, with an EventSub secret of its own; the app may be the same |
| `ttac-api-tunnel` | `credentials.json` | `ttac-api-tunnel` | The `ttac-api` tunnel's credentials (below, "The tunnels") |
| `ttac-api-dev-tunnel` | `credentials.json` | `ttac-api-tunnel-dev` | The `ttac-api-dev` tunnel's credentials (below) |
| `ttacommunity-github-app`, **in `flux-system`** | `githubAppID`, `githubAppInstallationID`, `githubAppPrivateKey` | Flux | Reads this repo as the GitHub App `ttacommunity-flux` (contents and metadata, read only). The cluster's maintainers hold it |

## If one is lost

None needs keeping in a password manager: each is either made new on a
rebuild or reissued by the service it comes from. There is also an encrypted
copy of every Secret here in the R2 bucket `ttacommunity-config-backup`, made
nightly by the `backup-config` CronJob; a holder of the backup key restores
them all at once (README, "The Secrets and Cloudflare's settings are backed
up nightly"). Reissuing is for when that copy is lost.

| Secret | How it comes back |
|---|---|
| `ratings-db`, `ratings-engine` | **New on a rebuild**, before the database's first start (below). On the running database, Postgres keeps the old password whatever the Secret says: set a new one with `ALTER ROLE ratings PASSWORD …` inside the pod, then replace both Secrets |
| `ratings-api`, `ratings-admin`, `ratings-player`, and the `ratings-dev-*` logins | **New on a rebuild**, or at any time: a new password with `ALTER ROLE`, then the Secret (below) |
| `discord-signin` | **Reissued** from Discord's developer portal (Reset Secret) |
| `discord-bot` | **Reissued** from Discord's developer portal (the app's Bot page, Reset Token), then the Secret (below) and a restart of `api` |
| `discord-roles` | **Reissued** from Discord's developer portal (the sign-in Worker's app, Bot page, Reset Token), then the Secret (below), a restart of `api` and `api-dev`, and the Worker's `DISCORD_TOKEN` (`npx wrangler secret put DISCORD_TOKEN` in `infra/access-oidc`). Until the api holds the new token, nobody is let into admin |
| `microsoft-signin` | **Reissued**: a new client secret on the app (entra.microsoft.com, App registrations, Certificates & secrets), then delete the old one |
| `google-signin` | **Reissued**: add a new secret to the client (Google Auth Platform, Clients; Google shows it only once, so store it as below before closing), then disable and delete the old one |
| `cge-signin`, `cge-signin-dev` | **Reissued by CGE**: ask CGE for a new client secret (at once if it may have leaked; the old one stops working), then the Secret (below) and a restart of the api |
| `email-signin` | **Reissued**: a new key in Resend's dashboard (API Keys: sending access, domain ttacommunity.org), then delete the old one |
| `turnstile-signin` | **Reissued**: `cf turnstile widgets rotate-secret <sitekey>`, piped straight into the Secret as below |
| `ttac-api-tunnel`, `ttac-api-dev-tunnel` | **Reissued**: a new tunnel on the Cloudflare account (below, "The tunnels") |
| `web-push`, `web-push-dev` | **New on a rebuild**, but restore the copy if you can: every device registered with the old pair stops getting pushes, and each player has to turn push on again on each device (below, "Push notifications") |
| `ratings-backup` | **New on a rebuild**, or at any time: a new password with `ALTER ROLE`, then the Secret (below, "Backups") |
| `backup-r2`, `backup-config-r2` | **Reissued**: a new R2 token for the bucket, then the Secret (below, "Backups"); delete the old token |
| `cloudflare-readonly` | **Reissued**: a new API token with the permissions below ("Backups"), then the Secret; delete the old token |
| `cloudflare-analytics` | **Reissued**: a new API token with Account Analytics Read alone (below, "The visit count"), then the Secret; delete the old token |
| `twitch`, `twitch-dev` | **Reissued**: a new client secret on the app (dev.twitch.tv, Your Console, Applications, Manage, New Secret) and a new EventSub secret, then the Secret (below, "Twitch"), a restart of the api, and each streamer removed and added again in admin, which subscribes them with the new secret |
| `images-r2`, `images-r2-dev` | **Reissued**: a new R2 token for the bucket (below, "Images"), then the Secret and a restart of the api; delete the old token. The images stay in the bucket |
| `movies`, `movies-dev` | **New at any time**: a new hub secret (below, "Movies"), and the API key reissued in Google Cloud (Credentials, the key, Regenerate key) or kept; then run the `movies` job by hand, which renews every subscription with the new secret. The Gemini key: make a new one in Google AI Studio, put it in the Secret (below, "Movies"), restart the api, then delete the old key there |
| `ghcr`, `ttacommunity-github-app` | **Reissued** by the cluster's maintainers, who issued them |

## Creating them

The ratings database's two Secrets share one password, and must exist before
its first start: Postgres sets the owner's password only when it creates the
database. Changing the Secret later does not change the password.

```sh
ns=(-n ttacommunity)
pw=$(openssl rand -hex 24)
printf %s "$pw" | kubectl "${ns[@]}" create secret generic ratings-db --from-file=password=/dev/stdin
printf 'postgres://ratings:%s@ratings-db:5432/ratings?sslmode=disable' "$pw" |
  kubectl "${ns[@]}" create secret generic ratings-engine --from-file=database-url=/dev/stdin

pw=$(openssl rand -hex 24)
printf 'postgres://ratings_api:%s@ratings-db:5432/ratings?sslmode=disable' "$pw" > /dev/shm/url
printf %s "$pw" | kubectl "${ns[@]}" create secret generic ratings-api \
  --from-file=password=/dev/stdin --from-file=database-url=/dev/shm/url
rm /dev/shm/url
unset pw
```

`scripts/seed-cluster-db.sh` gives `ratings_api` the password in `ratings-api`.

The dev site's (`deploy/dev/`). `scripts/seed-dev-db.sh` then creates both
logins with these passwords, and `ratings_dev` as a copy of `ratings`:

```sh
ns=(-n ttacommunity)
pw=$(openssl rand -hex 24)
printf 'postgres://ratings_dev:%s@ratings-db:5432/ratings_dev?sslmode=disable' "$pw" |
  kubectl "${ns[@]}" create secret generic ratings-dev-engine --from-file=database-url=/dev/stdin

pw=$(openssl rand -hex 24)
printf 'postgres://ratings_dev_api:%s@ratings-db:5432/ratings_dev?sslmode=disable' "$pw" > /dev/shm/url
printf %s "$pw" | kubectl "${ns[@]}" create secret generic ratings-dev-api \
  --from-file=password=/dev/stdin --from-file=database-url=/dev/shm/url
rm /dev/shm/url
unset pw
```

The dev api's admin login. The role `ratings_admin` must exist first (as the
database's superuser: `CREATE ROLE ratings_admin NOLOGIN`); the password goes
in on stdin:

```sh
ns=(-n ttacommunity)
umask 077
pw=$(openssl rand -hex 24); printf %s "$pw" > /dev/shm/pw
printf 'postgres://ratings_dev_admin_api:%s@ratings-db:5432/ratings_dev?sslmode=disable' "$pw" > /dev/shm/url
unset pw
{ cat /dev/shm/pw; echo; cat <<'SQL'; } | kubectl "${ns[@]}" exec -i deploy/ratings-db -- \
  sh -c 'read -r PW; psql -q -v ON_ERROR_STOP=1 -v pw="$PW" -U ratings -d postgres'
DO $$ BEGIN CREATE ROLE ratings_dev_admin_api LOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$;
SELECT format('ALTER ROLE ratings_dev_admin_api PASSWORD %L', :'pw') \gexec
GRANT ratings_admin TO ratings_dev_admin_api;
SQL
kubectl "${ns[@]}" create secret generic ratings-dev-admin \
  --from-file=password=/dev/shm/pw --from-file=database-url=/dev/shm/url
rm /dev/shm/pw /dev/shm/url
```

The api's admin login is made the same way, with `ratings_admin_api` for
`ratings_dev_admin_api`, `ratings` for `ratings_dev` in the URL, and Secret
`ratings-admin`. Only listed logins may connect to `ratings`, so its SQL also
has `GRANT CONNECT ON DATABASE ratings TO ratings_admin_api;`.

### Player sign-in

The player logins are made as the admin ones are. The role `ratings_player`
is per server, and the migration that grants to it can create it only when
the migrating login may create roles, so make it here first. For dev:

```sh
ns=(-n ttacommunity)
umask 077
pw=$(openssl rand -hex 24); printf %s "$pw" > /dev/shm/pw
printf 'postgres://ratings_dev_player_api:%s@ratings-db:5432/ratings_dev?sslmode=disable' "$pw" > /dev/shm/url
unset pw
{ cat /dev/shm/pw; echo; cat <<'SQL'; } | kubectl "${ns[@]}" exec -i deploy/ratings-db -- \
  sh -c 'read -r PW; psql -q -v ON_ERROR_STOP=1 -v pw="$PW" -U ratings -d postgres'
DO $$ BEGIN CREATE ROLE ratings_player NOLOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$;
DO $$ BEGIN CREATE ROLE ratings_dev_player_api LOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$;
SELECT format('ALTER ROLE ratings_dev_player_api PASSWORD %L', :'pw') \gexec
GRANT ratings_player TO ratings_dev_player_api;
SQL
kubectl "${ns[@]}" create secret generic ratings-dev-player \
  --from-file=password=/dev/shm/pw --from-file=database-url=/dev/shm/url
rm /dev/shm/pw /dev/shm/url
```

Production's is the same with `ratings_player_api`, `ratings` for
`ratings_dev` in the URL, Secret `ratings-player`, and
`GRANT CONNECT ON DATABASE ratings TO ratings_player_api;`.

`discord-signin` is the players' application's client secret, from
Discord's developer portal (the application's OAuth2 page, Reset Secret).
Its redirects must include each api's `/v1/auth/discord/callback`:

```sh
read -rsp 'Discord client secret: ' secret; echo
printf %s "$secret" | kubectl -n ttacommunity create secret generic discord-signin --from-file=client-secret=/dev/stdin
unset secret
```

`discord-bot` is the bot token of "TTA Community Hub" (the app's Bot page,
Reset Token). Each api pod registers the commands in
`backend/internal/discordcommands/commands.json` everywhere the app is
installed as it starts, and logs "registered the Discord bot's commands":

```sh
read -rsp 'Discord bot token: ' token; echo
printf %s "$token" | kubectl -n ttacommunity create secret generic discord-bot --from-file=token=/dev/stdin
unset token
kubectl -n ttacommunity rollout restart deployment api
```

`discord-roles` is the bot token of the Access sign-in Worker's Discord app
(its Bot page, Reset Token, with Server Members Intent on; the bot is invited
to the server with no permission). The api refuses to start with
`DISCORD_ROLES_SERVER` set and no token:

```sh
read -rsp 'Roles bot token: ' token; echo
printf %s "$token" | kubectl -n ttacommunity create secret generic discord-roles --from-file=token=/dev/stdin
unset token
kubectl -n ttacommunity rollout restart deployment api api-dev
```

`microsoft-signin` is the players' Microsoft app's client secret (Certificates
& secrets, New client secret, 24 months at most; copy its Value, not its id).
The app takes any work, school or personal account, and its Web redirects
include each api's `/v1/auth/microsoft/callback`:

```sh
read -rsp 'Microsoft client secret: ' secret; echo
printf %s "$secret" | kubectl -n ttacommunity create secret generic microsoft-signin --from-file=client-secret=/dev/stdin
unset secret
```

`google-signin` is the players' Google client's secret (Google Auth Platform,
Clients, the Web client). The project's audience is External and in
production, asking only for `openid`, `email` and `profile`, and the
client's authorised redirect URIs are each api's `/v1/auth/google/callback`:

```sh
read -rsp 'Google client secret: ' secret; echo
printf %s "$secret" | kubectl -n ttacommunity create secret generic google-signin --from-file=client-secret=/dev/stdin
unset secret
```

`cge-signin` is the application CGE registered for production, and
`cge-signin-dev` the one for the dev site: CGE sends each one's client id and
secret. An application's redirect URIs are its api's `/v1/auth/cge/callback`
(the dev one's also list a local api's). Both keys or none; then restart that
api to pick it up. For dev:

```sh
read -rp 'CGE client id: ' id
read -rsp 'CGE client secret: ' secret; echo
kubectl -n ttacommunity create secret generic cge-signin-dev \
  --from-file=client-id=<(printf %s "$id") --from-file=client-secret=<(printf %s "$secret")
unset id secret
kubectl -n ttacommunity rollout restart deployment/api-dev
```

For production the same with `cge-signin` and `deployment/api`.

`email-signin` is a Resend API key with sending access only, restricted to
the domain ttacommunity.org (Resend's dashboard, API Keys):

```sh
read -rsp 'Resend API key: ' key; echo
printf %s "$key" | kubectl -n ttacommunity create secret generic email-signin --from-file=resend-api-key=/dev/stdin
unset key
```

`turnstile-signin` is the Turnstile widget's secret. The widget is made once
with `cf turnstile widgets create`, hostnames ttacommunity.org and
dev.ttacommunity.org; a lost secret is rotated. Pipe the answer's `secret`
straight into the Secret, never to the screen:

```sh
cf turnstile widgets rotate-secret <sitekey> | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d.get("result", d)["secret"], end="")' \
  | kubectl -n ttacommunity create secret generic turnstile-signin --from-file=secret=/dev/stdin --dry-run=client -o yaml | kubectl apply -f -
```

`ghcr` holds a **machine account's classic token with `read:packages` only**
(a personal token would tie the cluster to one person):

```sh
read -rp 'machine account username: ' user
read -rsp 'token: ' token; echo
printf '{"auths":{"ghcr.io":{"auth":"%s"}}}' "$(printf '%s:%s' "$user" "$token" | base64 -w0)" |
  kubectl -n ttacommunity create secret generic ghcr \
    --type=kubernetes.io/dockerconfigjson --from-file=.dockerconfigjson=/dev/stdin
unset token
```

### Backups

The backup job's login is made as the player logins are, with the role
`ratings_backup` (made by its migration when the migrating login may create
roles, so make it here first):

```sh
ns=(-n ttacommunity)
umask 077
pw=$(openssl rand -hex 24); printf %s "$pw" > /dev/shm/pw
printf 'postgres://ratings_backup_job:%s@ratings-db:5432/ratings?sslmode=disable' "$pw" > /dev/shm/url
unset pw
{ cat /dev/shm/pw; echo; cat <<'SQL'; } | kubectl "${ns[@]}" exec -i deploy/ratings-db -- \
  sh -c 'read -r PW; psql -q -v ON_ERROR_STOP=1 -v pw="$PW" -U ratings -d postgres'
DO $$ BEGIN CREATE ROLE ratings_backup NOLOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$;
DO $$ BEGIN CREATE ROLE ratings_backup_job LOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$;
SELECT format('ALTER ROLE ratings_backup_job PASSWORD %L', :'pw') \gexec
GRANT ratings_backup TO ratings_backup_job;
GRANT CONNECT ON DATABASE ratings TO ratings_backup_job;
SQL
kubectl "${ns[@]}" create secret generic ratings-backup \
  --from-file=password=/dev/shm/pw --from-file=database-url=/dev/shm/url
rm /dev/shm/pw /dev/shm/url
```

`backup-r2` holds an R2 token made in the dashboard (R2, Manage API tokens:
Object Read & Write, applied to `ttacommunity-backup` only; `cf` cannot make
account tokens) and the bucket's EU endpoint. In a terminal, with the token's
keys at the prompts:

```sh
ns=(-n ttacommunity)
umask 077
read -rsp 'R2 Access Key ID: ' id; echo; printf %s "$id" > /dev/shm/r2-id
read -rsp 'R2 Secret Access Key: ' sk; echo; printf %s "$sk" > /dev/shm/r2-sk
unset id sk
account=$(cf auth whoami | jq -r '.accounts[0].id')   # run in this repo: its cf profile is the project's account
printf 'https://%s.eu.r2.cloudflarestorage.com' "$account" > /dev/shm/r2-ep
kubectl "${ns[@]}" create secret generic backup-r2 \
  --from-file=endpoint=/dev/shm/r2-ep --from-file=access-key-id=/dev/shm/r2-id --from-file=secret-access-key=/dev/shm/r2-sk
rm /dev/shm/r2-id /dev/shm/r2-sk /dev/shm/r2-ep
```

`backup-config-r2` is made the same way, with a token applied to
`ttacommunity-config-backup` only, and `backup-config-r2` for `backup-r2` in
the last command.

`cloudflare-readonly` holds an account-owned API token (Manage account,
Account API tokens, Create Token, custom; `cf` cannot make one) that the
nightly `backup-config` job reads Cloudflare's settings with. Its
permissions, all Read, and nothing else:

| On | Permissions |
|---|---|
| The whole account | Access: Apps; Access: Policies; Access: Organizations; Access: Identity Providers; Access: Groups; Access: Service Tokens; Turnstile Sites; Email Routing Addresses; Workers Scripts; Workers R2 Storage |
| Zone `ttacommunity.org` only | DNS; Zone; Zone Settings (Email Routing's state); Email Routing Rules; Zone WAF; Cache Settings |

Workers Builds is not exported: its API refuses an account-owned token
whatever its permissions ("Invalid token"), so "Workers CI Read" buys nothing.

An account-owned token is 53 characters, and `/user/tokens/verify` calls it
invalid: check it with a read instead (`GET /zones?name=ttacommunity.org`).
A hand run of the job (`deploy/backup-config.yaml`) names the first read
the token is refused, should one be missing. Run the `read` line on its
own and paste the token at its prompt (pasting the whole block feeds the
next line to the prompt), then the rest:

```sh
umask 077
read -rsp 'Cloudflare API token: ' t; echo; printf %s "$t" > /dev/shm/cf-token; unset t
kubectl -n ttacommunity create secret generic cloudflare-readonly --from-file=token=/dev/shm/cf-token
rm /dev/shm/cf-token
```

### Push notifications

`web-push` (production) and `web-push-dev` hold the key pair that signs push
notifications. Browsers bind each device's registration to the public key, so
a pair is made once and kept: a new pair silently ends every registration made
with the old one. The nightly configuration backup keeps a copy (above, "If one
is lost"). `VAPID_SUBJECT` is unset: push services are told to write to
`EMAIL_SUPPORT`. Make a pair and its Secret, here for production (for dev, name
it `web-push-dev` and restart `api-dev`):

```sh
umask 077; d=$(mktemp -d /dev/shm/push.XXXX)
openssl ecparam -name prime256v1 -genkey -noout -out "$d/key.pem"
b64url() { base64 -w0 | tr '+/' '-_' | tr -d '='; }
openssl ec -in "$d/key.pem" -outform DER 2>/dev/null | head -c 39 | tail -c 32 | b64url > "$d/VAPID_PRIVATE_KEY"
openssl ec -in "$d/key.pem" -pubout -outform DER 2>/dev/null | tail -c 65 | b64url > "$d/VAPID_PUBLIC_KEY"
kubectl -n ttacommunity create secret generic web-push \
  --from-file=VAPID_PUBLIC_KEY="$d/VAPID_PUBLIC_KEY" --from-file=VAPID_PRIVATE_KEY="$d/VAPID_PRIVATE_KEY"
rm -r "$d"
kubectl -n ttacommunity rollout restart deployment api
```

With half a pair the api refuses to start and logs why; with a whole one,
`GET /v1/push-key` answers `"enabled": true`.

### The visit count

`cloudflare-analytics` holds an account-owned API token (Manage account,
Account API tokens, Create Token, custom; `cf` cannot make one) with one
permission, **Account Analytics: Read** on the project's account, and the
account's id. The api asks Cloudflare's GraphQL API for the site's Web
Analytics visits with it every hour. Check the token with a read (an
account-owned token fails `/user/tokens/verify`):
`curl -s https://api.cloudflare.com/client/v4/graphql -H "Authorization: Bearer $t" --data '{"query":"{viewer{accounts(filter:{accountTag:\"<id>\"}){accountTag}}}"}'`
names the account when it can read it. Run the `read` line on its own, then
the rest, in this repo (its `cf` profile is the project's account):

```sh
umask 077
read -rsp 'Cloudflare API token: ' t; echo; printf %s "$t" > /dev/shm/cf-token; unset t
cf auth whoami | jq -r '.accounts[0].id' | tr -d '\n' > /dev/shm/cf-account
kubectl -n ttacommunity create secret generic cloudflare-analytics \
  --from-file=token=/dev/shm/cf-token --from-file=account-id=/dev/shm/cf-account
rm /dev/shm/cf-token /dev/shm/cf-account
kubectl -n ttacommunity rollout restart deployment/api deployment/api-dev
```

### Images

`images-r2` holds what the api needs to keep images in the R2 bucket
`ttacommunity-assets`, served at `https://assets.ttacommunity.org` (an R2
custom domain on the `ttacommunity.org` zone, which the zone's "Only listed
hostnames" WAF rule must list). The token is an **Account API token** made in
the dashboard (R2 object storage, Account Details, API Tokens, Manage, Create
Account API token; `cf` cannot make one) with **Object Read & Write** on that
bucket alone. The dashboard shows its Access Key ID (32 hex characters) and
Secret Access Key (64) once. `images-r2-dev` is the same for the bucket
`ttacommunity-assets-dev` at `https://assets-dev.ttacommunity.org`, with a
token of its own. Run this in this repo (its `cf` profile is the project's
account), with the dev values for `images-r2-dev`:

```sh
umask 077
read -rp 'Access Key ID: ' id; read -rsp 'Secret Access Key: ' secret; echo
# A terminal's paste markers would otherwise end up in the keys.
id=$(printf %s "$id" | sed 's/\x1b\[20[01]~//g' | tr -d '[:space:]')
secret=$(printf %s "$secret" | sed 's/\x1b\[20[01]~//g' | tr -d '[:space:]')
if [[ $id =~ ^[0-9a-f]{32}$ && $secret =~ ^[0-9a-f]{64}$ ]]; then
  printf %s "$id" > /dev/shm/r2-id; printf %s "$secret" > /dev/shm/r2-secret
  cf auth whoami | jq -r '.accounts[0].id' | tr -d '\n' > /dev/shm/r2-account
  printf %s ttacommunity-assets > /dev/shm/r2-bucket
  printf %s https://assets.ttacommunity.org > /dev/shm/r2-url
  kubectl -n ttacommunity create secret generic images-r2 \
    --from-file=account-id=/dev/shm/r2-account --from-file=access-key-id=/dev/shm/r2-id \
    --from-file=secret-access-key=/dev/shm/r2-secret --from-file=bucket=/dev/shm/r2-bucket \
    --from-file=public-url=/dev/shm/r2-url
  rm /dev/shm/r2-*
else
  echo 'not an R2 key pair: nothing created'
fi
unset id secret
kubectl -n ttacommunity rollout restart deployment/api
```

### Movies

`movies` holds the secret YouTube's WebSub hub signs each push with, and the
YouTube Data API key. The key is `ttacommunity-movies` in the Google Cloud
project `tta-community` (APIs & Services, Credentials), with **API
restrictions: YouTube Data API v3** alone and no application restriction (the
api and the job call it from the cluster, whose address can change). Its free
quota is 10,000 units a day; the Movies use a few. The dev site's `movies-dev`
gets a hub secret of its own, so neither api takes the other's pushes; the two
may share the key. Run the `read` line on its own, then the rest; for dev, name
the Secret `movies-dev` and restart `api-dev`:

```sh
umask 077
openssl rand -hex 32 | tr -d '\n' > /dev/shm/hub-secret
read -rsp 'YouTube Data API key: ' k; echo; printf %s "$k" > /dev/shm/youtube-key; unset k
kubectl -n ttacommunity create secret generic movies \
  --from-file=hub-secret=/dev/shm/hub-secret --from-file=youtube-api-key=/dev/shm/youtube-key
rm /dev/shm/hub-secret /dev/shm/youtube-key
kubectl -n ttacommunity rollout restart deployment/api
kubectl -n ttacommunity create job --from=cronjob/movies movies-manual-1
```

A new hub secret takes effect for a channel when the job next subscribes it,
so run the job by hand after replacing one.

`gemini-api-key` is a Gemini API key from Google AI Studio
(https://aistudio.google.com, Get API key), made in a Google Cloud project
of its own **with no billing account**, so it uses only the free tier and
cannot spend. Adding billing to that project makes all of its use paid. On
the free tier Google may use what is sent to improve its products, so the
tagger sends only what a video shows in public (below). The api
sends a new video's title and description to Gemini for its tags, and the
`movies` job does the same for every shown video that has none. The
`movie-frames` job sends frames of a video whose text gives no replay code,
for the players of its game. To add the
key to the Secret that exists, or to replace it (for dev, `movies-dev` and
`api-dev`); run the `read` line on its own, then the rest:

```sh
umask 077
read -rsp 'Gemini API key: ' k; echo; printf %s "$k" > /dev/shm/gemini-key; unset k
jq -n --rawfile k /dev/shm/gemini-key '{stringData: {"gemini-api-key": $k}}' > /dev/shm/movies-patch.json
kubectl -n ttacommunity patch secret movies --type merge --patch-file /dev/shm/movies-patch.json
rm /dev/shm/gemini-key /dev/shm/movies-patch.json
kubectl -n ttacommunity rollout restart deployment/api
```

### Twitch

`twitch` holds the Twitch app's id and secret, and a secret of our own that
EventSub signs each push to `/v1/twitch/eventsub` with. The app is registered
at dev.twitch.tv (Your Console, Applications) by an account with two-factor
sign-in: category Website Integration, client type Confidential, OAuth redirect
`http://localhost` (nothing signs in with it). The dev site's `twitch-dev` may
use the same app: each api subscribes with its own callback and its own
EventSub secret, so neither takes the other's pushes. Run the `read`
lines on their own, then the rest; for dev, name the Secret `twitch-dev` and
restart `api-dev`:

```sh
umask 077
read -rp 'Twitch client id: ' i; printf %s "$i" > /dev/shm/twitch-id; unset i
read -rsp 'Twitch client secret: ' c; echo; printf %s "$c" > /dev/shm/twitch-secret; unset c
openssl rand -hex 32 | tr -d '\n' > /dev/shm/twitch-eventsub
kubectl -n ttacommunity create secret generic twitch --from-file=client-id=/dev/shm/twitch-id \
  --from-file=client-secret=/dev/shm/twitch-secret --from-file=eventsub-secret=/dev/shm/twitch-eventsub
rm /dev/shm/twitch-id /dev/shm/twitch-secret /dev/shm/twitch-eventsub
kubectl -n ttacommunity rollout restart deployment/api
```

The api logs "Twitch's EventSub callback is on" when it starts with them.

### The tunnels

`ttac-api-tunnel` and `ttac-api-dev-tunnel` hold the credentials of the
tunnels `ttac-api` and `ttac-api-dev`. They were made through Cloudflare's
API: locally managed (`config_src: local`, so their routes come from
`base/cloudflare-tunnel.yaml` and, for dev, `dev/patches.yaml`), each with a random 32-byte secret. The Secret holds
`{"AccountTag", "TunnelSecret", "TunnelID"}`, the shape `cloudflared tunnel
create` writes. To recreate one:

1. Create a new tunnel the same way, with an account API token that has
   **Cloudflare One Connector: cloudflared** (Edit)
   ([Cloudflare's guide](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/get-started/create-remote-tunnel-api/))
2. Create the Secret from that JSON on stdin, as above
3. Put the new tunnel id in `base/cloudflare-tunnel.yaml` (dev's: `dev/patches.yaml`), and point the DNS
   records at it once its hostnames exist
