# Run what CI runs for this branch that Windows can: its areas at once, and as in CI not an area the branch
# leaves untouched (scripts/ci-changes.sh). The Windows twin of scripts/ci.sh; it ends by listing what it does
# not cover. Usage: scripts\ci.ps1 [-All] [-Serial] [-TestsOnly] [-Only go|engine|web|checks]
param(
    # Only the tests (what scripts\test.ps1 runs).
    [switch]$TestsOnly,
    # One area at a time, printing as it goes.
    [switch]$Serial,
    # Every area, touched or not.
    [switch]$All,
    [ValidateSet('', 'go', 'engine', 'web', 'checks')][string]$Only = '',
    # Set by this script when it starts itself for one area: the file that area leaves its lists in.
    [string]$Results = ''
)
$ErrorActionPreference = 'Stop'
. "$PSScriptRoot\env.ps1"
$root = Split-Path -Parent $PSScriptRoot
$failures = [System.Collections.Generic.List[string]]::new()
# The checks written in bash run in Git for Windows' bash, which comes with git.
$bash = if ($onWindows) { Join-Path $env:ProgramFiles 'Git\bin\bash.exe' } else { 'bash' }
$devNull = if ($onWindows) { 'NUL' } else { '/dev/null' }
$notCovered = [System.Collections.Generic.List[string]]::new()

# How long each area took, and its steps of 5 s or more: printed at the end.
$timings = [System.Collections.Generic.List[string]]::new()
$started = Get-Date

# Timed records how long $Name took since $Since, when it is 5 s or more or $Always is set.
function Timed($Name, $Since, [switch]$Always) {
    $seconds = [int]((Get-Date) - $Since).TotalSeconds
    if ($Always -or $seconds -ge 5) { $timings.Add(('{0,4}s  {1}' -f $seconds, $Name)) }
}

# Run-Step runs a native command in $Dir and records a failure by its exit code, and how long it took.
function Run-Step($Dir, $Name, [scriptblock]$Command) {
    Write-Host "`n== $Name"
    $since = Get-Date
    Push-Location (Join-Path $root $Dir)
    try {
        $global:LASTEXITCODE = 0
        & $Command
        if ($LASTEXITCODE -ne 0) { $failures.Add($Name) }
    } finally {
        Pop-Location
        Timed "    $Name" $since
    }
}

# Bash-Has says whether Git for Windows' bash finds every one of $Tools.
function Bash-Has([string[]]$Tools) {
    & $bash -c "for t in $($Tools -join ' '); do command -v `$t >/dev/null || exit 1; done"
    return $LASTEXITCODE -eq 0
}

# Unchanged reports a failure when generating code changed a committed file.
function Unchanged($Name, $Path) {
    git -C $root diff --quiet -- $Path
    if ($LASTEXITCODE -ne 0) { $failures.Add("$Name differs from the spec: regenerate and commit it") }
}

# The tests' own login, made by install.ps1, on the same server as .env's databases.
if ($env:RATINGS_DATABASE_URL -notmatch '@([^/]+)/') { throw 'ci.ps1: RATINGS_DATABASE_URL in .env has no host' }
$env:TEST_DATABASE_URL = "postgres://ttac:local-only@$($Matches[1])/ttac_test?sslmode=disable"

