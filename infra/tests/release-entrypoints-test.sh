#!/usr/bin/env bash
# Contracts of the production shell entry points. Release selection, the
# hand-off between releases and the update itself are Go tests
# (backend/cmd/infra: handoff_test.go, update_test.go; internal/release).
set -euo pipefail

TESTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" >/dev/null 2>&1 && pwd)"
INFRA_DIR="$(cd "$TESTS_DIR/.." >/dev/null 2>&1 && pwd)"
UPDATE_SCRIPT="$INFRA_DIR/update.sh"
INSTALL_SCRIPT="$INFRA_DIR/install.sh"
TEST_DIR="$(mktemp -d)"
trap 'rm -rf -- "$TEST_DIR"' EXIT

fail() {
    echo "FAIL: $*" >&2
    exit 1
}

bash -n "$UPDATE_SCRIPT"
bash -n "$INSTALL_SCRIPT"

# Sourcing an entry point defines functions only; it once ran real LXD work.
for script in "$INSTALL_SCRIPT" "$UPDATE_SCRIPT"; do
    (
        . "$script"
        declare -F main >/dev/null || fail "$(basename "$script") does not define main"
    ) >"$TEST_DIR/source.log" 2>&1
    [ ! -s "$TEST_DIR/source.log" ] || fail "sourcing $(basename "$script") produced output"
done

# ───────────────── install.sh ─────────────────

# An origin with a release and an unreleased main commit.
ORIGIN="$TEST_DIR/origin.git"
SOURCE="$TEST_DIR/source"
git init --bare --quiet "$ORIGIN"
git init --quiet "$SOURCE"
git -C "$SOURCE" config user.name Test
git -C "$SOURCE" config user.email test@example.com
printf 'release\n' > "$SOURCE/source.txt"
git -C "$SOURCE" add source.txt
git -C "$SOURCE" commit --quiet -m release
release_commit="$(git -C "$SOURCE" rev-parse HEAD)"
git -C "$SOURCE" tag 0.21.0
printf 'unreleased\n' >> "$SOURCE/source.txt"
git -C "$SOURCE" commit --quiet -am unreleased
main_commit="$(git -C "$SOURCE" rev-parse HEAD)"
git -C "$SOURCE" branch -M main
git -C "$SOURCE" remote add origin "$ORIGIN"
git -C "$SOURCE" push --quiet origin main --tags
git -C "$SOURCE" push --quiet origin main:qa
git --git-dir="$ORIGIN" symbolic-ref HEAD refs/heads/qa

# run_install NAME ARGS... runs install.sh's main under $TEST_DIR/NAME/opt
# with the host steps replaced: no root, APT, Go or build. It records the
# checkout remote-infra would be built from, and the hand-off's argv and
# environment.
run_install() {
    local name="$1"
    shift
    (
        export FUTRX_INSTALL_DIR="$TEST_DIR/$name/opt/remote.futrx"
        export FUTRX_LEGACY_INSTALL_DIR="$TEST_DIR/$name/opt/remote.futrx.dev"
        . "$INSTALL_SCRIPT"
        eval "$(declare -f remote_load_configuration | sed '1s/.*/remote_load_production_configuration ()/')"
        remote_load_configuration() {
            remote_load_production_configuration
            REPOSITORY_URL="$ORIGIN"
        }
        remote_require_supported_host() { OS_ID=debian; }
        remote_install_bootstrap_packages() { :; }
        remote_build_infra_tool() { printf '%s\n' "$CHECKOUT_DIR" > "$TEST_DIR/$name.checkout"; }
        remote_replace_process() {
            printf '%s\n' "$@" > "$TEST_DIR/$name.argv"
            env > "$TEST_DIR/$name.env"
        }
        main "$@"
    ) >"$TEST_DIR/$name.log" 2>&1
}

# A fresh host clones main, whatever GitHub's default branch, keeps the
# token-bearing config owner-only, fetches tags, and lets remote-infra select
# the release: no --checkout-ref, no --selected.
GITHUB_TOKEN=test-token run_install fresh remote.example.com --skip-dns-check \
    --google-client-id=test-client --google-client-secret=test-secret ||
    fail "fresh install failed: $(cat "$TEST_DIR/fresh.log")"
