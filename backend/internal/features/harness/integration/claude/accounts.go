package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/shared/output"
)

// credentialWriter replaces one CLI file atomically. Production passes
// replaceCredentialFile; tests pass a writer that fails, to provoke write
// failures that file permissions cannot, since they may run as root.
type credentialWriter func(path string, data []byte) error

// accountCredential is the opaque value saved per account: the account's
// token entries plus the oauthAccount profile the CLI keeps in .claude.json.
type accountCredential struct {
	Credentials  map[string]json.RawMessage `json:"credentials"`
	OAuthAccount json.RawMessage            `json:"oauthAccount,omitempty"`
}

// accountCredentials is Claude's half of saved accounts: the host login lives
// in two CLI files, the CLI validates it, and oauthAccount identifies it.
type accountCredentials struct {
	// host locates the CLI's files on this host.
	host service.HostEnvironment
	// validate checks a saved login with the CLI: validateAccountCredential.
	validate func(context.Context, json.RawMessage) (auth.ValidatedAccount, error)
}

// accountLoginFlow runs `claude auth login` for a saved account through the
// shared code service. The pasted code arrives through the regular code
// route, and the code service's completion hands the result to
// AccountService.FinishLogin.
type accountLoginFlow struct{ auth *Auth }

// accountLogin is one `claude auth login` writing to a private
// CLAUDE_CONFIG_DIR, so the host login is untouched until AccountService has
// validated and saved the result.
type accountLogin struct {
	root string
	home string
}

// accountCredentialKeys are the .credentials.json entries that belong to one
// Claude subscription login. Other entries, such as MCP server OAuth tokens,
// stay with the host and survive an account switch.
func accountCredentialKeys() []string {
	return []string{"claudeAiOauth", "organizationUuid"}
}

// replaceCredentialFile atomically replaces path with a mode-0600 file, creating
// its folder, so a concurrent CLI never observes a partially written credential.
func replaceCredentialFile(path string, credential []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), corestorage.DirMode); err != nil {
		return err
	}
	return corestorage.ReplaceFile(path, credential, corestorage.FileMode)
}

var _ auth.AccountCredentials = (*accountCredentials)(nil)

// ReadHost returns the subscription login the host CLI uses, read from its
// credentials and global config files. The error wraps os.ErrNotExist when
// the host is signed out.
func (c *accountCredentials) ReadHost() (json.RawMessage, error) {
	return readAccountCredential(claudeCredentialPath(c.host), claudeGlobalConfigPath(c.host))
}

// WriteHost makes credential the host CLI's login, replacing only the account
// entries in its credentials and global config files.
func (c *accountCredentials) WriteHost(credential json.RawMessage) error {
	return WriteAccountCredential(replaceCredentialFile, claudeCredentialPath(c.host), claudeGlobalConfigPath(c.host), credential)
}

// Validate asks the CLI whether credential is a usable subscription login and
// returns the account it signs in as, with any tokens the CLI refreshed.
func (c *accountCredentials) Validate(ctx context.Context, credential json.RawMessage) (auth.ValidatedAccount, error) {
	return c.validate(ctx, credential)
}

// Identity returns the account credential signs in as, read from its
// oauthAccount profile: the account UUID, or the email when it has none.
func (c *accountCredentials) Identity(credential json.RawMessage) auth.AccountIdentity {
	return AccountIdentity(credential)
}

// AccountIdentity reads the account a saved credential signs in as from its
// oauthAccount profile: the stable account UUID, or the trimmed, lowercased
// email when the profile has no UUID. It is exported for the harness tests,
// which check Claude's account matching rules directly.
func AccountIdentity(credential []byte) auth.AccountIdentity {
	identity := auth.AccountIdentity{}
	var stored accountCredential
	if json.Unmarshal(credential, &stored) != nil || len(stored.OAuthAccount) == 0 {
		return identity
	}
	var profile struct {
		AccountUUID  string `json:"accountUuid"`
		EmailAddress string `json:"emailAddress"`
	}
	if json.Unmarshal(stored.OAuthAccount, &profile) != nil {
		return identity
	}
	// The account UUID is stable; the email can change, so it stands in only
	// for a profile without a UUID.
	if account := strings.TrimSpace(profile.AccountUUID); account != "" {
		identity["account"] = account
	} else if email := strings.ToLower(strings.TrimSpace(profile.EmailAddress)); email != "" {
		identity["email"] = email
	}
	return identity
}

var _ auth.AccountLoginFlow = accountLoginFlow{}

// Reset stops a code login that was abandoned or timed out, which never
// resolves on its own, so a new account login replaces it instead of waiting
// for it.
func (f accountLoginFlow) Reset(ctx context.Context) error {
	return f.auth.code.Cancel(ctx)
}

// Prepare creates the private CLAUDE_CONFIG_DIR one account login writes to.
func (f accountLoginFlow) Prepare() (auth.AccountLogin, error) {
	root, home, err := prepareIsolatedClaudeHome("remote-claude-login-*")
	if err != nil {
		return nil, err
	}
	return &accountLogin{root: root, home: home}, nil
}

// Start launches `claude auth login` through the shared code service and
// returns the login's state, including the sign-in URL to show the user.
func (f accountLoginFlow) Start(ctx context.Context) (auth.LoginSnapshot, error) {
	if _, err := f.auth.code.Start(ctx); err != nil {
		return auth.LoginSnapshot{}, err
	}
	state := f.auth.code.Status().Login
	return auth.LoginSnapshot{
		Active: state.Active, URL: state.AuthURL, AwaitingCode: state.AwaitingCode,
		StartedAt: state.StartedAt, Completed: state.Completed, Error: state.Error,
	}, nil
}

