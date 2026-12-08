@echo off
setlocal
cd /d "%~dp0"

echo Restarting SL Cal at http://localhost:3000
echo Keep this window open. Press Ctrl+C to stop the app.
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0bin\start.ps1"
if errorlevel 1 (
    echo.
    echo SL Cal could not start. See the error above.
    pause
    exit /b 1
)
