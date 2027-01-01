---
trigger: glob
globs: backend/**
description: Go backend rules: the API spec first, net/http, connection pools, migrations, errors, logging, tests, gofmt/vet/staticcheck
---

# Go (`backend/`)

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
- **A speed check is a benchmark**, never a time limit in a test: a busy
  machine or `-race` (which CI uses) fails a limit without anything being
  slower. Write `Benchmark…` with `b.Loop()` and run it by hand:
  `go test -run '^$' -bench <Name> ./internal/<pkg>`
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
