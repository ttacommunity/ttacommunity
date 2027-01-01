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
| `frames/` | The tools one job takes a Movies video's frames with (yt-dlp and ffmpeg, pinned by uv) and the script that runs them |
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
- **A large new feature can ship hidden** behind a setting in admin's
  Features tab, the API refusing its routes, not only the site hiding them:
  `docs/architecture.md`, "Features we can hide", says how. Its new routes
  and fields go behind the setting in the same pull request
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
  in `.agents/rules/engine.md` and `web.md`), and add no dependency. A low number is not a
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
   purpose rather than name (`.agents/rules/web.md`), and use it; the
   second hand-made copy of anything becomes a component
5. **Walk the issue's "Done when"** line by line and say how each is met.
   If something is not done, write `Part of #<n>`, not `Closes #<n>`

## Go (`backend/`)

The rules for `backend/` are in [`.agents/rules/go.md`](.agents/rules/go.md). Read it
before changing a file there.

## Engine (`engine/`)

The rules for `engine/` are in [`.agents/rules/engine.md`](.agents/rules/engine.md). Read it
before changing a file there.

## Web (`web/`)

The rules for `web/` are in [`.agents/rules/web.md`](.agents/rules/web.md). Read it
before changing a file there.

## Git and pull requests

- Branch from the latest `main`; never commit to `main` or `dev` directly.
  The pre-push hook refuses a push to `main`
- **A pull request targets `main`**, or, when it builds on another open
  pull request, that one's branch (a stack, merged bottom first). **Read a
  pull request's base before merging it** (`gh pr view <n> --json
  baseRefName`): GitHub's required checks guard only merges into `main`
- **`dev` is a playground** for trying work on the dev site before it
  reaches `main`. Every change starts on a branch: commit there, push it,
  then merge the branch into `dev` (it need not fast-forward). Never commit
  on `dev` itself, so each branch stays clean to merge into `main`. A fix
  found while testing is a commit on the branch it fixes (in a stack, the
  top branch), merged into `dev` again
- **New work may reset `dev`**, once all of its work is safe on a pushed
  branch. This lists any commit on `dev` that no other branch has; it must
  print nothing:
  `git fetch origin; git log --oneline --no-merges origin/dev --not --exclude=origin/dev --exclude=origin/HEAD --remotes=origin`.
  Then `git push --force-with-lease origin <branch>:dev`
- **Work on an issue starts from it**: `gh issue develop <n> --base main
  --checkout` (or "Create a branch" on the issue) makes a branch linked to
  it. End the PR's **What it does** with `Closes #<n>`, so merging to `main`
  closes the issue. A stacked PR merging into another branch closes
  nothing. Branch names alone link nothing
- **Commit messages**: one line, imperative, capitalised, no full stop, about
  50 characters (72 at most). Describe the change in plain words:
  `Add sign-in with Discord to the API`. It may name the issue it resolves.
  No AI or tool attribution trailers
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
- **One commit per issue.** A pull request may carry several related
  issues, each in its own commit and each with its `Closes #<n>`. Unrelated
  work goes on its own branch. A side fix rides along only when **What it
  does** names it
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
