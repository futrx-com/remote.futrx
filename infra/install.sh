#!/usr/bin/env bash
#
# remote.futrx — installer bootstrap and full host-convergence entry point.
#
# Use this for a first installation or an intentional repair/re-convergence of
# an existing host. It only gets the host to where Go can take over: git, curl
# and ca-certificates when missing, a clone of main (or a refresh of the
# existing checkout), that checkout's pinned Go (steps/01-prerequisites.sh),
# and its backend/remote-infra. `remote-infra install` then selects the
# release (the latest release tag, or --ref), hands over to that release's own
# remote-infra when the selection moves the checkout, and converges the host.
#
# A re-run is not an application-only deployment: it can change host
# configuration and restart the backend. For normal releases, prefer
# Settings -> Updates, or infra/update.sh for a manual infrastructure update.
#
# Usage (from a clone):
#   sudo bash infra/install.sh <hostname> [flags]
#   sudo bash infra/install.sh --local [flags]
#
# Usage (fresh box, curl|bash):
#   curl -fsSL https://remote.futrx.com/get | sudo bash -s -- <hostname> [flags]
#   (https://remote.futrx.com/get is a 301 to this file's raw.githubusercontent
#   URL, served by the marketing site's public/_redirects.)
#
# Flags:
#   --local                          serve https://remote.localhost on this host
#                                    and its LXD bridge, trusting a local CA.
#   --skip-dns-check                 useful on cloud bootstrap where the public
#                                    A record is set but propagation isn't done.
#   --ref=<40-character commit SHA>  install an immutable candidate commit instead
#                                    of the latest release (used by QA installs).
#   --github-token=ghp_xxx           private-repo PAT; prefer the GITHUB_TOKEN
#                                    environment variable to keep it out of
#                                    shell history.
#   --google-client-id=...           optional; can be added in Settings later.
#   --google-client-secret=...       optional; can be added in Settings later.
#
# Environment:
#   GITHUB_TOKEN                     same as --github-token.
#   GOOGLE_CLIENT_SECRET             same as --google-client-secret; keeps the
#                                    secret out of shell history.
#   FUTRX_INSTALL_DIR                override /opt/remote.futrx (QA/tests).
#   FUTRX_LEGACY_INSTALL_DIR         override /opt/remote.futrx.dev (tests).
#
# CROSS-RELEASE CONTRACT: an older release's installer selects a release and
# then re-executes that release's infra/install.sh with the GitHub token and
# Google client secret NUL-separated on FUTRX_INSTALL_REEXEC_SECRETS_FD, and
# with FUTRX_INSTALL_CHECKOUT_SELECTED=1, FUTRX_CHECKOUT_REF and, from its
# updater, FORCE_REBUILD_BASE_IMAGE=1. They map to `remote-infra install`'s
# --selected, --checkout-ref and --rebuild-base-image.

set -euo pipefail

# remote_replace_process COMMAND...
# Replace this process; tests override it.
remote_replace_process() {
    exec "$@"
}

