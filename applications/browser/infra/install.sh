#!/usr/bin/env bash
set -euo pipefail

# Browser installer. Runs as root inside the project container.
# Installs the pinned Chrome for Testing build, and an
# unprivileged `browser` user so Chromium runs with its sandbox enabled.

CHROME_VERSION=156.0.8078.80
VENDOR_URL=https://github.com/futrx-com/remote.futrx/releases/download/vendors-browser-156.0.8078.80-pw-1.60.0
INSTALL_DIR=/opt/remote-browser
APP_DIR=/opt/remote-browser
STATE_DIR=/workspace/.browser
BROWSER_USER=browser

/usr/bin/node -e 'if (typeof WebSocket !== "function") process.exit(1)'

case "$(uname -m)" in
  x86_64)
    CFT_PLATFORM=linux64
    CHROME_ARCHIVE=chrome-linux64
    CHROME_SHA=b711c720f774be355197f32edf37e0651418ba036d92446ee2da19ac017540a7
    ;;
  aarch64|arm64)
    CFT_PLATFORM=linux-arm64
    CHROME_ARCHIVE=chrome-linux-arm64
    CHROME_SHA=1f496a826c9ba4d6a5f5bf2de686145fe718528c2cc3dbeb96b5893b89653724
    ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

chrome_installed() {
  [ -x "$INSTALL_DIR/chrome/chrome" ] &&
    "$INSTALL_DIR/chrome/chrome" --version 2>/dev/null | grep -Fq "Chrome for Testing $CHROME_VERSION"
}

install_packages() {
  export DEBIAN_FRONTEND=noninteractive
  # Wait for the apt/dpkg lock instead of failing when apt-daily is mid-run.
  local apt="apt-get -o DPkg::Lock::Timeout=300"
  $apt update -qq
  $apt install -y -qq \
    libgtk-3-0t64 libgbm1 libasound2t64 libnss3 libxshmfence1 \
    curl unzip iproute2 fonts-liberation fonts-noto-core fonts-noto-color-emoji

  # Ubuntu 24.04 ships AppArmor profiles for browser binaries whose network
  # rules fail to match inside a nested LXD AppArmor namespace, denying every
  # socket a confined browser creates. Allow network through the profile's
  # local include, which survives chrome package upgrades.
  mkdir -p /etc/apparmor.d/local
  echo "  network," > /etc/apparmor.d/local/chrome
  if [ -f /etc/apparmor.d/chrome ] && command -v apparmor_parser >/dev/null 2>&1; then
    apparmor_parser -r /etc/apparmor.d/chrome 2>/dev/null || true
  fi
}

install_chrome() {
  chrome_installed && return 0
  local stage name url
  stage="$(mktemp -d)"
  trap 'rm -rf -- "$stage"' RETURN
  name="$CHROME_ARCHIVE.zip"
  url="https://storage.googleapis.com/chrome-for-testing-public/$CHROME_VERSION/$CFT_PLATFORM/$name"
  if ! curl -fsSL --retry 3 --connect-timeout 15 --max-time 300 -o "$stage/$name" "$url"; then
    echo "upstream unavailable; downloading $name from the vendored release"
    curl -fsSL --retry 3 --connect-timeout 15 --max-time 300 -o "$stage/$name" "$VENDOR_URL/$name"
  fi
  printf '%s  %s\n' "$CHROME_SHA" "$stage/$name" | sha256sum -c --quiet
  unzip -q "$stage/$name" -d "$stage"
  rm -rf -- "$INSTALL_DIR/chrome"
  install -d -m 0755 "$INSTALL_DIR"
  mv "$stage/$CHROME_ARCHIVE" "$INSTALL_DIR/chrome"
  chmod -R a+rX "$INSTALL_DIR"
  chrome_installed
}

ensure_user() {
  if ! id "$BROWSER_USER" >/dev/null 2>&1; then
    useradd --system --create-home --home-dir /var/lib/browser \
      --shell /usr/sbin/nologin "$BROWSER_USER"
  fi
}

# Reuse logins from a profile left by the retired built-in Agent Browser. Only
# copied once, and only if the new profile does not exist yet.
migrate_profile() {
  local old=/workspace/.browser-gui/profile
  install -d -o "$BROWSER_USER" -g "$BROWSER_USER" -m 0700 "$STATE_DIR"
  if [ ! -e "$STATE_DIR/profile" ] && [ -d "$old" ]; then
    cp -a "$old" "$STATE_DIR/profile"
    rm -f -- "$STATE_DIR/profile"/Singleton{Lock,Cookie,Socket}
  fi
  install -d -m 0700 "$STATE_DIR/profile"
  chown -R "$BROWSER_USER:$BROWSER_USER" "$STATE_DIR"
}

install_app() {
  install -d "$APP_DIR"
  install -m 0644 "${APP_PACKAGE_DIR:?}/infra/"{server.mjs,screenshot.mjs,websocket.mjs,http_api.mjs,profile-preferences.mjs} "$APP_DIR/"
  install -m 0755 "$APP_PACKAGE_DIR/infra/"{open-url.mjs,cli.mjs,browser-up.sh} "$APP_DIR/"
  ln -sf "$APP_DIR/cli.mjs" /usr/local/bin/browser
}

install_packages
install_chrome
ensure_user
migrate_profile
install_app
