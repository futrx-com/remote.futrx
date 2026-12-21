package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/process"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

// claudeFakeAuthStatus is the part of a fake Claude CLI that answers
// `claude auth status` the way the CLI does for a subscription login: signed
// in on the plan in $FAKE_CLAUDE_PLAN (pro by default) and, like the CLI for
// most logins, without an email of its own, so the login's profile supplies
// it. A login whose token is "rejected" reads as signed out. A run (-p) with
// $FAKE_CLAUDE_RUN_STARTED set creates that file, holds until
// $FAKE_CLAUDE_RUN_RELEASE exists, and completes.
const claudeFakeAuthStatus = `
if [ "$1 $2" = "auth status" ]; then
  if grep -q '"rejected"' "$CLAUDE_CONFIG_DIR/.credentials.json"; then
    printf '%s\n' '{"loggedIn":false,"authMethod":"none"}'
    exit 1
  fi
  printf '{"loggedIn":true,"authMethod":"claude.ai","subscriptionType":"%s"}\n' "${FAKE_CLAUDE_PLAN:-pro}"
  exit 0
fi
if [ "$1" = "-p" ] && [ -n "$FAKE_CLAUDE_RUN_STARTED" ]; then
  : > "$FAKE_CLAUDE_RUN_STARTED"
  while [ ! -e "$FAKE_CLAUDE_RUN_RELEASE" ]; do sleep 0.02; done
  printf '%s\n' '` + claudeResult + `'
  exit 0
fi
`

// `claude auth status --json` may print text before its JSON. Validating a
// saved account reads the status after it: the CLI's own email wins over the
// login's profile, and the plan is the subscription type. The account is
// activated only because the status says it is a claude.ai login.
func TestClaudeParseClaudeAuthStatusReadsSubscriptionMetadata(t *testing.T) {
	claudeInstallFakeClaude(t, `
if [ "$1 $2" = "auth status" ]; then
  printf '%s\n' notice '{"loggedIn":true,"authMethod":"claude.ai","email":"person@example.test","subscriptionType":"max"}'
fi
`)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: claudeTestClaudeCredential("saved", "uuid-1", "profile@example.test")},
		},
	}}
	accounts := claudeNewTestAuth(t, store)
	if err := accounts.binding.ActivateAccount(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}
	saved, _ := store.accounts.Find("one")
	if store.accounts.ActiveAccountID != "one" || saved.Email != "person@example.test" || saved.PlanType != "max" {
		t.Fatalf("status = active %q, email %q, plan %q", store.accounts.ActiveAccountID, saved.Email, saved.PlanType)
	}
}

