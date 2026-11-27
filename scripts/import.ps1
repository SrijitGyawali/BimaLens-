param([switch]$Offline)
$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path -Parent $PSScriptRoot
Push-Location $projectRoot
try {
    if (-not $Offline) {
        python ingestion/fetch.py
        if ($LASTEXITCODE -ne 0) { throw 'Report acquisition failed. See docs/data-audit.md for offline import.' }
    }
    python ingestion/normalize.py
    if ($LASTEXITCODE -ne 0) { throw 'Normalization failed. No database import attempted.' }
    Push-Location backend
    try {
        go run ./cmd/import --file ../data/staging/facts.json
        if ($LASTEXITCODE -ne 0) { throw 'Database import failed.' }
    } finally { Pop-Location }
} finally { Pop-Location }
