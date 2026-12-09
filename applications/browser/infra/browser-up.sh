#!/bin/sh
# Browser launcher - runs inside the project container as root.
#
# Starts sandboxed headless Chromium as the unprivileged browser user in a
# supervised transient systemd service. Chromium exposes CDP on loopback.
#
# Usage: browser-up.sh start|stop|restart|status
set -u

# Every path, port and unit name can be overridden through the environment so
# the launcher can be exercised next to a running instance.
STATE_DIR="${BROWSER_STATE_DIR:-/workspace/.browser}"
PROFILE="$STATE_DIR/profile"
LOG="$STATE_DIR/browser.log"
CHROME="${BROWSER_CHROME:-/opt/remote-browser/chrome/chrome}"
BROWSER_USER="${BROWSER_USER_NAME:-browser}"
CDP_PORT="${BROWSER_CDP_PORT:-9222}"
LEGACY_XVFB_UNIT="${BROWSER_UNIT_PREFIX:-browser}-xvfb"
CHROME_UNIT="${BROWSER_UNIT_PREFIX:-browser}-chrome"
# Opt-in escape hatch for hosts where Chromium's sandbox cannot start (for
# example user namespaces disabled). Creating this file turns the sandbox off.
NO_SANDBOX_FLAG="$STATE_DIR/allow-no-sandbox"

log() { echo "[browser-up] $*"; }

unit_active() { systemctl is-active --quiet "$1.service" 2>/dev/null; }

cdp_ready() {
  curl -sf --max-time 2 "http://127.0.0.1:$CDP_PORT/json/version" >/dev/null 2>&1
}

prepare_state() {
  install -d -o "$BROWSER_USER" -g "$BROWSER_USER" -m 0700 "$STATE_DIR" "$PROFILE"
  touch "$LOG"
  # Remote re-owns the whole workspace to container root whenever the project
  # container is launched, which would lock the unprivileged browser user out
  # of its own profile. Hand back only what changed; find does not follow
  # symlinks and chown -h never dereferences them.
  find "$STATE_DIR" -not -user "$BROWSER_USER" -exec chown -h "$BROWSER_USER:$BROWSER_USER" {} +
  # A force-deleted container cannot let Chromium clean these symlinks. Remove
  # only Chromium's known lock links, and only while no unit owns the profile.
  if ! unit_active "$CHROME_UNIT"; then
    for lock in SingletonLock SingletonCookie SingletonSocket; do
      [ ! -L "$PROFILE/$lock" ] || rm -f -- "$PROFILE/$lock"
    done
  fi
  install -d -o "$BROWSER_USER" -g "$BROWSER_USER" -m 0700 "$PROFILE/Default"
  /usr/bin/node /opt/remote-browser/profile-preferences.mjs "$PROFILE/Default/Preferences"
  chown "$BROWSER_USER:$BROWSER_USER" "$PROFILE/Default/Preferences"
}

start_chrome() {
  unit_active "$CHROME_UNIT" && return 0
  sandbox_flag=""
  if [ -e "$NO_SANDBOX_FLAG" ]; then
    sandbox_flag="--no-sandbox"
    log "WARNING: sandbox disabled by $NO_SANDBOX_FLAG"
  fi
  systemctl reset-failed "$CHROME_UNIT.service" >/dev/null 2>&1 || true
  # TasksMax counts threads: Chromium passes the 300-task systemd default with
  # a few tabs, and its zygote cannot launch renderers again after one failure.
  # The drawer sets the viewed tab’s size through DevTools. Keep the
  # default surface small for tabs without a viewer.
  # shellcheck disable=SC2086
  systemd-run --quiet --collect --unit="$CHROME_UNIT" --service-type=exec \
    --uid="$BROWSER_USER" --setenv=HOME="$STATE_DIR" \
    -p MemoryMax=1536M -p CPUQuota=200% -p TasksMax=1200 \
    -p "StandardOutput=append:$LOG" -p "StandardError=append:$LOG" \
    "$CHROME" \
    --user-data-dir="$PROFILE" \
    $sandbox_flag --headless --no-first-run --no-default-browser-check \
    --disable-dev-shm-usage \
    --use-gl=angle --use-angle=swiftshader-webgl \
    --renderer-process-limit=4 \
    --disable-background-networking \
    --disable-features=Translate,MediaRouter,OptimizationHints \
    --metrics-recording-only \
    --mute-audio \
    --remote-debugging-port="$CDP_PORT" \
    --force-device-scale-factor=2 \
    --window-position=0,0 --window-size=400,300
}

start() {
  if [ ! -x "$CHROME" ]; then
    log "Chromium is not installed at $CHROME; reinstall the Browser application"
    return 1
  fi
  # Running installations may still have the headed browser from before
  # the upgrade. Restart it once so the new launcher takes effect.
  if unit_active "$LEGACY_XVFB_UNIT"; then
    systemctl stop "$CHROME_UNIT.service" "$LEGACY_XVFB_UNIT.service" || return 1
  fi
  prepare_state
  start_chrome || return 1
  i=0
  while [ "$i" -lt 30 ]; do
    if cdp_ready; then log "ready (cdp :$CDP_PORT)"; return 0; fi
    if ! unit_active "$CHROME_UNIT"; then
      log "Chromium exited before CDP became ready; last log lines:"
      tail -n 15 "$LOG" 2>/dev/null
      if [ ! -e "$NO_SANDBOX_FLAG" ]; then
        log "if the sandbox cannot start on this host, run: touch $NO_SANDBOX_FLAG"
      fi
      stop
      return 1
    fi
    i=$((i + 1)); sleep 1
  done
  log "timed out waiting for CDP"
  stop
  return 1
}

stop() {
  systemctl stop "$CHROME_UNIT.service" "$LEGACY_XVFB_UNIT.service" >/dev/null 2>&1 || true
}

status() {
  if unit_active "$CHROME_UNIT" && cdp_ready; then echo running; else echo stopped; exit 3; fi
}

case "${1:-}" in
  start) start ;;
  stop) stop ;;
  restart) stop; sleep 1; start ;;
  status) status ;;
  *) echo "usage: $0 start|stop|restart|status" >&2; exit 2 ;;
esac