# remote_receive_reexec_secrets
# Read the credentials an older installer passed on an inherited descriptor,
# then close it, so neither appears in argv or the environment.
remote_receive_reexec_secrets() {
    local secrets_fd="${FUTRX_INSTALL_REEXEC_SECRETS_FD:-}"
    FUTRX_INSTALL_REEXEC_HAS_SECRETS=0
    if [ -z "$secrets_fd" ]; then
        return 0
    fi
    if ! [[ "$secrets_fd" =~ ^[1-9][0-9]*$ ]] || (( 10#$secrets_fd < 10 )); then
        echo "invalid installer credential descriptor" >&2
        exit 1
    fi
    if ! IFS= read -r -d '' FUTRX_INSTALL_REEXEC_GITHUB_TOKEN <&"$secrets_fd" ||
       ! IFS= read -r -d '' FUTRX_INSTALL_REEXEC_GOOGLE_CLIENT_SECRET <&"$secrets_fd"; then
        echo "could not receive installer credentials from selected checkout" >&2
        exit 1
    fi
    exec {secrets_fd}<&-
    unset FUTRX_INSTALL_REEXEC_SECRETS_FD
    FUTRX_INSTALL_REEXEC_HAS_SECRETS=1
}

# remote_load_configuration
# Set the defaults, the older installers' hand-off state, and the received
# credentials as unexported shell variables.
remote_load_configuration() {
    INSTALL_DIR="${FUTRX_INSTALL_DIR:-/opt/remote.futrx}"
    LEGACY_INSTALL_DIR="${FUTRX_LEGACY_INSTALL_DIR:-/opt/remote.futrx.dev}"
    SERVICE_PORT="${SERVICE_PORT:-7682}"
    REPOSITORY_URL="https://github.com/futrx-com/remote.futrx.git"
    MAIN_REFSPEC="+refs/heads/main:refs/remotes/origin/main"
    HOSTNAME=""
    LOCAL_INSTALL=0
    SKIP_DNS_CHECK=0
    CANDIDATE_REF=""
    CHECKOUT_REF="${FUTRX_CHECKOUT_REF:-}"
    CHECKOUT_SELECTED="${FUTRX_INSTALL_CHECKOUT_SELECTED:-0}"
    REBUILD_BASE_IMAGE="${FORCE_REBUILD_BASE_IMAGE:-}"
    # Credentials stay unexported; the hand-off state is consumed here. The
    # flags and an older installer's descriptor win over the environment.
    local github_token="${GITHUB_TOKEN:-}" google_client_secret="${GOOGLE_CLIENT_SECRET:-}"
    unset GITHUB_TOKEN GOOGLE_CLIENT_SECRET FUTRX_CHECKOUT_REF FUTRX_INSTALL_CHECKOUT_SELECTED FORCE_REBUILD_BASE_IMAGE
    GITHUB_TOKEN="$github_token"
    GOOGLE_CLIENT_ID=""
    GOOGLE_CLIENT_SECRET="$google_client_secret"
    if [ "${FUTRX_INSTALL_REEXEC_HAS_SECRETS:-0}" = "1" ]; then
        GITHUB_TOKEN="$FUTRX_INSTALL_REEXEC_GITHUB_TOKEN"
        GOOGLE_CLIENT_SECRET="$FUTRX_INSTALL_REEXEC_GOOGLE_CLIENT_SECRET"
    fi
    unset FUTRX_INSTALL_REEXEC_HAS_SECRETS
    unset FUTRX_INSTALL_REEXEC_GITHUB_TOKEN FUTRX_INSTALL_REEXEC_GOOGLE_CLIENT_SECRET
    PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin"
    export PATH
}

# remote_parse_install_arguments ARGS...
# Parse and validate the flags and the hostname before anything needs root.
remote_parse_install_arguments() {
    local a
    for a in "$@"; do
        case "$a" in
            --local)                  LOCAL_INSTALL=1 ;;
            --skip-dns-check)         SKIP_DNS_CHECK=1 ;;
            --ref=*)                  CANDIDATE_REF="${a#*=}" ;;
            --google-client-id=*)     GOOGLE_CLIENT_ID="${a#*=}" ;;
            --google-client-secret=*) GOOGLE_CLIENT_SECRET="${a#*=}" ;;
            --github-token=*)         GITHUB_TOKEN="${a#*=}" ;;
            --*) echo "unknown flag: $a" >&2; exit 1 ;;
            *)   [ -n "$HOSTNAME" ] || HOSTNAME="$a" ;;
        esac
    done
    if [ -n "$CANDIDATE_REF" ]; then
        # Inline: in curl|bash mode no checkout exists to source helpers from.
        if ! [[ "$CANDIDATE_REF" =~ ^[0-9a-fA-F]{40}$ ]]; then
            echo "--ref must be a full 40-character commit SHA" >&2
            exit 1
        fi
        CHECKOUT_REF="$CANDIDATE_REF"
    fi
    if [ "$LOCAL_INSTALL" = 1 ]; then
        if [ -n "$HOSTNAME" ]; then
            echo "--local cannot be combined with a hostname" >&2
            exit 1
        fi
        return 0
    fi
    if [ -z "$HOSTNAME" ] && [ -t 0 ]; then
        read -rp "Public hostname (must already point here in DNS): " HOSTNAME || true
    fi
    if [ -z "$HOSTNAME" ]; then
        echo "hostname is required (pass as first argument)" >&2
        echo "  example: sudo bash infra/install.sh remote.example.com" >&2
        exit 1
    fi
    # Let's Encrypt rejects IP identifiers: a Caddyfile with an IP hostname
    # loads but never gets a certificate, taking the site down silently.
    if [[ "$HOSTNAME" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$|^\[.*\]$ ]]; then
        echo "hostname must be a DNS name, not an IP address (got: $HOSTNAME)" >&2
        echo "  Let's Encrypt cannot issue certs for IPs and your site will lose TLS." >&2
        exit 1
    fi
}