fresh="$TEST_DIR/fresh/opt/remote.futrx"
[ "$(git -C "$fresh" rev-parse HEAD)" = "$main_commit" ] || fail "fresh install did not clone main"
[ "$(stat -c '%a' "$fresh/.git/config")" = "600" ] || fail "clone config is not owner-only"
[ -n "$(git -C "$fresh" tag --list 0.21.0)" ] || fail "fresh install did not fetch release tags"
[ "$(cat "$TEST_DIR/fresh.checkout")" = "$fresh" ] || fail "remote-infra was not built from the install dir"
printf '%s\n' "$fresh/backend/remote-infra" install --hostname=remote.example.com \
    "--install-dir=$fresh" --service-port=7682 --os-id=debian --skip-dns-check \
    --google-client-id=test-client | cmp - "$TEST_DIR/fresh.argv" ||
    fail "installer handed incorrect arguments to remote-infra: $(cat "$TEST_DIR/fresh.argv")"
grep -Fxq 'FUTRX_GOOGLE_CLIENT_SECRET=test-secret' "$TEST_DIR/fresh.env" ||
    fail "the Google client secret did not reach remote-infra's environment"
if grep -q 'test-token' "$TEST_DIR/fresh.env" "$TEST_DIR/fresh.argv" "$TEST_DIR/fresh.log" ||
   grep -q 'test-secret' "$TEST_DIR/fresh.argv" "$TEST_DIR/fresh.log"; then
    fail "installer exposed a credential in argv, the environment or its output"
fi

# A local install needs no hostname or terminal and stays local on hand-off.
run_install local --local "--ref=$release_commit" </dev/null ||
    fail "local install failed: $(cat "$TEST_DIR/local.log")"
grep -Fxq -- --local "$TEST_DIR/local.argv" || fail "local mode lost on hand-off"
grep -Fxq -- "--checkout-ref=$release_commit" "$TEST_DIR/local.argv" || fail "local candidate lost"
if grep -q '^--hostname=' "$TEST_DIR/local.argv" ||
   run_install conflict --local remote.example.com ||
   run_install conflict remote.example.com --local; then
    fail "local mode must exclude an explicit hostname"
fi

# GOOGLE_CLIENT_SECRET in the environment works like --google-client-secret,
# as GITHUB_TOKEN does for --github-token, and stays out of the environment
# remote-infra inherits under its own name.
GOOGLE_CLIENT_SECRET=env-secret run_install envsecret remote.example.com --skip-dns-check \
    --google-client-id=test-client || fail "install with an environment secret failed: $(cat "$TEST_DIR/envsecret.log")"
grep -Fxq 'FUTRX_GOOGLE_CLIENT_SECRET=env-secret' "$TEST_DIR/envsecret.env" ||
    fail "GOOGLE_CLIENT_SECRET from the environment did not reach remote-infra"
if grep -q '^GOOGLE_CLIENT_SECRET=' "$TEST_DIR/envsecret.env" || grep -q 'env-secret' "$TEST_DIR/envsecret.argv"; then
    fail "GOOGLE_CLIENT_SECRET leaked into remote-infra's argv or environment"
fi

# An existing checkout on a narrow refspec moves to main and keeps fetching it.
mkdir -p "$TEST_DIR/narrow/opt"
git clone --quiet --branch qa --single-branch "$ORIGIN" "$TEST_DIR/narrow/opt/remote.futrx"
git -C "$TEST_DIR/narrow/opt/remote.futrx" reset --quiet --hard "$release_commit"
run_install narrow remote.example.com || fail "existing install failed: $(cat "$TEST_DIR/narrow.log")"
[ "$(git -C "$TEST_DIR/narrow/opt/remote.futrx" rev-parse HEAD)" = "$main_commit" ] ||
    fail "an existing checkout did not move to main"
git -C "$TEST_DIR/narrow/opt/remote.futrx" config --get-all remote.origin.fetch |
    grep -Fxq '+refs/heads/main:refs/remotes/origin/main' || fail "the main refspec was not persisted"

# --ref pins a candidate commit, which remote-infra must select as given.
run_install candidate remote.example.com "--ref=$release_commit" ||
    fail "candidate install failed: $(cat "$TEST_DIR/candidate.log")"
[ "$(git -C "$TEST_DIR/candidate/opt/remote.futrx" rev-parse HEAD)" = "$release_commit" ] ||
    fail "candidate install did not check out the candidate"
grep -Fxq -- "--checkout-ref=$release_commit" "$TEST_DIR/candidate.argv" ||
    fail "candidate install did not pass the candidate to remote-infra"

# A pre-rename checkout is prepared in place; remote-infra moves it.
mkdir -p "$TEST_DIR/legacy/opt"
git clone --quiet "$ORIGIN" "$TEST_DIR/legacy/opt/remote.futrx.dev"
run_install legacy remote.example.com || fail "legacy install failed: $(cat "$TEST_DIR/legacy.log")"
[ "$(cat "$TEST_DIR/legacy.checkout")" = "$TEST_DIR/legacy/opt/remote.futrx.dev" ] ||
    fail "legacy install did not build from the legacy checkout"
