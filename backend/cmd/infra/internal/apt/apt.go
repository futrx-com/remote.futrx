// Package apt runs APT through infra/lib/host-apt.sh and installs the pinned
// Node runtime from NodeSource.
//
// The APT wrapper stays a shell script because the installer needs it before
// Go exists on a fresh host. It keeps refreshes strict except for Caddy's
// Cloudsmith repository answering HTTP 402 while Caddy is already installed.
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

// APT runs apt-get through the host-apt.sh wrapper.
type APT struct {
	// Runner starts bash, node, npm and dpkg.
	Runner host.Runner
	// Script is the path to infra/lib/host-apt.sh.
	Script string
	// Client downloads the NodeSource setup script; nil uses a client with a
	// two-minute timeout.
	Client *http.Client
	// SetupURL overrides https://deb.nodesource.com/setup_<major>.x.
	SetupURL string
}

// setupTimeout bounds the NodeSource setup-script download.
const setupTimeout = 2 * time.Minute

// New returns an APT that runs script, the path to infra/lib/host-apt.sh.
func New(r host.Runner, script string) APT {
	return APT{Runner: r, Script: script}
}

// Get runs `bash <Script> args...`, which behaves like apt-get.
func (a APT) Get(ctx context.Context, args ...string) error {
	return a.Runner.Run(ctx, host.Cmd("bash", append([]string{a.Script}, args...)...))
}

// InstallNodeSource adds the NodeSource repository for major and installs
// nodejs from it. NodeSource's setup script refreshes APT itself; a temporary
// apt-get on PATH routes those refreshes through the same wrapper.
func (a APT) InstallNodeSource(ctx context.Context, major string) error {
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
	shim := fmt.Sprintf("#!/usr/bin/env bash\nexec bash %s \"$@\"\n", shellquote.Quote(a.Script))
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
