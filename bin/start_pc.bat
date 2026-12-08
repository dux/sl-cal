@echo off
rem SL Cal on Windows: checks .env, the config and the Firebird server, then serves until this window closes.
rem Lives in bin\ next to the folder with sl-cal.exe, config\, app\views\, public\ and .env.
cd /d "%~dp0.."
if not exist .env (
  echo .env is missing: copy .env.dev to .env and fill it in
  pause
  exit /b 1
)
sl-cal.exe check
if errorlevel 1 (
  echo Fix the problem above, then start again.
  pause
  exit /b 1
)
sl-cal.exe serve
