# Stops this checkout's app instances, checks .env, the config and Firebird, then serves a freshly compiled build.
$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path $PSScriptRoot -Parent
$appExe = Join-Path $projectRoot 'bin\compiled\app.exe'
$running = Get-Process -Name app -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $appExe }
foreach ($appProcess in $running) {
    Write-Host "Stopping SL Cal (PID $($appProcess.Id))..."
    Stop-Process -Id $appProcess.Id -ErrorAction Stop
    $appProcess.WaitForExit()
}
& (Join-Path $PSScriptRoot 'app.ps1') check
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
& (Join-Path $PSScriptRoot 'app.ps1') serve
exit $LASTEXITCODE
