# Architecture

How the pieces fit together, what the ratings database holds, and where the
trust boundaries are. **Built:** the ratings site, its public API, admin,
the data load job and the engine; blitz tournaments' entrants (their
pairings, results and standings are being built); player sign-in with
Discord, an emailed link, Microsoft or Google. **Planned:** Tournaments, TTA Pulse, other ways to sign in,
the worker's timed jobs and the app database; they are
drawn dashed below and marked *(planned)* in the text.

## Pieces

```mermaid
flowchart LR
    subgraph cf["Cloudflare"]
        site["site (Astro, static)<br/>ttacommunity.org: /ratings, /blitz, /tournaments, /pulse"]
        admin["admin (Astro + Worker proxy)<br/>admin.ttacommunity.org"]
        access["Access + Discord OIDC Worker<br/>(admin only)"]
    end
    subgraph cluster["k3s: namespace ttacommunity (default-deny)"]
        api["api (Go)<br/>public ratings API · admin routes"]
        engine["engine (Python)<br/>Job: compute a new run"]
        load["load (Go)<br/>data load job, by hand"]
        rdb[("ratings DB")]
        worker["worker (Go)<br/>timed jobs"]
        adb[("app DB")]
    end
    browser["Browser"] --> site
    browser -->|"api.ttacommunity.org (CORS, Origin-checked)"| api
    browser --> access --> admin
    admin -->|"/api/* + Access JWT"| api
    api -->|"SELECT; admin's writes"| rdb
    api -->|starts a Job| engine
    engine --> rdb
    load --> rdb
    worker -.-> adb
    worker -.->|games, results| cge["CGE API"]
    worker -.->|bot DMs| discord["Discord"]
    api -->|player sign-in| discord
    discord -->|"slash commands, signed"| api
    api -->|"notifications, to webhooks set in admin"| discord
    api -->|player sign-in| microsoft["Microsoft"]
    api -->|player sign-in| google["Google"]
    api -.-> adb
    classDef planned stroke-dasharray: 5 5
    class worker,adb planned
```

| Piece | Role | Writes to |
|---|---|---|
| **api** | Public ratings reads (cacheable, by run), and **admin routes that accept only a valid admin-app Access JWT** (audience-pinned, fail closed), reached through admin's Worker. Starts engine runs as Kubernetes Jobs. **Player sign-in** with Discord, Microsoft, Google or an emailed link: server-side sessions, and the signed-in player's own routes, fetched by the site alone with credentials. **The Discord bot's endpoint**, for our slash commands. **Notifications**: a new player and their blitz reports and flags are queued in an outbox in the same transaction, and the api posts them to the Discord webhooks admin sets, each once across replicas. **Ratings run news**: a community run published for the first time queues its news in the same transaction, compared when sent with the run current before it: the games it covers and how many players gained or lost a title, and, as a separate event, the changes in the top 10 of the leaderboard as it first shows. **Blitz news**: a round published queues its games, byes and deadline in the same transaction, unless that round was last posted with the same games; each pass of the outbox also queues, once, the podium of an edition just finished (its final won, or every game of its last Swiss round played). Both are read when sent as the site shows the edition. Each pass also queues a deadline reminder of a published round for each endpoint taking reminders, once its deadline is within that endpoint's hours (once per round and endpoint; not for a round published within those hours), listing the games still to play when it is sent. **YouTube Live**: a Movies channel's stream that the hub pushes, live or scheduled, is checked with the Data API (one call a minute for every stream due, only while one is near its start or live) and posted when it starts, if Movies shows its video, and edited to "was live" when it ends. *(Planned: Tournaments and Pulse actions.)* | Ratings DB: admin's edits, runs started and published, through a role that can write only those; players' sign-ins, sessions and requests, through a third |
| **engine** | Reads the games, computes every model and the tournament results, and writes a **new run**. It never overwrites a published one | Ratings DB: the run's result tables |
| **load** (`cmd/load`) | The data load job, run by hand: restores a baseline export, loads CGE's data extract, applies migrations, exports. It reads nothing else: any other change to the data is a one-off script in the data repository, run on a restored baseline and ending in a new export. The extract load validates every row and records what it refuses. Also the daily **Movies** job (`load movies`, a CronJob): it reads every video of each linked YouTube channel again (admin can also start it, for every channel or for one), renews its subscription to YouTube's push notifications, drops videos YouTube no longer shows, and has Gemini tag the shown videos that have no tags. The **Movies frames** job (`load movie-frames`, a CronJob the api also starts for a new video): for a video whose text gives no replay code, a container of its own takes up to three frames with yt-dlp and ffmpeg, Gemini reads the game's players from them in starting order, and every video waiting for its game is linked once the game is in our data. A video of a TTA Pulse game is linked to its Pulse match instead: by its code, or by its players' latest Pulse match before it. And the **feeds** job (`load feeds`, a CronJob every 10 minutes): it reads each RSS or Atom feed admin adds by its https address (refusing any address that is not public, redirects included), and queues new posts in the notification outbox, which the api posts to the Discord webhooks taking that feed; a feed's first read posts nothing | Ratings DB input tables; the Movies, frames and feeds jobs write through admin's login |
| **sync** (`cmd/sync`) | The sync with CGE's API, a CronJob that admin can also start: fetches the tournaments shared with us, loads the games that changed, anonymises deleted accounts, and when a game changed starts the engine for each ranking, publishes the run without posting it, and deletes old runs. Last it lists CGE's stages and reads the players of those taking players (the sign-ups), which admin can also ask for alone, for one tournament or one stage. One runs at a time (a Postgres advisory lock). It reads nothing but CGE's API and never applies migrations | Ratings DB input tables; publishes runs |
| **site, admin** | Astro, built and hosted by Cloudflare from `main` (previews from `dev`). One public site with sections, and admin on its own host behind Access. Types generated from the OpenAPI spec | nothing |
| **worker** *(planned)* | Everything that happens *at a time*: reminders, kick-offs, rounds, the outbox. **Exactly one acts at a time** (a Postgres advisory lock), so a rollout cannot start a game twice | app DB |

**Separate roles per purpose.** Public routes read the ratings DB through a
`SELECT`-only login, so a bug in a public endpoint cannot write ratings.
Admin's writes go through a second login that can change only what admin
edits, and sign-in's through a third that can change only players'
sign-ins, sessions and requests, and a linked member's own country and zone.
They live in the ratings DB beside the members they link to. The app DB
*(planned)* holds matches, apart from the ratings.

## Data flow for ratings

**games** (a baseline restore, or CGE's data extract, through the load
job) → **import batch** (validated; duplicates, renamed players and junk
are matched or *refused*, never silently kept) → **run**, started from admin
(the api creates a Job from the engine's CronJob) or by hand → **published**
from admin once its checks pass (a one-row switch) → the API serves it. The
analysis pages' counts (seat results by skill tier, games and pairs per
format) are counted as the run is made, so a corrected result shows there
from the next run.

