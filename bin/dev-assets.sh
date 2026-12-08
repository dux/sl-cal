#!/bin/sh
# dboss dev `js_dev` process: rollup watch of app/assets/app.js into public/assets
set -e
cd "$(dirname "$0")/.."
export NODE_PRESERVE_SYMLINKS=1
exec bun x rollup -cw
