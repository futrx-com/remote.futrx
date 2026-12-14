#!/usr/bin/env bash
# Bootstrap prerequisites: the packages the Go toolchain installer needs and
# the checkout's pinned Go toolchain. `remote-infra install`, which needs Go to
# build, converges everything else, including the rest of the base packages
# with the Caddy 402 APT recovery. Idempotent: a converged host runs no APT
# command and keeps its Go.
#
# Source this file; it defines step_01_prerequisites only. Expects
# lib/common.sh and lib/go-toolchain.sh to be sourced by the caller.

# bootstrap_packages are what lib/go-toolchain.sh runs: curl downloads Go over
# HTTPS and jq reads GitHub's fallback manifest.
bootstrap_packages=(curl ca-certificates jq)

# step_01_prerequisites CHECKOUT
# Install the missing bootstrap packages, then CHECKOUT's Go pin.
step_01_prerequisites() {
    local checkout="$1" package
    local -a missing=()
    for package in "${bootstrap_packages[@]}"; do
        dpkg-query -W -f='${Status}' "$package" 2>/dev/null | grep -q 'install ok installed' ||
            missing+=("$package")
    done
    if [ "${#missing[@]}" -gt 0 ]; then
        log "apt install ${missing[*]}"
        DEBIAN_FRONTEND=noninteractive apt-get update -qq
        DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "${missing[@]}"
    fi
    ensure_checkout_go_toolchain "$checkout"
}