// The host counts as signed in only with a login the CLI can still use: one
// with a refresh token, or an access token that has not expired.
func TestClaudeCheckOAuthUsableRejectsExpiredLoginWithoutRefreshToken(t *testing.T) {
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	cliAuth, ok := claudeNewTestRuntime(module.BuildDependencies{Launcher: process.New(os.Environ)}).AuthBinding(service.ProviderClaude)
	if !ok {
		t.Fatal("Claude has no sign-in")
	}
	now := time.Now()
	for _, test := range []struct {
		oauth string
		ok    bool
	}{
		{oauth: `{"refreshToken":"r","expiresAt":1}`, ok: true},
		{oauth: fmt.Sprintf(`{"accessToken":"a","expiresAt":%d}`, now.Add(time.Hour).UnixMilli()), ok: true},
		{oauth: fmt.Sprintf(`{"accessToken":"a","expiresAt":%d}`, now.Add(-time.Hour).UnixMilli()), ok: false},
		{oauth: `{}`, ok: false},
	} {
		if err := os.WriteFile(filepath.Join(host, ".credentials.json"), []byte(`{"claudeAiOauth":`+test.oauth+`}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := cliAuth.Authenticated(); got != test.ok {
			t.Fatalf("authenticated with %s = %v, want %v", test.oauth, got, test.ok)
		}
	}
}

// A saved account runs with its own private CLAUDE_CONFIG_DIR, and inherited
// API credentials that would take precedence over its login are removed.
func TestClaudeIsolatedClaudeAuthEnvOverridesInheritedCredentials(t *testing.T) {
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "token")
	if err := os.Mkdir(filepath.Join(host, "rules"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"CLAUDE.md", "rules/style.md"} {
		if err := os.WriteFile(filepath.Join(host, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "one",
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: claudeChatLogin("uuid-one", "one@example.test")},
		},
	}}
	provider := claudeNewTestRuntime(module.BuildDependencies{
		Accounts: auth.NewAccountVault(store, claudeAllowAccountUse{}),
	}).Lookup(service.ProviderClaude)

	env := claudeRecordedRun(t, provider, service.RunRequest{Cwd: t.TempDir(), Prompt: "hello"}).env
	joined := strings.Join(env, "\n")
	configDirs := claudeEnvValues(env, "CLAUDE_CONFIG_DIR")
	if len(configDirs) != 1 || configDirs[0] == host || !strings.HasPrefix(configDirs[0], filepath.Join(host, "run-accounts")+string(filepath.Separator)) {
		t.Fatalf("isolated auth env = %#v", env)
	}
	for _, name := range []string{"CLAUDE.md", "rules/style.md"} {
		if data, err := os.ReadFile(filepath.Join(configDirs[0], name)); err != nil || string(data) != name {
			t.Fatalf("isolated account lost %s: %v", name, err)
		}
	}
	if strings.Contains(joined, "ANTHROPIC_API_KEY=") || strings.Contains(joined, "CLAUDE_CODE_OAUTH_TOKEN=") {
		t.Fatalf("inherited credential leaked into isolated auth env: %#v", env)
	}
}

func TestClaudeValidateAccountCredentialKeepsTokensRefreshedByStatus(t *testing.T) {
	claudeInstallFakeClaude(t, `
if [ "$1 $2" = "auth status" ]; then
  grep -q '"refreshToken": "old"' "$CLAUDE_CONFIG_DIR/.credentials.json" || exit 1
  printf '%s' '{"claudeAiOauth":{"refreshToken":"rotated"}}' > "$CLAUDE_CONFIG_DIR/.credentials.json"
  printf '%s\n' '{"loggedIn":true,"authMethod":"claude.ai","subscriptionType":"pro"}'
fi
`)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: claudeTestClaudeCredential("old", "uuid-1", "person@example.test")},
		},
	}}
	accounts := claudeNewTestAuth(t, store)
	// Activating a saved account validates it and saves what validation
	// returned.
	if err := accounts.binding.ActivateAccount(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}
	validated, _ := store.accounts.Find("one")
	if validated.Email != "person@example.test" || validated.PlanType != "pro" {
		t.Fatalf("validated = %#v", validated)
	}
	if !strings.Contains(string(validated.Credential), "rotated") || !strings.Contains(string(validated.Credential), "uuid-1") {
		t.Fatalf("validated credential = %s", validated.Credential)
	}
}

func TestClaudeValidateAccountCredentialRejectsSignedOutStatus(t *testing.T) {
	claudeInstallFakeClaude(t, `
printf '%s\n' '{"loggedIn":false,"authMethod":"none"}'
exit 1
`)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: claudeTestClaudeCredential("old", "uuid-1", "")},
		},
	}}
	accounts := claudeNewTestAuth(t, store)
	if err := accounts.binding.ActivateAccount(context.Background(), "one"); err == nil || store.accounts.ActiveAccountID != "" {
		t.Fatal("signed-out credential was accepted")
	}
}

func TestClaudeAccountIdentityReadsOAuthAccount(t *testing.T) {
	for _, test := range []struct {
		name       string
		credential string
		want       auth.AccountIdentity
	}{
		{
			// The email can change, so the UUID alone names the account.
			name:       "account and email",
			credential: `{"credentials":{},"oauthAccount":{"accountUuid":"uuid-1","emailAddress":"person@example.test"}}`,
			want:       auth.AccountIdentity{"account": "uuid-1"},
		},
		{
			name:       "email only",
			credential: `{"oauthAccount":{"emailAddress":" Person@Example.TEST "}}`,
			want:       auth.AccountIdentity{"email": "person@example.test"},
		},
		{name: "no profile", credential: `{"credentials":{"claudeAiOauth":{}}}`, want: auth.AccountIdentity{}},
		{name: "malformed profile", credential: `{"oauthAccount":"person"}`, want: auth.AccountIdentity{}},
		{name: "not JSON", credential: `not json`, want: auth.AccountIdentity{}},
	} {
		if got := claudeAccountIdentity([]byte(test.credential)); !maps.Equal(got, test.want) {
			t.Errorf("%s: AccountIdentity = %#v, want %#v", test.name, got, test.want)
		}
	}

	saved := claudeAccountIdentity(claudeTestClaudeCredential("saved", "uuid-1", "person@example.test"))
	if !saved.Same(claudeAccountIdentity(claudeTestClaudeCredential("refreshed", "uuid-1", ""))) {
		t.Error("a refreshed login without an email no longer matches its account")
	}
	if !saved.Same(claudeAccountIdentity(claudeTestClaudeCredential("renamed", "uuid-1", "new@example.test"))) {
		t.Error("a changed email turned the login into another account")
	}
	if saved.Same(claudeAccountIdentity(claudeTestClaudeCredential("other", "uuid-2", "person@example.test"))) {
		t.Error("another account with the same email matched")
	}
}

// claudeAccountIdentity returns the account Claude's adapter says a saved
// login signs in as.
func claudeAccountIdentity(credential []byte) auth.AccountIdentity {
	return auth.AccountIdentity(claude.Adapter{}.AccountIdentity("subscription", credential))
}

// Claude's adapter reads one account's login from the CLI's files, leaving
// the home's other entries out, and writes it back keeping them; a file
// holding no subscription login is not signed in.
func TestClaudeAccountLoginsLeaveTheHomesOtherEntries(t *testing.T) {
	a := claude.Adapter{}
	files := map[string][]byte{
		".credentials.json": []byte(`{"claudeAiOauth":{"refreshToken":"old"},"organizationUuid":"org","mcpOAuth":{"server":"kept"}}`),
		".claude.json":      []byte(`{"oauthAccount":{"accountUuid":"uuid-old"},"projects":{"/workspace":{}}}`),
	}
	login, err := a.ReadLogin("subscription", files)
	if err != nil || strings.Contains(string(login), "mcpOAuth") || strings.Contains(string(login), "projects") ||
		!strings.Contains(string(login), "org") || !strings.Contains(string(login), "uuid-old") {
		t.Fatalf("ReadLogin() = %s, %v", login, err)
	}
	written, err := a.WriteLogin("subscription", files, claudeTestClaudeCredential("new", "uuid-new", ""))
	if err != nil {
		t.Fatal(err)
	}
	credentials, config := string(written[".credentials.json"]), string(written[".claude.json"])
	if !strings.Contains(credentials, `"refreshToken": "new"`) || !strings.Contains(credentials, "kept") || strings.Contains(credentials, "org") ||
		!strings.Contains(config, "uuid-new") || !strings.Contains(config, "/workspace") {
		t.Fatalf("WriteLogin() = %s, %s", credentials, config)
	}
	if _, err := a.WriteLogin("subscription", files, json.RawMessage(`{"credentials":{}}`)); !errors.Is(err, claude.ErrNotSubscriptionLogin) {
		t.Fatalf("WriteLogin(no subscription) = %v", err)
	}
	for name, broken := range map[string]map[string][]byte{
		"no files":        {},
		"no subscription": {".credentials.json": []byte(`{"mcpOAuth":{}}`)},
	} {
		if _, err := a.ReadLogin("subscription", broken); !errors.Is(err, adapter.ErrNotSignedIn) {
			t.Errorf("ReadLogin(%s) = %v, want ErrNotSignedIn", name, err)
		}
	}
	if _, err := a.ReadLogin("subscription", map[string][]byte{".credentials.json": []byte(`not json`)}); err == nil || errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("ReadLogin(unreadable) = %v", err)
	}
}

func TestClaudeAccountLoginCapturesCredentialWrittenToIsolatedConfig(t *testing.T) {
	claudeInstallFakeClaude(t, `
if [ "$1 $2" = "auth login" ]; then
  printf '%s\n' 'https://claude.com/cai/oauth/authorize?code=true&state=test'
  read code
  printf '%s' '{"claudeAiOauth":{"refreshToken":"new"}}' > "$CLAUDE_CONFIG_DIR/.credentials.json"
  printf '%s' '{"oauthAccount":{"accountUuid":"uuid-new","emailAddress":"new@example.test"}}' > "$CLAUDE_CONFIG_DIR/.claude.json"
fi
`+claudeFakeAuthStatus)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	claudeWriteHostFiles(t, host,
		`{"claudeAiOauth":{"refreshToken":"old"},"mcpOAuth":{"server":"kept"}}`,
		`{"oauthAccount":{"accountUuid":"uuid-old"},"projects":{"/workspace":{}}}`,
	)

	store := &claudeMemoryAccountStore{}
	accounts := claudeNewTestAuth(t, store)
	login, err := accounts.binding.StartAccountLogin(context.Background(), "Company", "")
	if err != nil {
		t.Fatal(err)
	}
	if !login.Active || !login.AwaitingCode || !strings.HasPrefix(login.URL, "https://claude.com/cai/oauth/authorize") {
		t.Fatalf("login = %#v", login)
	}
	if err := accounts.binding.SubmitCode(context.Background(), "pasted-code"); err != nil {
		t.Fatal(err)
	}
	if state := accounts.binding.Snapshot().Login; !state.Completed || state.Error != "" {
		t.Fatalf("login state = %#v", state)
	}
	if len(store.accounts.Accounts) != 1 || store.accounts.ActiveAccountID != store.accounts.Accounts[0].ID {
		t.Fatalf("saved accounts = %#v", store.accounts)
	}
	credentials := claudeReadFile(t, filepath.Join(host, ".credentials.json"))
	config := claudeReadFile(t, filepath.Join(host, ".claude.json"))
	if !strings.Contains(credentials, `"new"`) || !strings.Contains(credentials, "kept") {
		t.Fatalf("host credentials = %s", credentials)
	}
	if !strings.Contains(config, "uuid-new") || !strings.Contains(config, "/workspace") {
		t.Fatalf("host config = %s", config)
	}
}

func TestClaudeActivateAccountValidatesBeforeReplacingCurrentCredential(t *testing.T) {
	claudeInstallFakeClaude(t, claudeFakeAuthStatus)
	t.Setenv("FAKE_CLAUDE_PLAN", "max")
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	oldCredential := claudeTestClaudeCredential("old", "uuid-old", "old@example.test")
	newCredential := claudeTestClaudeCredential("new", "uuid-new", "new@example.test")
	claudeWriteHostFiles(t, host,
		`{"claudeAiOauth":{"refreshToken":"old"},"mcpOAuth":{"server":"kept"}}`,
		`{"oauthAccount":{"accountUuid":"uuid-old"},"projects":{"/workspace":{}}}`,
	)
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "old",
		Accounts: []auth.AccountRecord{
			{ID: "old", Label: "Old", Credential: oldCredential},
			{ID: "new", Label: "New", Credential: newCredential},
		},
	}}
	accounts := claudeNewTestAuth(t, store)
	if err := accounts.binding.ActivateAccount(context.Background(), "new"); err != nil {
		t.Fatal(err)
	}
	credentials := claudeReadFile(t, filepath.Join(host, ".credentials.json"))
	config := claudeReadFile(t, filepath.Join(host, ".claude.json"))
	if !strings.Contains(credentials, `"new"`) || !strings.Contains(credentials, "kept") {
		t.Fatalf("host credentials = %s", credentials)
	}
	if !strings.Contains(config, "uuid-new") || !strings.Contains(config, "/workspace") {
		t.Fatalf("host config = %s", config)
	}
	snapshot := *accounts.binding.Snapshot().Accounts
	if snapshot.ActiveAccountID != "new" || !snapshot.Items[1].Active || snapshot.Items[1].PlanType != "max" {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "refreshToken") {
		t.Fatalf("credential leaked through account snapshot: %s", encoded)
	}
}

// A run holds the host login only while no saved account is active (a saved
// account runs in its own home), so the account switch refused during the run
// starts from that state; the failed switch afterwards starts from an active
// account.
func TestClaudeActivateAccountFailureAndRunLeasePreserveCurrentCredential(t *testing.T) {
	claudeInstallFakeClaude(t, claudeFakeAuthStatus)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	claudeWriteHostFiles(t, host, `{"claudeAiOauth":{"refreshToken":"old"}}`, `{"oauthAccount":{"accountUuid":"uuid-old"}}`)
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		Accounts: []auth.AccountRecord{
			{ID: "old", Label: "Old", Credential: claudeTestClaudeCredential("old", "uuid-old", "")},
			// The new account's login has expired, so validating it fails.
			{ID: "new", Label: "New", Credential: json.RawMessage(`{"credentials":{"claudeAiOauth":{"accessToken":"new","expiresAt":1}},"oauthAccount":{"accountUuid":"uuid-new"}}`)},
		},
	}}
	accounts := claudeNewTestAuth(t, store)
	release := accounts.holdHostRun(t)
	if err := accounts.binding.ActivateAccount(context.Background(), "new"); !errors.Is(err, auth.ErrAccountInUse) {
		t.Fatalf("activate during run error = %v", err)
	}
	release()
	if err := accounts.binding.ActivateAccount(context.Background(), "old"); err != nil {
		t.Fatal(err)
	}
	if err := accounts.binding.ActivateAccount(context.Background(), "new"); err == nil || err.Error() != "saved Claude login has expired; reconnect this account" {
		t.Fatalf("invalid activation error = %v", err)
	}
	if got := claudeReadFile(t, filepath.Join(host, ".credentials.json")); !strings.Contains(got, `"old"`) || accounts.binding.Snapshot().Accounts.ActiveAccountID != "old" {
		t.Fatalf("failed switch changed active account: credential=%s snapshot=%#v", got, accounts.binding.Snapshot().Accounts)
	}
}

// The CLI refreshes the active account's tokens on the host. Switching away
// must keep them, or switching back would restore tokens the CLI has since
// rotated.
func TestClaudeActivateAccountKeepsOutgoingAccountsRefreshedLogin(t *testing.T) {
	claudeInstallFakeClaude(t, claudeFakeAuthStatus)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	claudeWriteHostFiles(t, host,
		`{"claudeAiOauth":{"refreshToken":"refreshed-one"}}`,
		`{"oauthAccount":{"accountUuid":"uuid-1","emailAddress":"one@example.test"}}`,
	)
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "one",
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: claudeTestClaudeCredential("saved-one", "uuid-1", "one@example.test")},
			{ID: "two", Label: "Two", Credential: claudeTestClaudeCredential("saved-two", "uuid-2", "two@example.test")},
		},
	}}
	accounts := claudeNewTestAuth(t, store)

	if err := accounts.binding.ActivateAccount(context.Background(), "two"); err != nil {
		t.Fatal(err)
	}
	one, _ := store.accounts.Find("one")
	if !strings.Contains(string(one.Credential), "refreshed-one") {
		t.Fatalf("outgoing account credential = %s", one.Credential)
	}
	credentials := claudeReadFile(t, filepath.Join(host, ".credentials.json"))
	config := claudeReadFile(t, filepath.Join(host, ".claude.json"))
	if !strings.Contains(credentials, "saved-two") || !strings.Contains(config, "uuid-2") || store.accounts.ActiveAccountID != "two" {
		t.Fatalf("after switch: credentials = %s, config = %s, active = %q", credentials, config, store.accounts.ActiveAccountID)
	}

	if err := accounts.binding.ActivateAccount(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}
	if credentials := claudeReadFile(t, filepath.Join(host, ".credentials.json")); !strings.Contains(credentials, "refreshed-one") {
		t.Fatalf("switching back restored stale tokens: %s", credentials)
	}
}

// A host login for the active account may be newer than its saved copy, so
// startup keeps it. It reaches the vault only once a capture validates it;
// activating the account captures the host login first.
func TestClaudeNewAuthKeepsNewerHostTokensForTheSameActiveAccount(t *testing.T) {
	claudeInstallFakeClaude(t, claudeFakeAuthStatus)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	claudeWriteHostFiles(t, host, `{"claudeAiOauth":{"refreshToken":"refreshed"}}`, `{"oauthAccount":{"accountUuid":"uuid-1"}}`)
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "one",
		Accounts:        []auth.AccountRecord{{ID: "one", Label: "One", Credential: claudeTestClaudeCredential("stale", "uuid-1", "")}},
	}}
	accounts := claudeNewTestAuth(t, store)
	if got := claudeReadFile(t, filepath.Join(host, ".credentials.json")); !strings.Contains(got, "refreshed") {
		t.Fatalf("host credential was overwritten: %s", got)
	}
	if saved := string(store.accounts.Accounts[0].Credential); !strings.Contains(saved, "stale") {
		t.Fatalf("startup saved an unvalidated host login: %s", saved)
	}

	if err := accounts.binding.ActivateAccount(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}
	if saved := string(store.accounts.Accounts[0].Credential); !strings.Contains(saved, "refreshed") {
		t.Fatalf("validated host login was not saved: %s", saved)
	}
}

func TestClaudeNewAuthRestoresActiveAccountOverDifferentHostLogin(t *testing.T) {
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	claudeWriteHostFiles(t, host, `{"claudeAiOauth":{"refreshToken":"other"}}`, `{"oauthAccount":{"accountUuid":"uuid-other"}}`)
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "one",
		Accounts:        []auth.AccountRecord{{ID: "one", Label: "One", Credential: claudeTestClaudeCredential("saved", "uuid-1", "")}},
	}}
	claudeNewTestAuth(t, store)
	if got := claudeReadFile(t, filepath.Join(host, ".credentials.json")); !strings.Contains(got, "saved") {
		t.Fatalf("active account was not restored: %s", got)
	}
}

// claudeMemoryAccountStore keeps one provider's saved accounts in memory.
type claudeMemoryAccountStore struct{ accounts auth.AccountSet }

func (s *claudeMemoryAccountStore) HarnessAccounts(context.Context, service.ProviderID) (auth.AccountSet, error) {
	return s.accounts.Clone(), nil
}

func (s *claudeMemoryAccountStore) SaveHarnessAccounts(_ context.Context, _ service.ProviderID, accounts auth.AccountSet) error {
	s.accounts = accounts.Clone()
	return nil
}

// claudeAccounts is Claude's saved-account surface as the catalog builds it:
// the auth binding that manages the accounts and the provider whose runs use
// them.
type claudeAccounts struct {
	binding  auth.Binding
	provider service.Provider
}

// claudeNewTestAuth builds Claude from its factory with saved accounts over
// store, as the server wires it. Saved accounts validate a login by asking
// the CLI (`claude auth status`), so the test installs a fake CLI that
// answers, such as one with claudeFakeAuthStatus.
func claudeNewTestAuth(t *testing.T, store auth.AccountStore) claudeAccounts {
	t.Helper()
	runtime := claudeNewTestRuntime(module.BuildDependencies{
		Accounts: auth.NewAccountVault(store, claudeAllowAccountUse{}),
		Launcher: process.New(os.Environ),
	})
	binding, ok := runtime.AuthBinding(service.ProviderClaude)
	if !ok || !binding.AccountsAvailable() {
		t.Fatal("Claude was built without saved accounts")
	}
	return claudeAccounts{binding: binding, provider: runtime.Lookup(service.ProviderClaude)}
}

// holdHostRun starts a turn and returns once its CLI is running; the turn
// then holds the host login until release is called. A turn runs on the host
// login only while no saved account is active, and the fake CLI must hold its
// run as claudeFakeAuthStatus does.
func (a claudeAccounts) holdHostRun(t *testing.T) (release func()) {
	t.Helper()
	dir := t.TempDir()
	started, released := filepath.Join(dir, "started"), filepath.Join(dir, "released")
	t.Setenv("FAKE_CLAUDE_RUN_STARTED", started)
	t.Setenv("FAKE_CLAUDE_RUN_RELEASE", released)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	done := make(chan error, 1)
	go func() {
		done <- a.provider.Run(ctx, service.RunRequest{Cwd: dir, Prompt: "hold"}, nil)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		select {
		case err := <-done:
			cancel()
			t.Fatalf("held run ended before its CLI started: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("held run did not start its CLI")
		}
		time.Sleep(10 * time.Millisecond)
	}
	var once sync.Once
	release = func() {
		once.Do(func() {
			defer cancel()
			if err := os.WriteFile(released, nil, 0o600); err != nil {
				t.Error(err)
				return
			}
			if err := <-done; err != nil {
				t.Errorf("held run: %v", err)
			}
		})
	}
	t.Cleanup(release)
	return release
}

// claudeTestClaudeCredential returns a saved Claude account credential: the
// subscription login's token entry and its oauthAccount profile.
func claudeTestClaudeCredential(refreshToken, accountUUID, email string) json.RawMessage {
	credential, err := json.Marshal(struct {
		Credentials  map[string]json.RawMessage `json:"credentials"`
		OAuthAccount json.RawMessage            `json:"oauthAccount,omitempty"`
	}{
		Credentials: map[string]json.RawMessage{
			"claudeAiOauth": json.RawMessage(`{"refreshToken":"` + refreshToken + `"}`),
		},
		OAuthAccount: json.RawMessage(`{"accountUuid":"` + accountUUID + `","emailAddress":"` + email + `"}`),
	})
	if err != nil {
		panic(err)
	}
	return credential
}

// claudeInstallFakeClaude puts a fake claude running the shell script body
// first on PATH.
func claudeInstallFakeClaude(t *testing.T, body string) {
	t.Helper()
	claudeInstallFakeCommand(t, "claude", body)
}

// claudeInstallFakeCommand puts a fake name running the shell script body
// first on PATH.
func claudeInstallFakeCommand(t *testing.T, name, body string) {
	t.Helper()
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, name), []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func claudeWriteHostFiles(t *testing.T, dir, credentials, config string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(credentials), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
}

func claudeReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
