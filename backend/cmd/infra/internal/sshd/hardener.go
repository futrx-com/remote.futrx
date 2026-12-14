// Package sshd restricts SSH to public-key authentication, box-wide.
//
// Root is already `prohibit-password` out of the box, but
// PasswordAuthentication defaults to yes for every other (and future)
// account, leaving an online brute-force surface on the internet-facing port
// 22. No account on the box carries a usable password hash, so this locks in
// the secure default rather than changing anyone's live access.
//
// The settings go in a drop-in, never the distro sshd_config. sshd is
// first-match-wins and the stock config includes sshd_config.d/*.conf at the
// very top, so the 10- prefix wins over any later drop-in (a cloud-init file,
// say) that might re-enable passwords.
package sshd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/systemd"
)

// Hardener writes and verifies the key-only drop-in, then reloads sshd.
type Hardener struct {
	// Runner starts sshd and systemctl.
	Runner host.Runner
	// Console receives progress.
	Console host.Console
	// DropIn is the drop-in file Remote owns.
	DropIn string
	// PrivsepDir is sshd's privilege separation directory, which `sshd -t`
	// requires.
	PrivsepDir string
}

const (
	// dropIn is the drop-in path; the 10- prefix makes its settings win.
	dropIn = "/etc/ssh/sshd_config.d/10-futrx-hardening.conf"
	// privsepDir is where Debian's sshd expects its privilege separation
	// directory.
	privsepDir = "/run/sshd"
	// dropInBody disables the password and keyboard-interactive paths.
	dropInBody = `# Managed by remote.futrx infra (backend/cmd/infra) — do not edit by hand.
# Public-key authentication only. Disables the password and keyboard-
# interactive (PAM password) paths so no account is brute-forceable over SSH.
PasswordAuthentication no
KbdInteractiveAuthentication no
`
	// reportTailLines is how much of sshd -t's report an error keeps.
	reportTailLines = 20
)

// NewHardener returns a Hardener for Remote's standard drop-in path.
func NewHardener(r host.Runner, console host.Console) Hardener {
	return Hardener{Runner: r, Console: console, DropIn: dropIn, PrivsepDir: privsepDir}
}

// Apply writes the drop-in, validates the whole sshd configuration, confirms
// that password authentication is really off, and reloads sshd so existing
// sessions survive. An invalid configuration removes the drop-in again.
func (h Hardener) Apply(ctx context.Context) error {
	h.Console.Step("Hardening sshd (key-only auth)")

	if err := os.MkdirAll(filepath.Dir(h.DropIn), 0o755); err != nil {
		return err
	}
	if err := host.WriteFile(h.DropIn, []byte(dropInBody), 0o644); err != nil {
		return err
	}

	// Validate the main config and every drop-in before touching the daemon.
	// With socket-activated ssh (Ubuntu 22.10 and later) nothing creates
	// /run/sshd until the first connection, and `sshd -t` fails with
	// "Missing privilege separation directory" without it.
	if err := os.MkdirAll(h.PrivsepDir, 0o755); err != nil {
		return err
	}
	if _, err := h.Runner.Output(ctx, host.Cmd("sshd", "-t")); err != nil {
		_ = os.Remove(h.DropIn)
		out, checkErr := h.Runner.Output(ctx, host.Cmd("sshd", "-t"))
		return fmt.Errorf("sshd config invalid after writing %s — reverting.\n%s",
			h.DropIn, lastLines(report(out, checkErr), reportTailLines))
	}

	// Without an Include of the drop-in directory the file would be silently
	// ignored; fail instead of reporting success on a box still taking passwords.
	effective := h.passwordAuthentication(ctx)
	if effective != "no" {
		if effective == "" {
			effective = "unset"
		}
		return fmt.Errorf("Drop-in written but PasswordAuthentication is still '%s'.\nThe distro sshd_config may not Include %s/*.conf.",
			effective, filepath.Dir(h.DropIn))
	}

	// Reload, not restart. The service is ssh on Debian/Ubuntu; tolerate the
	// sshd alias elsewhere.
	ssh := systemd.NewUnit(h.Runner, "ssh")
	if err := ssh.Quietly().Reload(ctx); err != nil {
		if err := systemd.NewUnit(h.Runner, "sshd").Quietly().Reload(ctx); err != nil {
			if err := ssh.ReloadOrRestart(ctx); err != nil {
				return err
			}
		}
	}

	h.Console.OK("sshd: password auth disabled (public-key only)")
	return nil
}

// passwordAuthentication returns the effective PasswordAuthentication value
// from `sshd -T`, or "" when it cannot be read.
func (h Hardener) passwordAuthentication(ctx context.Context) string {
	out, _ := h.Runner.Output(ctx, host.Cmd("sshd", "-T"))
	var values []string
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.HasPrefix(line, "passwordauthentication") {
			values = append(values, fields[1])
		}
	}
	return strings.Join(values, "\n")
}

// report combines a command's output with its error report.
func report(stdout string, err error) string {
	var exit *host.ExitError
	if errors.As(err, &exit) {
		return strings.TrimSpace(stdout + "\n" + exit.Stderr)
	}
	if err != nil {
		return strings.TrimSpace(stdout + "\n" + err.Error())
	}
	return strings.TrimSpace(stdout)
}

// lastLines keeps the last n lines of s.
func lastLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
