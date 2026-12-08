# Runs sl-cal on Windows; defaults to serve. Also accepts seed, migrate and help.
param([Parameter(ValueFromRemainingArguments = $true)][string[]]$AppArgs = @('serve'))
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$localTools = Join-Path (Split-Path (Get-Location) -Parent) '.tools'
if (Test-Path "$localTools\go\bin\go.exe") {
    $env:PATH = "$localTools\go\bin;$env:PATH"
    $env:GOPATH = "$localTools\gopath"
    $env:GOCACHE = "$localTools\gocache"
}
if (-not $env:LUX_ENV) { $env:LUX_ENV = 'development' }
$appExe = Join-Path (Get-Location) 'bin\compiled\app.exe'
& go build -o $appExe .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& $appExe @AppArgs
exit $LASTEXITCODE