# Area-Go checks and tests the backend, and that the generated Go is the spec's.
function Area-Go {
    if (-not $TestsOnly) {
        Run-Step . 'go: gofmt' { & $bash checks/gofmt.sh origin/main }
        # With the tag every file is built, until a file says it is built only without it.
        git -C $root grep --untracked -qE '^//go:build .*!integration' -- '*.go'
        if ($LASTEXITCODE -eq 0) { $failures.Add('a file is built only without -tags=integration: vet and staticcheck would skip it') }
        Run-Step backend 'go: vet' { go vet -tags=integration ./... }
        Run-Step backend 'go: staticcheck' { go tool staticcheck -tags=integration ./... }
    }
    # A package unchanged since it last passed is not run again: its line says "(cached)".
    $cover = New-TemporaryFile
    Run-Step backend 'go: unit tests' { go test "-coverprofile=$cover" ./... }
    # Coverage is reported, never enforced, as in scripts/ci.sh.
    Push-Location (Join-Path $root backend)
    Write-Host "  unit tests' total coverage: $((go tool cover "-func=$cover" | Select-Object -Last 1) -split '\s+' | Select-Object -Last 1)"
    Pop-Location
    Remove-Item $cover
    if ($env:STORE_TESTS -eq 'false') {
        $notCovered.Add("go: the store's integration tests (this change touches neither internal/store, the migrations nor go.mod; CI runs them on main and dev)")
    } else {
        # Only the packages with integration-tagged files run again, as in scripts/ci.sh.
        Run-Step backend 'go: integration tests' {
            $pkgs = @(git grep --untracked -l '^//go:build integration' -- '*.go' | ForEach-Object { "./$($_ -replace '/[^/]+$', '')" } | Sort-Object -Unique)
            if ($pkgs.Count -eq 0) { Write-Host 'no file has //go:build integration'; $global:LASTEXITCODE = 1; return }
            # The store tests wait on Postgres, not the CPU: 16 at once measured fastest; more run it out of connections.
            go test -tags=integration -count=1 -shuffle=on -parallel 16 @pkgs
        }
    }
    if (-not $TestsOnly) {
        Run-Step backend 'go: build' { go build -o $devNull ./... }
        Run-Step backend 'spec: generate Go' { go generate ./internal/httpapi }
        Unchanged 'backend/internal/httpapi/api.gen.go' backend/internal/httpapi/api.gen.go
    }
}

# Area-Engine checks and tests the rating engine.
function Area-Engine {
    Run-Step engine 'engine: sync' { uv sync --frozen --quiet }
    if (-not $TestsOnly) {
        Run-Step engine 'engine: ruff' { uv run --frozen ruff check . }
        Run-Step engine 'engine: ruff format' { uv run --frozen ruff format --check . }
        Run-Step engine 'engine: mypy' { uv run --frozen mypy }
    }
    Run-Step engine 'engine: tests' { uv run --frozen pytest -q -m 'not slow' }
}

# Area-Web checks, tests and builds the sites, and tests the workers in infra/.
function Area-Web {
    $env:COREPACK_ENABLE_DOWNLOAD_PROMPT = '0'
    # The workspace scripts call pnpm by name, so it must be on PATH, not only `corepack pnpm`.
    $pnpmShims = Join-Path ([System.IO.Path]::GetTempPath()) 'ttac-ci-pnpm'
    New-Item -ItemType Directory -Force $pnpmShims | Out-Null
    corepack enable --install-directory $pnpmShims pnpm
    $env:PATH = "$pnpmShims$([System.IO.Path]::PathSeparator)$env:PATH"
    Run-Step web 'web: install' { corepack pnpm install --frozen-lockfile --silent }
    if (-not $TestsOnly) {
        Run-Step web 'web: generate TS' { corepack pnpm --filter '@ttac/shared' gen:api }
        Unchanged 'web/shared/api' web/shared/api
        Run-Step web 'web: lint' { corepack pnpm lint }
        Run-Step web 'web: check' { corepack pnpm check }
        Run-Step . 'web: shared-look warning''s test' { & $bash checks/shared-look.test.sh }
        # A page restyling a shared piece is a warning for the person to decide on (AGENTS.md, Web); it never fails.
        node (Join-Path $root 'checks/shared-look.mjs') (Join-Path $root 'web')
    }
    Run-Step web 'web: tests' { corepack pnpm test }
    if (-not $TestsOnly) {
        Run-Step web 'web: build' { corepack pnpm build }
        foreach ($site in 'site', 'admin') {
            $dist = Join-Path $root "web/$site/dist"
            if (-not (Test-Path (Join-Path $dist 'index.html'))) { $failures.Add("${site}: the build produced no dist/index.html") }
            $headers = Join-Path $dist '_headers'
            if (-not ((Test-Path $headers) -and (Select-String -Path $headers -Pattern '^  Content-Security-Policy:' -Quiet))) {
                $failures.Add("${site}: dist/_headers is missing or sets no CSP")
            }
            if (-not (Select-String -Path (Join-Path $root "web/$site/package.json") -Pattern 'csp-inline\.mjs dist' -Quiet)) {
                $failures.Add("${site}: its build no longer runs checks/csp-inline.mjs")
            }
            $want = (Get-Content (Join-Path $root "web/$site/.node-version") -Raw).Trim()
            $have = (node --version) -replace '^v(\d+).*', '$1'
            if ($want -ne $have) { $failures.Add("${site}: .node-version says '$want' but this is Node $have") }
        }
    }
    Run-Step infra/access-oidc 'sign-in worker: install' { npm ci --omit=dev --ignore-scripts --no-audit --no-fund --silent }
    Run-Step infra/access-oidc 'sign-in worker: tests' { npm test }
    Run-Step infra/build-notifier 'build notifier: tests' { npm test }
    Run-Step infra/mail-forward 'mail forwarder: tests' { npm test }
}

