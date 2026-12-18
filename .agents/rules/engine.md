---
trigger: glob
globs: engine/**
description: Rating engine rules: the numbers are the product, engine versions and golden hashes, runs, Python tooling and tests
---

# Engine (`engine/`)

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
