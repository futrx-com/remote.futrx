package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

var (
	// The CLI prints the URL as an OSC 8 terminal hyperlink, so the match must
	// stop at the ESC and BEL bytes that wrap it; otherwise they end up inside
	// the OAuth state parameter.
	claudeAuthURLRE = regexp.MustCompile(`https://(?:claude\.ai|claude\.com/cai)/oauth/authorize\?[^[:space:][:cntrl:]]+`)
)

// AuthStatus is the host login and sign-in snapshot that Auth reports and
// streams.
type AuthStatus = auth.CodeStatus

// LoginState is the state of an interactive `claude auth login` sign-in.
type LoginState = auth.CodeLoginState

// StartResult reports a started login's sign-in URL and whether a login that
// was already running was reused.
type StartResult = auth.CodeStartResult

// Auth combines Claude's authorization-code login with its optional saved
// accounts. CodeService owns the login process and subscriptions and
// AccountService owns the account lifecycle; this package supplies only
// Claude credential mechanics.
type Auth struct {
	code *auth.CodeService
	// accounts is nil when saved accounts are unavailable.
	accounts    *auth.AccountService
	credentials *accountCredentials
}

// NewAuth configures the shared authorization-code service for the Claude CLI
// and, given a vault, opens Claude's saved accounts. Opening keeps a host
// login for the active account and replaces any other with the saved one.
func NewAuth(vault *auth.AccountVault, launcher auth.Launcher, host service.HostEnvironment) (*Auth, error) {
	cliAuth := &Auth{credentials: &accountCredentials{
		host: host,
		validate: func(ctx context.Context, credential json.RawMessage) (auth.ValidatedAccount, error) {
			return validateAccountCredential(ctx, credential, host)
		},
	}}
	cliAuth.code = auth.NewCodeService(auth.CodeConfig{
		Command:           "claude",
		Args:              []string{"auth", "login", "--claudeai"},
		Env:               cliAuth.codeAuthEnv,
		Launcher:          launcher,
		ResolveCompletion: cliAuth.resolveCompletion,
		URLPattern:        claudeAuthURLRE,
		LoginTimeout:      claudeLoginTimeout,
		URLReadTimeout:    claudeURLReadWait,
		ExitTimeout:       claudeExitWait,
		Authenticated:     func() bool { return authenticated(host) },
		NotFound:          ErrClaudeNotFound,
		CodeRequired:      ErrCodeRequired,
		NoSession:         ErrNoSession,
		Errors: auth.CodeErrorFormatters{
			PTYStart: func(err error) error {
				return fmt.Errorf("pty start: %w", err)
			},
			URLReadTimeout: func(wait time.Duration, _ string) error {
				return fmt.Errorf("Claude did not provide a recognized sign-in link within %s. Start sign-in again", wait)
			},
			ExitBeforeURL: func(err error, output string) error {
				message := "claude exited before printing OAuth URL"
				if err != nil {
					message += " (" + err.Error() + ")"
				}
				return fmt.Errorf("%s; output: %s", message, output)
			},
			WriteCode: func(err error) error {
				return fmt.Errorf("write to claude stdin: %w", err)
			},
			ExitTimeout: func(wait time.Duration, output string) error {
				return fmt.Errorf(
					"claude did not exit within %s after code paste; last output: %s",
					wait,
					output,
				)
			},
			Exit: func(err error, output string) error {
				return fmt.Errorf("claude exited with error: %w; output: %s", err, output)
			},
			MissingCredentials: func(output string) error {
				return fmt.Errorf(
					"claude exited cleanly but no credentials file was written; output: %s",
					output,
				)
			},
		},
	})
	if vault != nil {
		accounts, err := vault.Open(context.Background(), auth.AccountConfig{
			Provider:    service.ProviderClaude,
			Label:       "Claude",
			Credentials: cliAuth.credentials,
			Login:       accountLoginFlow{auth: cliAuth},
			// Cancelling a code login stops it without reporting an
			// outcome, so an abandoned account login must be replaceable.
			ReplacePendingLogin: true,
			// Claude account logins always write to a private
			// CLAUDE_CONFIG_DIR, so runs may continue during one.
			LoginMayWriteHost: false,
			Changed:           cliAuth.Broadcast,
		})
		if err != nil {
			return nil, fmt.Errorf("open saved Claude accounts: %w", err)
		}
		cliAuth.accounts = accounts
	}
	return cliAuth, nil
}

// Authenticated reports whether the host holds a Claude subscription login
// the CLI can still use.
func (a *Auth) Authenticated() bool { return a.code.Authenticated() }

// Status returns the current host login and sign-in snapshot.
func (a *Auth) Status() AuthStatus { return a.code.Status() }

// Subscribe returns a channel that receives the current status at once and
// after each change, and a function that unsubscribes and closes it.
func (a *Auth) Subscribe() (<-chan AuthStatus, func()) { return a.code.Subscribe() }