**How a new run reaches visitors.** Every ratings answer is at a URL that
names its run (`/v1/runs/{run}/…`), and the site asks `/v1/runs/current`
first. A published run is new URLs, so nothing is purged. Cloudflare and
browsers keep what the API's `Cache-Control` says:

| Answers | Kept for | Why |
|---|---|---|
| `/v1/runs/current` | 60 s | A new run shows within about two minutes (Cloudflare, then the browser) |
| Under `/v1/runs/{run}/`, and `/robots.txt` | 5 min | A run never changes, but its answers include player details edited between runs, and an answer's shape can change with a deploy |
| `/v1/blitz`, `/v1/community/editions` | 60 s | They change during an event |
| `/v1/countries` | a day | Changes only with a release |
| A blitz edition, sign-in, `/v1/me…`, admin, health, every error | never (`no-store`) | Changes as results are recorded, is personal, or must not stick |

### Rating runs

The engine never changes the ratings people are reading. Each recompute
writes a whole **run**, and every result table (ratings, history,
calibration) carries its `run_id`. A single row, `current_run`, names the run
the API serves. Publishing is changing that row in one transaction, and
rolling back is pointing it at the previous run. Only a run whose checks
passed (`status = 'complete'`) can be current: the schema refuses anything
else.

A run records its **cause**: the engine version and a fingerprint of the
input matches. A few recent runs are kept, so two can be compared before
one is published.

**Games on the same day are processed in chronological order**, because
GlickoD sets a newcomer's starting rating from their first 15 games. The engine
orders games by date, then by CGE's finish time (`finished_at`) when known,
breaking ties and pre-CGE games (date only) by load order (`match_id`).

**Tournament results** (standings, podiums, Hall of Fame, each player's
achievements) are derived by the engine from matches and the tournament
rules. Organisers record what matches
cannot show, such as seeding and official rulings, in the admin site, scoped
to the series they run.

## The ratings database

