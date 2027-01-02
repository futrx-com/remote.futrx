package caddy

import (
	"context"
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// localRoot is the public root certificate of the packaged Caddy service.
const localRoot = "/var/lib/caddy/.local/share/caddy/pki/authorities/local/root.crt"

// trustNSS runs as the desktop user, never as root. Chromium uses the
// existing ~/.pki database when present and the XDG location on new installs.
const trustNSS = `
db="$HOME/.local/share/pki/nssdb"
if [ -d "$HOME/.pki/nssdb" ]; then db="$HOME/.pki/nssdb"; fi
mkdir -p "$db"
if [ ! -f "$db/cert9.db" ]; then
    certutil -N --empty-password -d "sql:$db" </dev/null
fi
certutil -A -a -d "sql:$db" -t "C,," -n "Remote local CA"
`

// TrustLocal asks the running Caddy service for its CA through caddy trust.
// For a sudo install, also give the invoking user's NSS database the public
// certificate. Neither user needs access to Caddy's private keys.
func (s Site) TrustLocal(ctx context.Context, user string) error {
	if err := s.Runner.Run(ctx, host.Cmd("caddy", "trust")); err != nil {
		return err
	}
	if user == "" {
		return nil
	}
	cert, err := s.Runner.Output(ctx, host.Cmd("runuser", "-u", "caddy", "--", "cat", localRoot))
	if err != nil {
		return err
	}
	importCert := host.Cmd("runuser", "-u", user, "--", "sh", "-ec", trustNSS)
	return s.Runner.Run(ctx, importCert.WithStdin(strings.NewReader(cert)))
}

// CheckLocal exercises normal host resolution and certificate verification.
// The sample origins have no assigned project, so only the main site needs
// a successful HTTP status.
func (s Site) CheckLocal(ctx context.Context, hostname string) error {
	for _, prefix := range []string{"", "app--example.", "example--5173.dev."} {
		url := "https://" + prefix + hostname + "/"
		args := []string{"--noproxy", "*", "-sS", "-o", "/dev/null", "--max-time", "5", "--retry", "5", "--retry-delay", "1", "--retry-all-errors"}
		if prefix == "" {
			args = append(args, "-f")
		}
		if err := s.Runner.Run(ctx, host.Cmd("curl", append(args, url)...)); err != nil {
			return fmt.Errorf("checking %s: %w", url, err)
		}
		s.Console.OK("Verified HTTPS for %s", url)
	}
	return nil
}
