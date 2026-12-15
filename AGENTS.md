# AGENTS.md: working on ttacommunity

Instructions for coding agents and the people who use them. Read it before
changing anything. Commands are given for **Windows (PowerShell)** first and
Linux/macOS (bash) beside them.

## What this is

A community platform for the board game **Through the Ages**, run on one Go
backend:

- **Ratings**: a rebuild of DANeo's Glicko community ratings site, with a
  public API. The rating math is DANeo's Python code, in `engine/`
- **Tournaments**: players in official CGE tournament matches agree start
  times; reminders go out and games start through CGE's API
- **TTA Pulse**: a blitz queue that pairs players by rating

| Path | What |
|---|---|
| `backend/` | Go: `cmd/api` (JSON API), `cmd/load` (the data load job), `cmd/sync` (the sync with CGE's API), `cmd/discord-commands` (the bot's slash commands), `internal/`, `migrations/` |
| `backend/api/openapi.yaml` | The API contract. The TS types are generated from it |
| `engine/` | Python (uv): the rating engine. Runs as a job, not a server |
| `web/` | Astro + React + TypeScript (pnpm): `site` (public), `admin`, `shared` |
| `infra/access-oidc/` | The Worker that signs admins in with Discord |
| `deploy/` | Kubernetes manifests for the home cluster |
| `scripts/` | Everything you run: dev, tests, CI. `.ps1` twins for Windows |
| `checks/` | Repo checks CI runs (comment density, secrets, digests…) |

## Getting started

```powershell
# Windows, once: allow local scripts, then install everything
Set-ExecutionPolicy -Scope CurrentUser RemoteSigned
scripts\install.ps1                         # mise, Go, Node, uv, PostgreSQL 18 (user install; -Service for a Windows service), local databases
scripts\ratings-db.ps1 ..\ttac-ratings-data\baseline   # load the data
scripts\dev.ps1                             # api :8080, site :4321, admin :4322
scripts\test.ps1                            # the tests of the areas your branch touches (-All: every test)
scripts\ci.ps1                              # what CI runs for your branch that Windows can (-All: every area)
```

```bash
# Linux / macOS (Docker or Podman for Postgres)
mise install
scripts/ratings-db.sh --native ../ttac-ratings-data/baseline
scripts/dev.sh --native
scripts/test.sh          # the tests of the areas your branch touches (--all: every test)
scripts/ci.sh            # what CI runs for your branch, its areas at once (--all: every area)
```

- **Tool versions live in `mise.toml`** (Go, Node, uv, …) and pnpm's in
  `web/package.json`. CI installs the same. Don't install a different version
  by hand
- `.env` is created from `.env.example` on first run. Its values are for
  local use only. `scripts/dev.sh` and `scripts\dev.ps1` warn when `.env`
  lacks a setting added to `.env.example` since: copy it across. In PowerShell, always dot-source `. scripts\env.ps1` to load
  it and add mise shims (`%LOCALAPPDATA%\mise\shims`) and Postgres tools to PATH
- **Postgres startup**: `scripts\env.ps1` starts Postgres if stopped. After a
  restart or crash recovery, wait for `pg_isready` before connecting if queries
  report "the database system is starting up"
- **psql: connect with a URL from `.env`**, as the scripts do, never
  `-U`/`-h`/`-p` alone: the local servers need a password, and psql waits
  at a prompt for one. With `-X -w` it never prompts or reads a `psqlrc`:
  `psql -X -w $env:RATINGS_DATABASE_URL -c "…"` after `. scripts\env.ps1`
  (bash: `set -a; . ./.env; set +a; psql -X -w "$RATINGS_DATABASE_URL" -c "…"`).
  Agents always pass `-w`, so a missing password is an error, not a hang
- **Data is never in this repo.** The maintainers keep a baseline export (every
  input table, no personal data) in a private repo in the ttacommunity
  organization: `ttac-ratings-data` (`git@github.com:ttacommunity/ttac-ratings-data.git`).
  Clone it beside this repository (`..\ttac-ratings-data`). Compute ratings after
  loading: see README, "Compute ratings"
