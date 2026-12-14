// Package apt runs APT for the host installer and installs the pinned Node
// runtime from NodeSource.
//
// Package lists refresh strictly, except for one recovery: when Caddy's
// Cloudsmith repository refuses downloads with HTTP 402 while a working Caddy
// is already installed, the refresh is retried against a temporary source
// view without only that repository (SourceView). The host's sources and
// trust settings are never edited, and every other repository failure still
// stops convergence.
package apt

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/shellquote"
)

// APT runs apt-get with the Caddy 402 recovery.
type APT struct {
	// Runner starts apt-get, apt-config, caddy, dpkg, node, npm and bash.
	Runner host.Runner
	// Console receives a refresh's output and recovery notes.
	Console host.Console
	// Binary is the real apt-get. It is an absolute path because the
	// NodeSource shim named apt-get precedes it on PATH.
	Binary string
	// Shim is the command that runs Get with its arguments, such as
	// ["/opt/remote.futrx/backend/remote-infra", "apt-get"]. NodeSource's
	// setup script calls apt-get itself; a temporary apt-get on its PATH
	// routes those calls back through Get.
	Shim []string
	// Client downloads the NodeSource setup script; nil uses a client with a
	// two-minute timeout.
	Client *http.Client
	// SetupURL overrides https://deb.nodesource.com/setup_<major>.x.
	SetupURL string
}

const (
	// setupTimeout bounds the NodeSource setup-script download.
	setupTimeout = 2 * time.Minute
	// DefaultBinary is Debian's apt-get.
	DefaultBinary = "/usr/bin/apt-get"
)

// actions are the apt-get commands that end the search for "update" among
// the arguments, as in `apt-get -o X=Y update`.
var actions = []string{"update", "install", "remove", "upgrade", "full-upgrade", "dist-upgrade", "autoremove", "clean", "autoclean"}

// New returns an APT that runs /usr/bin/apt-get and routes NodeSource's own
// apt-get calls through shim.
func New(r host.Runner, console host.Console, shim ...string) APT {
	return APT{Runner: r, Console: console, Binary: DefaultBinary, Shim: shim}
}

// Get runs apt-get with args. An update refreshes strictly and recovers only
// from Caddy's repository answering 402; anything else passes straight
// through with its output streamed.
func (a APT) Get(ctx context.Context, args ...string) error {
	if !updates(args) {
		return a.Runner.Run(ctx, host.Cmd(a.binary(), args...))
	}
	return refresh{apt: a, args: args}.run(ctx)
}

// Refresh refreshes the package lists, strictly and with the Caddy 402
// recovery.
func (a APT) Refresh(ctx context.Context) error {
	a.Console.Step("apt update")
	return a.Get(ctx, "update", "-qq")
}