# remote_require_supported_host
# Require root on Ubuntu or Debian, and remember the os-release ID.
remote_require_supported_host() {
    if [ "$EUID" -ne 0 ]; then
        echo "this installer needs root; rerun with sudo" >&2
        exit 1
    fi
    # cloud-init user-data and systemd-run start this without HOME; Go then
    # has no module cache and npm no cache directory.
    export HOME="${HOME:-/root}"
    if [ ! -r /etc/os-release ]; then
        echo "cannot detect distro — /etc/os-release missing" >&2
        exit 1
    fi
    OS_ID="$(. /etc/os-release && printf '%s' "${ID:-}")"
    case "$OS_ID" in
        ubuntu|debian) ;;
        *) echo "only Ubuntu/Debian supported (detected: ${OS_ID:-unknown})." >&2; exit 1 ;;
    esac
}

# remote_install_bootstrap_packages
# Install git, curl and ca-certificates with plain APT, only when missing.
remote_install_bootstrap_packages() {
    local package
    local -a missing=()
    for package in git curl ca-certificates; do
        dpkg-query -W -f='${Status}' "$package" 2>/dev/null | grep -q 'install ok installed' ||
            missing+=("$package")
    done
    if [ "${#missing[@]}" -gt 0 ]; then
        echo "==> apt install ${missing[*]}"
        DEBIAN_FRONTEND=noninteractive apt-get update -qq
        DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "${missing[@]}"
    fi
}

# remote_prepare_checkout
# Set CHECKOUT_DIR to the checkout remote-infra is built from. An older
# installer's selected checkout is used as it is; otherwise main is cloned,
# or an existing checkout is moved to main (or the --ref candidate). A
# pre-rename checkout is prepared in place; `remote-infra install` moves it.
remote_prepare_checkout() {
    if [ "$CHECKOUT_SELECTED" = "1" ] && [ -n "${BASH_SOURCE[0]:-}" ] &&
       [ -f "$(dirname "${BASH_SOURCE[0]}")/../backend/go.mod" ]; then
        CHECKOUT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
        return 0
    fi
    CHECKOUT_DIR="$INSTALL_DIR"
    if [ -d "$LEGACY_INSTALL_DIR/.git" ] && [ ! -L "$LEGACY_INSTALL_DIR" ]; then
        if [ -d "$INSTALL_DIR/.git" ]; then
            echo "both $LEGACY_INSTALL_DIR and $INSTALL_DIR contain installations; refusing to overwrite either" >&2
            exit 1
        fi
        CHECKOUT_DIR="$LEGACY_INSTALL_DIR"
    fi

    if [ ! -d "$CHECKOUT_DIR/.git" ]; then
        if [ -d "$CHECKOUT_DIR" ] && [ -n "$(ls -A "$CHECKOUT_DIR" 2>/dev/null)" ]; then
            echo "$CHECKOUT_DIR exists and is not empty — refusing to overwrite" >&2
            exit 1
        fi
        remote_clone_main
    elif [ -z "$CANDIDATE_REF" ]; then
        echo "==> Moving $CHECKOUT_DIR to main"
        # Persist the main refspec, not just this fetch, so later plain
        # fetches keep refreshing origin/main on a checkout whose
        # remote.origin.fetch still names another branch.
        git -C "$CHECKOUT_DIR" config remote.origin.fetch "$MAIN_REFSPEC"
        git -C "$CHECKOUT_DIR" fetch --quiet --tags --prune --prune-tags origin
        git -C "$CHECKOUT_DIR" reset --hard origin/main
    fi
    if [ -n "$CANDIDATE_REF" ]; then
        echo "==> Selecting candidate commit $CANDIDATE_REF"
        git -C "$CHECKOUT_DIR" fetch --quiet --depth=1 origin "$CANDIDATE_REF"
        git -C "$CHECKOUT_DIR" reset --hard "$CANDIDATE_REF"
    fi
}

