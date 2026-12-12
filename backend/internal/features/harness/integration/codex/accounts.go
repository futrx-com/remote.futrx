package codex

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	output "github.com/futrx-com/remote.futrx.com/internal/core/output"
	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// accountCredentials is Codex's half of saved accounts: the host auth.json
// the CLI reads, validation through the Codex app server, and the ChatGPT
// account a login names.
type accountCredentials struct {
	// paths locates the host's Codex files.
	paths *hostPaths
	// validate asks Codex whether a credential is a usable ChatGPT login.
	validate func(context.Context, json.RawMessage) (auth.ValidatedAccount, error)
}

var _ auth.AccountCredentials = (*accountCredentials)(nil)

// codexIDTokenClaims are the id_token claims that name a ChatGPT account.
type codexIDTokenClaims struct {
	Email string `json:"email"`
	Auth  struct {
		ChatGPTAccountID string `json:"chatgpt_account_id"`
		ChatGPTUserID    string `json:"chatgpt_user_id"`
		UserID           string `json:"user_id"`
	} `json:"https://api.openai.com/auth"`
}

// accountLoginFlow runs `codex login --device-auth` for a saved account.
type accountLoginFlow struct{ auth *Auth }

// accountLogin is one Codex account login writing to an isolated CODEX_HOME.
type accountLogin struct {
	root string
	home string
	// external holds host credential files a Codex build that ignores the
	// isolated CODEX_HOME writes instead, such as a Snap package that pins
	// CODEX_HOME to its own data directory.
	external []watchedCredential
}

// watchedCredential remembers a host credential file as it was before an
// account login so the login's write can be detected and undone.
type watchedCredential struct {
	path     string
	previous []byte
	existed  bool
}

// ReadHost returns the contents of the host's Codex auth.json.
func (c *accountCredentials) ReadHost() (json.RawMessage, error) {
	return os.ReadFile(c.paths.credentialPath())
}

// WriteHost atomically replaces the host's Codex auth.json with credential.
func (c *accountCredentials) WriteHost(credential json.RawMessage) error {
	return replaceCredentialFile(c.paths.credentialPath(), credential)
}

// Validate asks Codex whether credential is a usable ChatGPT login and returns
// the account it names with the refreshed credential.
func (c *accountCredentials) Validate(ctx context.Context, credential json.RawMessage) (auth.ValidatedAccount, error) {
	return c.validate(ctx, credential)
}

// Identity returns the ChatGPT account and user credential signs in as; see
// AccountIdentity.
func (c *accountCredentials) Identity(credential json.RawMessage) auth.AccountIdentity {
	return AccountIdentity(credential)
}

