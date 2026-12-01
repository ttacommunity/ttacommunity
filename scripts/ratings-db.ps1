# Seed the local ratings database from a baseline export kept outside the repo:
# a folder with manifest.json, restored whole into an empty database.
# Usage: scripts\ratings-db.ps1 <baseline>
param(
    [Parameter(Mandatory)][string]$Dir
)
$ErrorActionPreference = 'Stop'
. "$PSScriptRoot\env.ps1"

if (-not (Test-Path $Dir -PathType Container)) { throw "ratings-db.ps1: no folder $Dir" }
$Dir = (Resolve-Path $Dir).Path
if (-not (Test-Path (Join-Path $Dir 'manifest.json'))) {
    throw "ratings-db.ps1: $Dir has no manifest.json: give a baseline export, such as ..\ttac-ratings-data\baseline"
}

Push-Location (Join-Path (Split-Path -Parent $PSScriptRoot) 'backend')
try {
    go run ./cmd/load restore $Dir
    if ($LASTEXITCODE -ne 0) { throw 'ratings-db.ps1: the restore failed' }
} finally {
    Pop-Location
}
