package codex

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// hostPaths locates the Codex CLI's files on this host, from the host
// environment the wiring read at startup.
type hostPaths struct {
	host service.HostEnvironment
	// snapBin is where snapd exposes application commands.
	snapBin string
}

// newHostPaths returns the paths for host, with snapd's usual command folder.
func newHostPaths(host service.HostEnvironment) *hostPaths {
	return &hostPaths{host: host, snapBin: "/snap/bin"}
}

// SnapCredentialPath returns the auth.json a Snap-packaged Codex reached
// through binary uses for the user whose home directory is home, and false
// when binary does not lead into snapd's command folder. The host's own Codex
// is checked the same way; it is exported so tests can check Snap detection,
// including symlink chains, without a Snap install.
func SnapCredentialPath(binary, home string) (string, bool) {
	return newHostPaths(service.HostEnvironment{}).snapCredentialPathFor(binary, home)
}

// authenticated reports whether the host holds a Codex login, the login's
// auth mode, and whether that login is an API key rather than ChatGPT.
func (p *hostPaths) authenticated() (bool, string, bool) {
	authMode, usesAPIKey := codexAuthMode(p.credentialPath())
	if usesAPIKey {
		return false, authMode, true
	}
	if authMode == "" {
		return false, "", false
	}
	return true, authMode, false
}

// credentialPath returns the auth.json the host's Codex CLI uses:
// $CODEX_HOME/auth.json, a Snap package's own file, or ~/.codex/auth.json.
func (p *hostPaths) credentialPath() string {
	if p.host.CodexHome != "" {
		return filepath.Join(p.host.CodexHome, "auth.json")
	}
	if snapPath, ok := p.snapCredentialPath(); ok {
		return snapPath
	}
	return filepath.Join(p.homeDir(), "auth.json")
}

// snapCredentialPath returns the auth.json of a Snap-packaged codex on the
// PATH, and false when codex is not a Snap.
func (p *hostPaths) snapCredentialPath() (string, bool) {
	binary, err := exec.LookPath("codex")
	if err != nil {
		return "", false
	}
	return p.snapCredentialPathFor(binary, p.snapUserHome())
}

// snapCredentialPathFor returns the auth.json a Snap-packaged Codex uses. The
// Snap pins CODEX_HOME to its per-user data directory, so it ignores any
// CODEX_HOME Remote sets. binary may reach the Snap command folder through
// symlinks, such as a /usr/local/bin link or an alias.
func (p *hostPaths) snapCredentialPathFor(binary, home string) (string, bool) {
	name, ok := p.snapCommandName(binary)
	if !ok || home == "" {
		return "", false
	}
	snapName, _, _ := strings.Cut(name, ".")
	return filepath.Join(home, "snap", snapName, "current", "auth.json"), true
}

// snapCommandName follows binary's symlink chain and returns the command name
// under the Snap command folder, if the chain passes through it.
func (p *hostPaths) snapCommandName(binary string) (string, bool) {
	path := filepath.Clean(binary)
	for range 16 {
		if filepath.Dir(path) == filepath.Clean(p.snapBin) {
			return filepath.Base(path), true
		}
		target, err := os.Readlink(path)
		if err != nil {
			return "", false
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = filepath.Clean(target)
	}
	return "", false
}

// snapUserHome is the home directory snapd derives SNAP_USER_DATA from: the
// account's home directory, not the process's HOME.
func (p *hostPaths) snapUserHome() string {
	if account, err := user.Current(); err == nil && account.HomeDir != "" {
		return account.HomeDir
	}
	return p.host.Home
}

// externalCredentialPaths lists the host files a Codex login may write when
// the CLI does not honor the isolated CODEX_HOME.
func (p *hostPaths) externalCredentialPaths() []string {
	paths := []string{p.credentialPath()}
	if snapPath, ok := p.snapCredentialPath(); ok && snapPath != paths[0] {
		paths = append(paths, snapPath)
	}
	return paths
}

// homeDir returns where Codex keeps its state on the host: $CODEX_HOME,
// otherwise ~/.codex.
func (p *hostPaths) homeDir() string {
	if p.host.CodexHome != "" {
		return p.host.CodexHome
	}
	if p.host.Home != "" {
		return filepath.Join(p.host.Home, ".codex")
	}
	return "/root/.codex"
}

// authEnv returns base pointed at the host's Codex home, without an inherited
// API key.
func (p *hostPaths) authEnv(base []string) []string {
	return codexAuthEnvFor(base, p.homeDir())
}