PostgreSQL. **The exact schema is
[`backend/migrations/ratings/00001_schema.sql`](../backend/migrations/ratings/00001_schema.sql)**
(every table, function, index, grant and starting row), plus any numbered
migration after it (goose, plain SQL). To see the tables, apply them to an
empty database (`go run ./cmd/load migrate`) and use `\d` in `psql`. A
database is rebuilt from scratch from an export (README, "Rebuild a
database from scratch"). What follows is the shape, which changes only when
a new kind of data arrives.

```mermaid
erDiagram
    import_batches ||--o{ games : "loaded by"
    import_batches ||--o{ refused_rows : "refused by"
    series ||--o{ tournaments : has
    tournaments ||--o{ stages : has
    stages ||--o{ groups : has
    groups ||--o{ games : "played in"
    groups ||--o{ group_members : has
    games ||--o{ seats : "one per player"
    players ||--o{ player_accounts : "CGE accounts"
    player_accounts ||--o{ seats : "played"
    series ||--o| settings : "defaults"
    tournaments ||--o| settings : "overrides"
    stages ||--o| settings : "overrides"
    rankings ||--o{ ranking_series : "counts"
    series ||--o{ ranking_series : "counted in"
    rankings ||--o{ rating_runs : "computed as"
    rating_runs ||--o| current_run : "published as"
    rating_runs ||--o{ RUN_RESULTS : "writes"
    RUN_RESULTS {
        int run_id "every result row names its run"
    }
```

A **series** (International, World Championship) holds **tournaments** (a
season or a year), each in **stages**, each in **groups** of **games**. A
**seat** is one player in one game: their culture (never negative), their
**place** (finishers by CGE's standing, then resigners, the last to resign
highest, then timed-out players, tied last) and how they finished. A
**setting** (points per place, time-out penalty, tiebreakers) sits on a
series and may be overridden by a tournament or a stage; a stage of a CGE
tournament holds CGE's own, from its extract. Two views put this
together: `stage_settings` (each stage's settings, resolved) and
`game_lines` (one row per game, its seats in seat order and each seat's game
points). The engine rates who placed above whom, and scores standings from
game points.

The tables fall into these groups:

| Group | What it holds | Tables (examples) | Written by |
|---|---|---|---|
| **Games** | Every game and its seats: players, culture, place, outcome, CGE game, account and times; its state (played, never played, unconfirmed, running, prepared). A seat CGE holds no player for is a player removed from the game: the load leaves it out. The engine still rates no pair with the name "Unknown player", which an earlier load gave such seats. The input to every run | `games`, `seats`, `players`, `player_accounts`, `import_batches`, `refused_rows` | load job |
| **Catalogue and recorded facts** | Series, tournaments, stages and groups with their settings; what counts towards which ranking; and what games cannot say: official placements, divisions, podium and title overrides, rules, notes, cards, regulations, stories, CGE's own standings, community points | `series`, `tournaments`, `stages`, `groups`, `settings`, `rulesets`, `rankings`, `ranking_series`, `cge_tournaments`, `tournament_official_placements`, `tournament_cards`, `community_scores`, `badges` | load job, admin |
| **Runs** | One row per computation: its ranking, engine version, input fingerprint, status, progress, whether it is protected; and which run each ranking publishes | `rating_runs`, `run_progress`, `current_run` | engine, admin |
| **Run results** | Everything a run computes, each row keyed by `run_id`: ratings and history per model and format, the 1v1 pairs, each player's record and rank per format and year, their rank at each rating date, and seat statistics, the analysis pages' counts, calibration, titles, tournament standings, boards, records and achievements, the community leaderboard | `player_ratings`, `rating_history`, `pairwise_matches`, `player_year_records`, `player_year_ranks`, `player_period_ranks`, `player_seat_stats`, `seat_tier_stats`, `run_format_counts`, `player_titles`, `tournament_standings`, `points_tables`, `tournament_records`, `community_rankings` | engine |
| **Admin** | Who may use admin and with which role; an audit of every admin change and of players' changes to their own sign-ins and blitz games, which names members and accounts by id and a change by the fields it set, never a member's details; admins read it on admin's Audit tab | `admins`, `admin_audit` | admin |
| **Features** | Who each feature admin can hide is shown to | `feature_settings` | admin |
| **Members and sign-in** | Everyone who takes part in what the community runs, and how players sign in: their accounts, each way in to one, sessions, tournament sign-ups waiting for an account to be linked, and emailed sign-in links | `members`, `accounts`, `logins`, `player_sessions`, `tournament_sign_ups`, `email_links` | load job, admin, players |
| **Sign-ups on CGE** | CGE's tournaments shared with us, their stages with CGE's state for each and when each started and finished, when CGE was last asked of each tournament, and a stage's players as CGE's API last gave them: CGE's id and login for each, where they stand (invited, asked to join, joined, waiting, declined, blocked, not taking part) and since when, in CGE's order. A stage that takes players is read again each time and its players replaced; one that has started keeps its last read; a finished stage's players are read only when admin asks for them. How many players a stage takes comes with its players. Admin reads them all; the site's current tournaments show those who joined or wait | `cge_sign_up_tournaments`, `cge_sign_up_stages`, `cge_sign_ups` | sync |
| **Blitz** | Each blitz edition, its entrants, rounds and games, and the Swiss rounds an entrant skips | `blitz_editions`, `blitz_entries`, `blitz_waiting_list`, `blitz_rounds`, `blitz_matches`, `blitz_cge_games`, `blitz_skips` | admin, players |
| **Challenges** | The single-player challenges, the dominations entered for them, and the weekly challenge's winners | `challenges`, `challenge_entries`, `challenge_weeks`, `challenge_week_places` | load job, admin, players |

Patterns that hold across the schema:

- **Runs, not overwrites.** A result table never changes a published run's
  rows. A protected run cannot be deleted
- **One partition per run.** Every run result table is partitioned by
  `run_id` (`<table>_run<id>`): a trigger on `rating_runs` adds a new run's
  partitions, and `delete_run` drops them, so deleting a run leaves nothing
  to vacuum. The engine vacuums its run's partitions before the run can be
  published, so the player pages read a run's pairs and history from their
  covering per-player indexes alone. A run result table is one with a
  foreign key to `rating_runs` `ON DELETE CASCADE`; a test fails one that
  is not partitioned by run
- **A player's rows are read together.** What a player page counts over many
  games (seat statistics, records by year) is counted once as the run is
  made; a player's tournament records are written together. When a run is
  published, and after each engine run, `prewarm_player_pages` loads what
  the player pages read for the current run into the database's memory, and
  the server reloads its memory after a restart (`pg_prewarm`)
- **Facts are keyed by name** (tournament or series, season, player), not by
  foreign keys to games, so a recorded fact survives a re-import of the games
- **The export is the import.** Every input table (Games, Catalogue and
  recorded facts, admin's settings) is exported as CSV with a manifest
  (`go run ./cmd/load export`, or **Download all data** in admin) and
  restored whole by `load restore`. Personal data (`admins`, `admin_audit`, the
  blitz tables, players' sign-ins, sessions and requests) and
  `refused_rows` are left out, and of `members` only the name, its ids and
  the country are written (the manifest names the columns); a test
  enforces it. A backup (`load backup-to`, the nightly job) holds every input
  table whole, members included, and is encrypted
- **Roles:** `ratings` owns the schema (load job, engine); `ratings_read`
  may only `SELECT` (the api's public routes); `ratings_admin` may write
  only admin's tables (the api's admin routes); `ratings_player` may write
  only sign-ins, sessions and a linked member's
  country and zone (the api's player routes). Anything more a player may
  do, such as saying they are ready for their blitz game, is a `SECURITY DEFINER`
  function granted to `ratings_player` alone, which checks the session and
  that format's rules before it writes; the shared writer behind it,
  `write_game`, is granted to nobody. Reading is the same: a player sees
  everything kept about them (`GET /v1/me/data`), and the member fields the
  login cannot select, such as the email, come through `own_member`, which
  returns the session's own member and no other. A linked member's Discord
  name is their Discord sign-in's whenever they have one, so a name an
  organiser typed is a pre-fill, and an empty email is filled from their
  sign-ins (`fill_member_from_logins`, for both the player and admin logins).
  A name changed this way, and a way in added or removed, is audited by ids. The api checks each login's limits
  when it starts, and refuses to serve with one that can do more

The **app database** *(planned)* will hold tournament
matches, the Pulse queue and their own notifications, with its own
migrations in `backend/migrations/app/`.

## Site content

Text pages and cards (the FAQ, the methodology, the analysis commentary)
are MDX files in `web/site/src/content/`, changed by pull request. MDX is
used across the whole site so there is one way to write content: Markdown
for prose, maths in `$…$` rendered to MathML by KaTeX at build (no maths
script in the browser), and HTML with classes or small components where a
page needs styled boxes or tables. A new page is a new file.
Interactive parts write maths the same way, as TeX, through a small
`<Tex>` component that runs the same KaTeX in the browser.

### Features we can hide

Admin's Features tab shows a feature to nobody (Off), to signed-in admins
and organisers alone (Admins only), or to everyone (On), with no deploy.
**Only a feature we may want to hide gets a setting**, such as a large new
one to try on the live site first. Most changes need none, and each setting
is one more state to think of.

The API decides. A hidden feature's routes answer 404, and `/v1/features`
(open to everyone) and `/v1/me` (an admin's own) tell the site what to show.
A feature nobody has set is off, and so is every one while the settings
cannot be read. The site's code and this list are public: a setting hides a
feature, it does not keep it secret.

**To put a feature behind a setting:**

1. Add it to `All` in `backend/internal/features/features.go`: its key, its
   name and description for admin, and its public and player routes. Admin
   routes are left out, as only admins and organisers reach them. A public
   route that changes something belongs under `/v1/me/`, whose gate checks
   where a request comes from
2. Give its menu entry, or its whole section, in
   `web/site/src/lib/nav.ts` `feature: '<key>'`
3. Wrap each of its pages in `FeaturePage`, and make its requests with the
   `fetch` that passes on: it sends the session cookie while only admins see
   the feature
4. On a page everyone sees, draw a tab, panel, button or link of the
   feature only when `useFeature(apiUrl, '<key>')` is not null, and make its
   requests with the `fetchFn` that gives

5. A part of the feature on another feature's route, such as a field or a
   filter, is hidden by its handler: list the route in the feature's
   `Parts`, and have the handler leave the field out, and answer a filter
   with 404, unless `featureShown(ctx, '<key>')`. While only admins see the
   feature, an admin's answer is never cached and every answer varies by the
   session cookie; the page asks with `useFeature`'s `fetchFn`
6. Text in a content page (MDX) goes in `<div data-feature="<key>" hidden>`,
   which the site's header shows to whoever sees the feature. It is hidden,
   not refused: keep the feature's data out of it

A new route of the feature goes in its `Routes` in the same pull request;
a test lists every card route against `game-cards` as an example.

**Once it stays**, set it On, then remove the setting in two pull requests:
the site's and the handlers' parts first (steps 2 to 6), then the entry in
`All`. The other way round, the site hides the feature until its own deploy lands. Its row in
`feature_settings` does nothing by then; never use the key for another
feature, which would start with the old setting.

### Blitz tournaments

A blitz tournament is an ordinary tournament whose series has the **Blitz**
setting: organisers run it from admin's Blitz tab, a round a week, in the
format CGE's US Open uses (Swiss rounds, then a knockout). Admin holds each
edition's format and tiebreak seed (`blitz_editions`), its entrants
(`blitz_entries`: a member, in or dropped, shown on the site once
entered), added one at a time by searching the members and the players the ratings know (a player
who is no member yet becomes one, in the ratings' spelling), and its rounds (`blitz_rounds`, `blitz_matches`):
paired by the api (`internal/blitz`: equal points, never the same opponent
twice, the best time-zone fit within a score group, the bye to the lowest
in the standings without one), changed by hand, then published. A Swiss
pairing never repeats: when the score groups leave players who have all
met, the whole field is searched for a round without a repeat, and a round
that cannot avoid one is refused (fewer Swiss rounds then go on to the
knockout). Admin warns when the Swiss rounds pass half the active entrants,
the most that can always be paired. Pairing a
round already made pairs only the players it leaves out, keeping the rest
as they are, so a late entrant joins a round still in play. An entrant who
has played (a result, or a bye in a published round) and withdraws is
dropped: their results stand and they are not paired again. One who has
not played is removed instead, coming out of the Swiss round they are
paired in and leaving their opponent for Pair to fill in. An entrant may
skip the next Swiss round (`blitz_skips`, by round number, so the round can
be deleted and paired again without them): they are left out of its
pairing and score the edition's skip points for it, and the site lists
them under the round.

**Stepladder finals.** The knockout is a bracket, best seed against worst,
unless the edition's format makes it a stepladder (`blitz_editions.stepladder`,
a top 8 only), which takes four rounds: seeds 5 v 8 and 6 v 7; then seeds 3
and 4 join the two winners; then 1 and 2, in the semi-finals; then the
final. A seed sitting a round out is a match with a slot and a seed but no
opponent, so each round holds everyone still in and the next is paired from
it alone. Once a round has both its winners, the higher of the two seeds
joining next chooses which one to meet, on the edition's page; the database
checks it is theirs to choose (`choose_blitz_opponent`) and keeps it on their
bye (`blitz_matches.chosen`). Pairing the next round follows the choice, or
gives them the lowest seed left when none was made, and an organiser may swap
the two opponents while the round is a draft.

**Sign-ups and the waiting list.** Players sign up on the site while an
edition's sign-ups are open, and only with a CGE sign-in, since CGE makes
the games for their CGE login; admin cannot enter anyone without one
either. An edition may have a player limit (`tournaments.sign_ups_limit`).
Past it, or past the closing time, players join its waiting list
(`blitz_waiting_list`, first come first), and while round 1 is unpaired a
place given up (a withdrawal, a removal, a raised limit) goes to the first
of them. Once round 1 is paired, an organiser may swap a waiting player in
for an entrant who has played nothing: the waiting player takes over the
entrant's round 1 match and starting rank. Joining the list and swaps stop
three days before round 1's deadline, or when round 2 is paired if round 1
has none. The database decides all of it (`sign_ups_state`, `blitz_join`,
`blitz_fill`); Go and the pages pass it through.

**Games made on CGE.** Every blitz game is made through CGE's API, as
Pulse's are and at Pulse's settings (superBlitz, the mixed card set, digital
rules), set in code. Each player of a match says they are ready for its next
game (`blitz_ready`); a ready lasts five minutes (`blitz_ready_window`), and
once both are ready inside it the game is due a minute later
(`blitz_cge_games`). The api's blitz games step, one api at a time by an
advisory lock, creates and starts each due game with the first player in
seat 1: by lot in games 1 and 3, and in game 2 whoever went second in game 1.
It follows the games being played and records each finished one as a result
(below), with CGE's game code as its share code. These games reach us only
this way, never through CGE's extract or sync. A game CGE refuses or cancels
fails, and its players say they are ready again. Each recorded game is posted
to the endpoints taking `blitz_report`, and the
player's own match (`/v1/me/blitz/…`) and the edition's pairings say where
its game stands; a game's code is shown only once it is finished. The players
who chose Pulse's Discord or push alerts are told once when their opponent is
ready (`blitz_cge_games.nudged_at`, again after a lapsed ready) and once when
the game is starting (`told_at`). An organiser's reset fails the match's games
on CGE, so a replay is a new game there. One game the step cannot record is
logged and failed, and the others go on. Players do not report games: each
records itself, and an organiser may still enter a game by hand or rule on
one played.

**A result is a game.** A played game is written to `games` and `seats`
under the edition's stage "Round N", from an `import_batches` row of
source `admin`, with the time it finished (entered on the clocks of a zone
or region, stored in UTC; its `date` is that time's UTC day, as for the
games CGE's data brings), so the tournament's page shows it at once and a later CGE
extract load matches it by share code instead of adding a copy (a game
recorded without a code has nothing to match it by); recording
the match again corrects that one game. Every result gives each player's
turn, stored as the seat's `starting_position` (0 for who went first), so
game lines and seat figures follow the order they played in; a game
recorded before turn order was asked for has none, and counts in pairing
order until an organiser adds it. A result in the latest round can
be reset, a match's or the whole round's: the game goes with its seats and
batch, through `delete_blitz_game`, since the admin login cannot delete
games itself. Resetting the edition removes every round and game and puts
everyone back in. A ratings run that included a game reset loses its rows
for it, and is made again to bring its pages up to date. The match keeps the result (a win,
a draw or a double loss) and, when the organisers decided it instead, their
ruling and its reason (a ruling may overrule a played game). The next round
is paired only once every match has a result. The standings are computed
on read from the published Swiss rounds (`internal/blitz`, the same for
admin and the site): points, then the tie-breaks of
[FIDE's regulations](https://handbook.fide.com/chapter/TieBreakRegulations032026)
for Swiss tournaments, Direct Encounter (Article 6) and then Buchholz
(8.1), with unplayed rounds counted as Article 16 says (a bye, a forfeit or
a round not paired is a game against a dummy with the player's own score; an
opponent's rounds after dropping out count as draws), and last a draw from
the edition's seed. A result the organisers ruled with no game played is a
forfeit; a resignation or timeout is a played game. For this the
admin login may insert and update games, seats, players and stages; it
still cannot delete games, players or runs, and the api refuses to start
if it could.

**The knockout** follows the last Swiss round, and the same Pair makes it:
the top of the standings, the best seed against the worst, then each
round's winners until the final. Each knockout match keeps its place in
the bracket (`blitz_matches.slot`): the winners of slots 2k and 2k+1 meet
in slot k of the next round. It also keeps its players' seeds, their
places in the Swiss standings when the knockout began, so a later
correction to a Swiss result never moves the bracket. A knockout round
follows the bracket, so it is never changed by hand, and it may repeat a
Swiss pairing; the one exception is a player who dropped from a match still
to play, whom the round's reserve (the best Swiss place among active
entrants not in it) or a wildcard (an entrant, or anyone entered on the
spot) replaces in the same slot with the same seed. A knockout match needs a winner: a drawn game stays a draw
as a game and sends the higher seed through, and a ruling there names the
winner. The standings count the Swiss rounds only. The champion is
the winner of the published final, worked out on read; once the knockout
has a round, the edition's format no longer changes.

The site's `/blitz` shows the editions, each one's knockout and champion,
its standings, the published Swiss pairings with their results, and who is
in, each with their country's flag. A ruling's reason stays in admin.

Blitz belongs to the root site, not to the ratings: the header on the home
page and `/blitz` lists the root site's sections (Ratings, Blitz, Challenges), and
everything under `/ratings/` keeps the ratings' own menu and footer.

### Members

Everyone who takes part in anything the community runs is a **member**
(`members`), apart from the ratings' `players`, which the engine's data
alone defines. A member is keyed by their TTA username exactly as in the
app, unique without case; the CGE account (`cge_user`) and ratings player
(`player_id`) are attached as they become known. Adding a member whose
name a CGE account or the ratings know takes their spelling and their ids;
after every data load the load job matches members to the accounts and
players it brought by name, and renames a member with an account to that
account's current name, so a CGE rename follows through. Admin may enter a
CGE id by hand. The ratings never make or change a player from a member.
A player's country lives on their member alone: every page's flag is the
member's, and a player who has signed in sets or clears their own.

A member also carries a Discord name, an email (so organisers can reach
players who have no Discord), a country (one of ISO 3166's two-letter
codes, or XK for Kosovo; the site has a flag for each, from
[Flagpedia](https://flagpedia.net), whose flags are public domain), a time
zone (an IANA zone; until that is known, a region such as US East, which
keeps one of its cities' time, or Unknown, paired as UTC), and a
**community ban** with its reason, which stops them being entered in an
edition and leaves their games and ratings alone. Admins and organisers
add and edit members; bans and removals are admins' only, and a member in
an edition cannot be removed. Blitz entrants are members: an entry holds
only the edition, the status and a `member_id`.

**Personal data never leaves admin**: the public role has no `SELECT` on a
member's Discord name, email or ban, so no public route can read them, and
the export holds only a member's name, ids and country. A blitz tournament's
entrants, organisers, rounds and results are in it; its Discord threads are
not.

### Challenges

The game's single-player challenges and the dominations players enter for
them, at `/challenges/`. They came from the community's Challenge
Highscores site, whose pages they keep: the highscores (`/challenges/`),
a page per challenge (`/challenges/<id>/`, built with its link preview),
the players, a player (`/challenges/player/?name=`), comparing two, the
weekly winners and submitting, linked by a row of tabs under the header.

- **The challenge list is committed**: `web/site/src/data/challenges.json`,
  in the game's order, with each challenge's picture in
  `web/site/public/img/challenges/<id>.jpg` and each group's background in
  `img/groups/<group>.jpg`. They are CGE's material, made from an installed
  copy of the game and shown with CGE's agreement. The load job copies the
  list into `challenges` (`load challenges <file>`); a challenge that has
  entries cannot be removed
- **An entry** (`challenge_entries`) is one domination for one challenge:
  the member it belongs to (by TTA username), the name it was entered under
  (an imported entry whose name matches no member keeps only that until an
  admin links it), the account that submitted it, a proof link, when, and
  where it came from (`sheet` or `web`, the old site, or `site`, made
  here). Admins mark an entry hidden with a reason, bugged, or its proof
  checked, correct its domination or proof, and move everything under a name
  (a misspelling, or a member the import made) to the member it belongs to;
  each change writes its audit row. A linked
  player, not banned, submits their own through `submit_challenge_entries`,
  which checks their session as `blitz_ready` does. A proof must be a
  message link in the TtA Discord server: `challenge_proof_url` in the
  database is the one place that rule lives, and writes the link the one
  way, for players' submissions and admins' corrections alike. The old site's entries
  are imported with `load challenge-entries <file>`, its admin list as
  JSON: it replaces every imported entry, and links each name to the member
  of that TTA username, ignoring case only, adding a member for a name that
  has none (spelt as the player of that name is, when there is one); it
  never touches entries made here
- **The weekly challenge** (September 2024 to July 2025) is a finished event:
  each week's challenge and the names that won or came second, loaded whole
  with `load challenge-weeks <weekly.json>` from the data repo, each placing
  linked to the member of that TTA username as entries are (admin's name
  merge moves placings too)
- **The rules** are in `internal/challenges`, with their tests. The score is
  a **domination** in everything players read, as in the game. An entry is
  **verified** when it links a message in the Through the Ages Discord. A
  **bugged** entry, made through a since-fixed game bug, is listed but never
  counts. A negative domination ranks as it is but counts as 0 in sums and
  percentages. A challenge's **record**: each player's best counts (their
  highest, a verified one winning their own tie, then the earlier); of
  those, the highest holds it, and of equal ones the earliest. A player's
  **rating** averages each best as a percentage of the record over every
  challenge, an unplayed one counting 0; their **total** adds their bests up
- **Routes**, each public one cached a minute and taking `verified=false` to
  count every entry: `GET /v1/challenges` (the highscores),
  `/v1/challenges/{id}` (a board), `/v1/challenges/players`,
  `/v1/challenges/players/{name}` (with `as_if_verified`),
  `/v1/challenges/weekly` and `/v1/challenges/entries` (to download, and
  `/v1/challenges/entries.csv` as a CSV file);
  `POST /v1/me/challenges/entries` to submit; and for admins and organisers
  `GET /v1/admin/challenges/entries?view=` with what looks wrong
  about each entry, `PATCH /v1/admin/challenges/entries/{id}` and
  `POST /v1/admin/challenges/names`. Pages ask for what they show; the
  rules run in Go, never in the browser
- **Personal data**: the public role cannot read an entry's account, hidden
  reason, checked flag or source, and the site never sees a hidden entry.
  The export holds the challenges, the weeks and every entry, but never an
  entry's account or hidden reason; a backup holds them whole

The site's pages are the `Challenge*.tsx` components under
`pages/challenges/`, their decisions in `lib/challenges.ts`,
`lib/challenge-*.ts` and `lib/record-chart.ts`; admin's is the Challenges
tab (`ChallengesPanel.tsx`).

### Player sign-in

A player signs in on the site with Discord, Microsoft, Google, a CGE
account or an emailed link. Discord's scope is `identify`: their id, username and
display name, never their email. Each way a player signs in
is a **login** (`logins`): the provider, its id for them, their names
there, and the member it is linked to. A login is linked to a member in
one of two ways:

- **By the recorded Discord name**: at sign-in, a login not yet linked is
  linked to the one member whose recorded Discord name is its username
  (ignoring case and a leading @), unless that member is banned or already
  has a Discord login
- **By their CGE account**: a signed-in player connects the CGE account
  they play with (below), and is linked at once to the member its login
  names, added when there is none. A first sign-in with CGE joins the
  account already linked to that member, when it has no CGE login yet

A login an admin unlinks is not linked by name again. A banned member's
login cannot sign in.

A player can also sign in with **any Microsoft account**, personal, work or
school (scopes `openid profile email`). The api checks the ID token itself:
Microsoft's signature, this app's audience, expiry, the nonce, and an issuer
naming the token's own tenant. The login is keyed by `sub`, Microsoft's id
for the account in this app alone, and keeps the account's name, and its
email when Microsoft vouches for it: a personal account's, which Microsoft
made it prove, or a work or school account's whose domain its directory
verified (`xms_edov`).
A player can sign in with **a Google account** the same way (scopes `openid
email profile`): Google's signature, this app's audience, expiry, the nonce,
and Google as the issuer. The login is keyed by `sub`, the account's Google
id, and keeps its name, and its email when Google has verified it
(`email_verified`).
Either email is for writing to the player: it never links a login to a
member, though it fills a linked member's empty email like an email
login's address.
A player can sign in with **their CGE account**, or connect it to an
account they are signed in to (`/v1/auth/cge`): the
same code flow with state and PKCE at CGE Account, asking for `profile`
(their login) and `games` (their leave to be put into games). CGE answers
with the login, which is the TTA username, so nothing is typed and
nobody approves it, and with its id for the player: one it makes for this
site alone, which never changes. The login is kept as a login of provider
`cge` keyed by that id, never by the name, since a deleted account's name
can be registered again by someone else; CGE's tokens are dropped once
both are read. It is refused when that member is
another account's, or the account is another member's. Where no CGE
application is configured, the page offers nothing.
The api exchanges at most 5 sign-in codes a minute for one visitor, and 12 a
minute with CGE in each process, so replayed callbacks cannot spend a
provider's allowance for this api's address; past either, the browser goes
back with `signin=busy` and the provider is not asked.
A player can also sign in with **a link emailed to them** (`email_links`),
sent through Resend once a Turnstile check shows a person asked. The link
opens a site page that posts its token to the api only when the player
asks, so a mail scanner opening it spends nothing. A link works once,
within the hour, and a newer one replaces it; an address is sent at most
5 a day, and all addresses 90 between them. Only the token's hash is
stored. A signed-in player adds an address to their account the same way. Sessions (`player_sessions`) are server-side: the
browser holds an opaque token in a cookie on the API host, and the database
only its hash; a session ends at sign-out or after 30 days unused. A
player sets their own country and time zone: on their member once linked,
until then on the login, where whoever answers the request sees them, and
the link moves them to the member. A first sign-in opens the account page
to add these details; later ones go straight back to the page signed in
from. A signed-in admin or
organiser is shown the way to admin, which still checks Access.

### Tournaments: data, not code

Everything that differs between tournaments is a row that admin edits, so
a new or renamed tournament needs no code change:

- **What it is**: `tournaments.kind` (league, cup or ladder) and, for a
  league, `top_divisions`, whose final standings make its podium
- **How its podium is worked out**: its **ruleset** (`rulesets`), or a
  season's own where its rules differed. A ruleset says where a podium
  comes from (a final, the last stage's top group, points over every
  stage, a team tournament's final, where partners share their team's
  place…), whether players rank by points or by matches won, which
  tiebreakers split them, and whether players still level share the place
  or leave it open. The engine reads it at each run, so results follow
  from the games. Admin sets a podium by hand only for a ruling the games
  cannot show
- **Which points tables it has**: `series.points_tables`, one for each
  group, one for a whole season, or none. Each run works them out into
  `points_tables`, every player of a group in its ruleset's order. A stage
  played as one pool in two parts (`stage_pools`: the first part's points
  that skip the second, and how many more go straight through when the
  organisers need an even number) also says who is through,
  still playing for a place, or out, and has a table of each part
- **Which teams play it**: `teams` and `team_players`, a season's named teams,
  and `stages.team_scorers`, how many of a team's players count in a stage.
  Each run adds their points up into `team_tables`, one table for the groups
  the same teams are spread over, in the order the ruleset's
  `team_tiebreaks` gives. `team_rulings` hold the organisers' order of level
  teams, with the reason
- **Who has how many chips**: a tournament played for them, such as the Poker
  Cup, has its rules (buy-ins, prizes, cashback) in the engine's
  `chip_counts.py`, by CGE's id. A table's stake is the first word of its
  group's name. Each run works out `chip_counts`: every player's chips after
  each stage, what they have in play, and who is out and why
- **What the organisers ruled on a game**: a `ruling` in `game_changes`, with
  the points each player gets in `game_ruling_points`. `game_lines` gives
  those points in place of the stage's, so standings and podiums follow at
  the next run. Scores and places stay as played, so ratings do not move.
  The site shows the reason beside the game
- **Who won a stage, where games cannot say**: `stages.champion_id`, for a
  tournament that keeps a champion a stage, such as a ladder's round. Admin
  or the organisers' record sets it, and the next run names that player over
  the one the games give
- **How it presents itself**: its card (icon, short description,
  information box, page subtitle, cadence), Format & Regulations, and
  stories
- **What counts towards ratings**: the tournament, each season, and the
  player counts rated
- **Where it came from**: tournaments, seasons and stages keep an
  `original_name`, the name they were imported with, so renamed data can
  still be matched against new imports

Every tournament page is the same components in the same order: the
header (`TournamentHero`), Format & Regulations beside the Trophyboard,
stories, highest scores, one Stages panel and one "Champions & Seasons"
table. The cards on the Hall of Fame and Every Tournament are one
`TournamentCard`. A panel with nothing to show is left out rather than
switched off per tournament.

Hard-coded content is limited to what is not one tournament's: the Hall of
Fame's own text and its circuits (Grand Slams, Ladders), which group
several tournaments.

### Look and type

The ratings site keeps DANeo's design. What is shared lives in two places:

- **Tokens** in `web/shared/styles/tokens.css`: the four font families (Cinzel
  for titles and table headers, Marcellus for buttons and labels, Source Serif
  for reading, Inter for numbers), the colours (see [Colours](#colours)), and a
  text size for each role (page title, card title, subheading, body, table
  header, table cell, label). Use a token before writing a new value
- **Components** for anything that appears on more than one page:
  `Segmented` (a row of buttons choosing one value, in each page's look),
  `SearchBox`, `FilterInput`, `PlayerLink`, `ScrollTable`, `Waiting` (loading
  and could-not-load messages), `TournamentCard` and `TournamentHero`

A page's own layout stays in that page's stylesheet; its colours are roles.

### Colours

`tokens.css` has two layers. The **palette** names each colour by how it looks
(`--gold`, `--violet`, `--parchment`) and is used only inside `tokens.css`. The
**roles** below it name what a colour is for (`--text-accent`, `--player-name`,
`--medal-gold`, `--tier-m`, `--model-daneo`, `--overlay-surface`), each pointing
at the palette. Pages, components, charts and the FAQ's MDX use only roles.

- **A meaning has one role.** Tiers, medals, results, rating models and
  tournament places each have their own, so one colour never means two things
  on a page, and changing one meaning never moves another
- **A mode is a block of overrides.** A light or colour-blind mode redefines
  palette colours or roles in one place; nothing outside `tokens.css` holds a
  colour it would miss. Charts read roles when they draw
  (`documentTokens` in `web/site/src/lib/chart-theme.ts`), so they would
  redraw in a mode's colours
- **Checked, not remembered.** `checks/colour-tokens.sh` fails CI on any colour
  value, `color-mix()` or palette token outside `tokens.css` (CSS, Astro,
  TypeScript, MDX), and on a token no file defines. Its few allowed values
  are listed in the script, each with its reason.
  `web/shared/src/tokens.test.ts` checks every text role against the surfaces
  it is drawn on, at WCAG AA (4.5:1, 3:1 for large text)

### Web tests

Tests cover what the page does, not how it looks. A component stays thin:
its decisions (what to show, in what order, which fallback) live in a
function in `lib/` with a Vitest test. There are no render or DOM tests,
so a change to markup, styling or wording changes no test.

## The community's data outlives the site

Every input table can be exported as CSV and restored whole (see [the
ratings database](#the-ratings-database)): **the export format is the import
format**, and **it contains no personal data**. Today the maintainers keep
baselines in a private data repository. *(Planned: the worker publishes
exports on a schedule to a public data repository, so anyone can rebuild an
instance from the public backup alone.)* Operational backups, which hold
personal data, are separate and private.

## Time

Instants are `timestamptz` in UTC, and each player has an **IANA timezone**
name, never an offset. The browser's timezone only pre-fills the setup form.
Times are rendered in the viewer's zone.

## Notifications *(planned)*

An **outbox** row is written in the same transaction as its cause. The worker
sends it and records the result. A crash between those steps causes at worst a
duplicate, never a lost message. Channels are a Discord DM from the bot on the
TTA community server and email via `mail-relay`.

## Trust boundaries

- **Admin is behind Cloudflare Access**, signed in with Discord through
  our own OIDC Worker; the api verifies the Access JWT on every admin
  request, and a person's level (owner, admin, organiser, tester; a
  tester never enters admin) is decided there: by the role the person
  holds in the community's Discord server, asked of Discord and kept for
  a minute. The api copies those levels into its `admins` table every
  minute, so the public site follows them too, and keeps the last copy
  while Discord does not answer. An installation without a Discord
  server set up uses admin's own list instead. The
  public site and API need no sign-in
- **Player sign-in proves a Discord, Microsoft or Google identity, or an
  email address**: the authorization code flow with `state` and PKCE (and
  a checked ID token for Microsoft and Google), or a one-time link to the
  address; anything wrong leaves the player signed out. The session cookie
  is opaque, host-only, `HttpOnly`, `Secure` and `SameSite=Lax`, and no
  provider's token is kept. **The TTA username is
  linked by name or by approval** (above), not proven: a proof by email to
  the address CGE holds waits on CGE's API.
- **The player routes answer the site alone**: CORS with credentials for
  the site's exact origin, never `*`, and never cached.
- **The Discord bot's endpoint takes only Discord's requests**
  (`/v1/discord/interactions`, the api's answer to our slash commands):
  each must carry an Ed25519 signature by the application's public key
  (`DISCORD_APP_PUBLIC_KEY`), checked before anything else, and any other
  is refused with 401. So the Discord id in it is the one Discord vouches
  for, and no shared secret exists. With no key set it is a 404. A
  player's own rating is found through the player login, which already
  reads sign-ins. Replies go to the asker alone unless they share them,
  mention no one, and escape Discord's formatting, since player names are
  scraped.
- **The Movies callback takes only YouTube's hub's pushes**
  (`/v1/movies/hub`): each must carry an HMAC of its body by the secret we
  gave the hub when subscribing (`MOVIES_HUB_SECRET`), and any other is
  refused with 401. The hub's check of a request is answered only for a
  subscribe to a linked channel (or an unsubscribe from one no longer
  linked). Pushed videos are judged with the YouTube Data API, read with an
  API key limited to that API, which also says whether one is a live or
  scheduled stream. With no secret set it is a 404.
- **What Gemini is sent, and what its answer can do.** A shown video's
  title, description, channel name and day, and for one with no replay code
  up to three of its frames, go to Google's Gemini API on its free tier,
  where Google may use them to improve its products; all of it is public on
  YouTube, and nothing from our database is sent. The video's text is untrusted: the answer is held to a
  JSON schema, its tags must be in our list and its players 2 to 4 names,
  and it only ever fills in a video no admin has tagged. The container
  that fetches from YouTube holds no database login and no API key. With
  no Gemini key set, nothing is sent.
- **CSRF:** the sites and the API are same-site, so `SameSite` does not
  protect. Every state-changing request checks `Origin`.
- **Egress:** default-deny. The api reaches only public HTTPS (Cloudflare
  Access's signing keys; Discord's, Microsoft's and Google's sign-in;
  Resend for sign-in emails; Turnstile; Cloudflare's GraphQL API for the
  visit count; the YouTube Data API; Google's Gemini API) and the Kubernetes API (to start
  engine, Movies and frames Jobs); the Movies and frames jobs reach YouTube
  and Google's Gemini API on public HTTPS and the ratings DB; the worker
  *(planned)* will reach CGE and Discord. RFC1918 ranges are excluded.
- **Personal data** (Discord id and handle, optional email, TTA username,
  timezone) is **never logged at any level**. A reported error is found by
  the random request id the API sets on every answer (`X-Request-Id`);
  people see it as "ref …" in a server error's message.
- **Metrics** are served on a port of their own that the tunnel does not
  reach, and only the cluster's Prometheus may connect to it. They name
  route patterns and status codes, never a path.
- **Analytics:** the public site allows the beacon Cloudflare injects for
  its Web Analytics (`https://static.cloudflareinsights.com/beacon.min.js/`
  in the CSP's `script-src`, trailing slash included, since the beacon's
  path continues past it); it reports to the site's own origin. Cloudflare
  states that Web Analytics "does not collect or use your visitors'
  personal data" ([Cloudflare Web
  Analytics](https://developers.cloudflare.com/web-analytics/about/)).
  The footer's visit count comes from it: every hour the api asks
  Cloudflare's GraphQL API for the visits to the site's host in the last
  28 days, bots left out, with a token that can only read analytics, and
  serves the last answer at `/v1/site/visits`. It counts visits, not
  people: there are no cookies to tell a returning visitor apart, and a
  browser that blocks the beacon is not counted

## Backups

Three things exist in one place only, and each has an encrypted copy in a
Cloudflare R2 bucket of the project's own, in the EU. Every copy is
encrypted with [age](https://age-encryption.org) to the maintainers' public
key before it leaves the machine that made it; the private key is held by
the maintainers alone, outside the cluster and the repository. A bucket lock
refuses deletion of any copy younger than 29 days, whatever token asks.

- **The ratings database's inputs**: every input table (the same tables the
  export holds, plus the ones that carry personal data), nightly, by a
  CronJob in the cluster to the bucket `ttacommunity-backup`, with a login
  that can only read those tables and a token that can only write that
  bucket. A lifecycle rule deletes a copy after 30 days, so a deleted
  account is gone from backups within a month. Rating runs are not backed
  up: the engine recomputes them from the inputs.
- **The Kubernetes Secrets** of the `ttacommunity` namespace: the database
  logins, the sign-in and R2 keys, the tunnel credentials.
- **The Cloudflare settings that are not in git** (below).

The last two go to the bucket `ttacommunity-config-backup`, nightly, by a
second CronJob. It reads the Secrets from the Kubernetes API as a service
account that may read Secrets in this namespace and nothing else, and the
Cloudflare settings with an API token that can only read them; it holds no
database login. Each export is encrypted in memory and written whole, every
night, as `secrets/<time>.json.age` and `cloudflare/<time>.json.age`. Its
R2 token can write that bucket only, and the database backup's token cannot
reach it. A lifecycle rule deletes a copy after 90 days. Restoring the
Secrets is one command for a key holder:
`age -d -i <key> secrets/<time>.json.age | kubectl apply --dry-run=server -f -`,
then the same without `--dry-run`.

### When a backup does not happen

The cluster's Prometheus watches the backup CronJobs through
kube-state-metrics, and its Alertmanager posts to a maintainers' Discord
channel. A night that works posts nothing. Three alerts, each for the job
named in it:

| Alert | Fires when | Look at first |
|---|---|---|
| failed | the last scheduled run ended without a success and nothing is running (also `KubeJobFailed`, 15 minutes after a Job gives up) | the failed pod's logs: `kubectl -n ttacommunity logs job/<name> --all-containers` |
| stale | no successful run for 26 hours | whether the CronJob is suspended or the cluster was off; `kubectl -n ttacommunity get cronjob,jobs` |
| missing | the CronJob is gone from the cluster | Flux: `flux -n flux-system get kustomizations ttacommunity`, and `deploy/kustomization.yaml` |

A run that produced nothing to upload fails too: rclone runs with
`--error-on-no-transfer`, so an empty night exits 9 instead of green. None of
this shows that a copy can be decrypted; the monthly restore drill does.

### What only Cloudflare holds

The Workers and their custom domains are in git (`wrangler.jsonc`), and so
are the tunnel's routes (`deploy/base/cloudflare-tunnel.yaml`). The rest lives in
the Cloudflare account, and the export holds it under these keys. A
setting comes back from the export by hand in the dashboard, or with
Cloudflare's `cf` CLI where it can write:

| Setting | In the export | Comes back by |
|---|---|---|
| The Zero Trust organization (team domain, session defaults) | `organization` | `cf zero-trust organizations update` |
| Access applications: admin's, its hostname, session length and allowed identity provider | `access_applications` | `cf zero-trust access applications create --body` |
| Access policies: who may sign in to admin (ids and roles, hence encrypted) | `access_policies` | `cf zero-trust access policies create --body`, then the application's policy list |
| Access groups and service tokens (none in use) | `access_groups`, `access_service_tokens` | the same family of commands |
| Identity providers: the Discord sign-in Worker as an OIDC provider | `identity_providers` | `cf zero-trust identity-providers create --body`; its client secret is not exported, so set a new one on the `ttac-auth` Worker and here (README, "Admin") |
| DNS records of the zone | `dns_records` | `cf dns records create` per record |
| Rulesets: the hostname allowlist (WAF custom rule), the API rate limit, the cache rule | `rulesets.<id>` | `cf rulesets account-rulesets phases update <phase> -z <zone> --body` |
| Turnstile widgets | `turnstile_widgets` | `cf turnstile widgets create`; the new secret is rotated into the `turnstile-signin` Secret (`deploy/SECRETS.md`) and the sitekey into the site's build variables |
| Email Routing: its state, the rules, the catch-all rule, the destination addresses | `email_routing` | `cf email-routing enable`, `rules create`, `addresses create` (each destination verifies by email again) |
| The Workers' names and tags | `workers` | the Workers themselves are deployed from git (`infra/`, `web/`) |
| R2 buckets: each bucket's lifecycle and lock rules | `r2_buckets` | `cf r2 buckets create`, `lifecycle update`, `locks update` |

Not exported, so recreated by hand: every Worker secret (`ttac-auth`'s
Discord client secret, `ttac-mail-forward`'s addresses, the build
notifier's webhooks), the R2 tokens, and Workers Builds as a whole (the
GitHub repository connection, each Worker's build triggers and their build
variables), whose API refuses an account-owned token. `deploy/SECRETS.md`
and the README say where each is set.

## What it sits on

A small Kubernetes cluster (k3s) with replicated storage (Longhorn) and
Flux. Flux applies `deploy/` from `main`, and `deploy/dev/` from `dev`, as
an account that can change only the `ttacommunity` namespace. Images are
built for amd64 and arm64 by CI, on GitHub's hosted runners, into GitHub's
container registry, and pinned by digest in each overlay's `kustomization.yaml`.
Both overlays build on `deploy/base/`; dev renames it and patches its own
Secrets, hosts and labels. TLS terminates at
Cloudflare, and traffic arrives through a cloudflared tunnel.

The nodes are labelled by size (`workload-size`: small, medium, large).
The api's two replicas run on any sized node, never two on one, and a
disruption budget keeps one up while a node is drained. The tunnel's two
connectors are spread the same way, on the arm64 workers. The engine's Job
runs on an amd64 node: the large one when it is up, else a medium one.

### Failover

The ratings database runs on the large node when it is up, and otherwise
on a medium one, where its volume keeps replicas (`deploy/ratings-db.yaml`).
Kubernetes gives up an unreachable or not-ready node after 60 seconds
rather than its default five minutes, and starts the database on a medium
node, which attaches the volume's replica there. Longhorn writes every
replica before it answers, so a committed write survives; the api answers
again once it reconnects.
