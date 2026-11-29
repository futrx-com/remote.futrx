#!/usr/bin/env bash
# Rebuild after editing an installer asset. Run from any working directory.
set -euo pipefail
cd "$(dirname "$0")/.."
tar --sort=name --mtime='UTC 1970-01-01' --owner=0 --group=0 --numeric-owner \
    -cf - infra/app.js infra/browser-up.sh infra/cli.mjs infra/index.html infra/open-url.mjs infra/server.mjs infra/style.css | gzip -n > infra/payload.tar.gz
