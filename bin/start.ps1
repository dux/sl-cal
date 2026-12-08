# Stops this checkout's app instances and starts a freshly compiled server.
$ErrorActionPreference = 'Stop'
$projectRoot = Split-Path $PSScriptRoot -Parent
$appExe = Join-Path $projectRoot 'bin\compiled\app.exe'
$running = Get-Process -Name app -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $appExe }
foreach ($appProcess in $running) {
    Write-Host "Stopping SL Cal (PID $($appProcess.Id))..."
    Stop-Process -Id $appProcess.Id -ErrorAction Stop
    $appProcess.WaitForExit()
}
& (Join-Path $PSScriptRoot 'app.ps1') serve
exit $LASTEXITCODE