# Area-Checks runs the repo checks in checks/ that Windows can.
function Area-Checks {
    if ($TestsOnly) { return }
    Run-Step . 'checks: comment density' { & $bash checks/comment-density.sh }
    Run-Step . 'checks: raw HTML' { & $bash checks/no-raw-html.sh }
    Run-Step . 'checks: colour check''s test' { & $bash checks/colour-tokens.test.sh }
    Run-Step . 'checks: colours' { & $bash checks/colour-tokens.sh }
    Run-Step . 'checks: secret scan''s test' { & $bash checks/secret-scan.test.sh }
    Run-Step . 'checks: secrets' { & $bash checks/secret-scan.sh --all }
    Run-Step . 'checks: sign-off check''s test' { & $bash checks/dco.test.sh }
    Run-Step . 'checks: CI path filter''s test' { & $bash checks/ci-changes.test.sh }
    if (Bash-Has kustomize, yq) {
        Run-Step . 'checks: env values check''s test' { & $bash checks/deploy-env-strings.test.sh }
        Run-Step . 'checks: overlays check''s test' { & $bash checks/deploy-overlays.test.sh }
        Run-Step . 'checks: pin check''s test' { & $bash checks/deploy-current.test.sh }
    } else {
        $notCovered.Add("deploy/'s env values, overlays and pin checks' tests: need kustomize and yq in Git's bash")
    }
    if (Bash-Has jq) {
        Run-Step . 'checks: golden hashes'' test' { & $bash checks/engine-golden.test.sh }
        Run-Step . 'checks: golden hashes' { & $bash checks/engine-golden.sh }
    } else {
        $notCovered.Add("the engine's golden hashes: need jq in Git's bash")
    }
    if (Bash-Has jq, kustomize) {
        Run-Step . 'checks: digest check''s test' { & $bash checks/verify-digests.test.sh }
    } else {
        $notCovered.Add("the digest check's test: needs jq and kustomize in Git's bash")
    }
    Run-Step . 'checks: PowerShell parses' { & "$root/checks/ps-parse.ps1" }
    Write-Host "`n== git hooks"
    if ((git -C $root config core.hooksPath) -ne '.githooks') { $failures.Add('git hooks are not enabled: git config core.hooksPath .githooks') }
}

# Run-Area runs one area here, and records how long it took.
function Run-Area($Name) {
    $since = Get-Date
    & "Area-$Name"
    Timed $Name $since -Always
}

$areas = @('go', 'engine', 'web', 'checks')
if ($Only) {
    $areas = @($Only)
} elseif (-not $All -and -not $env:CI) {
    # A developer's run leaves out what CI's jobs would for this branch: an area it does not touch, the store's tests.
    Push-Location $root
    $touched = @(& $bash scripts/ci-changes.sh --local)
    $known = $LASTEXITCODE -eq 0
    Pop-Location
    if ($known) {
        $areas = @()
        foreach ($a in 'go', 'engine', 'web') {
            if ($touched -contains "$a=false") {
                $notCovered.Add("${a}: this branch changes nothing its checks read (-All runs it; CI runs it on main and dev)")
            } else {
                $areas += $a
            }
        }
        $areas += 'checks'
        if (($touched -contains 'store=false') -and -not $env:STORE_TESTS) { $env:STORE_TESTS = 'false' }
    }
}

