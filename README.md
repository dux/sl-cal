# SL Cal

Shared task calendar with task lists, calendar and day views. Users sign in with AuthCog.

Open your avatar in the header to view your profile and copy the **LLM API link**.
The link contains a signed user token and returns plain-text instructions for
creating, searching, updating and deleting tasks, plus the full API reference.
Tokens work as `Authorization: Bearer <token>` for 30 days, with the user's normal
space permissions. Keep the link private. **Revoke links and sign out everywhere**
in the profile invalidates existing tokens and browser sessions.

The backend uses Go 1.26+, a project-local lux-go adapter, Bun ORM and Firebird 3.0.
Fez components and PostWind styles are bundled with Rollup and Bun.

## Run on Windows

Double-click `start.bat`, or run it from this directory. It stops this checkout's
running SL Cal instances, rebuilds the executable and starts a fresh server at
http://localhost:3000. Keep its window open; Ctrl+C stops the server.

The Firebird service must already be running. Connection settings are read from
`.env.local`; database files and credentials are ignored by Git.

```powershell
.\bin\app.ps1 seed       # migrate and top up demo data
.\bin\app.ps1 migrate    # create missing tables, columns and indexes
.\bin\app.ps1 serve      # compile and run without stopping existing instances
.\bin\test.ps1           # go vet and Firebird integration tests
```

The Windows scripts find Go in `../.tools/go/bin` when available, falling back to
Go on PATH. This machine's portable Bun is in `../.tools/bun-windows-x64`.

Build the frontend after pulling changes to components or JavaScript, then restart
the server. `start.bat` rebuilds the Go executable only:

```powershell
bun run build
.\start.bat
```

If Bun is not on PATH on this machine, use
`& C:\web_apps\.tools\bun-windows-x64\bun.exe run build` instead.
To compile the backend without starting it (with Go on PATH):

```powershell
go build -o bin/compiled/app.exe .
```

Development sign-in from localhost:

- http://localhost:3000/?uref=slobodanloncarevic%40gmail.com
- http://localhost:3000/?uref=rejotl%40gmail.com

Both accounts get 100 demo tasks in their own default space, spread across past,
yesterday, today, tomorrow and future dates. Each space is shared with the seed
users (including Ana, Ivan and Luka). Repeating `seed` adds missing tasks up to
100 per space and keeps existing tasks intact. Production refuses seeding.

## Install on another machine

Requirements: Go 1.26+, Bun, and a running Firebird 3.0 server. PostgreSQL is not
needed. The Firebird driver is pure Go and does not require client DLLs.

The framework adapter is committed in `third_party/lux-go` (upstream base
`8903bc2`). Frontend libraries are sibling checkouts:

```text
web_apps/
  libs/
    fez/
    postwind/
  sl-cal/
    third_party/lux-go/
```

```sh
git clone https://github.com/dux/fez.git ../libs/fez
git clone https://github.com/dux/postwind.git ../libs/postwind
(cd ../libs/fez && bun install && bun run build)
(cd ../libs/postwind && bun install && bun run build)
go mod download
bun install
bun run build
```

Copy `.env.example` to `.env.local` and supply the Firebird credentials and database
path. Create a new UTF8 database with Firebird's `isql` before running `seed`:

```sql
CREATE DATABASE 'C:\web_apps\sl-cal\data\sl-cal.fdb'
  USER 'YOUR_USER' PASSWORD 'YOUR_PASSWORD' DEFAULT CHARACTER SET UTF8;
```

Create the `data` directory first. Use a new database path; do not overwrite an
existing database. The example local DSN format is:

```text
USERNAME:PASSWORD@localhost:3050/C:/web_apps/sl-cal/data/sl-cal.fdb?charset=UTF8
```

URL-encode special characters in credentials. On Linux/macOS, `bin/app seed` and
`bin/app serve` remain available. Frontend watch: `bun run dev`.

The repository includes application source, the local Firebird framework adapter,
dependency lockfiles and startup/test scripts. Fez and PostWind are fetched from
their GitHub repositories with the commands above. Local `.env` files, Firebird
databases/backups, installed dependencies, logs and compiled assets are excluded
from Git. Each developer must configure their own `.env.local` and database and
run the frontend build after installing dependencies.

## Configuration and tests

`config/config.yaml` merges `default` with `LUX_ENV` (`development`, `test`, or
`production`). `HOST`, `PORT`, `SECRET` and `DB_URL` override the file; `.env.local`
overrides `.env`, and exported variables override both. A production setup needs
its own host, secret (at least 32 bytes), database credentials and built assets.

Tests create disposable databases under `data/test-*` using the connection
credentials from `.env.local`, or `FIREBIRD_TEST_DSN`. They use a local Firebird
server only and remove their databases after closing all connections. They do
not reset the app database.

Firebird stores list fields as JSON text BLOBs and timestamps as UTC at
100-microsecond precision. Reads bypass the framework's PostgreSQL notification
cache; event streams are process-local. Migrations add missing tables, columns
and scalar indexes, without changing existing column types/nullability. Assignee
and tag filtering is handled in Go for this backend.
