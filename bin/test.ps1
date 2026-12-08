# Runs vet and the tests on Windows, each test on its own Firebird database next to TEST_DB_URL (.env.local).
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$localTools = Join-Path (Split-Path (Get-Location) -Parent) '.tools'
if (Test-Path "$localTools\go\bin\go.exe") {
    $env:PATH = "$localTools\go\bin;$env:PATH"
    $env:GOPATH = "$localTools\gopath"
    $env:GOCACHE = "$localTools\gocache"
}
New-Item -ItemType Directory -Force data\test | Out-Null
& go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& go test ./...
exit $LASTEXITCODE