// Broadcast pushes the current status to every subscriber; saved-account
// changes call it.
func (a *Auth) Broadcast() { a.code.Broadcast() }

// Start launches `claude auth login --claudeai` and waits for its sign-in
// URL, or resumes the login that is already running.
func (a *Auth) Start(ctx context.Context) (StartResult, error) {
	return a.code.Start(ctx)
}

// SubmitCode writes the pasted authorization code to the running login and
// waits for the CLI to save its credentials.
func (a *Auth) SubmitCode(ctx context.Context, code string) error {
	return a.code.SubmitCode(ctx, code)
}

// Cancel stops the running login and clears its state.
func (a *Auth) Cancel(ctx context.Context) error { return a.code.Cancel(ctx) }

// codeAuthEnv points the CLI at the private directory of a pending account
// login. A plain login keeps the host environment. Both ask for the full
// authorization URL.
func (a *Auth) codeAuthEnv(base []string) []string {
	env := base
	if a.accounts != nil {
		if accountEnv, ok := a.accounts.LoginEnv(base); ok {
			env = accountEnv
		}
	}
	return withFullSignInLink(env)
}

// withFullSignInLink returns base with claudeFullSignInLinkEnv set in place of
// any earlier value, so the CLI prints the full authorization URL.
func withFullSignInLink(base []string) []string {
	name, _, _ := strings.Cut(claudeFullSignInLinkEnv, "=")
	out := make([]string, 0, len(base)+1)
	for _, env := range base {
		if !strings.HasPrefix(env, name+"=") {
			out = append(out, env)
		}
	}
	return append(out, claudeFullSignInLinkEnv)
}

// resolveCompletion hands the result of an account login to AccountService.
// Plain logins keep CodeService's default credential check.
func (a *Auth) resolveCompletion(exitErr error, output string) (bool, error) {
	if a.accounts == nil {
		return false, nil
	}
	return a.accounts.FinishLogin(exitErr, output)
}

// authenticated reports whether the host holds a Claude subscription login the
// CLI can still use.
func authenticated(host service.HostEnvironment) bool {
	for _, name := range []string{".credentials.json", "credentials.json"} {
		if credentialUsable(filepath.Join(claudeHomeDir(host), name)) {
			return true
		}
	}
	return false
}

// credentialUsable reports whether path holds a Claude subscription login the
// CLI can still use, rather than merely existing: a stale or expired
// credentials file with no refresh token must not read as signed in.
func credentialUsable(path string) bool {
	credentials, err := readJSONObject(path)
	if err != nil {
		return false
	}
	oauth, ok := credentials["claudeAiOauth"]
	if !ok || len(oauth) == 0 {
		return false
	}
	return checkOAuthUsable(oauth, time.Now()) == nil
}

// claudeHomeDir returns where the Claude CLI keeps its state on the host:
// $CLAUDE_CONFIG_DIR, otherwise ~/.claude.
func claudeHomeDir(host service.HostEnvironment) string {
	if host.ClaudeConfigDir != "" {
		return host.ClaudeConfigDir
	}
	if host.Home != "" {
		return filepath.Join(host.Home, ".claude")
	}
	return "/root/.claude"
}

// claudeCredentialPath returns the host's Claude credentials file.
func claudeCredentialPath(host service.HostEnvironment) string {
	return filepath.Join(claudeHomeDir(host), ".credentials.json")
}

// claudeGlobalConfigPath is where the CLI keeps oauthAccount. It lives inside
// CLAUDE_CONFIG_DIR when that is set and beside the home directory otherwise.
func claudeGlobalConfigPath(host service.HostEnvironment) string {
	if host.ClaudeConfigDir != "" {
		return filepath.Join(host.ClaudeConfigDir, ".claude.json")
	}
	if host.Home != "" {
		return filepath.Join(host.Home, ".claude.json")
	}
	return "/root/.claude.json"
}

// isolatedClaudeAuthEnvFor points the CLI at a private config directory and
// removes inherited credentials that would take precedence over the
// subscription login being created or inspected. The CLI stores OAuth tokens
// under CLAUDE_SECURESTORAGE_CONFIG_DIR when that is set, so it is removed
// too; otherwise a login would land outside the private directory.
func isolatedClaudeAuthEnvFor(base []string, configDir string) []string {
	out := make([]string, 0, len(base)+1)
	for _, env := range base {
		if strings.HasPrefix(env, "CLAUDE_CONFIG_DIR=") ||
			strings.HasPrefix(env, "CLAUDE_SECURESTORAGE_CONFIG_DIR=") ||
			strings.HasPrefix(env, "ANTHROPIC_API_KEY=") ||
			strings.HasPrefix(env, "ANTHROPIC_AUTH_TOKEN=") ||
			strings.HasPrefix(env, "CLAUDE_CODE_OAUTH_TOKEN=") {
			continue
		}
		out = append(out, env)
	}
	return append(out, "CLAUDE_CONFIG_DIR="+configDir)
}

// truncate shortens s to n bytes, appending "..." when it cut anything.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