- **The load job reads only CGE's extract and a baseline** (`cge-extract`;
  `restore`; `export` writes the next baseline), and `cmd/sync` reads only
  CGE's API. Any other change to the
  data is a one-off script kept in `ttac-ratings-data` with its inputs, in
  SQL or standard-library Python, run on a restored baseline and ending in a
  new export: never a new reader in `cmd/load` (README, "Add new data")
- **Admin in local dev**: the dev scripts run admin at http://127.0.0.1:4322.
  With `ADMIN_DEV_USER` set in `.env`, the api signs a request with no Access
  token in as that admin, and a token `dev-<id>` as admin `<id>` (to try
  other roles; the id must be in `admins`). The api refuses to start with it
  unless `ADMIN_ORIGIN` is `http://127.0.0.1:…`, `API_ADDR` is
  `127.0.0.1:…`, and it is not in Kubernetes. Add the admin once:
  `go run ./cmd/load add-admin -name "Local admin" -role admin 100000000000000001`.
  An older `.env` may say `API_ADDR=:8080`: change it to `127.0.0.1:8080`
- **Player sign-in in local dev**: with `DISCORD_DEV_USER` set in `.env`,
  "Sign in with Discord" on the site signs you in at once as that invented
  Discord account, with no Discord app. The api refuses it on the same
  terms as `ADMIN_DEV_USER`, and when `DISCORD_CLIENT_ID` is set
