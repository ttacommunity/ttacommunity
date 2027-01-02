# ttacommunity

A community platform for **Through the Ages**, with three sites on one backend:

- **Ratings**: community Glicko ratings, with a public API. The rating math is
  DANeo's rating engine
- **Tournaments** (planned): players in official tournament matches agree a
  start time, get reminders, and have the game started for them
- **Blitz tournaments** (being built): organisers run a Swiss-and-knockout
  blitz tournament from admin, and the site shows who is in, the weekly
  pairings, results and standings
- **TTA Pulse** (planned): a blitz queue that pairs players near their level

The ratings site, its public API and the admin site are built, and blitz
tournaments' entrants with them; Tournaments and Pulse are not yet. How the
pieces fit, and the database schema:
[`docs/architecture.md`](docs/architecture.md). Rules for contributors and
coding agents: [`AGENTS.md`](AGENTS.md).

## Layout

| Directory | What | Language |
|---|---|---|
| `backend/` | `cmd/api` (the JSON API), `cmd/load` (the data load job), `cmd/discord-commands` (registers the Discord bot's slash commands), `internal/`, `migrations/`, and `api/openapi.yaml` (the API contract) | Go |
| `engine/` | The rating engine, run as a job | Python (uv) |
| `web/` | `site` (public), `admin`, and `shared` (theme, components, generated API types) | Astro, React, TypeScript (pnpm) |
| `infra/access-oidc/` | The Worker that signs admins in to Cloudflare Access with Discord | JavaScript |
| `deploy/` | What the home cluster runs (Flux applies it from `main`) | Kubernetes YAML |
| `scripts/` | Install, run, test and CI entry points; `.ps1` twins for Windows | Bash, PowerShell |
| `checks/` | Repo checks: secrets, digests, comment density, no raw HTML | Bash |
| `docs/` | Architecture | Markdown |

## Develop

### 1. Get the code and the data

The code is here; the data never is (it lives in a private repository the
maintainers share). Clone both side by side:

```bash
git clone git@github.com:ttacommunity/ttacommunity.git
git clone git@github.com:ttacommunity/ttac-ratings-data.git
```

On Windows over HTTPS, sign in to GitHub once when Git Credential Manager
asks, or use `git@github.com:` URLs with an SSH key.

### 2. Install the tools

Every tool version is pinned in [`mise.toml`](mise.toml) (Go, Node, uv, which
fetches Python 3.12 itself, and CI's linters), and pnpm's in
`web/package.json`, used through Node's corepack. CI installs the same.

**Linux and macOS:** install [mise](https://mise.jdx.dev), then `mise
install`. Postgres runs in a container: Docker, or Podman with a compose
provider (turn on its socket once: `systemctl --user enable --now
podman.socket`).

**Windows** (no Docker; Windows PowerShell 5.1 or PowerShell 7). Allow local
scripts once, then install:

```powershell
Set-ExecutionPolicy -Scope CurrentUser RemoteSigned
scripts\install.ps1
```

`install.ps1` installs mise with winget, then Go, Node and uv, and
PostgreSQL 18 on port 55432, for your user only: no admin rights, unpacked
to `%LOCALAPPDATA%\ttacommunity`, and started by the scripts when they need
it (`pg_ctl stop` stops it). It asks once for a password for the local
`postgres` superuser, which only it uses. With `-Service` it installs
PostgreSQL as a Windows service instead (asks for admin). It is safe to run
again. `. scripts\env.ps1` loads `.env` into a PowerShell session for
running anything by hand.

Either way, turn on the git hooks, which refuse a commit or push that looks
like it holds a credential (`install.ps1` does this for you):

```bash
git config core.hooksPath .githooks
```

The first run of any script creates `.env` from `.env.example`. Its values
are for local use only. The dev scripts warn when `.env` lacks a setting
added to `.env.example` since; copy that line across.

### 3. Load the data and compute ratings

Restore the newest baseline from the data repository into the empty local
database, then compute a rating run and publish it locally:

```bash
scripts/ratings-db.sh --native ../ttac-ratings-data/baseline
cd engine && set -a && . ../.env && set +a
uv run python -m tta_ratings_engine.run --make-current
```

```powershell
scripts\ratings-db.ps1 ..\ttac-ratings-data\baseline
. scripts\env.ps1; cd engine
uv run python -m tta_ratings_engine.run --make-current
```

A full run takes a few minutes. `--formats 2` rates two-player games only,
for a quicker look. More in [Load ratings data](#load-ratings-data) and
[Compute ratings](#compute-ratings).

### 4. Run it

```bash
scripts/dev.sh --native    # api, site and admin here; Postgres in a container
scripts/dev.sh             # or everything in containers, the engine once too
scripts/dev.sh down        # stop the containers (data volumes are kept)
```

```powershell
scripts\dev.ps1            # api, site and admin; Ctrl-C stops them
```

The site is at http://127.0.0.1:4321, admin at http://127.0.0.1:4322 and
the API at http://127.0.0.1:8080/healthz. Locally, `ADMIN_DEV_USER` in `.env`
stands in for Cloudflare Access: a request with no Access token is that
admin, and the token `dev-<id>` is admin `<id>` (to try another role). Add
that admin once, `go run ./cmd/load add-admin -name "Local admin" -role
admin 100000000000000001`. The api refuses `ADMIN_DEV_USER` unless
`ADMIN_ORIGIN` and `API_ADDR` are `127.0.0.1` and it runs outside
Kubernetes, so it can never open a deployed admin. `DISCORD_DEV_USER` does
the same for players' sign-in: "Sign in with Discord" signs you in at once
as that invented Discord account, with no Discord app. The api refuses it
on the same terms, and when a Discord app is set.

### 5. Test it

```bash
scripts/test.sh    # the tests of the areas your branch touches: Go, the engine, web, on the local dev Postgres (else a throwaway one)
scripts/ci.sh      # what CI runs for your branch, its areas at once (--all: every area; --serial: one at a time)
```

```powershell
scripts\test.ps1   # the same tests, against the local Postgres
scripts\ci.ps1     # what CI runs, all but the few it lists (-All, -Serial)
```

CI runs `scripts/ci.sh` unchanged, one job per area, so a green run here
means a green pipeline. Like CI, the scripts leave out an area (go, engine,
web) your branch does not touch. Each script ends by listing what it did
not cover.
The `windows` workflow runs `install.ps1` and `ci.ps1` on GitHub's Windows
runner when started by hand.

With Windows 11's **Smart App Control** on, Go's tests fail at random with
"An Application Control policy has blocked this file": Windows refuses the
unsigned test programs `go test` builds, and offers no exception for them.
Turn Smart App Control off while developing (Windows Security → App &
browser control → Smart App Control; on a Windows 11 with the April 2026
updates it can be turned back on there), or rely on CI for the Go tests.

### 6. Make a change

Read [`AGENTS.md`](AGENTS.md) first: how we test, comment, commit and open
pull requests. Then, by kind of change:

- **The API**: change `backend/api/openapi.yaml` first, then the handler
  in `backend/internal/httpapi`. Regenerate both sides and commit them:
  `cd backend && go generate ./internal/httpapi` and `corepack pnpm
  --filter @ttac/shared gen:api` (in `web/`). A test fails while a route and
  the spec disagree
- **The database**: add the next numbered file to
  `backend/migrations/ratings/` (goose, plain SQL, with its `-- +goose
  Down`), after `00001_schema.sql`, the whole schema at its start. Never
  edit one that has reached `main`. Apply it locally with `go
  run ./cmd/load migrate`. The export and import must stay equal: a new
  table the data needs goes into the export too, and the data repository
  then needs a new baseline. The schema at a glance:
  [`docs/architecture.md#the-ratings-database`](docs/architecture.md#the-ratings-database)
- **The engine**: `engine/`; don't change the rating math itself
  (`engine.py`, `solver.py`) to make something else easier. `uv run pytest`,
  `uv run ruff check .`, `uv run ruff format .`
- **A page**: `web/site/src/pages/`; text pages are MDX in
  `web/site/src/content/`. Keep components thin: decisions go in a tested
  `lib/` function
- **The api, engine or frames image**: once the code is final, add the `images`
  label to the pull request and pin the digests it prints in `deploy/kustomization.yaml` and
  `deploy/dev/kustomization.yaml` (see
  [Shipping a change](#shipping-a-change-to-the-api-or-the-engine))

Branch from `main` and open a pull request to `main`. Merging needs a
maintainer.

### Show a local build to someone: Cloudflare quick tunnels

To check the site on a phone, or show it to someone, before it is merged:
serve a production build locally and put it and the API behind
`cloudflared` quick tunnels. Quick tunnels need no Cloudflare account, and
**their URLs are public until you stop them**.

1. Stop `scripts/dev.sh`, then run the API against your local ratings
   database **with every dev sign-in off**. `.env`'s `ADMIN_DEV_USER` and
   the other `*_DEV_*` settings sign in anyone who reaches the API, and
   behind a tunnel that is anyone with its URL. Without them, player
   sign-in needs a Discord client, so give it a placeholder that signs
   nobody in, and leave Turnstile and email unset:

   ```bash
   cd backend && set -a && . ../.env && set +a &&
     ADMIN_DEV_USER= DISCORD_DEV_USER= MICROSOFT_DEV_USER= GOOGLE_DEV_USER= CGE_DEV_USER= EMAIL_DEV_MAIL= \
     MICROSOFT_DEV_EMAIL= GOOGLE_DEV_EMAIL= DISCORD_CLIENT_ID=tunnel DISCORD_CLIENT_SECRET=tunnel \
     TURNSTILE_SECRET= RESEND_API_KEY= EMAIL_FROM= EMAIL_SUPPORT= \
     MICROSOFT_CLIENT_ID= MICROSOFT_CLIENT_SECRET= GOOGLE_CLIENT_ID= GOOGLE_CLIENT_SECRET= \
     VAPID_PUBLIC_KEY= VAPID_PRIVATE_KEY= VAPID_SUBJECT= PULSE_DEV_MOCK= \
     go run ./cmd/api
   ```

   Check it: its log has no "bypassed" or "stand-in" warning, and
   `curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/v1/admin/me`
   prints `401`. **Never leave the API's tunnel up while `scripts/dev.sh`
   runs**: its API listens on the same port with the dev sign-ins on. To
   keep `scripts/dev.sh` running meanwhile, give this API another port and
   no metrics port (`API_ADDR=127.0.0.1:8090 METRICS_ADDR=`), and tunnel
   that port in step 2

2. Open a tunnel to it, and note the `https://….trycloudflare.com` URL it
   prints:

   ```bash
   cloudflared tunnel --no-autoupdate --url http://127.0.0.1:8080
   ```

3. Build the site against that URL (the browser calls the API directly, so
   the default `http://127.0.0.1:8080` only works on this machine), then
   serve the build and open a second tunnel to it:

   ```bash
   cd web
   PUBLIC_API_URL=https://<api-tunnel>.trycloudflare.com pnpm --filter @ttac/site build
   cd site && pnpm exec astro preview --port 4321 --host 127.0.0.1 --allowed-hosts <site-tunnel>.trycloudflare.com
   cloudflared tunnel --no-autoupdate --url http://127.0.0.1:4321
   ```

   `astro preview` refuses a host it was not told about, so start the site's
   tunnel first if you need its URL for `--allowed-hosts`, then start the
   preview.

**Any other site build overwrites the one being served**, including the one
`scripts/ci.sh` runs, with the default API URL: the page then loads, but
every request fails with a network error. Rebuild as in step 3 afterwards,
and check the page carries the tunnel's URL:

```bash
curl -s "https://<site-tunnel>.trycloudflare.com/ratings/" | grep -o 'props="[^"]*"'
```

The preview sends none of `public/_headers`, so the real CSP is only
checked on the deployed site.

**Admin** is shown another way, because its dev sign-in works on
`127.0.0.1` only: tunnel admin's dev server, not the API. The dev server
proxies `/api/*` to the API on `127.0.0.1:8080` and sets the `Origin` the
API expects itself (`web/admin/astro.config.mjs`), so the API never sees
the tunnel. With `scripts/dev.sh` running (its API keeps `ADMIN_DEV_USER`):

```bash
cd web && pnpm --filter admin exec astro dev --ignore-lock --port 4324 --host 127.0.0.1 --allowed-hosts .trycloudflare.com
cloudflared tunnel --no-autoupdate --url http://127.0.0.1:4324
```

`curl -s https://<admin-tunnel>.trycloudflare.com/api/me` answers with the
dev admin. **Anyone with that URL is that admin on your local database**
until the tunnel stops, so share it with the one person testing and stop it
after.

### Let someone sign in as a test player: one tunnel

The steps above keep every dev sign-in off, so nobody can sign in through
them: the site and the API are two tunnel addresses, and a browser treats
each `*.trycloudflare.com` address as its own site, so the API's session
cookie would not reach the site anyway. To let someone try what a signed-in
player does (say they are ready, answer best of 3), `scripts/share-player.sh`
puts both behind **one** address with `backend/cmd/shareproxy`: `/v1/*`
goes to the API, everything else to the site build, and admin routes are
refused. "Sign in with Discord" signs the visitor straight in as an
invented player (`DISCORD_DEV_USER`); the proxy tells the API that requests
from the tunnel come from the local site, and points its redirects back at
the tunnel.

**Anyone with the URL is signed in as that player**, on your local database.
Keep the URL to the people testing, and stop everything when they are done.

It needs `cloudflared` (Windows: `winget install --id Cloudflare.cloudflared`;
macOS: `brew install cloudflared`). `scripts/dev.sh` or `scripts\dev.ps1` can
keep running beside it.

```powershell
scripts\share-player.ps1
```

```bash
scripts/share-player.sh
```

It opens the tunnel, then runs:

- a second API on port 8090, with the Discord dev sign-in on as
  `local_player` and admin's, Microsoft's, Google's and CGE's off. Email's, if
  `.env` has it, prints its sign-in links in your terminal, so a visitor
  cannot finish one
- the site, built against the tunnel's URL, on port 4323
- the proxy, on port 4325, where the tunnel points

Then it checks through the tunnel that a page and the API answer and admin
is refused, and prints the URL only if they do. Ctrl-C stops all of it. To
make the invented player someone in a tournament, sign in once through the
tunnel, then link the account in admin's Members tab like any other.

The same warnings hold as above: another site build overwrites this one, and
the preview sends no `public/_headers`. Admin is shown through its own
tunnel, as above.

### The Discord bot

The api answers our Discord slash commands at
`POST /v1/discord/interactions`: `/rating <name>`, `/myrating`, `/versus`,
`/rivals`, `/compare`, `/seats`, `/upsets`, `/winchance` (shown to the asker alone unless `share` is
set) and `/roll`, `/choose`, `/permutation` (shown to the channel unless `private` is set). Discord sends each use of a command there,
signed with the application's key, and the api checks the signature before
anything else. The commands are defined in
`backend/internal/discordcommands/commands.json`. With no
`DISCORD_APP_PUBLIC_KEY` set, the endpoint is a 404.

**In production** the app is "TTA Community Hub" (its bot "TTA Hub Bot"),
owned by the maintainers' Discord team. It is private (Public Bot off), so
only the team adds it to a server: the maintainers' test server and the TTA
community server. Its public key is `DISCORD_APP_PUBLIC_KEY` in
`deploy/base/api.yaml`, and its Interactions Endpoint URL is
`https://api.ttacommunity.org/v1/discord/interactions`. To add it to a
server, a team member opens the install link below (step 4) with its
Application ID and picks the server, once. The api registers the commands
everywhere the app is installed each time it starts (`DISCORD_APP_ID` and
the `discord-bot` Secret, `deploy/SECRETS.md`), so a deploy brings a new or
changed command to every server with nothing to run.

**A Discord application to try it with**, once. Make your own: an app has
one endpoint, so pointing the production app at your machine would stop it
answering everyone else.

1. In Discord: User Settings → Advanced → Developer Mode on. Then
   right-click your server → Copy Server ID
2. https://discord.com/developers/applications → New Application. On
   General Information, note the Application ID and the Public Key (not
   secret)
3. Installation: Guild Install only, Install Link "None". Then Bot: Public
   Bot off
4. Add it to your server: open
   `https://discord.com/oauth2/authorize?client_id=<application id>&scope=applications.commands&integration_type=0`
   and pick the server. It asks for no permissions; your server's audit
   log shows it was added

**Try it against your local api:**

1. Discord must reach the api, so it goes behind a quick tunnel: start it
   as in "Show a local build to someone", step 1, **with every dev sign-in
   off**, adding `DISCORD_APP_PUBLIC_KEY=<the public key>` to that command.
   Its log says "the Discord bot's endpoint is on"
2. Open the tunnel (step 2 there) and note its URL. In the application's
   General Information, set **Interactions Endpoint URL** to
   `https://<api-tunnel>.trycloudflare.com/v1/discord/interactions` and
   save. Discord checks it first: a PING, and a request with a bad
   signature that must be refused, so the save working proves both
3. Register the commands, again after any change to `commands.json`. On
   the Bot page, Reset Token and copy it. The program reads it from the
   environment, so it is never in a file or your shell history. Run the
   line for your shell from `backend/`, alone: pasted with another line
   after it, the prompt would take that line as the token.

   ```bash
   read -rsp 'Discord bot token: ' t; echo; DISCORD_BOT_TOKEN="$t" go run ./cmd/discord-commands -app <application id> -server <server id>; unset t
   ```

   ```powershell
   $t = Read-Host -AsSecureString 'Discord bot token'; $env:DISCORD_BOT_TOKEN = [Net.NetworkCredential]::new('', $t).Password; go run ./cmd/discord-commands -app <application id> -server <server id>; Remove-Item Env:DISCORD_BOT_TOKEN
   ```

   "Missing Access" (403) means the application is not in that server.
   With `-server` the commands are that server's own and show at once;
   without it they are registered everywhere the app is installed, as the
   api does. A server holding both shows each command twice: `-clear` with
   `-server` removes the server's own
4. Type `/rating` and a name in your server, or `/myrating`. Stop the
   tunnel when you are done; its URL changes each time, so step 2 is
   repeated each session

`/myrating` looks up the Discord account that used it, so it
finds you only on an api where you signed in with Discord for real, not
with the local stand-in.

**Blitz games' private threads** are made by the bot itself, so it must
be in the server as a bot, not only as commands:

1. On the Bot page, turn on **Server Members Intent**: the bot finds a
   player who never signed in with Discord by their Discord username
2. In OAuth2, URL Generator, tick the scopes `bot` and
   `applications.commands` and the permissions View Channels, Create
   Private Threads, Send Messages in Threads and Manage Threads (only
   to lock the threads of games a round paired again no longer has).
   Open the URL it gives and pick the server
3. Give the api the bot's token as `DISCORD_BOT_TOKEN` (in `.env`
   locally; in the cluster, deploy/SECRETS.md). Without it a bot
   channel's threads fail, and its status says why
4. In admin's Notifications tab, add an endpoint of kind **Bot channel**
   with the channel's id (Developer Mode on, right-click the channel,
   Copy Channel ID), and press Test. Publishing a round with a
   deadline then makes a thread per game, whose message mentions its
   players and the organisers, which brings them in; moving the deadline edits
   each and tells its players. Tick its reminders to remind the players
   of games still to play in their threads, hours before the deadline

## Load ratings data

No match or rating data is kept in this repo. The data lives outside it, and
a database starts from a **baseline**: an export of every input table (games,
CGE seats, players, the tournament catalogue, every recorded fact and admin's
settings, but no personal data) with every correction already applied. Restore one into an empty
database, then compute ratings:

```bash
scripts/ratings-db.sh ../ttac-ratings-data/baseline            # in a container
scripts/ratings-db.sh --native ../ttac-ratings-data/baseline   # with local Go
scripts\ratings-db.ps1 ..\ttac-ratings-data\baseline            # Windows
```

The script starts the ratings database if needed and restores the export
whole. It refuses a database that already holds data: to start again,
remove the database's volume. Then [compute ratings](#compute-ratings).

A new baseline is any export: **Download all data** on admin's home page
(admins and organisers; a zip of the same files), or `go run ./cmd/load
export <new folder>` (see [Export the data, and rebuild from
it](#export-the-data-and-rebuild-from-it)). It replaces the contents of the
data repo's `baseline/` folder, whose name never changes, so the commands here
stay the same.

After pulling a new migration, apply it to a database you already loaded:

```bash
cd backend && set -a && . ../.env && set +a && go run ./cmd/load migrate
```

### Load the challenges

An export holds the challenges, their entries and the weekly challenge's
weeks, so a baseline restored from one exported after they reached
production needs none of this. Until then, or to refresh them from the old
challenges site, load the committed challenge list, then the old site's
entries. Until its admin export is in the data repo, its public list will do
for local work: it has every entry but the hidden ones, none marked checked.

```bash
cd backend && set -a && . ../.env && set +a
go run ./cmd/load challenges ../web/site/src/data/challenges.json
curl -sSf -o /tmp/entries.json https://tta-challenges.olesch.workers.dev/api/entries
go run ./cmd/load challenge-entries /tmp/entries.json
```

```powershell
. scripts\env.ps1; cd backend
go run ./cmd/load challenges ..\web\site\src\data\challenges.json
curl.exe -sSf -o $env:TEMP\entries.json https://tta-challenges.olesch.workers.dev/api/entries
go run ./cmd/load challenge-entries $env:TEMP\entries.json
```

The weekly challenge's winners are in the data repo as `weekly.json`:
`go run ./cmd/load challenge-weeks <weekly.json>` loads them.

Each prints what it did; an entry it refuses is named by its id on the old
site, with the reason. Loading the entries again replaces every imported
entry, admins' marks on them included.

### Add new data

New games come from CGE's data extract alone, loaded on top of a restored
baseline. Any other change to the data is a script in the data repository
(below). Either way, the next export is the next baseline.

**CGE's data extract.** CGE sends its tournament games (one row per player
per game) as a delivery: a folder holding any of `tournaments_export.csv`
(every game it holds), `tournaments_export_changes.csv` (the rows new,
changed or removed since the delivery before), `tournaments_export_stages.csv`
(each stage's settings) and `tournaments_export_special_rules.csv`; any of
them may be gzipped. A delivery is kept dated in the data repository's
`cge/extract/`, and loaded in order: each changes file is relative to the
delivery before it. `load cge-extract` applies whatever the delivery holds
to our database:

- Each game it holds is matched to ours (by share code, else by players and
  finished scores; a game of ours from before 2020-04-15, CGE's first day,
  with no CGE session, is never CGE's) and takes what CGE recorded: each
  seat's account, outcome and place, the game's state, times and share code,
  CGE's finish date as its date, and our group for its CGE group. A game we
  lack is added (a CGE tournament we do not link becomes a hidden, unrated
  series). A game of which the delivery holds only some seats takes the rest
  from ours.
- A changes file's removed rows delete their games (and seats), played or
  not. A game missing from a full file is never deleted, only listed.
- Each CGE stage's settings (time-out penalty, points by place, "Each player
  plays" per player count, AI replacement, tiebreakers and least winner
  score), name and times go on our stage for it. Where several CGE stages
  share one stage of ours, it takes what they agree on.
- Each CGE tournament takes CGE's name, organiser and times. A moderator, or
  a game's special rules, CGE no longer lists is kept, and counted.
- A game that may be a copy of ours is held back; a file of pairs checked by
  hand (`share_code,game_id,reason`) matches them, and a game an earlier load
  added for a session the file gives to another game of ours is removed as a
  copy. A seat CGE holds no player for (player id 0) is a player removed from
  the game: the load never adds that seat and drops our seat paired with it.
- A season ticked "Run on this site" in admin (a blitz tournament CGE only
  advertises) takes its CGE tournament's page and nothing else.
- A load that adds, changes or removes a game or a seat is recorded as a
  data load, dated by the last game the delivery shows finished. The
  leaderboard's "Last Webmaster Update" compares a run with the latest
  published run made from the data load before its own.

It writes a summary of what the delivery changes (`-json` for the same as
JSON), naming no player, and writes nothing unless given `-apply`: without
it, the load runs and is rolled back, so the summary is exactly what
`-apply` would do. A dry run never migrates: on a database whose schema is
behind the code it stops and names the missing migrations (run `load
migrate` first). Loading the same delivery again changes nothing:

```bash
cd backend && set -a && . ../.env && set +a
go run ./cmd/load cge-extract [-pairs <file>] [-apply] [-json] ../../ttac-ratings-data/cge/extract/2026-11-03
```

**Sync with CGE's API.** `sync` is its own command, not part of the load
job. It fetches the tournaments shared with our application from CGE's API
(`CGE_CLIENT_ID` and `CGE_CLIENT_SECRET` of an application allowed
`tournaments:read` and `deleted-players:read`) and loads their games as one
import batch, then anonymises the players who deleted their CGE account.
When the load changed a game or a stage's settings, or gave a group CGE's
id, it then rates each ranking of `-rankings` (Standard, SuperBlitz, then Standard + SuperBlitz
unless told) with the engine and publishes each run, with no news of it
posted. One that fails does not keep the others from being rated, but the
sync counts as not completed; a sync after one that did
not complete rates whatever it loads. Last, it deletes the old runs: every
run but each ranking's 2 newest complete ones (`-keep`; 0 deletes none), the protected,
the current and the running ones. In the cluster the engine runs as a
Job of the CronJob `ENGINE_CRONJOB` names; on your machine, as a command in
the folder `ENGINE_DIR` names. Admin's Data card starts the same sync with
**Sync with CGE now**, where the api's `SYNC_CRONJOB` names the sync's
CronJob.
Last of all it reads the sign-ups: for each tournament CGE lists that it has
not read before or that changed since, its stages with CGE's state and
dates for each, and the players of each stage that is preparing, with where each stands
(invited, asked to join, joined, waiting, declined, blocked, not taking
part), replacing the stage's players held; once more those of a stage that
has started since; and once those of a running stage it never read. A
finished stage is listed without its players. It also records when CGE was
asked of each tournament, changed or not. A failure there is reported
and the sync still completes. `-sign-ups` reads the sign-ups alone: no game
is loaded, nothing is rated and the sync is not recorded. With
`-tournament <CGE's id>` it reads that tournament, changed or not, and with
`-stage <number>` too the players of that stage whatever its state, which
is how a finished stage's players are read. Admin's Sign-ups tab starts
each: **Fetch now** on the tab and on a tournament's page, **Fetch past**
beside a stage. It asks CGE only for the tournaments and stages CGE's own
lists name.
Each sync that writes is recorded, and the next asks only for the
tournaments changed since it started; `-all` lists every tournament again
(the daily sync, for the edits CGE does not report as a change). Of each
tournament it reads only the stages not finished before the sync that last
loaded it, and every stage of a tournament it loads for the first time, such
as one shared with us since. `-since` stands in for both times. One sync runs
at a time, and it refuses a database whose schema is behind the code.

Fetching:
It leaves out the seasons run on this site. A game of CGE's is our game of
the same share code, wherever ours sits: the code is the game's id, and
neither a name nor its players ever link a game. A game with no share code
yet (prepared, running, or cancelled) is counted and left out until it has
one. Names lose the white space CGE sends around them. A seat CGE lists as
timed out is left out of its game when the stage lists the player nowhere
(in no group's standings, and not among the players of a bye or dropped
group): they were taken out before the game started. A player who abandons
a tournament is moved to its dropped group, and their time-outs stay. A group of CGE's is
our group with the same id (`cge_group`), whatever its name: ours keeps our
name and holds CGE's name beside it (`cge_name`). A group of ours without an
id takes it from the games linked, when every linked game of a CGE group sits
in it and no other CGE group's does; else by CGE's name, when no other group of
the stage has it. When neither tells, the group's new games are held back.
While CGE prepares a stage it may remove groups: ours for one it no longer
lists is deleted when it holds no game, and kept and counted when it does. A
game we lack is added, in
its group, which is made with its stage as the extract load makes them. While
a game of ours is prepared or running it takes CGE's state and result; a
played game keeps its result, and each stage takes CGE's settings and
times. CGE's id for each player is learned from
the seats, and a login no player has is added as a player with the game
it played. A game is held back, never guessed, when a player cannot be
told (a login several players have, a deleted account we never met), or
when it may be a copy of a game of ours. It writes only with
`-apply`. The summary counts the matched games that sit in another group
of ours than CGE's, the games left out for having no share code, the
timed-out seats left out, and our played games that hold another result
than CGE's (ours is kept); `-names` lists those games, the games held back
and the logins we lack. It
asks one request a second, half of what CGE allows:

```bash
cd backend && set -a && . ../.env && set +a
go run ./cmd/sync [-all] [-since 2026-11-03] [-names] [-rankings community,superblitz] [-keep 2] [-apply]
ENGINE_DIR=../engine go run ./cmd/sync -all -apply   # the whole sync here, engine included
```

Anonymising: the same sync
asks CGE's API which players who approved our application have deleted
their account in the last 90 days, adds the deleted accounts the
tournaments it read hold (a player with CGE's id and no login), and makes
anonymous what we keep about each. Their CGE sign-in is deleted, with the
site account when it has no other way in; any other account is unlinked
from the member. The member, the player and their CGE accounts are renamed
(`deleted_member_…`, `deleted_player_…`), the member's details cleared,
earlier names deleted and copies of the name replaced. Games, results and
ratings stay, and the site shows the player as a deleted player. Running
it again changes nothing. It prints counts, never a name.

In the cluster the sync is the CronJob `sync` (`deploy/base/sync.yaml`),
which starts the engine's Job for each ranking. Admin's "Sync with CGE
now" starts it, or by hand:

```bash
kubectl -n ttacommunity create job --from=cronjob/sync sync-manual-1
```

**Any other change: a script in the data repository.** A correction, a fact
the organisers recorded, a list from another site: each is a one-off script,
kept in the data repository with its inputs (`corrections/<date>-<what>/`),
in SQL or standard-library Python. It runs against a database restored from
the baseline, and a new baseline is exported from the result; both are
reviewed there, not built into the load job. The load job reads only CGE's
extract (`cge-extract`) and a baseline (`restore`), and `sync` reads only
CGE's API:

```bash
scripts/ratings-db.sh --native ../ttac-ratings-data/baseline   # an empty database, restored
set -a && . ./.env && set +a
psql -X -w "$RATINGS_DATABASE_URL" -v ON_ERROR_STOP=1 -f ../ttac-ratings-data/corrections/<date>-<what>/fix.sql
cd backend && go run ./cmd/load export ../../ttac-ratings-data/new-baseline
```

The new export replaces the contents of `baseline/` in the data repository
(see its README). Production takes the same script, run by hand once a
maintainer agrees, so its next export matches.

Each tournament's points per place (for 2, 3 and 4 players), its top
divisions and each season's time-out penalty are set in admin's tournament
settings. The engine scores standings with them, and refuses to run when
International, Intermezzo, Royal League or the World Championship has none.

The API reads ratings as `ratings_api`, a login that can only `SELECT`.
`scripts/dev.sh` creates it, and the API refuses to start if its login can
write.

### Copy a loaded database to another server

To seed an empty ratings database elsewhere (a server, or the cluster) from
the local one, or from a `pg_dump -Fc` file:

```bash
PGPASSWORD=… RATINGS_API_PASSWORD=… \
  scripts/seed-cluster-db.sh --host db.example --port 5432 [--dump ratings.dump]
scripts/seed-cluster-db.sh --kubectl [--dump ratings.dump]   # through kubectl
```

`PGPASSWORD` is the `ratings` owner's password on the target, and
`RATINGS_API_PASSWORD` becomes `ratings_api`'s. `--kubectl` reads both from
the cluster's Secrets (`deploy/SECRETS.md`). Either way it refuses a database
that already has tables.

### Export the data, and rebuild from it

An export is every table that holds inputs (games, CGE seats, players, the
tournament catalogue and every recorded fact) as one CSV each, with a
`manifest.json` of the schema version, row counts and SHA-256s. Ratings are
not in it: the engine computes them again. **An export holds no personal
data, so it can be shared:** who the admins are, the audit of what they did,
players' sign-ins, blitz tournaments' Discord threads and the rows a load
refused are left out, and of a member only the name, its ids and the country (what the site
shows beside the name; the manifest names the columns). Keep exports
outside the repo.

```bash
go run ./cmd/load export <new or empty folder>
```

#### Rebuild a database from scratch

Everything a database needs comes back from an export: the schema from the
migrations, the inputs from the CSVs, the ratings from the engine. To start
again from nothing:

1. **An empty database.** Locally: `scripts/dev.sh down`, remove the
   `ratings-db` volume (`podman volume rm` or `docker volume rm`), and start
   it again; on Windows: `dropdb ratings` and `createdb -O ratings ratings`
   (as `postgres`), or rerun `install.ps1`. The cluster's:
   [Rebuild the cluster's database](#rebuild-the-clusters-database)
2. **Schema and data**, from the newest export:

   ```bash
   cd backend && go run ./cmd/load restore ../../ttac-ratings-data/baseline
   ```

   The restore applies the migrations, then loads everything in one
   transaction. It refuses a database that already holds games or runs, a
   file changed since the export, and an export taken at another schema
   version (restore with the `load` of that version, then migrate)
3. **Admins**, which no export holds (they are personal data):
   `go run ./cmd/load add-admin -name <name> -role admin <Discord id>`
4. **Ratings**: run the engine and publish the run
   ([Compute ratings](#compute-ratings), with `--make-current`)

## Compute ratings

With a baseline restored, the engine computes a new rating run from it:

```bash
cd engine
set -a; . ../.env; set +a
uv run python -m tta_ratings_engine.run
```

In PowerShell: `. scripts\env.ps1; cd engine; uv run python -m tta_ratings_engine.run`.

A full run of every model and format takes about 3 minutes on a desktop
(the 16-model runs before engine 1.4.0 took 20), and logs its progress and
time left as it goes. It is
not published until you add `--make-current`. The options and
what a run writes are in [`engine/README.md`](engine/README.md).

## Publish

The cluster runs what `deploy/` lists (Flux applies it from `main`); the
sites are built and served by Cloudflare Workers from git. Nothing here holds
a Cloudflare credential.

### Shipping a change to the api or the engine

The images are pinned in the same pull request as the code, so a merge
deploys both together:

1. When the code is final, run the `images` workflow on the pull request's
   branch (Actions → images → Run workflow). Each job pushes
   `<image>:sha-<commit>` to GHCR and prints the reference in its summary
2. Resolve each digest, and set the `newTag` and `digest` of each image in the `images:` of
   `deploy/kustomization.yaml` (production) and `deploy/dev/kustomization.yaml` (the dev site) alike.
   The packages are private, so log in with your `gh` token:

   ```bash
   gh auth token | crane auth login ghcr.io -u "$(gh api user -q .login)" --password-stdin
   crane digest ghcr.io/ttacommunity/ttacommunity/api:sha-<commit>
   ```

3. Nothing to do for migrations: each api pod's `migrate` init container
   (the api image run with `-migrate`, as the database's owner) applies them
   before the new api starts, one pod at a time. The api from before keeps
   serving meanwhile. Until TTA Pulse is live, a migration may also drop what
   its pull request stops using, and the old api can fail for the minute or
   two of the rollout; the pull request says so. Once Pulse is live,
   migrations only add, and a removal follows in a later pull request

`checks/deploy-current.sh` fails if `deploy/` or `deploy/dev/` runs an image
built from older code than the branch's, or one of ours without a pin, so a late
code change needs a new image and pin. A push to `dev` checks only `deploy/dev/`,
so a trial there pins its images in `deploy/dev/kustomization.yaml` alone.
It reads only a pin's tag, and the cluster pulls by digest, so
`checks/verify-digests.sh` asks GHCR for each tag of ours and fails if the
pinned digest is another image's. Change `newTag` and `digest` together.

Both sites run the manifests in `deploy/base/`, written as production runs them.
`deploy/` adds production's database and backups; `deploy/dev/` adds `-dev` to
every name and patches what dev does differently (`deploy/dev/patches.yaml`:
its Secrets, hosts and labels). `checks/deploy-overlays.sh` fails if dev would
use one of production's Secrets or hosts, so a new Secret in `deploy/base/`
needs dev's own in that file.

### The cluster's ratings database

Getting `kubectl` access to the cluster:
[`cluster-access`](https://github.com/ttacommunity/cluster-access)
(private; a maintainer adds you). The database is reached through
`kubectl port-forward`, as its owner
`ratings`, with the password read from its Secret into the environment only
(never onto disk or into shell history):

```bash
kubectl -n ttacommunity port-forward svc/ratings-db 55499:5432 &
export PGPASSWORD=$(kubectl -n ttacommunity get secret ratings-db -o jsonpath='{.data.password}' | base64 -d)
export RATINGS_DATABASE_URL="postgres://ratings@127.0.0.1:55499/ratings?sslmode=disable"
```

A port-forward can drop part way through a long load or restore. On the
maintainer's home network, use the port `deploy/ratings-db-lan.yaml` opens
instead: port 30432 of the node running the database (only that node answers):

```bash
node=$(kubectl -n ttacommunity get pod -l app=ratings-db -o jsonpath='{.items[0].status.hostIP}')
export RATINGS_DATABASE_URL="postgres://ratings@$node:30432/ratings?sslmode=disable"
```

**Apply migrations by hand** only when the deploy cannot (the api's init
container normally does it), and check the version moved:

```bash
psql "$RATINGS_DATABASE_URL" -Atc "SELECT max(version_id) FROM goose_db_version"
cd backend && go run ./cmd/load migrate
psql "$RATINGS_DATABASE_URL" -Atc "SELECT max(version_id) FROM goose_db_version"
```

**Recorded tournament facts** are in the baseline. To change them, run the
data repository's reviewed script for the change (see [Add new
data](#add-new-data)) against this database before the run that should use
it, then export a new baseline.

**Compute a rating run** with the engine image `deploy/kustomization.yaml` pins. The
CronJob is suspended, so a run is started by hand as a Job from it. It ends
`complete` or `failed` but **never published**:
the site keeps showing the current run.

```bash
kubectl -n ttacommunity create job --from=cronjob/engine engine-manual-<n>
kubectl -n ttacommunity logs -f job/engine-manual-<n>
psql "$RATINGS_DATABASE_URL" -c "SELECT run_id, status, engine_version, finished_at FROM rating_runs ORDER BY run_id"
```

**Check it against a local run** of the same code and data before
publishing: the two must print the same lines (a count and checksum per
table the run writes; ids that differ between databases are left out):

```bash
diff <(scripts/run-checksums.sh "$RATINGS_DATABASE_URL" <cluster_run_id>) \
     <(scripts/run-checksums.sh "<local ratings url>" <local_run_id>)
```

**Publish a complete run** when you have checked it. This is what the
engine's `--make-current` does, and the site shows the run within a minute
(the API's `/v1/runs/current` is cached for 60 seconds):

```bash
psql "$RATINGS_DATABASE_URL" -v run=<run_id> <<'SQL'
BEGIN;
INSERT INTO current_run (ranking_id, run_id)
  SELECT ranking_id, run_id FROM rating_runs WHERE run_id = :run
  ON CONFLICT (ranking_id) DO UPDATE SET run_id = excluded.run_id;
UPDATE rating_runs SET published_at = now() WHERE run_id = :run;
COMMIT;
SQL
```

Admin's runs panel publishes the same way. Only a `complete` run can be
made current: the database refuses any other. Going back is the same
statement with the earlier run's id.

When done, stop the port-forward (`kill %1` in the same shell) and
`unset PGPASSWORD`.

#### Rebuild the cluster's database

The cluster's `ratings` database rebuilt from an export, with the
port-forward and `RATINGS_DATABASE_URL` above. The dev site's `ratings_dev`
is usually refreshed from production instead, with
`scripts/seed-dev-db.sh --replace`: the inputs and the current run by
default, or `--no-runs` (inputs only) or `--all-runs`. The copy is made
beside the old `ratings_dev` and then takes its place, so a failure leaves
dev as it was; `--check` makes it, prints what it holds and drops it. CGE
gives each application its own id for a player, so the copy takes dev's from
the old database (`scripts/dev-copy.sql`). It leaves out what would act for
production's players: queues, open games, sessions, webhooks and push
subscriptions. A player who signs in with CGE alone, and whom dev does not
know, signs in on dev as new. While dev has run a migration production has
not (a branch being tried there), `--replace` refuses: the copy would lose
that branch's data, and `api-dev` does not start on it while the branch
numbers one below production's newest. `--drop-dev-only` goes ahead.

`ratings_dev` can also be rebuilt from an export the same way: its owner is
`ratings_dev`, its logins `ratings_dev_api` and `ratings_dev_admin_api`, and
its `RATINGS_DATABASE_URL` is in the `ratings-dev-engine` Secret. The api
serves errors from step 4 until step 8.

**What an export does not hold**, and where it comes from in a rebuild:

| What | Where it lives | Brought back by |
|---|---|---|
| Admins and their audit (personal data) | the database only | step 2's backup file, restored in step 7 |
| The database logins and their passwords | the server (roles) and the Secrets in [`deploy/SECRETS.md`](deploy/SECRETS.md) | untouched by a database rebuild; a new server needs them created again from the Secrets |
| The Secrets themselves | the cluster, made by hand | keep a copy outside the cluster; recreate as `SECRETS.md` describes |
| Ratings and tournament results | computed | step 8 |

1. **Keep a full copy first**, and prove it restores elsewhere (not on a
   cluster node's own disk: a large restore there can evict the database).
   It holds the admins, so keep it outside any repository, mode 600:
   `pg_dump -Fc "$RATINGS_DATABASE_URL" > ratings-<date>.dump`
2. **Back up what the export leaves out** (mode 600):
   `pg_dump -Fc --data-only -t admins -t admin_audit "$RATINGS_DATABASE_URL" > admins-<date>.dump`
3. **Note the highest run id**:
   `psql "$RATINGS_DATABASE_URL" -Atc "SELECT max(run_id) FROM rating_runs"`.
   Run-scoped API responses are cached at the edge for a year, so new runs
   must not reuse an old run's id
4. **Drop and recreate the database** with the same owner and connect
   rights (for `ratings_dev`: owner `ratings_dev`, and no `REVOKE`/`GRANT`):

   ```bash
   kubectl -n ttacommunity exec -i deploy/ratings-db -- psql -v ON_ERROR_STOP=1 -U ratings -d postgres <<'SQL'
   DROP DATABASE ratings WITH (FORCE);
   CREATE DATABASE ratings OWNER ratings;
   REVOKE CONNECT ON DATABASE ratings FROM PUBLIC;
   GRANT CONNECT ON DATABASE ratings TO ratings_api, ratings_admin_api;
   SQL
   ```

5. **Restore the newest export** (step 2 of [Rebuild a database from
   scratch](#rebuild-a-database-from-scratch)) as the database's owner. The
   export must be at the code's schema version
6. **Continue the run ids** after the highest from step 3:
   `psql "$RATINGS_DATABASE_URL" -c "SELECT setval('rating_runs_run_id_seq', <highest>)"`
7. **Restore the admins** from step 2:
   `pg_restore --data-only -d "$RATINGS_DATABASE_URL" admins-<date>.dump`
   (or add them by hand with `load add-admin`)
8. **Compute a run, check it, and publish it** (above)

### The sites and the sign-in worker on Cloudflare Workers

Each is a Worker configured by a `wrangler.jsonc`, which also declares its
custom domain (so a merge that changes it changes what is published).
Cloudflare's Workers Builds is connected to this repository and deploys each
one from its branch:

| Worker (host) | Branch | Root directory | Build command | Deploy command |
|---|---|---|---|---|
| `ttacommunity`, the site (`ttacommunity.org`) | `main` | `/web` | `pnpm --filter @ttac/site build` | `npx wrangler@4.141.0 deploy --config site/wrangler.jsonc` |
| `ttacommunity`, non-production builds | all but `main` | `/web` | `echo "No site previews: branch dev deploys as Worker ttacommunity-dev"` | the same `echo` |
| `ttacommunity-dev`, the dev site (`dev.ttacommunity.org`) | `dev` | `/web` | `if [ "$WORKERS_CI_BRANCH" = dev ]; then pnpm --filter @ttac/site build; else echo "ttacommunity-dev builds from branch dev only"; exit 1; fi` | `if [ "$WORKERS_CI_BRANCH" = dev ]; then npx wrangler@4.141.0 deploy --config site/wrangler.jsonc --env dev; else echo "ttacommunity-dev builds from branch dev only"; exit 1; fi` |
| `ttac-admin` (`admin.ttacommunity.org`) | `main` | `/web` | `pnpm --filter @ttac/admin build` | `npx wrangler@4.141.0 deploy --config admin/wrangler.jsonc` |
| `ttac-admin` Previews (`dev.admin.ttacommunity.org`) | all but `main` | `/web` | `if [ "$WORKERS_CI_BRANCH" = dev ]; then pnpm --filter @ttac/admin build; else echo "Previews are built for branch dev only"; fi` | `if [ "$WORKERS_CI_BRANCH" = dev ]; then npx wrangler@4.141.0 preview --config admin/wrangler.jsonc; else echo "Previews are built for branch dev only"; fi` |
| `ttac-auth`, Discord sign-in for Access (`auth.ttacommunity.org`) | `main` | `/infra/access-oidc` | none | `npx wrangler deploy` |
| `build-discord-notifier` (posts `main` builds to Discord with secret `DISCORD_WEBHOOK_URL`, and `dev` builds to their own channel with `DISCORD_DEV_WEBHOOK_URL`; without it, `dev` builds are not posted) | `main` | `/infra/build-notifier` | none | `npx wrangler deploy` |

**The site has no Previews**: on the zone's apex a Preview route claims every
subdomain (`*.ttacommunity.org`), the API's included. Branch `dev` is a
Worker of its own instead, `ttacommunity-dev`, from the site's `env.dev`.
**Keep the site's non-production trigger, which only echoes**: with none, a
push to another branch lands on the production trigger, and retrying that
build deploys the branch to production. The API is `api.ttacommunity.org`,
and `dev`'s `api-dev.ttacommunity.org`, through tunnels ("The API" below).

Build variables, set in each site Worker's build settings:

| Variable | Worker | Value | Why |
|---|---|---|---|
| `PUBLIC_API_URL` | `ttacommunity`, `ttacommunity-dev` | `https://api.ttacommunity.org`; on `dev`, `https://api-dev.ttacommunity.org` | Where the browser reads ratings, and the CSP's `connect-src`. Sent to the browser, so never a secret |
| `PUBLIC_ADMIN_URL` | `ttacommunity`, `ttacommunity-dev` | `https://admin.ttacommunity.org`; on `dev`, `https://dev.admin.ttacommunity.org` | Where the header, footer and home page link to admin |
| `PUBLIC_TURNSTILE_SITEKEY` | `ttacommunity`, `ttacommunity-dev` | `0x4AAAAAAFeTS4FLImf-aXyC` (the widget "ttacommunity email sign-in") | The email form's Turnstile widget. Public. Without it the build uses Cloudflare's test key, whose tokens the api refuses: email sign-in fails closed |
| `SITE_NOINDEX` | `ttacommunity-dev` | `1` | Adds `X-Robots-Tag: noindex`, so the dev site is never indexed |
| `NODE_VERSION` | the site Workers and admin | the `node` version in `mise.toml` | The build image's default is older |
| `PNPM_VERSION` | the site Workers and admin | the pnpm version in `web/package.json` | The build image does not read `packageManager` |

When importing a Worker, **turn off its non-production (preview) builds**
unless the table lists them. Admin's are for branch `dev` only, but they
have no branch filter, so both their build and deploy commands skip every
other branch: a push elsewhere runs a short build that does nothing and
passes. A preview build reports on the pull request's commit, and a failure
there blocks the merge. Previews Base has its own build variables; don't
click "Enable Preview URLs", which turns on `workers.dev`. A Preview on a
custom domain is `<branch>.<route host>`, and the route sets
`previews_enabled`. It appears only once a production deploy has attached
that route, and each Preview build also publishes `<version>.<route host>`.

**The zone answers only on a fixed list of hostnames**: a WAF custom rule on
`ttacommunity.org` blocks every other host, Preview version hosts included.
A new public hostname is added to that rule first.

`ttac-auth` has two runtime secrets, set under the Worker's Variables and
Secrets (not its build variables): `DISCORD_CLIENT_SECRET`, which it needs,
and `DISCORD_TOKEN`, the token of the same Discord application's bot. With
the token and `ROLE_SERVERS` in its `wrangler.jsonc`, a sign-in carries the
person's roles in that Discord server, for Access policies to allow by role.
The bot must be in the server and needs no permission there.

`ttac-mail-forward` (`infra/mail-forward`) is the Email Worker that Email
Routing's rules for support@, privacy@ and accounts@ (the shared login for
outside services) send mail to; it forwards each
message to every address in its secret `FORWARD_TO` (comma-separated, each a
verified Email Routing destination). It has no route and no build trigger: a
maintainer deploys it by hand, from that folder, with `npx wrangler deploy`,
and sets the secret with `printf %s '<addresses>' | npx wrangler secret put
FORWARD_TO`. A new address the site gives out is a routing rule to this
Worker, and a line in its `ROUTED` list.

**`ttac-admin` is only reachable through Cloudflare Access.** Its Access
application must exist before its domain is declared, and it covers
`*.admin.ttacommunity.org` before previews are turned on: `dev`'s
preview is `dev.admin.ttacommunity.org`.

### The Secrets and Cloudflare's settings are backed up nightly

The CronJob `backup-config` (`deploy/backup-config.yaml`) runs at 03:30 UTC:
`load backup-config-to` exports the namespace's Secrets and the Cloudflare
settings that are not in git (Access, DNS, Turnstile, Email Routing, the
zone's rulesets, the Workers' names, the R2 buckets' rules) as JSON, encrypts
each with `age` to the maintainers' key, and rclone puts them in the R2
bucket `ttacommunity-config-backup` as `secrets/<time>.json.age` and
`cloudflare/<time>.json.age`. Nothing unencrypted touches a disk. It needs
the Secrets `cloudflare-readonly` and `backup-config-r2` (`deploy/SECRETS.md`).
A copy is kept for 90 days. To take one now:

```bash
kubectl -n ttacommunity create job --from=cronjob/backup-config backup-config-manual-1
kubectl -n ttacommunity logs job/backup-config-manual-1 --all-containers -f
```

Restoring, for a holder of the private key: list the copies with
`rclone lsjson r2:ttacommunity-config-backup -R` (an `r2` remote on the
bucket's token), then
`rclone cat r2:ttacommunity-config-backup/secrets/<time>.json.age | age -d -i <key file> | kubectl apply --dry-run=server -f -`,
and the same without `--dry-run`. The Cloudflare copy decrypts to the
exact values; what each one recreates, and what is reissued by hand
instead, is in `docs/architecture.md`, "What only Cloudflare holds".

Which private key opens a copy, of the Secrets or of the database: one
encrypted to a post-quantum key (`age1pq1…`, made with `age-keygen -pq`)
opens with that key; older copies, encrypted to an X25519 key (`age1…`),
open only with the X25519 key, so keep it until the last of them is gone.
The post-quantum key needs `age` 1.3 or later. `-i` can be given
twice, and `age` uses the key that fits.

### Admin

Admin is the `ttac-admin` site and the API's `/v1/admin/` routes:

- **The site's Worker** serves the pages, and proxies `/api/*` to
  `/v1/admin/*` on `API_ORIGIN` after verifying the Access token itself.
  It does so only on `ADMIN_HOST` and refuses any other host. Both are
  vars in `web/admin/wrangler.jsonc`: production uses `api.ttacommunity.org`,
  the `dev` preview (`previews.vars`) `api-dev.ttacommunity.org`
- **The API verifies the token again** (signature, issuer, the admin app's
  audience, expiry, a Discord id), then decides the person's level:
  `owner`, `admin`, `organiser` or `tester`, each able to do all that the
  levels below it can. Owners, admins and organisers are let in; a tester
  never is. With `DISCORD_ROLES_TOKEN`, `DISCORD_ROLES_SERVER` and
  `DISCORD_OWNER_ROLES`, `DISCORD_ADMIN_ROLES`, `DISCORD_ORGANISER_ROLES`
  or `DISCORD_TESTER_ROLES` set, a role in that Discord server is what
  gives someone their level, asked of Discord and kept for a minute: give
  or remove the role in Discord and admin follows within the minute.
  Admin's own list is then not used: someone outside the server, or in it
  without one of the roles, is refused, and while Discord does not answer
  so is everyone. The Admins tab lists the people the roles give a level,
  and changes nothing. Every minute the api also makes the `admins` table
  hold exactly those people (`source` `role`), listed rows included, so
  the site (hidden features, logging any game's cards) follows the roles
  too; while Discord does not answer, the table keeps its last answer and
  the api logs an error. Turning those settings off later leaves no one
  listed: add an admin with `load add-admin`. Without them, as on a local
  stack, admin's list (the Admins tab, `load add-admin`) is who gets in. A change
  must come from `ADMIN_ORIGIN`, and
  every change is written to `admin_audit` in the change's own
  transaction: a change whose audit row fails is not made
- **The API refuses to start** without `ACCESS_TEAM`, `ACCESS_AUD`,
  `ADMIN_ORIGIN` and `RATINGS_ADMIN_DATABASE_URL`, or when the admin login
  could change games, players or a run's ratings

**Rating runs.** One button rates Standard, SuperBlitz and Standard +
SuperBlitz one after another in one Job, each in a run of its own. Admins
start them, watch a run, stop it, compare it with the
published run, and publish it (or publish an older one to roll back). A
stopped engine marks its run failed as it ends; a run left running by an
engine that was killed outright shows as failed once no engine Job is going. The engine writes
its latest progress line to `run_progress` as it goes. To start a run, the API
creates a Job from the CronJob named by `ENGINE_CRONJOB`, in its own namespace,
using its service account (`deploy/base/api-rbac.yaml`: read that CronJob, and
list, create and delete Jobs); stopping deletes that CronJob's unfinished Jobs. Without `ENGINE_CRONJOB`, as when run locally, starting a run
answers 503; the rest of admin works.

The admin login is a member of `ratings_admin`, which the migrations grant
only what admin edits. A database owner without `CREATEROLE` needs the role
made first (`scripts/seed-cluster-db.sh` does). Add someone to admin:

```bash
go run ./cmd/load add-admin -name <name> -role admin <Discord id>   # or organiser
```

### The API

`deploy/base/cloudflare-tunnel.yaml` runs the tunnel's connector. The hostname goes
live when a DNS record points at the tunnel and its ingress rule names it:

```bash
cloudflared tunnel route dns ttac-api api.ttacommunity.org
```

A WAF rate-limiting rule on that hostname comes first. cloudflared reads its
ingress rules only when it starts, so restart it after changing them:
`kubectl -n ttacommunity rollout restart deployment/ttac-api-tunnel`.

#### Find an error someone reports

The API sets an `X-Request-Id` header on every answer. Admin's proxy passes
it on; on the site only the browser's developer tools show it, as the
site's code cannot read it across origins. A server error (500) also puts
it in its body as `request_id` and in its log line, and that is where
people see it: the site and admin show it as "ref …" in the error's
message. The id is random, so it tells nothing about who asked. Find the
error by it (`app=api-dev` on dev):

```bash
kubectl -n ttacommunity logs -l app=api --tail=-1 | grep '"request_id":"<id>"'
```

#### Metrics

The api serves Prometheus metrics at `/metrics` on a listener of its own,
`METRICS_ADDR` (`127.0.0.1:8081` locally, `:8081` in the cluster), never on
the public port. They are how long requests take by route pattern and status
(`ttacapi_http_request_duration_seconds`; status `aborted` for an answer
cut off after it started, such as an export that failed part way), each
database pool's connections
(`ttacapi_db_pool_…`), and Go's runtime. A request taking a second or more
also logs a `slow request` line. In the cluster only Prometheus may reach
that port (`deploy/networkpolicy.yaml`); its scrape config and dashboard live
with the cluster's own configuration.

```bash
curl -s http://127.0.0.1:8081/metrics | grep '^ttacapi_'
```

## License

- **Code** is under the [GNU Affero General Public License](LICENSE),
  version 3 or any later version (`AGPL-3.0-or-later`). Whoever runs a
  changed copy as a website must offer its source to the people using it
- **Documentation and the site's written content** (`docs/`, this
  repository's Markdown files and `web/site/src/content/`) are under
  [Creative Commons Attribution 4.0](LICENSE-docs.txt) (`CC-BY-4.0`)
- **Under their own terms:** `infra/access-oidc/` (Erisa's
  discord-oidc-worker, MIT, its `LICENSE`); the fonts in
  `web/site/public/fonts/` (SIL Open Font License 1.1, from Google Fonts);
  the flags in `web/site/public/flags/` (public domain, from Flagpedia);
  `CODE_OF_CONDUCT.md` (adapted from Contributor Covenant 3.0, CC BY-SA
  4.0); the Google and Microsoft logos on the sign-in buttons (their owners'
  trademarks)

No match or rating data is kept in this repository. How a contribution
comes under these licenses: [`CONTRIBUTING.md`](CONTRIBUTING.md), "Sign off
your commits".