// AccountIdentity reads which ChatGPT account and user a Codex auth.json
// signs in as. The id_token signature is not verified: identity only checks
// that a login still belongs to its saved account, and a login is saved only
// after Validate has refreshed it through the Codex app server. An API-key or
// unreadable login names no account. Saved accounts read it through
// accountCredentials.Identity; it is exported so tests can check every
// credential shape the CLI writes.
func AccountIdentity(credential json.RawMessage) auth.AccountIdentity {
	var file struct {
		AuthMode string `json:"auth_mode"`
		Tokens   *struct {
			IDToken   string `json:"id_token"`
			AccountID string `json:"account_id"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(credential, &file); err != nil || file.Tokens == nil ||
		strings.EqualFold(strings.TrimSpace(file.AuthMode), "apikey") {
		return nil
	}
	claims := parseCodexIDToken(file.Tokens.IDToken)
	identity := auth.AccountIdentity{}
	// set records the first non-empty candidate for key.
	set := func(key string, candidates ...string) {
		for _, value := range candidates {
			if value = strings.TrimSpace(value); value != "" {
				identity[key] = value
				return
			}
		}
	}
	set("account", file.Tokens.AccountID, claims.Auth.ChatGPTAccountID)
	// The user ID names the person within a possibly shared workspace
	// account. The email can change, so it stands in only without one.
	set("user", claims.Auth.ChatGPTUserID, claims.Auth.UserID)
	if identity["user"] == "" {
		set("email", strings.ToLower(claims.Email))
	}
	return identity
}

// parseCodexIDToken decodes the claims of a JWT without verifying it. A
// malformed token yields no claims.
func parseCodexIDToken(token string) codexIDTokenClaims {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return codexIDTokenClaims{}
	}
	// JWTs omit base64 padding, but tolerate a token that kept it.
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return codexIDTokenClaims{}
	}
	var claims codexIDTokenClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return codexIDTokenClaims{}
	}
	return claims
}

var _ auth.AccountLoginFlow = accountLoginFlow{}

// Reset refuses to start while any Codex login runs: the device login is
// shared by plain and account logins.
func (f accountLoginFlow) Reset(context.Context) error {
	if f.auth.device.LoginState().Active {
		return fmt.Errorf("a Codex %w", auth.ErrAccountLoginInProgress)
	}
	return nil
}

// Prepare creates the isolated CODEX_HOME for a new account login and
// snapshots the host credential files the login might overwrite.
func (f accountLoginFlow) Prepare() (auth.AccountLogin, error) {
	login, err := newAccountLogin(f.auth.paths.externalCredentialPaths())
	if err != nil {
		return nil, err
	}
	return login, nil
}

// Start launches the shared `codex login --device-auth` process and returns
// its verification URL, user code, and state. The process gets its environment
// from deviceAuthEnv, so it writes to the pending account login's home.
func (f accountLoginFlow) Start(ctx context.Context) (auth.LoginSnapshot, error) {
	state, err := f.auth.device.StartDeviceLogin(ctx)
	return auth.LoginSnapshot{
		Active: state.Active, URL: state.VerificationURI, UserCode: state.UserCode,
		StartedAt: state.StartedAt, ExpiresAt: state.ExpiresAt,
		Completed: state.Completed, Error: state.Error,
	}, err
}

var _ auth.AccountLogin = (*accountLogin)(nil)

// newAccountLogin creates the isolated CODEX_HOME and remembers each host
// credential file in externalPaths so a write to it can be undone.
func newAccountLogin(externalPaths []string) (*accountLogin, error) {
	root, home, err := prepareIsolatedCodexHome("remote-codex-login-*")
	if err != nil {
		return nil, err
	}
	login := &accountLogin{root: root, home: home, external: make([]watchedCredential, 0, len(externalPaths))}
	for _, path := range externalPaths {
		watched, err := watchCredential(path)
		if err != nil {
			_ = os.RemoveAll(root)
			return nil, fmt.Errorf("read current Codex credential: %w", err)
		}
		login.external = append(login.external, watched)
	}
	return login, nil
}

// Env returns base pointed at the login's isolated CODEX_HOME and HOME, without
// an inherited OPENAI_API_KEY.
func (l *accountLogin) Env(base []string) []string {
	return isolatedCodexAuthEnvFor(base, l.home)
}

// Finish takes the login's credential, then puts every host file the CLI
// touched back as it was. Saving the account decides what becomes active.
func (l *accountLogin) Finish(exitErr error, loginOutput string) (json.RawMessage, error) {
	defer os.RemoveAll(l.root)
	credential, readErr := l.credential()
	if err := l.restoreExternal(); err != nil {
		return nil, errors.New("restore previous Codex credential: " + output.TruncateHead(err.Error(), 160))
	}
	if exitErr != nil {
		return nil, accountLoginFailure(fmt.Sprintf("codex login failed: %s", output.TruncateHead(exitErr.Error(), 300)), loginOutput)
	}
	if readErr != nil {
		return nil, accountLoginFailure(output.TruncateHead(readErr.Error(), 400), loginOutput)
	}
	return credential, nil
}

// Abort undoes what a login that will not finish may already have written.
func (l *accountLogin) Abort() {
	_ = l.restoreExternal()
	_ = os.RemoveAll(l.root)
}

// credential returns what the login wrote: the isolated CODEX_HOME file when
// the CLI honored it, otherwise a host file it changed instead.
func (l *accountLogin) credential() (json.RawMessage, error) {
	isolatedPath := filepath.Join(l.home, "auth.json")
	credential, err := os.ReadFile(isolatedPath)
	if err == nil {
		return credential, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read Codex login credential: %w", err)
	}
	checked := []string{isolatedPath}
	for _, watched := range l.external {
		if current, changed := watched.changed(); changed {
			return current, nil
		}
		checked = append(checked, watched.path)
	}
	return nil, fmt.Errorf("Codex login completed without writing credentials (checked %s)", strings.Join(checked, ", "))
}

// restoreExternal puts back every watched host credential file the login
// changed and returns the joined errors of those it could not restore.
func (l *accountLogin) restoreExternal() error {
	var failures []error
	for _, watched := range l.external {
		if _, changed := watched.changed(); !changed {
			continue
		}
		if err := watched.restore(); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// accountLoginFailure keeps the CLI's own last words, which usually say why
// no credential was written.
func accountLoginFailure(message, output string) error {
	if output != "" {
		message += "; codex output: " + output
	}
	return errors.New(message)
}

// watchCredential snapshots the file at path and whether it exists, so a later
// write can be detected and undone. A missing file is not an error.
func watchCredential(path string) (watchedCredential, error) {
	previous, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return watchedCredential{}, err
	}
	return watchedCredential{path: path, previous: previous, existed: err == nil}, nil
}

// changed returns the file's current content when the login wrote to it.
func (w watchedCredential) changed() ([]byte, bool) {
	current, err := os.ReadFile(w.path)
	if err != nil {
		return nil, false
	}
	return current, !w.existed || !bytes.Equal(current, w.previous)
}

// restore writes back the file's previous content, or removes the file when it
// did not exist before the login.
func (w watchedCredential) restore() error {
	if w.existed {
		return replaceCredentialFile(w.path, w.previous)
	}
	err := os.Remove(w.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// prepareIsolatedCodexHome creates a private temporary root named by pattern
// with a .codex folder inside, both mode 0700, and returns the root and the
// .codex path. The caller removes root when done.
func prepareIsolatedCodexHome(pattern string) (string, string, error) {
	root, err := os.MkdirTemp("", pattern)
	if err != nil {
		return "", "", err
	}
	if err := os.Chmod(root, corestorage.DirMode); err != nil {
		_ = os.RemoveAll(root)
		return "", "", err
	}
	home := filepath.Join(root, ".codex")
	if err := os.Mkdir(home, corestorage.DirMode); err != nil {
		_ = os.RemoveAll(root)
		return "", "", err
	}
	return root, home, nil
}

// replaceCredentialFile atomically replaces path with a mode-0600 file, creating
// its folder, so a concurrent CLI never observes a partially written credential.
func replaceCredentialFile(path string, credential []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), corestorage.DirMode); err != nil {
		return err
	}
	return corestorage.ReplaceFile(path, credential, corestorage.FileMode)
}
