package kimi

// Auth configures the host-side `kimi login` device-code flow for
// @moonshot-ai/kimi-code. Unlike Codex there is no API-key mode: Kimi Code
// auth is always a subscription OAuth grant under ~/.kimi-code/credentials/.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

var (
	// kimi prints e.g.
	//   https://www.kimi.com/code/authorize_device?user_code=T906-Q0QV
	deviceURLRE  = regexp.MustCompile(`https://www\.kimi\.com/code/authorize_device\S*`)
	deviceCodeRE = regexp.MustCompile(`[A-Z0-9]{4}-[A-Z0-9]{4,6}`)
)

// AuthStatus is Kimi's sign-in status as sent to clients: whether a Kimi Code
// credential exists on the host, and the state of any device-code login.
type AuthStatus struct {
	Authenticated bool             `json:"authenticated"`
	DeviceLogin   DeviceLoginState `json:"deviceLogin,omitempty"`
}

// DeviceLoginState is the progress of a `kimi login` device-code flow: the
// verification URL and user code to show, timing, and the outcome.
type DeviceLoginState = auth.DeviceState

// Auth runs and tracks the host's `kimi login` device-code flow, reporting
// AuthStatus snapshots.
type Auth = auth.DeviceService[AuthStatus]

// NewAuth returns the Kimi login service. It runs `kimi login` on the host
// through launcher with KIMI_CODE_HOME set, reads the device URL and user code
// from its output, and treats the login as complete once a credential file
// exists under the Kimi Code credentials folder.
func NewAuth(launcher auth.Launcher, host service.HostEnvironment) *Auth {
	authenticated := func() bool { return authenticated(host) }
	return auth.NewDeviceService(auth.DeviceConfig[AuthStatus]{
		Command:         "kimi",
		Args:            []string{"login"},
		Env:             func(base []string) []string { return kimiEnv(base, kimiHomeDir(host)) },
		Launcher:        launcher,
		NotFound:        ErrKimiNotFound,
		StartErrorLabel: "kimi login",
		ReadyTimeout:    deviceLoginReadyTimeout,
		LoginTimeout:    deviceLoginTimeout,
		LoginTTL:        deviceLoginTTL,
		URLPattern:      deviceURLRE,
		CodePattern:     deviceCodeRE,
		Authenticated:   authenticated,
		BuildStatus: func() auth.DeviceStatusBuilder[AuthStatus] {
			authenticated := authenticated()
			return func(state auth.DeviceState) AuthStatus {
				return AuthStatus{Authenticated: authenticated, DeviceLogin: state}
			}
		},
		ResolveCompletion: func(err error, _ string) auth.DeviceCompletion {
			switch {
			case authenticated():
				return auth.DeviceCompletion{Completed: true}
			case err != nil:
				return auth.DeviceCompletion{Error: fmt.Sprintf("kimi login failed: %s", truncate(err.Error(), 300))}
			default:
				return auth.DeviceCompletion{Error: "Kimi login ended before authentication completed."}
			}
		},
	})
}

// authenticated reports whether a Kimi Code OAuth credential exists on the
// host (any regular file under ~/.kimi-code/credentials/).
func authenticated(host service.HostEnvironment) bool {
	entries, err := os.ReadDir(kimiCredsDir(host))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Type().IsRegular() {
			return true
		}
	}
	return false
}

// kimiHomeDir returns where Kimi Code keeps its state on the host:
// $KIMI_CODE_HOME, otherwise ~/.kimi-code.
func kimiHomeDir(host service.HostEnvironment) string {
	if host.KimiCodeHome != "" {
		return host.KimiCodeHome
	}
	if host.Home != "" {
		return filepath.Join(host.Home, ".kimi-code")
	}
	return "/root/.kimi-code"
}

// kimiCredsDir returns the folder holding Kimi Code's OAuth credentials.
func kimiCredsDir(host service.HostEnvironment) string {
	return filepath.Join(kimiHomeDir(host), "credentials")
}

// kimiEnv returns base with KIMI_CODE_HOME set to home, unless base already
// sets it.
func kimiEnv(base []string, home string) []string {
	for _, env := range base {
		if strings.HasPrefix(env, "KIMI_CODE_HOME=") {
			return base
		}
	}
	return append(base, "KIMI_CODE_HOME="+home)
}

// truncate returns s cut to its first n bytes plus "..." when it is longer
// than n, or s unchanged otherwise. It may split a multibyte character.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