var _ auth.AccountLogin = (*accountLogin)(nil)

// Env returns base pointed at the login's private CLAUDE_CONFIG_DIR, without
// inherited credentials that would override the login.
func (l *accountLogin) Env(base []string) []string {
	return isolatedClaudeAuthEnvFor(base, l.home)
}

// Finish reads the login the CLI wrote to the private directory.
func (l *accountLogin) Finish(exitErr error, loginOutput string) (json.RawMessage, error) {
	defer l.Abort()
	if exitErr != nil && !errors.Is(exitErr, context.Canceled) {
		return nil, accountLoginFailure(fmt.Sprintf("claude login failed: %s", output.TruncateHead(exitErr.Error(), 300)), loginOutput)
	}
	credentialPath := filepath.Join(l.home, ".credentials.json")
	credential, err := readAccountCredential(credentialPath, filepath.Join(l.home, ".claude.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, accountLoginFailure("Claude login completed without writing credentials to "+credentialPath, loginOutput)
	}
	if err != nil {
		return nil, accountLoginFailure("read Claude login credential: "+output.TruncateHead(err.Error(), 300), loginOutput)
	}
	return credential, nil
}

// Abort deletes the login's private directory and anything written to it.
func (l *accountLogin) Abort() {
	_ = os.RemoveAll(l.root)
}

// accountLoginFailure keeps the CLI's own last words, which usually say why
// no credential was written.
func accountLoginFailure(message, output string) error {
	if output != "" {
		message += "; claude output: " + output
	}
	return errors.New(message)
}

// prepareIsolatedClaudeHome creates a private (0700) temporary directory
// named by pattern with a .claude config directory inside, and returns both
// paths. The caller removes the first when done.
func prepareIsolatedClaudeHome(pattern string) (string, string, error) {
	root, err := os.MkdirTemp("", pattern)
	if err != nil {
		return "", "", err
	}
	if err := os.Chmod(root, corestorage.DirMode); err != nil {
		_ = os.RemoveAll(root)
		return "", "", err
	}
	home := filepath.Join(root, ".claude")
	if err := os.Mkdir(home, corestorage.DirMode); err != nil {
		_ = os.RemoveAll(root)
		return "", "", err
	}
	return root, home, nil
}

// readAccountCredential extracts one account's entries from the CLI's
// credential and global config files.
func readAccountCredential(credentialPath, configPath string) (json.RawMessage, error) {
	credentials, err := readJSONObject(credentialPath)
	if err != nil {
		return nil, err
	}
	if len(credentials["claudeAiOauth"]) == 0 {
		return nil, fmt.Errorf("%s has no Claude subscription login: %w", credentialPath, os.ErrNotExist)
	}
	stored := accountCredential{Credentials: map[string]json.RawMessage{}}
	for _, key := range accountCredentialKeys() {
		if value, ok := credentials[key]; ok {
			stored.Credentials[key] = value
		}
	}
	config, err := readJSONObject(configPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	stored.OAuthAccount = config["oauthAccount"]
	return json.Marshal(stored)
}

// WriteAccountCredential merges one account into the CLI's files through
// write, keeping every unrelated entry. If the second file cannot be written,
// the first is restored so the host never mixes two accounts; a failed restore
// is reported with the write error, because the host may then do exactly that.
// It is exported for the harness tests, which pass a failing write to check
// the restore.
func WriteAccountCredential(write credentialWriter, credentialPath, configPath string, credential []byte) error {
	var stored accountCredential
	if err := json.Unmarshal(credential, &stored); err != nil || len(stored.Credentials["claudeAiOauth"]) == 0 {
		return errors.New("saved Claude credential is not a Claude subscription login")
	}
	previousCredentials, readErr := os.ReadFile(credentialPath)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	}
	credentials, err := readJSONObject(credentialPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if credentials == nil {
		credentials = map[string]json.RawMessage{}
	}
	for _, key := range accountCredentialKeys() {
		delete(credentials, key)
		if value, ok := stored.Credentials[key]; ok {
			credentials[key] = value
		}
	}
	config, err := readJSONObject(configPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if config == nil {
		config = map[string]json.RawMessage{}
	}
	delete(config, "oauthAccount")
	if len(stored.OAuthAccount) > 0 {
		config["oauthAccount"] = stored.OAuthAccount
	}

	if err := writeJSONObject(write, credentialPath, credentials); err != nil {
		return err
	}
	if err := writeJSONObject(write, configPath, config); err != nil {
		var restoreErr error
		if readErr == nil {
			restoreErr = write(credentialPath, previousCredentials)
		} else {
			restoreErr = os.Remove(credentialPath)
		}
		if restoreErr != nil {
			return errors.Join(err, fmt.Errorf("restore previous Claude credentials: %w", restoreErr))
		}
		return err
	}
	return nil
}

// readJSONObject reads the JSON object in path, keyed by top-level field. A
// missing file returns the os.ReadFile error; a JSON null reads as empty.
func readJSONObject(path string) (map[string]json.RawMessage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if object == nil {
		object = map[string]json.RawMessage{}
	}
	return object, nil
}

// writeJSONObject writes object to path as indented JSON through write.
func writeJSONObject(write credentialWriter, path string, object map[string]json.RawMessage) error {
	data, err := json.MarshalIndent(object, "", "  ")
	if err != nil {
		return err
	}
	return write(path, data)
}
