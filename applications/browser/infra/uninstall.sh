#!/usr/bin/env bash
set -euo pipefail

# Stops the browser and removes the program files. The profile in
# /workspace/.browser (saved logins) is left in place on purpose.
/opt/remote-browser/browser-up.sh stop 2>/dev/null || true
rm -f /usr/local/bin/browser
rm -f /opt/remote-browser/{server.mjs,index.html,app.js,style.css,open-url.mjs,cli.mjs,browser-up.sh}
rm -rf /opt/remote-browser/chrome
rmdir /opt/remote-browser 2>/dev/null || true
