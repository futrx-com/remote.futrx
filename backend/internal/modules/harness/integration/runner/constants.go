package runner

import "time"

// maxLineBytes is the longest stdout line a Session hands to a Protocol.
const maxLineBytes = 64 << 20

// stderrTailBytes is how much of the end of stderr a Session keeps for
// failure classification.
const stderrTailBytes = 16 << 10

// converseGrace is how long a Machine lets a CLI exit by itself after its
// input closes before stopping it.
const converseGrace = 2 * time.Second

// interruptGrace is how long a stopped run whose CLI took an interrupt has
// to end its turn and exit before its process group is killed.
const interruptGrace = 10 * time.Second

// exitGrace is how long a CLI may linger after its run settled and its
// input closed before its process group is stopped. CLIs exit at once;
// this bounds one that hangs, without cutting short a slow shutdown.
const exitGrace = 30 * time.Second

// containerUserHome is HOME inside a project container.
const containerUserHome = "/root"

// runTempPrefix starts the name of a run's private folder under /tmp.
const runTempPrefix = "/tmp/remote-run-"

// defaultLoginTimeout bounds a whole sign-in when the method sets no limit.
const defaultLoginTimeout = 10 * time.Minute

// defaultLoginReadyTimeout bounds the wait for a sign-in link when the
// method sets no limit.
const defaultLoginReadyTimeout = 30 * time.Second

// loginExitTimeout is how long a login command may take to save its login
// after the user's code.
const loginExitTimeout = time.Minute

// credentialFileMode is the mode of a login file copied into a container.
const credentialFileMode = "600"

// loginErrorBytes is how much of a failed device-code login's error the
// sign-in status shows.
const loginErrorBytes = 300

// contextLimitSubtype marks a failure because the context window is full,
// so the platform can tell it from other failures.
const contextLimitSubtype = "context_limit"

// quotaLimitSubtype marks a run that failed because the login's plan limit
// was reached.
const quotaLimitSubtype = "quota_limit"

// accountHomesDir is the folder, inside the default CLI home, that holds
// the isolated homes of runs on saved accounts.
const accountHomesDir = "run-accounts"

// linkSharedScript links shared entries of the default home into an
// isolated account home inside a container, then runs the command. Its
// arguments are the account home, the default home, the number of entries,
// the entries, and the command.
const linkSharedScript = `set -eu
run_home=$1
shared_home=$2
count=$3
shift 3
while [ "$count" -gt 0 ]; do
  target="$shared_home/$1"
  link="$run_home/$1"
  if { [ -e "$target" ] || [ -L "$target" ]; } && [ ! -e "$link" ] && [ ! -L "$link" ]; then
    mkdir -p "$(dirname "$link")"
    ln -sT "$target" "$link" || [ "$(readlink "$link")" = "$target" ]
  fi
  shift
  count=$((count - 1))
done
exec "$@"`

// linkUserHomeScript links every entry of the user home but one into a
// run's own user home inside a container (Home.ViaHOME), skipping entries
// it already has, then runs the command. Its arguments are the run's home,
// the user home, the entry to skip, and the command.
const linkUserHomeScript = `set -eu
run_home=$1
user_home=$2
skip=$3
shift 3
mkdir -p "$run_home"
for target in "$user_home"/* "$user_home"/.[!.]* "$user_home"/..?*; do
  name=${target##*/}
  if [ "$name" = "$skip" ] || { [ ! -e "$target" ] && [ ! -L "$target" ]; }; then
    continue
  fi
  link="$run_home/$name"
  if [ ! -e "$link" ] && [ ! -L "$link" ]; then
    ln -sT "$target" "$link" || [ "$(readlink "$link")" = "$target" ]
  fi
done
exec "$@"`

// loginCheckTimeout bounds asking the adapter whether the host is signed in.
const loginCheckTimeout = 10 * time.Second

// failureReadTimeout bounds asking an adapter.FailureReader why a run
// failed.
const failureReadTimeout = 20 * time.Second

// maxSettingsBytes is the largest Credentials.Settings file published into
// a project container.
const maxSettingsBytes = 1 << 20

// settingsFolderMode is the mode of a folder a Credentials.Settings file is
// published in, and settingsHashPrefix and settingsHashSuffix name the file
// beside it that records the published content's hash.
const (
	settingsFolderMode = "700"
	settingsHashPrefix = ".remote-"
	settingsHashSuffix = ".sha256"
)

// replaceAccessScript accepts login contents only over stdin. Rename in
// the same directory so a live CLI never observes a partial credential.
const replaceAccessScript = `set -eu
umask 077
tmp=$(mktemp "$1.XXXXXX")
trap 'rm -f -- "$tmp"' EXIT
cat > "$tmp"
mv -fT -- "$tmp" "$1"`
