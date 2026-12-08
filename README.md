# SL Cal

Shared task calendar.
Users sign in with [AuthCog](https://authcog.com), share spaces, and see a space's tasks as a list, a calendar or a day-by-day view.

Open your avatar in the header for your profile and its **LLM API link**.
The link carries a signed user token and returns plain-text instructions for creating, searching, updating and deleting tasks, plus the full API reference.
The token works as `Authorization: Bearer <token>` for 30 days, with the user's normal space permissions; keep the link private.
**Revoke links and sign out everywhere** in the profile invalidates the tokens and every browser session.

* Backend: Go on `./lux`, a copy of the in-house [lux-go](https://github.com/dux/lux-go) framework trimmed to what this app uses and rewritten for [Firebird](https://firebirdsql.org) on plain `database/sql` with the [firebirdsql](https://github.com/nakagami/firebirdsql) driver; HAML views in `./app/views`.
* Database: Firebird only. The client runs Firebird 3; development runs Firebird 5 on Mac, Firebird 3 on Windows, with the database in `./data`.
* Frontend: [Fez](https://github.com/dux/fez) components in `./app/assets/fez`, styled with [PostWind](https://github.com/dux/postwind), bundled by [Rollup](https://rollupjs.org) into `./public/assets/app.js`.
* Dev runner: [dboss](https://github.com/dux/dboss) on Mac (optional), `start.bat` on Windows.

## Requirements

* [Go](https://go.dev/dl/) 1.26+
* [Firebird](https://www.firebirdsql.org/en/downloads) server: on Mac the Firebird 5 package (`Firebird-5.0.4.1812-0-macos-arm64.pkg` on Apple Silicon), whose installer sets `SYSDBA`'s password to `masterkey` and starts the server on port 3050; on Windows Firebird 3 as a service
* [Bun](https://bun.sh)
* [Docker](https://www.docker.com) (or [OrbStack](https://orbstack.dev)), only for `bin/test-firebird3`
* [dboss](https://github.com/dux/dboss) (optional, runs the app and the asset watch together)

## Linked libraries

Two in-house frontend libraries are used from local checkouts, not from a registry:

| Library | Repo | Linked from |
|---|---|---|
| fez | [github.com/dux/fez](https://github.com/dux/fez) | `./package.json` `link:../libs/fez` |
| postwind | [github.com/dux/postwind](https://github.com/dux/postwind) | `./package.json` `file:../libs/postwind` |

So `libs/` sits next to the app's folder:

```
web_apps/            (on Mac e.g. ~/dev/web, with ~/dev/web/libs a link to ~/dev/libs)
  libs/
    fez/
    postwind/
  sl-cal/
```

## Install

```sh
# 1. libraries, next to the app folder
git clone git@github.com:dux/postwind.git ../libs/postwind
git clone git@github.com:dux/fez.git      ../libs/fez
(cd ../libs/fez && bun install && bun run build)   # fez does not commit its dist/

# 2. app, from its folder
go mod download
bun install
bun run build        # app/assets -> public/assets/app.js (minified)
cp .env.dev .env     # then fill it in; on Mac the defaults need nothing

# 3. database: on Mac bin/app creates ./data/sl_cal.fdb on the local Firebird server on first run
bin/app seed         # migrates, then seeds dev users and two demo spaces with 100 tasks each
```

## Run on Mac (development)

Firebird 5 runs as a system service and starts at boot.
Check it with `nc -z localhost 3050 && echo up`, restart it with `sudo launchctl kickstart -k system/org.firebird.gds`.

```sh
bin/app seed         # first run: creates data/sl_cal.fdb, migrates, adds the demo data
bin/start_mac.sh     # checks .env, the config and Firebird (bin/app check), then starts dboss
```

`bin/start_mac.sh` runs `dboss s` from `./dboss.yaml`: the app on http://lvh.me:3115 and the Rollup watch (with livereload).
Without dboss, start the two yourself:

```sh
bin/app serve        # http://lvh.me:3000
bin/dev-assets.sh
```

The app connects to Firebird on boot and refuses to start when the server isn't running.

In development, a request from localhost can sign in as any user with `?uref=<email>`, e.g. `http://lvh.me:3000/?uref=rejotl@gmail.com` or `?uref=slobodanloncarevic@gmail.com`.
Both own a demo space with 100 tasks around today, shared with the other seed users (Ana, Ivan, Luka); repeating `seed` only tops a space up to 100.
The "Sign in with AuthCog" button uses the hosted AuthCog realm (`auth.authcog.com`).

## Run on Windows (development)

With Firebird 3 running as a service, put the connection in `.env.local` (see `.env.dev`): `DB_URL` for the app, `TEST_DB_URL` for the tests, and create the database once with `isql` (below).
Double-click `start.bat`: it stops this checkout's running instances, rebuilds `bin\compiled\app.exe`, checks `.env`, the config and Firebird, and serves http://localhost:3000 until Ctrl+C.

```powershell
.\bin\app.ps1 seed       # migrate and top up the demo data
.\bin\app.ps1 migrate    # create missing tables, columns and indexes
.\bin\app.ps1 serve      # compile and run without stopping running instances
.\bin\test.ps1           # go vet and the tests, on databases next to TEST_DB_URL
```

The scripts use Go from `..\.tools\go\bin` when it is there, else Go on PATH.
`start.bat` rebuilds only the Go side: after changing components or JavaScript, run `bun run build` first.

## Run on Windows (the client, Firebird 3, production)

The client's Firebird 3 runs as a Windows service that starts at boot; its `SYSDBA` password is the one chosen in its installer.

1. Build on the Mac:

   ```sh
   bun run build                                       # public/assets
   GOOS=windows GOARCH=amd64 go build -o sl-cal.exe .
   ```

2. Copy `sl-cal.exe`, `config\`, `app\views\`, `public\`, `bin\start_pc.bat` and `.env.dev` to one folder on the client, e.g. `C:\SlCal\`: the app reads its views and assets from the disk next to it.
3. Create the empty database once, with Firebird's `isql`:

   ```sql
   CREATE DATABASE 'C:\SlCal\data\sl_cal.fdb' USER 'SYSDBA' PASSWORD '<password>' DEFAULT CHARACTER SET UTF8;
   ```

4. Copy `.env.dev` to `C:\SlCal\.env` and fill it in:

   ```
   LUX_ENV=production
   HOST=http://<pc-name>:3000
   SECRET=<random string, at least 32 characters>
   DB_URL=firebird://SYSDBA:<password>@localhost:3050/C:/SlCal/data/sl_cal.fdb
   ```

5. Run `sl-cal.exe migrate` once in `C:\SlCal`, then start the app with `bin\start_pc.bat`.
   It checks `.env`, the config and the Firebird server (`sl-cal.exe check`), stops with the problem when one fails, and otherwise serves until its window closes.
6. To keep it running without a window, register `sl-cal.exe serve` as a Windows service (e.g. with [NSSM](https://nssm.cc)) or as a Task Scheduler task at startup, with `C:\SlCal` as its working folder.

On Windows, `DB_URL` is a server URL (`firebird://...` or the driver's `user:password@host:3050/C:/...`): a plain file path, and creating a missing database on first run, work on Mac and Linux only.
The app listens on `127.0.0.1:3000` (or `127.0.0.1:PORT`), so other computers can't reach it; to serve the client's network, add a `production` section to `./config/config.yaml` with `listen: 0.0.0.0:3000`.
Sign-in goes through AuthCog, so `HOST` must be the address users open, registered with AuthCog; `?uref=` sign-in is development only.

## Commands

```sh
bin/help             # lists the bin scripts and the app commands
bin/start_mac.sh     # bin/app check, then dboss s
bin/app check        # checks .env, the config and the database, and reports them
bin/test-firebird3   # go test against Firebird 3 in docker, the client's version: run it before a release
bin/app serve        # serves until SIGINT or SIGTERM
bin/app migrate      # migrates the schema
bin/app seed         # migrates, then seeds development data (refused in production)
bin/test             # go vet and go test on the local server; each test gets its own database in ./data/test
bun run build        # one-shot production asset build
bun run dev          # asset watch with livereload
```

## Configuration

Settings live in `./config/config.yaml`; `LUX_ENV` picks the section (`development`, `test`, `production`) merged over `default`.
`bin/app` defaults `LUX_ENV` to `development` in a checkout.

These env vars override the file, and can also be set in `.env` or `.env.local`:

* `LUX_ENV` - environment
* `HOST` - public base URL, used for AuthCog redirects
* `PORT` - listen port
* `SECRET` - session and signing secret, at least 32 bytes (required in every env)
* `DB_URL` - Firebird URL, `firebird://user:password@host:3050/path/on/the/server/db.fdb` (the driver's form without `firebird://` works too; URL-encode special characters), or a file path for a database on this machine's server; `bin/app` and `bin/test` drop an exported `DB_URL`, so set it in `.env` instead
* `TEST_DB_URL` - tests only: the server and folder for their databases, read from the environment or `.env.local`; without it, `data/test/` on this machine's server

`./.env.dev` is the commented example to copy to `.env`.
`.env` takes `KEY=value` lines and `#` comments; any other line stops the app with its line number, and `bin/app check` warns about keys lux does not read (usually typos).

Development defaults to `data/sl_cal.fdb`, tests to `data/test/`; on Windows set `DB_URL` and `TEST_DB_URL`.
A `db.url` that is a file path means that file on this machine's Firebird server, connected as `SYSDBA` with the installer's password `masterkey`; the app creates the file on first run.
The server runs as root, so the files in `./data` belong to root; `./data` is ignored by git, delete it to start over.

Firebird 5 writes a newer file format than Firebird 3 reads, so never copy a `.fdb` between this machine and the client's server: move data with `gbak` backup and restore, or let the app's migrations build the database there.
The app's SQL is Firebird 3 SQL; `bin/test-firebird3` checks that nothing newer slipped in.

The app keeps its row and export caches in memory, so run one app process per database.

A production setup needs a `production` section (or the env vars above) with its own `host`, `secret` and `db.url`, plus the built `./public/assets`.

## Models and SQL

A model embeds `lux.Record` with its table and names its columns with `db` tags:

```go
type Task struct {
	lux.Record `table:"tasks"`
	Name string   `db:"name" lux:"required,max=255"`
	Tags []string `db:"tags"` // slices and maps are stored as JSON
}
```

`bin/app migrate` creates the tables, columns and indexes.
A string with `lux:"max=N"` (N up to 1000) is a `VARCHAR(N)`, a ref (`ref`, `*_ref`) a `VARCHAR(64)`, one with `lux:"unique"` or `lux:"index"` and no max a `VARCHAR(255)`, any other a `BLOB SUB_TYPE TEXT`, which Firebird can't index or sort.
The save hooks `BeforeSave`, `Validate`, `AfterSave`, `BeforeDelete` and `AfterDelete` run inside the write's transaction, with `lux.Changed` telling what changed.

Queries of your own go through `lux.Select` (rows of a model) or `c.DB()` (any SQL), with `?` parameters and unquoted column names:

```go
tasks, err := lux.Select[Task](c).Where("space_ref = ?", ref).OrderBy("created_at").All()
```