$atOnce = ''
if ($Serial -or $areas.Count -eq 1) {
    foreach ($a in $areas) { Run-Area $a }
} else {
    # Each area runs in a PowerShell of its own, which leaves its output and its three lists in $dir.
    $atOnce = ' (the areas ran at once)'
    $dir = Join-Path ([System.IO.Path]::GetTempPath()) "ttac-ci-$PID"
    New-Item -ItemType Directory -Force $dir | Out-Null
    Write-Host "running $($areas -join ' ') at once: the output of each follows when it has finished"
    $self = (Get-Process -Id $PID).Path
    $running = @{}
    foreach ($a in $areas) {
        $arguments = "-NoProfile -File `"$PSCommandPath`" -Only $a -Results `"$(Join-Path $dir "$a.json")`""
        if ($TestsOnly) { $arguments += ' -TestsOnly' }
        $running[$a] = Start-Process -FilePath $self -ArgumentList $arguments -NoNewWindow -PassThru `
            -RedirectStandardOutput (Join-Path $dir "$a.log") -RedirectStandardError (Join-Path $dir "$a.err")
    }
    foreach ($a in $areas) {
        $running[$a].WaitForExit()
        Get-Content (Join-Path $dir "$a.log") | ForEach-Object { Write-Host $_ }
        $errors = @(Get-Content (Join-Path $dir "$a.err"))
        if ($errors.Count -gt 0) {
            Write-Host "`n-- ${a}: its error output"
            $errors | ForEach-Object { Write-Host $_ }
        }
        $lists = Join-Path $dir "$a.json"
        if (Test-Path $lists) {
            $part = Get-Content $lists -Raw | ConvertFrom-Json
            foreach ($line in @($part.timings)) { $timings.Add($line) }
            foreach ($item in @($part.notCovered)) { $notCovered.Add($item) }
            foreach ($name in @($part.failures)) { $failures.Add($name) }
        } else {
            $failures.Add("${a}: stopped before its end")
        }
    }
    Remove-Item -Recurse -Force $dir
}

if ($Results) {
    # One area of a run of several: the run that started this one prints the lists.
    @{ timings = $timings.ToArray(); notCovered = $notCovered.ToArray(); failures = $failures.ToArray() } |
        ConvertTo-Json | Set-Content -Path $Results -Encoding UTF8
    exit 0
}

if ($Only) { $notCovered.Add("every area but '$Only': each runs in its own CI job") }
if ($TestsOnly) {
    $notCovered.Add('lint, type checks, site builds and checks/: scripts\ci.ps1 runs them')
} else {
    $notCovered.AddRange([string[]]@(
        "deploy/'s pins and env values, image digests, workflows and shellcheck: CI runs them"
        'gofmt on Go files this branch does not change: main is clean, CI checks every file'
        "sign-offs on an outsider's pull request (checks/dco.sh): CI checks each pull request"
        "Cloudflare's own Workers build (check its build log after a merge to main)"
        'container images: built by the CI image jobs, not by this script'
        'gitleaks and semgrep: steps of CI''s checks job, after scripts/ci.sh'
    ))
}
$notCovered.Add('Go race detector (needs a C compiler on Windows; Linux CI runs it)')
$notCovered.Add('engine: slow tests, and the SIGTERM stop (Windows has no catchable SIGTERM)')
Write-Host "`nTime:"
foreach ($line in $timings) { Write-Host $line }
Write-Host ('{0,4}s  in all{1}' -f [int]((Get-Date) - $started).TotalSeconds, $atOnce)

Write-Host "`nNot covered here:"
foreach ($item in $notCovered) { Write-Host "  - $item" }
if ($failures.Count -gt 0) {
    Write-Host "`n$($failures.Count) step(s) FAILED:" -ForegroundColor Red
    foreach ($name in $failures) { Write-Host "  - $name" }
    exit 1
}
Write-Host "`nall steps passed" -ForegroundColor Green
exit 0