[ ! -e "$TEST_DIR/legacy/opt/remote.futrx/.git" ] || fail "legacy install cloned a second checkout"
grep -Fxq -- "--install-dir=$TEST_DIR/legacy/opt/remote.futrx" "$TEST_DIR/legacy.argv" ||
    fail "legacy install did not name the canonical install dir"
git clone --quiet "$ORIGIN" "$TEST_DIR/legacy/opt/remote.futrx"
if run_install legacy remote.example.com; then
    fail "an install with both checkouts was accepted"
fi
grep -q 'refusing to overwrite either' "$TEST_DIR/legacy.log" || fail "unclear refusal of two checkouts"

# CROSS-RELEASE CONTRACT: an older installer re-executes this file in the
# release it selected, with its credentials on a descriptor and the selection
# in the environment. The checkout is used as it is.
exec {secrets_fd}< <(printf '%s\0%s\0' test-token test-secret)
FUTRX_INSTALL_REEXEC_SECRETS_FD="$secrets_fd" FUTRX_INSTALL_CHECKOUT_SELECTED=1 \
    FUTRX_CHECKOUT_REF=0.21.0 FORCE_REBUILD_BASE_IMAGE=1 GOOGLE_CLIENT_SECRET=ignored \
    run_install reexec remote.example.com --skip-dns-check --google-client-id=test-client ||
    fail "older installer hand-off failed: $(cat "$TEST_DIR/reexec.log")"
exec {secrets_fd}<&-
[ "$(cat "$TEST_DIR/reexec.checkout")" = "$(cd "$INFRA_DIR/.." && pwd)" ] ||
    fail "a selected checkout was not used as it is"
[ ! -e "$TEST_DIR/reexec/opt/remote.futrx" ] || fail "a selected install touched the install dir"
printf '%s\n' "$(cd "$INFRA_DIR/.." && pwd)/backend/remote-infra" install --hostname=remote.example.com \
    "--install-dir=$TEST_DIR/reexec/opt/remote.futrx" --service-port=7682 --os-id=debian --skip-dns-check \
    --checkout-ref=0.21.0 --google-client-id=test-client --rebuild-base-image --selected |
    cmp - "$TEST_DIR/reexec.argv" || fail "older installer hand-off mapped incorrectly: $(cat "$TEST_DIR/reexec.argv")"
grep -Fxq 'FUTRX_GOOGLE_CLIENT_SECRET=test-secret' "$TEST_DIR/reexec.env" ||
    fail "the descriptor's Google client secret did not reach remote-infra"
if grep -Eq '^(FUTRX_INSTALL_REEXEC_SECRETS_FD|GITHUB_TOKEN|GOOGLE_CLIENT_SECRET|FUTRX_CHECKOUT_REF|FUTRX_INSTALL_CHECKOUT_SELECTED|FORCE_REBUILD_BASE_IMAGE)=' \
    "$TEST_DIR/reexec.env" || grep -q test-token "$TEST_DIR/reexec.env" "$TEST_DIR/reexec.argv"; then
    fail "older installer hand-off state leaked to remote-infra"
fi

# Arguments are validated before anything needs root, including curl|bash.
if bash "$INSTALL_SCRIPT" test.example.com --ref=main >/dev/null 2>"$TEST_DIR/err"; then
    fail "install.sh accepted a movable ref"
fi
grep -q '^--ref must be a full 40-character commit SHA$' "$TEST_DIR/err" || fail "unclear immutable-ref error"
if bash "$INSTALL_SCRIPT" 192.0.2.1 >/dev/null 2>"$TEST_DIR/err"; then
    fail "install.sh accepted an IP address as hostname"
fi
grep -q 'not an IP address' "$TEST_DIR/err" || fail "unclear IP hostname error"
if bash "$INSTALL_SCRIPT" test.example.com --surprise </dev/null >/dev/null 2>"$TEST_DIR/err"; then
    fail "install.sh accepted an unknown flag"
fi

# ───────────────── update.sh ─────────────────

# --help needs neither root nor Go.
bash "$UPDATE_SCRIPT" --help | grep -q 'full infrastructure update' || fail "update.sh --help"

