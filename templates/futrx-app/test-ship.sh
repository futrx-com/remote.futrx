#!/usr/bin/env bash
# Exercise real deployments in a disposable app, with a private copy of Remote's setup file.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d /workspace/.futrx-ship.XXXXXX)"
export FUTRX_SETUP="$work/setup.sh"
cleanup() {
  if [ -n "${unit:-}" ] && grep -Fxq "# Written by $work/recipes/app install" "/etc/systemd/system/$unit.service" 2>/dev/null; then
    "$work/recipes/app" uninstall
  fi
  rm -r -- "$work"
}
trap cleanup EXIT
cp /workspace/setup.sh "$FUTRX_SETUP"
mkdir "$work/kit"
tar -czf - -C "$here" new-app.mjs template | tar -xz -C "$work/kit"
node "$work/kit/new-app.mjs" "Recipes" --host remote.example.com --folder "$work/recipes" --no-start \
  --about "Everything our family cooks" --icon chef-hat --color "#e4572e" \
  --modules recipes:chef-hat,shopping-lists:shopping-cart
cd "$work/recipes"
port="$(node -p "require('./app.json').port")"
unit="recipes-app-$port"
url="http://127.0.0.1:$port"
./app ship
original="$(readlink bin/live)"
curl -fsS "$url/" > "$work/page"
curl -fsS "$url/api/app" > "$work/version"

reject() {
  if ./app ship > "$work/log" 2>&1 || ! grep -Fq "$1" "$work/log"; then
    cat "$work/log" >&2
    exit 1
  fi
  test "$(readlink bin/live)" = "$original"
  test "$(readlink bin/current)" = "$original"
  curl -fsS "$url/" | cmp - "$work/page"
  curl -fsS "$url/api/app" | cmp - "$work/version"
  cmp bin/live/unit.service "/etc/systemd/system/$unit.service"
}

# Reject a bad manifest before restart, then a configuration the Go server cannot load.
cp app.json "$work/app.json"
sed -i 's/"name": "Recipes"/"name": "Too long for the icon"/' app.json
reject "The name is too long"
sed 's/"timeZone": "[^"]*"/"timeZone": false/' "$work/app.json" > app.json
reject "Restarting the previous release"

# A container replacement must also start the good release despite the broken working copy.
./app install --no-setup
curl -fsS "$url/api/app" | cmp - "$work/version"
cp "$work/app.json" app.json
./app ship
test "$(readlink bin/live)" != "$original"
curl -fsS "$url/build.txt" | cmp - frontend/dist/build.txt

# A packaged app is checked and built here, and run by Remote.
node "$work/kit/new-app.mjs" "Packed" --package --folder "$work/remote-app/futrx-app"
cd "$work/remote-app/futrx-app"
test ! -e .git
./app ship
test -x bin/app
test -s frontend/dist/build.txt
if ./app install > "$work/log" 2>&1; then
  echo "A packaged app must not install itself." >&2
  exit 1
fi
echo "Deployment, recovery and packaging passed."
