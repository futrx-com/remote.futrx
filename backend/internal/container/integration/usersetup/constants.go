package usersetup

import "time"

const (
	setupScriptPath  = "/workspace/setup.sh"
	setupMarkerPath  = "/var/lib/remote/user-setup.sha256"
	setupRunTimeout  = 15*time.Minute + 30*time.Second
	setupOutputLimit = 64 * 1024
)

// The marker lives in the replaceable root filesystem. A failed run never
// records success, so Start retries it; replacing the container or changing
// the script also replays setup. Missing/non-executable scripts alone are no-ops.
// timeout bounds the guest process even if the host-side lxc client disconnects.
const setupCommand = `set -eu
script="$1"
marker="$2"
verify="${3:-false}"
if [ ! -f "$script" ] || [ ! -x "$script" ]; then
  if [ "$verify" = true ]; then echo "setup.sh must exist and remain executable" >&2; exit 78; fi
  exit 0
fi
umask 077
mkdir -p "$(dirname "$marker")"
exec 9>"$marker.lock"
flock --exclusive 9
if [ "$verify" = true ]; then rm -f "$marker"; fi
checksum=$(sha256sum "$script")
if [ "$verify" != true ] && [ -f "$marker" ] && [ "$(cat "$marker")" = "$checksum" ]; then exit 0; fi
# Reserve an exit code for the project script so LXD/marker failures remain
# infrastructure errors. The outer timeout reports 124 for overlong setup.
bash -e "$script" 9>&- || exit 78
printf '%s\n' "$checksum" > "$marker.tmp"
mv "$marker.tmp" "$marker"
`
