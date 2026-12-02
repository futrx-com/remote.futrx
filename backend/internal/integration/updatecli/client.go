// Package updatecli shells out to git and the repo's installer scripts on
// behalf of the self-update flow. Deliberately policy-free: the selfupdate
// service decides what runs and when; this package only knows how.
package updatecli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"futrx.local/catalog/infra/migrationcheck"

	serviceselfupdate "github.com/futrx-com/remote.futrx.com/internal/service/selfupdate"
)

const lsRemoteTimeout = 30 * time.Second

type Client struct{}

func New() Client { return Client{} }

// ListRemoteTags returns the tag names on the checkout's origin remote,
// reusing whatever credentials are embedded in its git config. Annotated
// tags appear once (the "^{}" peel lines are folded into their tag).
func (Client) ListRemoteTags(ctx context.Context, installDir string) ([]string, error) {
	refs, err := listRemoteTagRefs(ctx, installDir)
	if err != nil {
		return nil, err
	}
	tags := make([]string, 0, len(refs))
	for _, ref := range refs {
		tags = append(tags, ref.name)
	}
	return tags, nil
}

// ListRemoteTagsForCommit finds release aliases for a running binary stamped
// with a commit hash rather than a version. A short hash must identify one
// commit across remote tags; otherwise it cannot safely establish a baseline.
func (Client) ListRemoteTagsForCommit(ctx context.Context, installDir, commitPrefix string) ([]string, error) {
	refs, err := listRemoteTagRefs(ctx, installDir)
	if err != nil {
		return nil, err
	}
	var commit string
	var tags []string
	for _, ref := range refs {
		if !strings.HasPrefix(strings.ToLower(ref.sha), strings.ToLower(commitPrefix)) {
			continue
		}
		if commit != "" && commit != ref.sha {
			return nil, fmt.Errorf("commit prefix %s matches multiple tagged commits", commitPrefix)
		}
		commit = ref.sha
		tags = append(tags, ref.name)
	}
	return tags, nil
}

type remoteTagRef struct {
	name string
	sha  string
}

// ReadReleaseNotes reads the release commit's body, as release-on-tag.yml does.
// Missing tags are fetched individually using origin's existing credentials;
// reading notes leaves the checkout, index and FETCH_HEAD untouched.
func (Client) ReadReleaseNotes(ctx context.Context, installDir, tag string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, lsRemoteTimeout)
	defer cancel()
	ref := "refs/tags/" + tag
	read := func() ([]byte, error) {
		return exec.CommandContext(ctx, "git", "-C", installDir, "log", "-1", "--format=%b", ref+"^{commit}", "--").Output()
	}
	out, err := read()
	if err != nil {
		if err := exec.CommandContext(ctx, "git", "-C", installDir, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "origin", ref+":"+ref).Run(); err != nil {
			return "", errors.New("could not fetch the release tag for its notes")
		}
		out, err = read()
	}
	if err != nil {
		return "", errors.New("could not read the release commit notes")
	}
	return strings.TrimSpace(string(out)), nil
}

func listRemoteTagRefs(ctx context.Context, installDir string) ([]remoteTagRef, error) {
	ctx, cancel := context.WithTimeout(ctx, lsRemoteTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", installDir, "ls-remote", "--tags", "origin").Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return nil, fmt.Errorf("git ls-remote: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("git ls-remote: %w", err)
	}
	indexes := map[string]int{}
	var refs []remoteTagRef
	for _, line := range strings.Split(string(out), "\n") {
		sha, ref, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		name := strings.TrimPrefix(strings.TrimSpace(ref), "refs/tags/")
		peeled := strings.HasSuffix(name, "^{}")
		name = strings.TrimSuffix(name, "^{}")
		if name == "" || strings.HasPrefix(name, "refs/") {
			continue
		}
		if index, found := indexes[name]; found {
			if peeled {
				refs[index].sha = sha
			}
			continue
		}
		indexes[name] = len(refs)
		refs = append(refs, remoteTagRef{name: name, sha: sha})
	}
	return refs, nil
}

// StartUpdater launches the selected release script in its own session so
// that the systemd restart cannot kill it (the unit runs with
// KillMode=process). Output streams to logPath; when the run finishes, its
// exit code is written to donePath — that file, not the process, is the
// durable record of the outcome, because the backend that spawned the run is
// usually replaced before the run ends.
func (Client) StartUpdater(launch serviceselfupdate.UpdaterLaunch) (int, error) {
	if launch.Kind != serviceselfupdate.UpdateKindApplication && launch.Kind != serviceselfupdate.UpdateKindInfrastructure {
		return 0, fmt.Errorf("unknown update kind: %s", launch.Kind)
	}
	// Check before either deployment path can replace the checkout. Use the
	// running binary's copy even if the selected release predates this check.
	if err := migrationcheck.Check(context.Background(), filepath.Join(launch.InstallDir, "data")); err != nil {
		return 0, err
	}
	logFile, err := os.OpenFile(launch.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	defer logFile.Close()

	// Values reach the script as positional parameters, never by string
	// interpolation. Infrastructure updates select the requested tag before
	// executing its entrypoint, so a broken updater left in the current checkout
	// cannot prevent a fixed release from recovering the installation.
	const script = `run_infrastructure() {
install_dir="$1"
target="$2"
git -C "$install_dir" fetch --quiet --tags origin || return
target_commit="$(git -C "$install_dir" rev-parse --verify --quiet "refs/tags/${target}^{commit}")" || return
git -C "$install_dir" reset --hard "$target_commit" || return
FUTRX_INSTALL_DIR="$install_dir" \
FUTRX_LEGACY_INSTALL_DIR="${FUTRX_LEGACY_INSTALL_DIR:-/opt/remote.futrx.dev}" \
FUTRX_UPDATE_REEXECED=1 \
bash "$install_dir/infra/update.sh" "--ref=$target"
}
case "$4" in
application) FUTRX_INSTALL_DIR="$1" bash "$1/infra/deploy-app.sh" "--ref=$2" ;;
infrastructure) run_infrastructure "$1" "$2" ;;
*) echo "unknown update kind: $4" >&2; exit 2 ;;
esac
status=$?
printf '{"exitCode":%d,"finishedAt":%d}\n' "$status" "$(date +%s)" > "$3.tmp" && mv "$3.tmp" "$3"
exit "$status"`
	cmd := exec.Command("bash", "-c", script, "self-update", launch.InstallDir, launch.Target, launch.DonePath, string(launch.Kind))
	cmd.Dir = launch.InstallDir
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = append(os.Environ(), "FUTRX_UPDATE_PROGRESS_PATH="+launch.ProgressPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	// Reap the child if this process outlives the run; after a restart the
	// orphan is init's problem and donePath carries the outcome.
	go func() { _ = cmd.Wait() }()
	return cmd.Process.Pid, nil
}

// ProcessAlive reports whether pid is still running.
func (Client) ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
