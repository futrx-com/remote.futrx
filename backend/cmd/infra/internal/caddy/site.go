package caddy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Site keeps the live Caddyfile equal to a rendered one. The file is
// generated, not hand-edited, so it is always overwritten when it differs.
type Site struct {
	// Runner starts caddy and systemctl.
	Runner host.Runner
	// Console receives progress.
	Console host.Console
	// LivePath is the Caddyfile Caddy serves.
	LivePath string
}

const (
	// livePath is the Caddyfile the Debian package's service loads.
	livePath = "/etc/caddy/Caddyfile"
	// validationTailLines is how much of caddy validate's report an error keeps.
	validationTailLines = 20
)

// NewSite returns a Site for /etc/caddy/Caddyfile.
func NewSite(r host.Runner, console host.Console) Site {
	return Site{Runner: r, Console: console, LivePath: livePath}
}

// Apply validates rendered, installs it when it differs from the live file,
// and starts or reloads Caddy as needed. An invalid render leaves the live
// configuration untouched and keeps the render for inspection.
func (s Site) Apply(ctx context.Context, rendered []byte) error {
	temporary, err := os.CreateTemp("", "Caddyfile.")
	if err != nil {
		return err
	}
	preview := temporary.Name()
	_, writeErr := temporary.Write(rendered)
	closeErr := temporary.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		os.Remove(preview)
		return err
	}

	validate := host.Cmd("caddy", "validate", "--config", preview, "--adapter", "caddyfile")
	if out, err := s.Runner.Output(ctx, validate); err != nil {
		return fmt.Errorf("Rendered Caddyfile is invalid — leaving live config untouched.\n%s\n  (rendered preview at: %s)",
			lastLines(validationReport(out, err), validationTailLines), preview)
	}
	defer os.Remove(preview)

	changed, err := s.changed(rendered)
	if err != nil {
		return err
	}
	if changed {
		if err := host.WriteFile(s.LivePath, rendered, 0o644); err != nil {
			return err
		}
	}

	_, _ = s.Runner.Output(ctx, host.Cmd("systemctl", "enable", "caddy"))

	if _, err := s.Runner.Output(ctx, host.Cmd("systemctl", "is-active", "--quiet", "caddy")); err != nil {
		if err := s.Runner.Run(ctx, host.Cmd("systemctl", "restart", "caddy")); err != nil {
			return err
		}
		s.Console.OK("Caddy started")
	} else if changed {
		if err := s.Runner.Run(ctx, host.Cmd("systemctl", "reload", "caddy")); err != nil {
			return err
		}
		s.Console.OK("Caddy reloaded (config changed)")
	} else {
		s.Console.OK("Caddy already running with current config")
	}
	return nil
}

// changed reports whether rendered differs from the live Caddyfile.
func (s Site) changed(rendered []byte) (bool, error) {
	live, err := os.ReadFile(s.LivePath)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return !bytes.Equal(live, rendered), nil
}

// validationReport combines caddy validate's output with its error report.
func validationReport(stdout string, err error) string {
	var exit *host.ExitError
	if errors.As(err, &exit) {
		return strings.TrimSpace(stdout + "\n" + exit.Stderr)
	}
	return strings.TrimSpace(stdout + "\n" + err.Error())
}

// lastLines keeps the last n lines of s.
func lastLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