# CROSS-RELEASE CONTRACT: older backends run `bash <install>/infra/update.sh
# --ref=<tag>` and operators pass a hostname and flags. update.sh builds its
# own checkout's remote-infra with its Go pin and forwards every argument and
# the environment to `remote-infra update --kind=infrastructure`.
checkout="$TEST_DIR/update-checkout"
mkdir -p "$checkout/infra/lib" "$checkout/backend"
cp "$UPDATE_SCRIPT" "$checkout/infra/update.sh"
cat > "$TEST_DIR/fake-remote-infra" <<STUB
#!/usr/bin/env bash
printf '%s\n' "\$@" > "$TEST_DIR/update.argv"
env > "$TEST_DIR/update.env"
STUB
chmod +x "$TEST_DIR/fake-remote-infra"
cat > "$checkout/infra/lib/common.sh" <<STUB
require_root() { echo "root \$1" >> "$TEST_DIR/update.steps"; }
build_infra_tool() { echo "build \$1 \$2" >> "$TEST_DIR/update.steps"; cp "$TEST_DIR/fake-remote-infra" "\$2"; }
STUB
cat > "$checkout/infra/lib/go-toolchain.sh" <<STUB
ensure_checkout_go_toolchain() { echo "go \$1" >> "$TEST_DIR/update.steps"; }
STUB
FUTRX_INSTALL_DIR=/opt/remote.futrx FUTRX_LEGACY_INSTALL_DIR=/opt/remote.futrx.dev \
    FUTRX_UPDATE_REEXECED=1 FUTRX_UPDATE_PROGRESS_PATH=/tmp/progress.json FUTRX_UPDATE_SELECTED_REF=0.21.0 \
    bash "$checkout/infra/update.sh" remote.example.com --ref=0.22.0 --include-busy --skip-workspaces ||
    fail "update.sh forwarder failed"
printf '%s\n' "root this updater" "go $checkout" "build $checkout $checkout/backend/remote-infra" |
    cmp - "$TEST_DIR/update.steps" || fail "update.sh did not install Go before building: $(cat "$TEST_DIR/update.steps")"
printf '%s\n' update --kind=infrastructure remote.example.com --ref=0.22.0 --include-busy --skip-workspaces |
    cmp - "$TEST_DIR/update.argv" || fail "update.sh forwarded incorrect arguments: $(cat "$TEST_DIR/update.argv")"
for variable in FUTRX_INSTALL_DIR=/opt/remote.futrx FUTRX_LEGACY_INSTALL_DIR=/opt/remote.futrx.dev \
    FUTRX_UPDATE_REEXECED=1 FUTRX_UPDATE_PROGRESS_PATH=/tmp/progress.json FUTRX_UPDATE_SELECTED_REF=0.21.0; do
    grep -Fxq "$variable" "$TEST_DIR/update.env" || fail "update.sh did not forward $variable"
done

# ───────────────── legacy boot unit ─────────────────

# CROSS-RELEASE CONTRACT: futrx-lxd-forward.service units rendered by releases
# <= 0.47.0 run `/bin/bash <install>/infra/lib/container-forwarding.sh --apply
# <bridge>` until remote-infra rewrites them. The script must exist, parse,
# and apply on its own (it sources nothing).
FORWARDING_SCRIPT="$INFRA_DIR/lib/container-forwarding.sh"
[ -f "$FORWARDING_SCRIPT" ] && [ -x "$FORWARDING_SCRIPT" ] ||
    fail "the legacy forwarding script for old futrx-lxd-forward.service units is missing"
bash -n "$FORWARDING_SCRIPT" || fail "the legacy forwarding script does not parse"
mkdir -p "$TEST_DIR/iptables-bin"
cat > "$TEST_DIR/iptables-bin/iptables" <<STUB
#!/usr/bin/env bash
printf '%s\n' "\$*" >> "$TEST_DIR/iptables.calls"
case "\$*" in
    "-S FORWARD") printf -- '-P FORWARD DROP\n' ;;
    "-S DOCKER-USER") exit 1 ;;
    "-C "*) exit 1 ;;
esac
STUB
chmod +x "$TEST_DIR/iptables-bin/iptables"
(cd "$TEST_DIR" && PATH="$TEST_DIR/iptables-bin:$PATH" /bin/bash "$FORWARDING_SCRIPT" --apply lxdbr0) \
    >"$TEST_DIR/forwarding.out" 2>&1 || fail "the legacy forwarding unit command failed: $(cat "$TEST_DIR/forwarding.out")"
grep -Fxq -- '-I FORWARD -i lxdbr0 -j ACCEPT' "$TEST_DIR/iptables.calls" &&
    grep -Fxq -- '-I FORWARD -o lxdbr0 -j ACCEPT' "$TEST_DIR/iptables.calls" ||
    fail "the legacy forwarding script did not accept the bridge: $(cat "$TEST_DIR/iptables.calls")"

echo "Production release entrypoint tests passed"
