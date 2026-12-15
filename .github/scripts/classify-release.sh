#!/usr/bin/env bash
# Classify a release tag and reject unsafe application-only releases.
#
# Usage: classify-release.sh MAJOR.MINOR.PATCH
#
# Run this from a Git checkout containing the target tag and its history. The
# script writes GitHub Actions-compatible key=value outputs to stdout. Errors
# and validation details are written to stderr.

set -euo pipefail

is_allowed_patch_hotfix_path() {
    local previous_tag="$1" target_tag="$2" path="$3"
    case "${previous_tag}:${target_tag}:${path}" in
        0.16.0:0.16.1:infra/install.sh|\
        0.16.0:0.16.1:infra/update.sh|\
        0.16.0:0.16.1:infra/steps/00-checkout.sh)
            return 0
            ;;
        *)
            return 1
            ;;
    esac
}

tag="${1:-}"
if ! [[ "$tag" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "release tags must use MAJOR.MINOR.PATCH (got: $tag)" >&2
    exit 1
fi

repo_root="$(git rev-parse --show-toplevel)"
current_train="${tag%.*}"
previous=""
while IFS= read -r candidate; do
    if [[ "$candidate" != "$tag" && "$candidate" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        previous="$candidate"
        break
    fi
done < <(git -C "$repo_root" tag --merged "$tag" --list '[0-9]*' --sort=-v:refname)

kind="infrastructure"
label="Infrastructure"
if [ -n "$previous" ] && [ "${previous%.*}" = "$current_train" ]; then
    kind="application"
    label="Application"

    # These paths affect host convergence, provider toolchains, or workspace
    # images. They cannot ship as a patch release because patch updates
    # deliberately skip the infrastructure updater. Everything under infra/
    # except the QA scripts and shell tests is host convergence (the install
    # and update entry points, their bootstrap steps and libraries, the Go
    # pin); backend/cmd/infra is the host tool they build and run.
    protected_changes="$(git -C "$repo_root" diff --name-only "$previous" "$tag" -- \
        infra \
        ':(exclude)infra/qa' \
        ':(exclude)infra/tests' \
        backend/cmd/infra \
		backend/internal/modules/harness/service/provisioning \
		':(glob)backend/internal/modules/harness/integration/*/assets/**' \
		':(glob)backend/internal/modules/harness/integration/*/factory*.go' \
		':(glob)backend/internal/modules/harness/integration/*/profile*.go' \
		':(glob)backend/internal/modules/harness/integration/*/manifest*.go' \
		backend/internal/modules/harness/integration/runner/bridge.go \
		':(glob)backend/internal/modules/harness/integration/*/install*.go' \
		':(glob)backend/internal/modules/harness/integration/*/provisioning*.go' \
		':(glob)backend/internal/modules/harness/integration/*/constants.go' \
        backend/internal/modules/harness/integration/builtin \
        backend/internal/modules/harness/service/module \
        backend/cmd/install-host-agents \
        backend/internal/integration/hostcli \
        backend/internal/modules/harness/service/hostcli \
        backend/internal/modules/container/service/image)"
    blocked_changes=""
    while IFS= read -r path; do
        [ -n "$path" ] || continue
        # 0.16.1 is a one-time recovery patch for entrypoint regressions in
        # 0.16.0. Keep the exception tied to that exact transition and those
        # exact files so later patch releases retain the normal safety gate.
        if is_allowed_patch_hotfix_path "$previous" "$tag" "$path"; then
            continue
        fi
        blocked_changes="${blocked_changes}${blocked_changes:+$'\n'}${path}"
    done <<<"$protected_changes"
    protected_changes="$blocked_changes"
    if [ -n "$protected_changes" ]; then
        echo "patch release $tag changes infrastructure-managed paths:" >&2
        echo "$protected_changes" >&2
        echo "bump the minor (or major) version so installations run the full updater" >&2
        exit 1
    fi
fi

printf 'kind=%s\n' "$kind"
printf 'label=%s\n' "$label"
printf 'previous=%s\n' "$previous"
