#!/bin/sh
# checks .env, the config and the Firebird server (bin/app check), then starts the dev stack with dboss
set -e
cd "$(dirname "$0")/.."
if ! command -v dboss >/dev/null; then
	echo "dboss is not installed (see README); bin/app serve starts the app alone" >&2
	exit 1
fi
bin/app check
exec dboss s
