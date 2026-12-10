package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

var (
	deviceURLRE  = regexp.MustCompile(`https://auth\.openai\.com/codex/device`)
	deviceCodeRE = regexp.MustCompile(`[A-Z0-9]{4}-[A-Z0-9]{5}`)
)

// AuthStatus is the Codex login status reported to clients: whether the host
// is signed in with ChatGPT, the login's auth mode, whether it is an API-key
// login, and the device login's state.
type AuthStatus struct {
	Authenticated bool             `json:"authenticated"`
	AuthMode      string           `json:"authMode,omitempty"`
	UsesAPIKey    bool             `json:"usesApiKey,omitempty"`
	DeviceLogin   DeviceLoginState `json:"deviceLogin,omitempty"`
}

// DeviceLoginState is the state of a Codex device-code login, the shared
// auth.DeviceState.
type DeviceLoginState = auth.DeviceState

// Auth combines Codex's device login with its optional saved accounts.
// DeviceService owns the login process and subscriptions and
// harnessauth.AccountService owns the account lifecycle; Auth supplies only
// Codex credential mechanics.
type Auth struct {
	device *auth.DeviceService[AuthStatus]
	// accounts is nil when saved accounts are unavailable.
	accounts    *auth.AccountService
	credentials *accountCredentials
	paths       *hostPaths
}

// NewAuth builds Codex's auth for host: the device login service that runs
// `codex login --device-auth` through launcher and, when vault is not nil, the
// saved-account service. It returns an error when the saved accounts cannot be
// opened.
func NewAuth(vault *auth.AccountVault, launcher auth.Launcher, host service.HostEnvironment) (*Auth, error) {
	paths := newHostPaths(host)
	cliAuth := &Auth{paths: paths, credentials: &accountCredentials{
		paths: paths,
		validate: func(ctx context.Context, credential json.RawMessage) (auth.ValidatedAccount, error) {
			return validateAccountCredential(ctx, credential, paths)
		},
	}}
	cliAuth.device = auth.NewDeviceService(auth.DeviceConfig[AuthStatus]{
		Command:         "codex",
		Args:            []string{"login", "--device-auth"},
		Env:             cliAuth.deviceAuthEnv,
		Launcher:        launcher,
		NotFound:        ErrCodexNotFound,
		StartErrorLabel: "codex login",
		ReadyTimeout:    deviceLoginReadyTimeout,
		LoginTimeout:    deviceLoginTimeout,
		LoginTTL:        deviceLoginTTL,
		URLPattern:      deviceURLRE,
		CodePattern:     deviceCodeRE,
		Authenticated: func() bool {
			authenticated, _, _ := paths.authenticated()
			return authenticated
		},
		BuildStatus: func() auth.DeviceStatusBuilder[AuthStatus] {
			authenticated, authMode, usesAPIKey := paths.authenticated()
			return func(state auth.DeviceState) AuthStatus {
				return AuthStatus{
					Authenticated: authenticated,
					AuthMode:      authMode,
					UsesAPIKey:    usesAPIKey,
					DeviceLogin:   state,
				}
			}
		},
		ResolveCompletion: func(err error, output string) auth.DeviceCompletion {
			if cliAuth.accounts != nil {
				if handled, loginErr := cliAuth.accounts.FinishLogin(err, output); handled {
					if loginErr != nil {
						return auth.DeviceCompletion{Error: loginErr.Error()}
					}
					return auth.DeviceCompletion{Completed: true}
				}
			}
			authenticated, _, usesAPIKey := paths.authenticated()
			switch {
			case authenticated:
				return auth.DeviceCompletion{Completed: true}
			case usesAPIKey:
				return auth.DeviceCompletion{Error: "Codex is still logged in with an API key. Sign in with ChatGPT to use subscription limits."}
			case err != nil:
				return auth.DeviceCompletion{Error: fmt.Sprintf("codex login failed: %s", truncate(err.Error(), 300))}
			default:
				return auth.DeviceCompletion{Error: "Codex login ended before authentication completed."}
			}
		},
	})
	if vault != nil {
		accounts, err := vault.Open(context.Background(), auth.AccountConfig{
			Provider:    service.ProviderCodex,
			Label:       "Codex",
			Credentials: cliAuth.credentials,
			Login:       accountLoginFlow{auth: cliAuth},
			// A Codex build that ignores CODEX_HOME, such as a Snap, may
			// write the host credential while an account login runs.
			LoginMayWriteHost: true,
			Changed:           cliAuth.Broadcast,
		})
		if err != nil {
			return nil, err
		}
		cliAuth.accounts = accounts
	}
	return cliAuth, nil
}

// Status returns the host's current Codex login status with the device login
// state.
func (a *Auth) Status() AuthStatus { return a.device.Status() }

// LoginState returns the state of the current or last device login.
func (a *Auth) LoginState() auth.DeviceState { return a.device.LoginState() }

// Broadcast pushes the current status to every status subscriber.
func (a *Auth) Broadcast() { a.device.Broadcast() }

// deviceAuthEnv points the Codex login at an account login's isolated
// CODEX_HOME while one is pending, and at the host login otherwise.
func (a *Auth) deviceAuthEnv(base []string) []string {
	if a.accounts != nil {
		if env, ok := a.accounts.LoginEnv(base); ok {
			return env
		}
	}
	return a.paths.authEnv(base)
}

// codexAuthMode reads the auth.json at authPath and returns its lowercased
// auth_mode and whether it is an API-key login. A file with no auth_mode but an
// OPENAI_API_KEY counts as "apikey"; a missing or unreadable file returns ""
// and false.
func codexAuthMode(authPath string) (string, bool) {
	data, err := os.ReadFile(authPath)
	if err != nil {
		return "", false
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", false
	}
	mode, _ := raw["auth_mode"].(string)
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode == "" {
		if _, hasAPIKey := raw["OPENAI_API_KEY"]; hasAPIKey {
			return "apikey", true
		}
		return "", false
	}
	return mode, mode == "apikey"
}

// codexAuthEnvFor returns base with OPENAI_API_KEY removed and CODEX_HOME set
// to home.
func codexAuthEnvFor(base []string, home string) []string {
	out := make([]string, 0, len(base)+1)
	for _, env := range base {
		if strings.HasPrefix(env, "OPENAI_API_KEY=") {
			continue
		}
		if strings.HasPrefix(env, "CODEX_HOME=") {
			continue
		}
		out = append(out, env)
	}
	return append(out, "CODEX_HOME="+home)
}

// isolatedCodexAuthEnvFor keeps both credential path conventions inside the
// same temporary root. Some Codex versions honor CODEX_HOME while others
// resolve the login file through $HOME/.codex.
func isolatedCodexAuthEnvFor(base []string, home string) []string {
	out := make([]string, 0, len(base)+2)
	for _, env := range base {
		if strings.HasPrefix(env, "OPENAI_API_KEY=") ||
			strings.HasPrefix(env, "CODEX_HOME=") ||
			strings.HasPrefix(env, "HOME=") {
			continue
		}
		out = append(out, env)
	}
	return append(out, "HOME="+filepath.Dir(home), "CODEX_HOME="+home)
}

// truncate returns s cut to its first n bytes followed by "..." when it is
// longer than n, and s unchanged otherwise.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