- **A local database from before 2026-10-06** (schema numbered past 1) does
  not take the new schema: rebuild it from the baseline (README, "Rebuild a
  database from scratch")
- **On a machine that is also a cluster node**, keep big local databases
  off its disk: a full restore there can make Kubernetes evict the cluster's
  own database. Remove throwaway containers with `podman rm -f -v <name>`,
  never a host-wide `prune`
- The Windows scripts are twins of the bash ones. **Change one, change the
  other.** CI only parses the `.ps1` files on Linux; the `windows` workflow
  runs them for real when started by hand

## Related repositories

Both private to the `ttacommunity` organisation; ask a maintainer for access.

- **[`ttac-ratings-data`](https://github.com/ttacommunity/ttac-ratings-data)**:
  the data a local database is restored from. Clone it beside this
  repository (`../ttac-ratings-data`)
- **[`cluster-access`](https://github.com/ttacommunity/cluster-access)**: how
  a maintainer reaches the home cluster with `kubectl` (tools, sign-in, the
  kubeconfig). Follow it rather than copying its steps here

## How we work

- **Boring and obvious beats clever.** A contributor who knows one of Go,
  Python or TypeScript should be able to change a file without learning a
  local framework. No custom DSLs, no code generation beyond the OpenAPI
  types, no clever abstractions
- **A new dependency is a decision.** Say why in the pull request. The
  standard library and what is already used come first
- **Vertical slices**: storage → API → page for one user need, deployable on
  its own. A change that only adds a layer is not a slice. A story brings its
  own migration
- **A rule about players applies wherever a player's name is returned.**
  List those responses from `backend/api/openapi.yaml` and check each,
  boards and records included
- **A new allowed value goes everywhere values are checked**: the spec's
  enum, Go, TypeScript and the database's CHECK constraints (a
  migration). Search for an existing value to find them all
  (`git grep -n "'SGM'"`), and test that the store accepts the new one
- **A rule about data lives in one place.** Where the database can check
  it (a `SECURITY DEFINER` function, a CHECK), it does; Go and the browser
  pass the input through and show the answer. Never the same regex in Go,
  SQL and TypeScript
- **A new section copies the site's patterns, not its old home's.** Before
  writing a download, a search or a page's meta tags, find how a sibling
  page does it (the leaderboard's CSV, the Members tab's search) and do
  the same. A section adds no build variable or environment setting: the
  sites know the API's and each other's addresses, and nothing else
- **A move that should change nothing proves it.** Save the API's JSON
  for every case before and after, and compare
- **Ask before building when something is unclear.** A question answered
  mid-implementation is a guess
- **Everything in this repo is public**, including comments and commit
  messages

### Speed

- **Make it as efficient as you reasonably can**, so the project runs
  well wherever it is hosted, small servers included. A host can be
  several times slower than your machine, and production logs every
  request over 1 s. Aim for under 0.1 s a route on your machine; over
  0.5 s is too slow. Past 0.1 s, speed a route up only where it pays
- **Know the sizes**: about 4,100 players, 205,000 games, 577,000 seats
  and 414,000 rated pairs per run. Code that scans every player for each
  player takes seconds here: sort once, use a map, or let Postgres do it
- **A page makes a handful of requests, each once.** Ask the API for what
  the page shows, not for everything to filter in the browser. Data
  several parts of a page need, such as the current run, comes from one
  shared request, never one per component: the browser's cache does not
  merge them everywhere. We fetch without a framework, so the client
  deduplicates requests, caches responses and avoids waterfalls itself,
  as [React's docs](https://react.dev/learn/synchronizing-with-effects#what-are-good-alternatives-to-data-fetching-in-effects)
  advise

### Comments: less comment than code

- A file comment says what the file does, in 1–3 lines. A function comment
  says what it does, accepts and returns (Go: start with the name; Python: a
  docstring; TS: a TSDoc line)
- Anything else is a one-liner, and only for a non-obvious *why* or a warning
- No decision narratives or incident stories in code
- `checks/comment-density.sh` measures it (about 20% inline at most, no block
  over 8 lines)

### Tests: TDD, on everything

- Write the failing test, **watch it fail**, make it pass, refactor. A test
  that passes before the code exists tests nothing
- **Test the failure paths**: the refused input, the expired token, the wrong
  audience
- **Control what you depend on**: inject the clock, config and network
  clients. No `time.Now()` below the wiring layer
- **Tests that need a database fail, never skip, when it is missing**
- **Test what it does, not how it looks.** A test changes only when behaviour
  changes, never when markup, styling, wording or data changes. No render or
  DOM tests of UI components: keep a component thin and put its decisions in
  a `lib/` function with its own test
- **A test checks what it is about**, not a whole struct or every field
- **One function, several cases: one table of cases**, not a test per case
  ([Go's guide](https://go.dev/wiki/TableDrivenTests); pytest
  `parametrize`, Vitest `it.each`). A table holds one kind of case: when
  cases need different fields, write a separate test
- **Hard-to-write tests mean hard-to-use code**: heavy setup or many fakes
  is a reason to change the code. Prefer simple stubs to mocks, test through
  the public interface
  ([anti-patterns](https://quii.gitbook.io/learn-go-with-tests/meta/anti-patterns))
- **Setup inserts rows; it never runs another feature's code.** A test
  calls production code only for what it is about. Its other data comes
  from builders that write rows with SQL (`internal/store`'s
  `builders_test.go`, `sample_games_test.go`), so removing a feature
  removes its tests and breaks no other
- **Each test builds its own data; no shared fixtures.** Nothing a test
  relies on is made by `TestMain`, another test or a file-wide setup.
  A builder takes only the values the test depends on and defaults the
  rest ([test data builders](https://blog.ploeh.dk/2017/08/15/test-data-builders-in-c/)),
  and every value a test checks appears in the test itself
- **A store test earns its database.** Logic with inputs and outputs is a
  unit test with no database. A store test is for what only Postgres
  shows: a query, a constraint, a permission or a lock that a library or
  Postgres update, a migration or another feature could break without
  anyone looking. One test per rule; a rule about every page (a hidden
  player, a published run) is one table over the readers, not a test
  per page
- **Builders make names and ids unique** (from the test's name or a
  counter), and a test checks only the rows it made, never a count over
  a whole table, so tests share one database (`shared(t)`). The store's
  tests run in parallel and in random order (`-shuffle=on`) to catch
  tests that lean on each other
- **Helpers set up; tests check.** A helper calls `t.Helper()`, cleans up
  with `t.Cleanup`, and asserts nothing about the code under test.
  Repetition that keeps a test readable is fine
  ([DAMP, not DRY](https://testing.googleblog.com/2019/12/testing-on-toilet-tests-too-dry-make.html))
- **A test that needs a database to itself** (migrations, backup,
  restore, anything that reads or changes every row of a table) takes a
  private copy (`alone(t)` or `migrated(t)`) and says why in one line
- **Never loosen a test to make it pass.** Dropping an assertion, a
  status code or a "refused requests never reach the store" check
  changes what is tested: name it in the PR
- **Test data is invented.** Never a real Discord id, handle, email or TTA
  username, and never a slice of real match data. Use ids like
  `100000000000000001`
- **Invented names in code too.** No real player as a test name, a
  default or a fallback, however well known
- **Coverage is a prompt to look, never a target.** `scripts/ci.sh` prints
  Go's. The engine's and web's are run by hand when you want them (commands
  under Engine and Web), and add no dependency. A low number is not a
  reason to write a test that asserts nothing

### Safety rules that are not negotiable

- **No credential in git, ever.** Not in code, docs, tests or commit
  messages. The git hooks (`git config core.hooksPath .githooks`; install
  scripts set it) and CI scan for them
- **Never invent a value you did not look up**: an image digest, an id, a
  version. Resolve it with a command. A plausible-looking digest is the worst
  kind of bug
- **Never log personal data**: no Discord id, handle, email, TTA username or
  IP, at any level. Log the matched route (`r.Pattern`), never the path
- **Fail closed.** Missing config, an empty audience, a missing role: refuse
  to start, never default to open. An unknown id, slug or edition is a 404,
  never a page built from defaults
- **Never render data as HTML** in the sites: no `set:html`,
  `dangerouslySetInnerHTML` or `innerHTML` with API data. Player names are
  scraped. A check fails CI on these
- **Verify a control by using it.** A header, a CSP, a permission check: prove
  it with a real request or a test that would fail without it

## Before you push

Run these in order and report each in the PR's **How to test it**. An
agent runs them itself.

1. **Run CI's checks**: `scripts\ci.ps1` (Linux, macOS: `scripts/ci.sh`).
   Red means something to fix before pushing. Like CI, it leaves out an
   area (go, engine, web) your branch, uncommitted work included, does not
   touch, and lists it under "Not covered here"; `-All` (`--all`) runs
   every area
2. **See each new test fail.** Commit your change, then put the code it
   tests back as on `main` (`git checkout main -- <file>`), run the test
   and see it fail, and restore yours (`git checkout HEAD -- <file>`).
   A test that passes on `main`'s code tests nothing
3. **Time it on the full data.** With the baseline loaded, time each
   route you added or changed:
   `curl.exe -s -o NUL -w "%{time_total}\n" http://127.0.0.1:8080/v1/…`
   (Linux, macOS: `curl -s -o /dev/null -w …`). Aim for under 0.1 s;
   over 0.5 s is too slow (see "Speed"). Open each page you changed and count its API requests
   in the browser's network tab
4. **Read your own diff.** Every file in `git diff main...HEAD --stat` is
   explained in **What it does**. A migration, an `openapi.yaml` change
   and a change to what an existing page shows are always named. For each
   field, control or piece of UI you wrote, search `shared/` and the app's
   `components/` and `lib/` for one that already does it, by look and
   purpose rather than name (see Web), and use it; the
   second hand-made copy of anything becomes a component
5. **Walk the issue's "Done when"** line by line and say how each is met.
   If something is not done, write `Part of #<n>`, not `Closes #<n>`

## Go (`backend/`)

- **The spec comes first.** Change `backend/api/openapi.yaml`, then the
  handler. `go generate ./internal/httpapi` regenerates the Go; the TS types
  are regenerated with `pnpm --filter @ttac/shared gen:api`. Commit both. A
  test checks every route is in the spec and vice versa
- JSON only; no HTML from Go. `net/http` `ServeMux` patterns, no router
  dependency. Explicit server timeouts
- **One connection pool per database role**: public routes read with a
  `SELECT`-only login; admin writes with its own narrow login
- State-changing routes check `Origin` against an exact allowlist. CORS is an
  exact allowlist, never `*` with credentials
- **Migrations**: goose, numbered plain `.sql` files in
  `backend/migrations/<db>/`. `00001_schema.sql` is the ratings schema at
  its start; a change is the next number after it. One that has reached
  `main` is never edited; fix forward. Write the `-- +goose Down`, or mark it
  `-- irreversible` with why. `TestMigrationsGoDownAndUpAgain` runs every
  Down. A migration that moves data gets its own test, that the data
  survives down and up, while its pull request is open; delete that test
  before the merge, since a migration on `main` never goes down again
  (`internal/store/ratings_test.go` shows how to migrate). The schema's shape:
  `docs/architecture.md#the-ratings-database`
- Errors: wrap with `%w` and context. An error crossing a trust boundary is
  rewritten, not wrapped (a database error can carry hosts and users)
- `slog`, JSON to stdout. A type holding a secret gets a redacting `String()`
- Tests: table tests with `name` and `t.Run`; messages read
  `got = %q, want %q`. Integration tests sit behind `//go:build integration`.
  Tests touching shared tables live in `internal/store`. The scripts reuse
  a unit test package's result until its code or the files it reads change
  (Go's test cache); `go test -count=1 ./...` runs them all
- Times are `timestamptz` in UTC plus an IANA zone name per player, never an
  offset. Test a DST change in both hemispheres
- `gofmt`, `go vet` and `go tool staticcheck ./...` must be clean;
  `scripts/ci.sh` and `scripts\ci.ps1` run all three. The pre-commit hook
  checks staged Go with gofmt, and refuses when gofmt is not on PATH (in
  PowerShell, dot-source `scripts\env.ps1` first). staticcheck and govulncheck are `tool`
  lines in `go.mod`, so they build with the project's Go. Fix the code rather than add a `//lint:ignore`; one that is truly
  needed says why on the same line

## Engine (`engine/`)

- **The numbers are the product.** `models/glicko2/engine.py` is DANeo's
  math: **do not edit it** to make something else easier. Storage changes
  go in the adapter layer. A change that *intends* to move ratings is a
  maintainers' decision, made explicitly
- **A change that moves results is a new engine version.** Bump `version`
  in `engine/pyproject.toml` and add its hashes to `engine/tests/golden.json`
  (the golden test's failure prints them): `ratings` for the ratings,
  `derived` for tournament results and titles, so a version shows which it
  moved. CI fails a change that moves results without a new version, and a
  version's hashes never change. A change to the invented season the hashes
  are taken on (`golden_season`, `golden_facts`) is a version too, with a
  `note` beside its hashes saying no real result moved. Every run records the version
- The engine reads only the database: no web code, scraping, CSV or
  spreadsheet parsing. Loading and checking data is the Go load job's work
- **Runs, not overwrites**: each computation writes a new run; publishing is
  a separate step
- Tournament results are derived from matches, with organisers' recorded
  rulings applied on top and the derived result kept visible
- Python 3.12 via uv; `uv run pytest`, `uv run ruff check .`,
  `uv run ruff format .`, `uv run mypy`. mypy checks our code (`data/`,
  `run.py`, `progress.py`), not upstream's `models/`: fix a finding in our
  code, never in the math. Slow tests are marked `slow` and run on `main`.
  Tests that touch the database require `TEST_DATABASE_URL` (which `scripts/test.ps1`
  and `scripts/test.sh` set automatically) and Go, since the load job applies
  the migrations to their database; without either, those tests fail
- `tests/` mirrors the package: one `test_<module>.py` per module
- **A rule is tested on rows passed in.** A step loads its rows, works them
  out in a function that reads nothing (`tournament_results`,
  `community_points`, `rate_pairs`, `walk_forward`), and writes the result:
  test the rule on that function, with rows from the builders in its test
  file. A test takes a database only for what a query, a view or a write
  decides (which games count, a filter, a join), and puts all of one
  query's cases in one database
- **A rule about every step is one table over the steps**
  (`tests/test_steps.py`): add a new step there. Tests that only read what
  a run wrote share runs made once (`made` in `test_run.py`, `counted`,
  `rated`); `tests/builders.py` holds what several files load
- **Coverage, by hand.** `--with` adds pytest-cov for this run only; it is
  not in `uv.lock`. The database is the tests' own, made by `install.ps1` or
  the first `scripts/test.sh` (use your `.env`'s port if it is not 55432):

  ```powershell
  cd engine
  $env:TEST_DATABASE_URL = 'postgres://ttac:local-only@127.0.0.1:55432/ttac_test?sslmode=disable'
  uv run --frozen --with pytest-cov pytest -m 'not slow' --cov=tta_ratings_engine --cov-branch
  ```

  ```bash
  cd engine
  TEST_DATABASE_URL='postgres://ttac:local-only@127.0.0.1:55432/ttac_test?sslmode=disable' \
    uv run --frozen --with pytest-cov pytest -m 'not slow' --cov=tta_ratings_engine --cov-branch
  ```

  Upstream's `models/` is in the report; we do not add tests to it

## Web (`web/`)

- pnpm through corepack: `corepack pnpm install`, `corepack pnpm test`,
  `corepack pnpm lint`, `corepack pnpm check`, `corepack pnpm build`
- **`check` is two checks a site**: `tsc` for the TypeScript, which reaches
  `shared` through the site's imports and rechecks only what changed, and
  `astro check` for the `.astro` files (`tsconfig.astro.json`). eslint keeps
  a cache too (`node_modules/.cache`); delete it to lint every file again
- **The tests' files share one module registry** (`isolate: false` in
  `vitest.config.ts`): a test that stubs a global puts it back
  (`vi.unstubAllGlobals()` in `afterEach`)
- **Static by default**: every page is prerendered. A page rendered on
  request needs the maintainers' agreement first
- `.astro` for layout and static content; React only where something is
  interactive. TypeScript `strict`, no `any` in shared code
- **Plain CSS**: tokens as custom properties in `shared`, scoped `<style>` per
  component. No Tailwind, no CSS-in-JS, **no inline `style="…"`**
- **Don't redesign a page's look without the maintainers' say-so**
- **A piece of UI is a component the first time, not the second.** A
  note, a prompt, a control or a state that another page could show goes
  in its own component (`SignInNote`, `Note`, `SaveNotice`, `Waiting`,
  `Pager`), with its CSS beside it (in `shared`: `styles/components/`),
  and on `/design`. Before writing one, look in `shared/src/` and the
  app's `components/` for one that already does it, and use it; when you
  find a page's own copy of one, move it over. Used by one app: its
  `components/`. By both: `shared`
- **A shared piece's options say what it does, never how it looks.** No
  `className`, placeholder or width props: a page that could restyle or
  reword a piece will, and the copies drift apart. `PlayerSearch` takes
  search, fill or filter, and the type refuses anything else. A page's
  CSS places a piece; it never reaches inside one (`.page .piece input`)
- **Look for a piece by its look and purpose, never by its name.** A
  search for one class finds one spelling: the same card is also
  `rating-card account-card`, or drawn from scratch in a page's CSS. To
  find every card, search the CSS for what draws one (a background, a
  border or shadow, and a `border-radius`), then sort what you find by
  what each is for: a panel, a header, a button, a badge, a bar
- **Use the shared pieces as they look; never restyle one in a page.**
  The site has one of each: page header (`PageHeader`; `emblem` for a
  tournament's framed icon), panel and its header (`Panel`, `PanelHeader`;
  `holds="text"` for text to read, in the reading look), table
  (`.leaderboard-table`, straight on a card; `.row-chosen` for a row
  singled out for the reader; its sortable headers `SortHeader`, or
  `SortLink` where the sort is in the page's address; a column's note
  sits behind the ⓘ of `ColumnNote`, never a `title` or a hover-only tip), button row
  (`Segmented`: a choice, tabs or a filter; `ToggleGroup` for several), bar of controls (`ViewBar`, `.view-bar`;
  a group inside a bar has no box of its own; `stacked` in a drawer), a question (`Dialog`),
  anything to read, choose or fill in above the page (`Sheet`: `holds` a
  table or a video for the wide one, `actions` and `resets` in its
  footer, `SheetSection` for its parts; from the bottom on a phone),
  a page's options (`SideDrawer`), player search and filter (`PlayerSearch`),
  a game's share or replay code, shown in capitals as typed (`GameCodeField`),
  a list of suggestions under a field (`.suggestions`, on both sites),
  an expander (`<details>`: its `<summary>` is the shared look),
  note (`Note`), box inside a panel (`Inset`: content, a row of figures, a short line,
  or a row: an item with its figures or actions), a player's name (`PlayerLink`;
  `place` where it stands for a result, `quiet` where it is not the subject),
  tile in a grid (`Tile`; a link tile is all one link, or its title's
  `TileLink` covers it; only what can be clicked moves under the mouse;
  `playable` when its picture plays a video),
  headline figure (`MetricCard` in a `MetricGrid`, `compact` for a
  header's facts), a fact singled out (`Highlight`), formula box (`$$…$$`, or
  `.formula` around several), buttons (`.btn-antique` for an action,
  `.btn-danger` only for one that cannot be undone, `.btn-quiet` for
  cancel, reset and paging, a bare `.btn-icon`, `.btn-close` in an
  overlay's head; `.btn-compact` inside a
  table row or list; `.btn-text` for a button inside a sentence or a
  table cell; a toggle says it is on with `aria-pressed`), labels (`.tag` beside a title, `.tag-special` and
  a division's level colour from `divisionTagClass`; `.pill` for a figure;
  `.chip` for a removable filter, `.chip-out` when it excludes; `.status`
  for a short state, in a tone from `statusClass`; `.count` for how
  many wait or are new), and admin's `AdminPage`, `AdminCard` and
  `AdminTable`. `/design` shows them all. Buttons set the heights
  (`--control-height`, `--control-height-compact`) and a field beside a
  button shares its height (`.input-antique`). A page's CSS sets only its own
  layout (widths, alignment, spacing): it never redefines a shared class
  or puts a shared piece in a box of its own colour. A look a piece
  lacks is a change to that piece, on `/design`, agreed with the
  maintainers, never a page's copy
- **`checks/shared-look.mjs` warns, never fails**, when a page's CSS
  changes how a shared piece looks (a rule on a shared class or a form
  control that sets more than layout); `scripts/ci.sh` and `ci.ps1` print
  it. An agent shows each warning to the person and asks: make it an
  option of the piece, or keep the rule, with its reason, in the
  script's kept list. Never silence one without asking
- **Every colour is a role**: a token in `shared/styles/tokens.css`
  named for what it is for (`--player-name`, `--text-accent`,
  `--medal-gold`, `--model-daneo`, `--tier-m`), never for how it looks.
  The palette at the top of `tokens.css` (colours by look: `--gold`,
  `--violet`) is used only by the roles below it. CSS, Astro,
  TypeScript and MDX write no colour value, `color-mix()` or palette
  token of their own; a colour the roles lack is a new role there.
  `checks/colour-tokens.sh` fails CI otherwise, and on a token no file
  defines. A chart reads its roles by name (`documentTokens('--model-std')`)
- **A colour means one thing.** Before using a role for something new,
  check what it already means: a meaning (a tier, a medal, a result, a
  model) has its own role, so a mode can change it alone. Grand Slam
  medals once took the win colours, and a colour-blind win colour
  would have recoloured them
- **Text meets WCAG AA** (4.5:1, 3:1 for large text) on the surfaces it
  sits on. `shared/src/tokens.test.ts` checks each text role on its
  surfaces: a new text role, or a role drawn on a new surface, adds its
  pair there
- Content pages are **MDX** in `src/content/`. Maths is TeX (`$…$`, `$$…$$`),
  rendered by KaTeX as MathML
- Times are shown in the viewer's zone, labelled. The API sends UTC
- `web/shared/api/` is generated: never edit it by hand
- The CSP has no `'unsafe-inline'` for scripts; our scripts and styles are
  never inlined
- Accessibility: semantic HTML, keyboard reachable, table headers and
  captions, a text alternative for every chart
- **Downloads come from the API.** Go writes the CSV
  (`/v1/runs/{run}/leaderboard.csv`) and the page links to it; the browser
  never builds or parses one
- **A list is asked for once and narrowed in the page.** An admin tab loads
  the list it shows and filters it as the search is typed, as the Members
  tab does (`membersMatching`): no request per keystroke, no search form
- Cloudflare builds and hosts both sites from `main`. CI building both sites
  is the real gate
- **Coverage, by hand.** `dlx` fetches the coverage package for this run
  only, at the installed vitest's version, which it must match. The report
  lists the files the tests import: components are not tested, so look at
  `lib/`:

  ```powershell
  cd web
  $v = (Get-Content node_modules/vitest/package.json | ConvertFrom-Json).version
  corepack pnpm "--package=vitest@$v" "--package=@vitest/coverage-v8@$v" dlx vitest run --coverage.enabled --coverage.reporter=text
  ```

  ```bash
  cd web
  v=$(node -p "require('./node_modules/vitest/package.json').version")
  corepack pnpm "--package=vitest@$v" "--package=@vitest/coverage-v8@$v" dlx vitest run --coverage.enabled --coverage.reporter=text
  ```

## Git and pull requests

- Branch from the latest `main`; never commit to `main` directly. The
  pre-push hook refuses a push to `main`
- **Work on an issue starts from it**: `gh issue develop <n> --base main
  --checkout` (or "Create a branch" on the issue) makes a branch linked to
  it. End the PR's **What it does** with `Closes #<n>`, so merging to `main`
  closes the issue. Branch names alone link nothing
- **Commit messages**: one line, imperative, capitalised, no full stop, about
  50 characters (72 at most). Describe the change in plain words:
  `Add sign-in with Discord to the API`. No AI or tool attribution trailers
- **Contributors outside the maintainers sign off each commit**
  (`git commit -s`): `CONTRIBUTING.md` says why, and `checks/dco.sh` fails
  a pull request whose commits lack it. A maintainer is exempt once their
  membership of the ttacommunity organisation is public (its People page):
  GitHub reports a private member as a contributor. Dependabot is exempt
  by its login
- **Open a draft pull request as soon as the branch exists.** CI runs on
  pull requests, not on branches, so a branch without one is never checked
  until the end
- **Pull requests have two sections only**: **What it does** and **How to
  test it** (commands and URLs). Merging needs a maintainer
- **One issue per pull request.** Work for another issue goes on its own
  branch. A side fix rides along only when **What it does** names it
- **No `WIP` commits reach `main`.** Fold fix-ups, such as formatting or
  a forgotten file, into the commit they fix before the image build
- **In PowerShell, backticks are escapes**, so `--body "…"` loses its
  code formatting. Write the description to a file and pass
  `gh pr create --body-file pr.md`
- **Review your own PR before merging**, as a reviewer would: the steps
  in "Before you push", then each changed function against the input
  that would break it
- **CI runs `scripts/ci.sh`**, one job per area (go, engine, web, checks),
  plus secret and code scanning. If it passes locally it should pass in CI;
  `scripts\ci.ps1` runs the same checks on Windows, all but the few it lists.
  Locally, red means something to fix: what only CI can check (our private
  images without `read:packages`, a branch's `deploy/` pins) is listed under
  "Not covered here" instead. Green is not the whole story: say what the
  change was *not* tested against
- Image builds: add the `images` label to a pull request once the code is
  final; it builds `sha-<commit>` images to pin in the `images:` of
  `deploy/kustomization.yaml` and `deploy/dev/kustomization.yaml` alike,
  so `main` pushed to `dev` runs the same images
- **A squash or rebase merge needs a repin.** The pins name a commit on
  the branch, which they leave out of `main`, so `checks/deploy-current.sh`
  fails `main`'s CI. After the merge, pin the `sha-<main's new commit>`
  images that `main`'s push builds, in a pull request of its own. A merge
  commit keeps the branch's commits and needs none
- **Dependabot** (`.github/dependabot.yml`) opens a pull request a month
  for each ecosystem (Actions, Go, uv, pnpm, the `infra/` Workers), and
  one for each security fix. Review it as any other. One that changes
  `backend/` or `engine/` fails `deploy-current` until its images are
  pinned: add the `images` label and push the pins to its branch. Kept by
  hand: `mise.toml`'s tools, `deploy/`'s pins and the container images in
  the workflows and `scripts/ci.sh`. GitHub reads neither `uv.lock` nor
  pnpm 12's lockfile for alerts: the weekly `vulns.yml` covers them
- **Issues** open through a form: Bug, Data (a wrong or missing game, score
  or result), Feature, Decision, Task. Label the area: `ratings`,
  `tournaments`, `site`, `admin`, `build` (CI, checks, images) or `infra`
  (hosting, Cloudflare, backups)
