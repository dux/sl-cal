# SL Cal

Shared task calendar.
Users sign in with [AuthCog](https://authcog.com), share spaces, and see a space's tasks as a list, a calendar or a day-by-day view.

* Backend: Go on [lux-go](https://github.com/dux/lux-go) with PostgreSQL ([pgx](https://github.com/jackc/pgx), [bun](https://github.com/uptrace/bun)) and HAML views in `./app/views`.
* Second database: Firebird 3 through bun and [bun-firebird](https://github.com/dux/bun-firebird) (a regular Go module, `go mod download` fetches it), next to PostgreSQL, which keeps the app's own data.
* Frontend: [Fez](https://github.com/dux/fez) components in `./app/assets/fez`, styled with [PostWind](https://github.com/dux/postwind), bundled by [Rollup](https://rollupjs.org) into `./public/assets/app.js`.
* Dev runner: [dboss](https://github.com/dux/dboss) (optional).

## Requirements

* [Go](https://go.dev/dl/) 1.26+
* [PostgreSQL](https://www.postgresql.org/download/) with `createdb` on the `PATH`, listening on the `/tmp` socket
* [Bun](https://bun.sh)
* [Docker](https://www.docker.com) (or [OrbStack](https://orbstack.dev)) for the development Firebird 3 server
* [dboss](https://github.com/dux/dboss) (optional, runs the app, Firebird and the asset watch together)

## Linked libraries

Three in-house libraries are used from local checkouts, not from a registry:

| Library | Repo | Linked from |
|---|---|---|
| lux-go | [github.com/dux/lux-go](https://github.com/dux/lux-go) | `./go.mod` `replace` -> `../../libs/lux-go` |
| fez | [github.com/dux/fez](https://github.com/dux/fez) | `./package.json` `link:/Users/dux/dev/libs/fez` |
| postwind | [github.com/dux/postwind](https://github.com/dux/postwind) | `./package.json` `file:/Users/dux/dev/libs/postwind` |

The expected layout is:

```
~/dev/
  libs/
    lux-go/
    fez/
    postwind/
  web/
    sl-cal/
```

If your libs live elsewhere, update the `replace` line in `./go.mod` and the two paths in `./package.json`.

## Install

```sh
# 1. libraries
mkdir -p ~/dev/libs ~/dev/web
git clone git@github.com:dux/lux-go.git   ~/dev/libs/lux-go
git clone git@github.com:dux/postwind.git ~/dev/libs/postwind
git clone git@github.com:dux/fez.git      ~/dev/libs/fez
(cd ~/dev/libs/fez && bun install && bun run build)   # fez does not commit its dist/

# 2. app
git clone git@github.com:dux/sl-cal.git ~/dev/web/sl-cal
cd ~/dev/web/sl-cal
go mod download
bun install
bun run build        # app/assets -> public/assets/app.js (minified)

# 3. databases
createdb sl_cal
bin/firebird         # Firebird 3 in docker, creates ./data/sl_cal.fdb on first start; leave it running
bin/app seed         # migrates, then seeds dev users, a shared space and 100 tasks
```

## Run

```sh
bin/firebird         # Firebird 3 on localhost:3050, database files in ./data
bin/app serve        # http://lvh.me:3000
```

In development the app connects to Firebird on boot and refuses to start when it isn't running.

For frontend work, run the Rollup watch (with livereload) next to it:

```sh
bin/dev-assets.sh
```

Or start all of them with dboss, as defined in `./dboss.yaml`:

```sh
dboss s
```

In development, a request from localhost can sign in as any user with `?uref=<email>`, e.g. `http://lvh.me:3000/?uref=ana@example.com`.
The "Sign in with AuthCog" button uses the hosted AuthCog realm (`auth.authcog.com`).

## Commands

```sh
bin/help             # lists the bin scripts and the app commands
bin/firebird         # runs the development Firebird 3 server in docker, files in ./data
bin/app serve        # serves until SIGINT or SIGTERM
bin/app migrate      # migrates the schema
bin/app seed         # migrates, then seeds development data (refused in production)
bin/test             # creates sl_cal_test if missing, then go vet and go test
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
* `DB_URL` - PostgreSQL URL, e.g. `postgres:///sl_cal?host=/tmp`; `bin/app` and `bin/test` drop an exported `DB_URL`, so set it in `.env` instead

`firebird.url` is the Firebird database, a [firebirdsql](https://github.com/nakagami/firebirdsql) DSN (`user:password@host:port/path/to/db.fdb`).
Only the `development` section sets it, to the `bin/firebird` server; with it unset (test, production) Firebird stays off.
Keep `?timezone=UTC` on it: Firebird `TIMESTAMP` columns have no time zone and the app writes UTC.
The development database lives in `./data`, which git ignores; delete `./data` to start over.

A production setup needs a `production` section (or the env vars above) with its own `host`, `secret` and `db.url`, plus the built `./public/assets`.
