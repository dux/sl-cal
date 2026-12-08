# Runs vet and integration tests using disposable local Firebird databases.
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$localTools = Join-Path (Split-Path (Get-Location) -Parent) '.tools'
if (Test-Path "$localTools\go\bin\go.exe") {
    $env:PATH = "$localTools\go\bin;$env:PATH"
    $env:GOPATH = "$localTools\gopath"
    $env:GOCACHE = "$localTools\gocache"
}
& go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& go test ./...
exit $LASTEXITCODE