# remote_clone_main
# Shallow-clone main into CHECKOUT_DIR regardless of the repository's GitHub
# default branch (which may temporarily point at a QA branch);
# `remote-infra install` then selects the latest release tag. The token
# authenticates a private repository and stays in the owner-only .git/config.
remote_clone_main() {
    local TARGET="$CHECKOUT_DIR" CLONE_URL="$REPOSITORY_URL"
    if [ -n "$GITHUB_TOKEN" ] && [[ "$REPOSITORY_URL" == https://* ]]; then
        CLONE_URL="https://x-access-token:${GITHUB_TOKEN}@${REPOSITORY_URL#https://}"
    fi
    echo "==> Cloning main to $TARGET"
    mkdir -p "$TARGET"
    if ! git clone --depth=1 --branch main --single-branch "$CLONE_URL" "$TARGET"; then
        echo "git clone failed." >&2
        if [ -z "$GITHUB_TOKEN" ]; then
            echo "  This repository is private. Re-run with GITHUB_TOKEN=<fine-grained PAT with Contents: Read>." >&2
        fi
        exit 1
    fi
    chmod 0600 "$TARGET/.git/config"
    git -C "$TARGET" fetch --quiet --tags origin
}

# remote_build_infra_tool
# Install the checkout's prerequisites and Go pin, then build its
# remote-infra beside the backend, where the systemd units run it.
remote_build_infra_tool() {
    # shellcheck source=lib/common.sh
    . "$CHECKOUT_DIR/infra/lib/common.sh"
    # shellcheck source=lib/go-toolchain.sh
    . "$CHECKOUT_DIR/infra/lib/go-toolchain.sh"
    # shellcheck source=steps/01-prerequisites.sh
    . "$CHECKOUT_DIR/infra/steps/01-prerequisites.sh"
    step_01_prerequisites "$CHECKOUT_DIR"
    log "Building the host convergence command (backend/cmd/infra)"
    build_infra_tool "$CHECKOUT_DIR" "$CHECKOUT_DIR/backend/remote-infra"
}

# remote_exec_infra_tool
# Replace this process with `remote-infra install`. Settings travel as
# arguments; the Google client secret only in the environment; the GitHub
# token is no longer needed and is dropped.
remote_exec_infra_tool() {
    local target="--hostname=$HOSTNAME"
    if [ "$LOCAL_INSTALL" = 1 ]; then
        target=--local
    fi
    local -a args=(
        install
        "$target"
        "--install-dir=$INSTALL_DIR"
        "--service-port=$SERVICE_PORT"
        "--os-id=$OS_ID"
    )
    [ "$SKIP_DNS_CHECK" -eq 0 ] || args+=(--skip-dns-check)
    [ -z "$CHECKOUT_REF" ] || args+=("--checkout-ref=$CHECKOUT_REF")
    [ -z "$GOOGLE_CLIENT_ID" ] || args+=("--google-client-id=$GOOGLE_CLIENT_ID")
    [ -z "$REBUILD_BASE_IMAGE" ] || args+=(--rebuild-base-image)
    [ "$CHECKOUT_SELECTED" != "1" ] || args+=(--selected)
    unset GITHUB_TOKEN
    FUTRX_GOOGLE_CLIENT_SECRET="$GOOGLE_CLIENT_SECRET" \
        remote_replace_process "$CHECKOUT_DIR/backend/remote-infra" "${args[@]}"
}

# main ARGS...
# Bootstrap the host and hand over to `remote-infra install`.
main() {
    remote_receive_reexec_secrets
    remote_load_configuration
    remote_parse_install_arguments "$@"
    remote_require_supported_host
    remote_install_bootstrap_packages
    remote_prepare_checkout
    remote_build_infra_tool
    remote_exec_infra_tool
}

# Sourced (e.g. by tests) - definitions only. Note the guard defaults to
# *executing*: BASH_SOURCE is unset when bash reads from stdin (`bash -s`),
# which must still run (curl|bash mode).
if [[ -n "${BASH_SOURCE[0]:-}" ]] && [[ "${BASH_SOURCE[0]}" != "${0}" ]]; then
    return 0 2>/dev/null || exit 0
fi
main "$@"