// InstallMissing installs the packages dpkg does not report installed. It
// does not refresh the package lists; Refresh first. It runs no APT command
// when every package is installed.
func (a APT) InstallMissing(ctx context.Context, packages ...string) error {
	var missing []string
	for _, name := range packages {
		if !a.installed(ctx, name) {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	a.Console.Step("apt install %s", strings.Join(missing, " "))
	return a.Get(ctx, append([]string{"install", "-y", "-qq"}, missing...)...)
}

// InstallNodeSource adds the NodeSource repository for major and installs
// nodejs from it. NodeSource's setup script refreshes APT itself; a temporary
// apt-get on its PATH routes those refreshes through Get.
func (a APT) InstallNodeSource(ctx context.Context, major string) error {
	if len(a.Shim) == 0 {
		return fmt.Errorf("apt: no shim command routes NodeSource's apt-get calls")
	}
	workDir, err := os.MkdirTemp("", "nodesource.")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)

	setup, err := a.download(ctx, a.setupURL(major))
	if err != nil {
		return err
	}
	setupPath := filepath.Join(workDir, "setup.sh")
	if err := os.WriteFile(setupPath, setup, 0o600); err != nil {
		return err
	}
	quoted := make([]string, len(a.Shim))
	for i, word := range a.Shim {
		quoted[i] = shellquote.Quote(word)
	}
	shim := fmt.Sprintf("#!/usr/bin/env bash\nexec %s \"$@\"\n", strings.Join(quoted, " "))
	if err := os.WriteFile(filepath.Join(workDir, "apt-get"), []byte(shim), 0o755); err != nil {
		return err
	}
	// Output discards the setup script's progress, as `>/dev/null` did.
	setupCmd := host.Cmd("bash", setupPath).WithEnv("PATH=" + workDir + ":" + os.Getenv("PATH"))
	if _, err := a.Runner.Output(ctx, setupCmd); err != nil {
		return err
	}
	return a.Get(ctx, "install", "-y", "-qq", "nodejs")
}

// EnsureNode converges the host to Node major at version minVersion or newer,
// installing from NodeSource when the current runtime does not qualify.
func (a APT) EnsureNode(ctx context.Context, console host.Console, major, minVersion string) error {
	if !a.nodeQualifies(ctx, major, minVersion) {
		console.Printf("Installing Node %s.x (>=%s) from NodeSource\n", major, minVersion)
		if err := a.InstallNodeSource(ctx, major); err != nil {
			return err
		}
	}
	if !a.nodeQualifies(ctx, major, minVersion) {
		return fmt.Errorf("Node %s.x >=%s is required; installed runtime is missing, incompatible, or below the required version", major, minVersion)
	}
	console.OK("node %s  npm %s", a.trimmedOutput(ctx, host.Cmd("node", "-v")), a.trimmedOutput(ctx, host.Cmd("npm", "-v")))
	return nil
}

// installed reports whether dpkg reports package name installed.
func (a APT) installed(ctx context.Context, name string) bool {
	status, err := a.Runner.Output(ctx, host.Cmd("dpkg-query", "-W", "-f=${Status}", name))
	return err == nil && strings.HasSuffix(strings.TrimSpace(status), "install ok installed")
}

// nodeQualifies reports whether the installed Node is in major and at least
// minVersion.
func (a APT) nodeQualifies(ctx context.Context, major, minVersion string) bool {
	current := a.trimmedOutput(ctx, host.Cmd("node", "-p", "process.versions.node"))
	pattern := regexp.MustCompile(`^` + regexp.QuoteMeta(major) + `\.[0-9]+\.[0-9]+$`)
	if !pattern.MatchString(current) {
		return false
	}
	_, err := a.Runner.Output(ctx, host.Cmd("dpkg", "--compare-versions", current, "ge", minVersion))
	return err == nil
}

// trimmedOutput returns a command's output without trailing newlines, or ""
// when it fails, like `$(cmd 2>/dev/null || true)`.
func (a APT) trimmedOutput(ctx context.Context, c host.Command) string {
	out, err := a.Runner.Output(ctx, c)
	if err != nil {
		return ""
	}
	return strings.TrimRight(out, "\n")
}

// binary is the real apt-get.
func (a APT) binary() string {
	if a.Binary == "" {
		return DefaultBinary
	}
	return a.Binary
}

// setupURL returns the NodeSource setup-script URL for major.
func (a APT) setupURL(major string) string {
	if a.SetupURL != "" {
		return a.SetupURL
	}
	return "https://deb.nodesource.com/setup_" + major + ".x"
}

// download fetches url, failing on an HTTP error status like `curl -f`.
func (a APT) download(ctx context.Context, url string) ([]byte, error) {
	client := a.Client
	if client == nil {
		client = &http.Client{Timeout: setupTimeout}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return nil, fmt.Errorf("download %s: %s", url, response.Status)
	}
	return io.ReadAll(response.Body)
}

// updates reports whether args run `apt-get update`: "update" is the first
// action word among them.
func updates(args []string) bool {
	for _, arg := range args {
		for _, action := range actions {
			if arg == action {
				return action == "update"
			}
		}
	}
	return false
}
