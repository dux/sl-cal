# SL Cal

Shared task calendar.
Users sign in with [AuthCog](https://authcog.com), share spaces, and see a space's tasks as a list, a calendar or a day-by-day view.

* Backend: Go on [lux-go](https://github.com/dux/lux-go) with PostgreSQL ([pgx](https://github.com/jackc/pgx), [bun](https://github.com/uptrace/bun)) and HAML views in `./app/views`.
* Frontend: [Fez](https://github.com/dux/fez) components in `./app/assets/fez`, styled with [PostWind](https://github.com/dux/postwind), bundled by [Rollup](https://rollupjs.org) into `./public/assets/app.js`.
* Dev runner: [dboss](https://github.com/dux/dboss) (optional).

## Requirements

* [Go](https://go.dev/dl/) 1.26+
* [PostgreSQL](https://www.postgresql.org/download/) with `createdb` on the `PATH`, listening on the `/tmp` socket
* [Bun](https://bun.sh)
* [dboss](https://github.com/dux/dboss) (optional, runs the app and the asset watch together)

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

# 3. database
createdb sl_cal
bin/app seed         # migrates, then seeds dev users, a shared space and 100 tasks
```

## Run

```sh
bin/app serve        # http://lvh.me:3000
```

For frontend work, run the Rollup watch (with livereload) next to it:

```sh
bin/dev-assets.sh
```

Or start both with dboss, as defined in `./dboss.yaml`:

```sh
dboss s
```

In development, a request from localhost can sign in as any user with `?uref=<email>`, e.g. `http://lvh.me:3000/?uref=ana@example.com`.
The "Sign in with AuthCog" button uses the hosted AuthCog realm (`auth.authcog.com`).

## Commands

```sh
bin/help             # lists the bin scripts and the app commands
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

A production setup needs a `production` section (or the env vars above) with its own `host`, `secret` and `db.url`, plus the built `./public/assets`.
