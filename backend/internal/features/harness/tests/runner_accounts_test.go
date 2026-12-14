package tests

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/process"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// runnerAccountsAdapter is a harness whose pasted-code login keeps saved
// accounts. Its login is two files: auth.json in the home holds the token,
// and .acme.json, kept beside the default home and inside a moved one,
// holds the account. It reads plan limits with `usage`.
type runnerAccountsAdapter struct {
	runnerBridgeAdapter
	// accountFile names the account's file in place of .acme.json.
	accountFile string
}

// runnerAccountLogin is one account's login as runnerAccountsAdapter keeps
// it.
type runnerAccountLogin struct {
	Token   string `json:"token"`
	Account string `json:"account"`
}

// runnerAccountPolicy allows managing accounts when manage is set, and
// using the default login and the saved accounts uses lists. It counts
// the use checks.
type runnerAccountPolicy struct {
	manage bool
	mu     sync.Mutex
	uses   map[string]bool
	// denyAfter, when positive, denies every use check after that many.
	denyAfter int
	checks    int
}

// runnerAccounts is the accounts harness built as the platform builds it:
// its provider, sign-in binding, account store, host home, and the records
// its fake CLI writes.
type runnerAccounts struct {
	provider   service.Provider
	binding    auth.Binding
	store      *memoryAccounts
	home       string
	record     string
	containers *runnerContainers
}

// runnerAccountsCLI is the fake CLI of runnerAccountsAdapter. `login`
// prints a link and saves the pasted code as both token and account, or
// $ACME_ACCOUNT's account; `login --device` prints a link and a code and
// saves, the same way, what is written to $ACME_RECORD/approved, failing
// for "denied". `whoami` describes the login: a "rejected"
// token is not signed in, and a "stale" one is refreshed to "fresh".
// `usage` prints the account's used percent, $ACME_USAGE_<account>, or
// fails without one, and refreshes a "stale" token too. A run records its
// environment and the login it found in $ACME_RECORD, named after its
// prompt, replaces the token with $ACME_REFRESH and the account with
// $ACME_REFRESH_ACCOUNT when set, and completes.
const runnerAccountsCLI = `home=${ACME_HOME:-$HOME/.acme}
config=${ACME_HOME:+$ACME_HOME/.acme.json}
config=${config:-$HOME/.acme.json}
field() { sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p" "$2" 2>/dev/null; }
case "$1" in
login)
  if [ "$2" = --device ]; then
    printf 'Open https://acme.example/device and enter the code ABCD-EFGH\n'
    env > "$ACME_RECORD/login-env"
    while [ ! -f "$ACME_RECORD/approved" ]; do sleep 0.02; done
    code=$(cat "$ACME_RECORD/approved")
    rm -f "$ACME_RECORD/approved"
    [ "$code" = denied ] && { echo "the code was denied" >&2; exit 4; }
  else
    printf 'Open this URL in a browser to sign in:\n\n  https://acme.example/auth?state=abc\n\nPaste the code and press Enter: '
    read code
    env > "$ACME_RECORD/login-env"
  fi
  mkdir -p "$home"
  printf '{"token":"%s"}' "$code" > "$home/auth.json"
  printf '{"account":"%s"}' "${ACME_ACCOUNT:-$code}" > "$config"
  echo "Signed in." ;;
whoami)
  token=$(field token "$home/auth.json")
  [ "$token" = rejected ] && { echo "not signed in" >&2; exit 1; }
  [ "$token" = stale ] && printf '{"token":"fresh"}' > "$home/auth.json"
  echo "$(field account "$config")@example.test pro" ;;
usage)
  account=$(field account "$config")
  [ "$(field token "$home/auth.json")" = stale ] && printf '{"token":"fresh"}' > "$home/auth.json"
  eval "used=\${ACME_USAGE_$account}"
  [ -n "$used" ] || { echo "no plan for $account" >&2; exit 3; }
  [ "$used" = none ] || echo "$used" ;;
*)
  read prompt
  env > "$ACME_RECORD/$prompt-env"
  cat "$home/auth.json" > "$ACME_RECORD/$prompt-auth"
  cat "$config" > "$ACME_RECORD/$prompt-config" 2>/dev/null
  [ -z "$ACME_REFRESH" ] || printf '{"token":"%s"}' "$ACME_REFRESH" > "$home/auth.json"
  [ -z "$ACME_REFRESH_ACCOUNT" ] || printf '{"account":"%s"}' "$ACME_REFRESH_ACCOUNT" > "$config"
  echo done ;;
esac`

var (
	_ adapter.AccountKeeper = runnerAccountsAdapter{}
	_ adapter.QuotaReader   = runnerAccountsAdapter{}
)

// Manifest signs in with a pasted code whose login keeps saved accounts,
// in a home moved by ACME_HOME, and claims plan limits.
func (a runnerAccountsAdapter) Manifest() adapter.Manifest {
	manifest := runnerBridgeAdapter{}.Manifest()
	manifest.Features.Platform.Quota = true
	manifest.Auth.Methods = []adapter.SignInMethod{{
		ID: "account", Label: "Acme account", Kind: adapter.AuthPastedCode,
		Instructions: "Sign in with your Acme account.",
		Login: adapter.LoginCommand{
			Args: []string{"login"}, Env: []string{"ACME_PRINT_LINK=1"},
			URLPattern: `https://acme\.example/auth\?[^[:space:][:cntrl:]]+`,
		},
		Credentials: adapter.Credentials{
			Files: []string{"auth.json", a.file()}, AuthPolicy: adapter.FileOAuth(),
			Env: []string{"ACME_FILE_LOGIN=1"}, StripEnv: []string{"ACME_API_KEY"},
		},
		SavedAccounts: true,
	}}
	manifest.Home = adapter.Home{Dir: ".acme", EnvVar: "ACME_HOME", Shared: []string{"settings.json", "skills"}, Beside: []string{a.file()}}
	return manifest
}

// ReadLogin reads the token and the account.
func (a runnerAccountsAdapter) ReadLogin(_ string, files map[string][]byte) (json.RawMessage, error) {
	var login runnerAccountLogin
	_ = json.Unmarshal(files["auth.json"], &login)
	if login.Token == "" {
		return nil, adapter.ErrNotSignedIn
	}
	var config struct{ Account string }
	_ = json.Unmarshal(files[a.file()], &config)
	login.Account = config.Account
	return json.Marshal(login)
}

// WriteLogin puts the token and the account in their files, keeping their
// other entries.
func (a runnerAccountsAdapter) WriteLogin(_ string, files map[string][]byte, encoded json.RawMessage) (map[string][]byte, error) {
	var login runnerAccountLogin
	if json.Unmarshal(encoded, &login) != nil || login.Token == "" {
		return nil, errors.New("not an Acme login")
	}
	merge := func(name, key, value string) []byte {
		object := map[string]any{}
		_ = json.Unmarshal(files[name], &object)
		object[key] = value
		data, _ := json.Marshal(object)
		return data
	}
	return map[string][]byte{
		"auth.json": merge("auth.json", "token", login.Token),
		a.file():    merge(a.file(), "account", login.Account),
	}, nil
}

// AccountIdentity names the login's account.
func (runnerAccountsAdapter) AccountIdentity(_ string, encoded json.RawMessage) map[string]string {
	var login runnerAccountLogin
	if json.Unmarshal(encoded, &login) != nil || login.Account == "" {
		return nil
	}
	return map[string]string{"account": login.Account}
}

// DescribeAccount asks `whoami`.
func (runnerAccountsAdapter) DescribeAccount(ctx context.Context, login adapter.Login) (adapter.AccountProfile, error) {
	output, err := login.Machine.Output(ctx, "whoami")
	if err != nil {
		return adapter.AccountProfile{}, err
	}
	email, plan, _ := strings.Cut(strings.TrimSpace(string(output)), " ")
	return adapter.AccountProfile{Email: email, Plan: plan}, nil
}

// SessionFiles names the session's file.
func (runnerAccountsAdapter) SessionFiles(id string) []string {
	return []string{"sessions/" + id + ".json"}
}

// ReadQuota reads `usage` as one session window.
func (runnerAccountsAdapter) ReadQuota(ctx context.Context, login adapter.Login) ([]service.Quota, error) {
	output, err := login.Machine.Output(ctx, "usage")
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(output))
	if text == "" {
		return nil, nil
	}
	used, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, err
	}
	return []service.Quota{{Window: service.QuotaWindowSession, UsedPercent: &used}}, nil
}

// file returns the name of the account's file.
func (a runnerAccountsAdapter) file() string {
	if a.accountFile != "" {
		return a.accountFile
	}
	return ".acme.json"
}

// Require allows what p allows.
func (p *runnerAccountPolicy) Require(_ context.Context, check rbac.Check) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if check.Permission == auth.PermissionAccountsManage {
		if p.manage {
			return nil
		}
		return rbac.ErrDenied
	}
	p.checks++
	if p.denyAfter > 0 && p.checks > p.denyAfter {
		return rbac.ErrDenied
	}
	for id, allowed := range p.uses {
		if allowed && check.Scope == rbac.ProviderAccountScope("acme", id) {
			return nil
		}
	}
	return rbac.ErrDenied
}

// runnerNewAccounts builds the accounts harness over the saved accounts
// set, as the platform does, with policy deciding access. Its server home
// is a new folder, which is also HOME, and its fake CLI records into
// record.
func runnerNewAccounts(t *testing.T, set auth.AccountSet, policy *runnerAccountPolicy) *runnerAccounts {
	t.Helper()
	return runnerNewAccountsOf(t, runnerAccountsAdapter{}, set, policy)
}

// runnerNewAccountsOf builds harness, a variant of the accounts harness,
// as runnerNewAccounts does.
func runnerNewAccountsOf(t *testing.T, harness adapter.RemoteHarnessAdapter, set auth.AccountSet, policy *runnerAccountPolicy) *runnerAccounts {
	t.Helper()
	runnerInstallFakeCLI(t, runnerAccountsCLI)
	home, record := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ACME_RECORD", record)
	t.Setenv("TMPDIR", t.TempDir())
	for _, name := range []string{"ACME_HOME", "ACME_REFRESH", "ACME_REFRESH_ACCOUNT", "ACME_ACCOUNT"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	store := &memoryAccounts{sets: map[service.ProviderID]auth.AccountSet{"acme": set}}
	factory, err := runner.NewFactory(harness, service.HostEnvironment{Home: home, Environ: os.Environ})
	if err != nil {
		t.Fatalf("NewFactory() = %v", err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	containers := &runnerContainers{}
	runtime, err := catalog.Build(module.BuildDependencies{
		Accounts: auth.NewAccountVault(store, policy), AccountAuthorizer: runnerPolicy{allow: false},
		Launcher: process.New(os.Environ), Projects: runnerProjects{}, Containers: containers.dependencies(),
		CredentialSyncTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	binding, ok := runtime.AuthBinding("acme")
	if !ok || !binding.AccountsAvailable() {
		t.Fatal("the accounts harness has no saved accounts")
	}
	return &runnerAccounts{provider: runtime.Lookup("acme"), binding: binding, store: store, home: home, record: record, containers: containers}
}

// runnerAccountsPolicy returns a policy that manages accounts and may use
// the default login and the accounts ids.
func runnerAccountsPolicy(ids ...string) *runnerAccountPolicy {
	uses := map[string]bool{"": true}
	for _, id := range ids {
		uses[id] = true
	}
	return &runnerAccountPolicy{manage: true, uses: uses}
}

// runnerAccountCredential returns a saved login of account with token.
func runnerAccountCredential(token, account string) json.RawMessage {
	data, _ := json.Marshal(runnerAccountLogin{Token: token, Account: account})
	return data
}

// saved returns the saved login of account id.
func (a *runnerAccounts) saved(t *testing.T, id string) runnerAccountLogin {
	t.Helper()
	set, _ := a.store.HarnessAccounts(context.Background(), "acme")
	record, ok := set.Find(id)
	if !ok {
		t.Fatalf("account %q is not saved: %+v", id, set)
	}
	var login runnerAccountLogin
	if err := json.Unmarshal(record.Credential, &login); err != nil {
		t.Fatal(err)
	}
	return login
}

// active returns the active account's ID.
func (a *runnerAccounts) active() string {
	set, _ := a.store.HarnessAccounts(context.Background(), "acme")
	return set.ActiveAccountID
}

// hostFile returns a host login file: auth.json in the default home, or
// .acme.json beside it.
func (a *runnerAccounts) hostFile(t *testing.T, name string) string {
	t.Helper()
	file := filepath.Join(a.home, ".acme", name)
	if name == ".acme.json" {
		file = filepath.Join(a.home, name)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// run runs req as prompt and returns its events, failing the test on an
// error.
func (a *runnerAccounts) run(t *testing.T, prompt string, req service.RunRequest) []service.Event {
	t.Helper()
	events, err := a.tryRun(t, prompt, req)
	if err != nil {
		t.Fatalf("run %s: %v", prompt, err)
	}
	return events
}

// tryRun runs req as prompt and returns its events and error.
func (a *runnerAccounts) tryRun(t *testing.T, prompt string, req service.RunRequest) ([]service.Event, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com")), 20*time.Second)
	defer cancel()
	req.Provider, req.Prompt = "acme", prompt
	if req.ConversationID == "" {
		req.ConversationID = prompt
	}
	if req.Cwd == "" && req.ProjectID == "" {
		req.Cwd = t.TempDir()
	}
	var events []service.Event
	err := a.provider.Run(ctx, req, func(event service.Event) { events = append(events, event) })
	return events, err
}

// recorded returns what the run of prompt recorded under kind: env, auth,
// or config; empty when it did not run.
func (a *runnerAccounts) recorded(prompt, kind string) string {
	data, _ := os.ReadFile(filepath.Join(a.record, prompt+"-"+kind))
	return string(data)
}

// variable returns the value of name in the environment the run of prompt
// recorded, and whether it was set.
func (a *runnerAccounts) variable(prompt, name string) (string, bool) {
	for _, entry := range strings.Split(a.recorded(prompt, "env"), "\n") {
		if value, ok := strings.CutPrefix(entry, name+"="); ok {
			return value, true
		}
	}
	return "", false
}

// login signs in a new account, or reconnects accountID, with code through
// the binding, and returns the submit error.
func (a *runnerAccounts) login(t *testing.T, label, accountID, code string) error {
	t.Helper()
	snapshot, err := a.binding.StartAccountLogin(context.Background(), label, accountID)
	if err != nil {
		t.Fatalf("StartAccountLogin() = %v", err)
	}
	if !snapshot.Active || !snapshot.AwaitingCode || snapshot.URL != "https://acme.example/auth?state=abc" {
		t.Fatalf("login snapshot = %+v", snapshot)
	}
	return a.binding.SubmitCode(context.Background(), code)
}

// TestRunnerSavedAccountsSignInImportActivateAndDelete checks the whole
// account lifecycle through the bridge: each login runs in a private home,
// with the method's login variables and without those that would override
// it, is validated by the CLI, saved, made active, and written to the host
// keeping the host's other settings; the host login can be imported; an
// account can be activated and deleted, except the active one.
func TestRunnerSavedAccountsSignInImportActivateAndDelete(t *testing.T) {
	a := runnerNewAccounts(t, auth.AccountSet{}, runnerAccountsPolicy())
	t.Setenv("ACME_API_KEY", "key")
	if err := os.MkdirAll(filepath.Join(a.home, ".acme"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.home, ".acme", "auth.json"), []byte(`{"mcp":"kept"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.home, ".acme.json"), []byte(`{"projects":"kept"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := a.login(t, "Personal", "", "personal"); err != nil {
		t.Fatalf("personal login: %v", err)
	}
	printLink, _ := a.variable("login", "ACME_PRINT_LINK")
	fileLogin, _ := a.variable("login", "ACME_FILE_LOGIN")
	_, keyKept := a.variable("login", "ACME_API_KEY")
	loginHome, _ := a.variable("login", "ACME_HOME")
	// Name only these variables: the recorded environment holds the test
	// process's own.
	if printLink != "1" || fileLogin != "1" || keyKept || !strings.HasPrefix(loginHome, os.Getenv("TMPDIR")) {
		t.Fatalf("account login: ACME_PRINT_LINK %q, ACME_FILE_LOGIN %q, ACME_API_KEY kept %v, ACME_HOME %q", printLink, fileLogin, keyKept, loginHome)
	}
	if err := a.login(t, "Work", "", "work"); err != nil {
		t.Fatalf("work login: %v", err)
	}
	snapshot := *a.binding.Snapshot().Accounts
	if len(snapshot.Items) != 2 || snapshot.Items[0].Email != "personal@example.test" || snapshot.Items[0].PlanType != "pro" {
		t.Fatalf("accounts = %+v", snapshot)
	}
	work := snapshot.Items[1].ID
	if a.active() != work || !strings.Contains(a.hostFile(t, "auth.json"), `"token":"work"`) ||
		!strings.Contains(a.hostFile(t, "auth.json"), "kept") || !strings.Contains(a.hostFile(t, ".acme.json"), `"account":"work"`) ||
		!strings.Contains(a.hostFile(t, ".acme.json"), "kept") {
		t.Fatalf("active %q, host login %s %s", a.active(), a.hostFile(t, "auth.json"), a.hostFile(t, ".acme.json"))
	}
	if leftovers, _ := filepath.Glob(filepath.Join(os.Getenv("TMPDIR"), "remote-acme-*")); len(leftovers) != 0 {
		t.Fatalf("private login homes left behind: %v", leftovers)
	}

	// A rejected login saves nothing and leaves the host alone.
	if err := a.login(t, "Broken", "", "rejected"); err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("rejected login = %v", err)
	}
	// Reconnecting must sign in as the same account.
	if err := a.login(t, "", work, "intruder"); !errors.Is(err, auth.ErrAccountIdentityMismatch) {
		t.Fatalf("reconnect as another account = %v", err)
	}
	t.Setenv("ACME_ACCOUNT", "work")
	if err := a.login(t, "", work, "work-again"); err != nil || a.saved(t, work).Token != "work-again" {
		t.Fatalf("reconnect = %v, saved %+v", err, a.saved(t, work))
	}
	os.Unsetenv("ACME_ACCOUNT")

	personal := snapshot.Items[0].ID
	if err := a.binding.ActivateAccount(context.Background(), personal); err != nil {
		t.Fatal(err)
	}
	if a.active() != personal || !strings.Contains(a.hostFile(t, "auth.json"), `"token":"personal"`) {
		t.Fatalf("after activation: active %q, host %s", a.active(), a.hostFile(t, "auth.json"))
	}
	if err := a.binding.DeleteAccount(context.Background(), personal); !errors.Is(err, auth.ErrActiveAccountDelete) {
		t.Fatalf("delete the active account = %v", err)
	}
	if err := a.binding.DeleteAccount(context.Background(), work); err != nil {
		t.Fatal(err)
	}

	// A login made on the host can be imported as an account.
	if err := os.WriteFile(filepath.Join(a.home, ".acme", "auth.json"), []byte(`{"token":"stale"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.home, ".acme.json"), []byte(`{"account":"imported"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.binding.ImportCurrentAccount(context.Background(), "Imported"); err != nil {
		t.Fatal(err)
	}
	imported := a.active()
	// Validation refreshed the login; the refreshed one is saved.
	if login := a.saved(t, imported); login.Token != "fresh" || login.Account != "imported" {
		t.Fatalf("imported login = %+v", login)
	}
}

// TestRunnerSavedAccountsNeedPermission checks that managing accounts and
// running on one need permission: a caller who may not use an account is
// refused before the CLI starts, and one who loses access while the run is
// prepared is refused before it starts too.
func TestRunnerSavedAccountsNeedPermission(t *testing.T) {
	set := auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerAccountCredential("one", "one")},
		{ID: "two", Label: "Two", Credential: runnerAccountCredential("two", "two")},
	}}
	policy := runnerAccountsPolicy("one")
	a := runnerNewAccounts(t, set, policy)
	if _, err := a.tryRun(t, "denied", service.RunRequest{AccountID: "two"}); !errors.Is(err, rbac.ErrDenied) || a.recorded("denied", "env") != "" {
		t.Fatalf("run on an account the caller may not use = %v", err)
	}
	a.run(t, "allowed", service.RunRequest{AccountID: "one"})

	policy.mu.Lock()
	policy.denyAfter, policy.checks = 1, 0
	policy.mu.Unlock()
	if _, err := a.tryRun(t, "revoked", service.RunRequest{}); !errors.Is(err, rbac.ErrDenied) || a.recorded("revoked", "env") != "" {
		t.Fatalf("run whose access was revoked while it was prepared = %v", err)
	}

	policy.mu.Lock()
	policy.manage, policy.denyAfter = false, 0
	policy.mu.Unlock()
	if err := a.binding.ActivateAccount(context.Background(), "two"); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("activate without permission = %v", err)
	}
	if _, err := a.binding.StartAccountLogin(context.Background(), "Three", ""); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("login without permission = %v", err)
	}
}

// TestRunnerSavedAccountsRunInIsolatedHomes checks that each saved
// account runs in its own home, one per account and chat, holding only
// that account's login, with the default home's shared entries linked in,
// the home variable set, and the variables that would override the login
// removed; and that its events are filed under the account.
func TestRunnerSavedAccountsRunInIsolatedHomes(t *testing.T) {
	set := auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerAccountCredential("token-one", "one")},
		{ID: "two", Label: "Two", Credential: runnerAccountCredential("token-two", "two")},
	}}
	a := runnerNewAccounts(t, set, runnerAccountsPolicy("one", "two"))
	t.Setenv("ACME_API_KEY", "key")
	if err := os.MkdirAll(filepath.Join(a.home, ".acme"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.home, ".acme", "settings.json"), []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	events := a.run(t, "first", service.RunRequest{})
	a.run(t, "second", service.RunRequest{AccountID: "two"})
	a.run(t, "again", service.RunRequest{ConversationID: "first"})

	first, _ := a.variable("first", "ACME_HOME")
	second, _ := a.variable("second", "ACME_HOME")
	again, _ := a.variable("again", "ACME_HOME")
	accountHomes := filepath.Join(a.home, ".acme", "run-accounts") + string(filepath.Separator)
	if !strings.HasPrefix(first, accountHomes) || !strings.HasPrefix(second, accountHomes) || first == second || again != first {
		t.Fatalf("account homes: first %q, second %q, again %q", first, second, again)
	}
	if auth := a.recorded("first", "auth"); !strings.Contains(auth, "token-one") || strings.Contains(auth, "token-two") {
		t.Fatalf("first run's login = %s", auth)
	}
	if auth := a.recorded("second", "auth"); !strings.Contains(auth, "token-two") || strings.Contains(auth, "token-one") {
		t.Fatalf("second run's login = %s", auth)
	}
	if config := a.recorded("second", "config"); !strings.Contains(config, `"account":"two"`) {
		t.Fatalf("second run's account file = %s", config)
	}
	for _, home := range []string{first, second} {
		if target, err := os.Readlink(filepath.Join(home, "settings.json")); err != nil || target != filepath.Join(a.home, ".acme", "settings.json") {
			t.Fatalf("shared settings in %s = %q, %v", home, target, err)
		}
		info, err := os.Stat(home)
		if err != nil || info.Mode().Perm() != 0o700 {
			t.Fatalf("account home %s mode = %v, %v", home, info, err)
		}
	}
	if _, set := a.variable("first", "ACME_API_KEY"); set {
		t.Fatal("a variable that overrides the login reached the run")
	}
	if value, _ := a.variable("first", "ACME_FILE_LOGIN"); value != "1" {
		t.Fatal("the login's variable did not reach the run")
	}
	for _, event := range events {
		if event.AccountID != "one" {
			t.Fatalf("event %s filed under %q", event.Type, event.AccountID)
		}
	}
}

// TestRunnerDefaultLoginRunsWhileNoAccountIsActive checks that without an
// active account a run uses the default home, with the home variable as
// the server has it, and holds the host login so accounts cannot change
// under it; a run that names an account it may not find is refused.
func TestRunnerDefaultLoginRunsWhileNoAccountIsActive(t *testing.T) {
	set := auth.AccountSet{Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerAccountCredential("token-one", "one")},
	}}
	a := runnerNewAccounts(t, set, runnerAccountsPolicy("one", "gone"))
	if err := os.MkdirAll(filepath.Join(a.home, ".acme"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.home, ".acme", "auth.json"), []byte(`{"token":"host"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a.run(t, "host", service.RunRequest{})
	if _, set := a.variable("host", "ACME_HOME"); set || !strings.Contains(a.recorded("host", "auth"), `"host"`) {
		t.Fatalf("default-login run: home variable set %v, login %s", set, a.recorded("host", "auth"))
	}
	if _, err := a.tryRun(t, "missing", service.RunRequest{AccountID: "gone"}); !errors.Is(err, auth.ErrAccountNotFound) {
		t.Fatalf("run on an unknown account = %v", err)
	}

	// While a default-login run holds the host login, an account cannot be
	// activated.
	dir := t.TempDir()
	runnerInstallFakeCLI(t, `read prompt; touch '`+dir+`/started'; while [ ! -e '`+dir+`/release' ]; do sleep 0.02; done; echo done`)
	done := make(chan error, 1)
	go func() {
		_, err := a.tryRun(t, "held", service.RunRequest{})
		done <- err
	}()
	runnerWaitForFile(t, filepath.Join(dir, "started"))
	if err := a.binding.ActivateAccount(context.Background(), "one"); !errors.Is(err, auth.ErrAccountInUse) {
		t.Fatalf("activate during a default-login run = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("held run: %v", err)
	}
	if err := a.binding.ActivateAccount(context.Background(), "one"); err != nil {
		t.Fatalf("activate after the run = %v", err)
	}
}

// TestRunnerSavedAccountsKeepTheirRefreshedLogin checks that a run's
// refreshed login is offered back to its own account: the account and, as
// it is the active one, the host keep it; a login of another account left
// in the home changes neither; and a project run copies the account's
// login back from its container first.
func TestRunnerSavedAccountsKeepTheirRefreshedLogin(t *testing.T) {
	set := auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerAccountCredential("token-one", "one")},
		{ID: "two", Label: "Two", Credential: runnerAccountCredential("token-two", "two")},
	}}
	a := runnerNewAccounts(t, set, runnerAccountsPolicy("one", "two"))

	t.Setenv("ACME_REFRESH", "refreshed-one")
	a.run(t, "refresh", service.RunRequest{})
	if login := a.saved(t, "one"); login.Token != "refreshed-one" || !strings.Contains(a.hostFile(t, "auth.json"), "refreshed-one") {
		t.Fatalf("refreshed login: saved %+v, host %s", login, a.hostFile(t, "auth.json"))
	}

	t.Setenv("ACME_REFRESH", "refreshed-two")
	a.run(t, "inactive", service.RunRequest{AccountID: "two"})
	if login := a.saved(t, "two"); login.Token != "refreshed-two" || strings.Contains(a.hostFile(t, "auth.json"), "refreshed-two") {
		t.Fatalf("inactive account's refresh: saved %+v, host %s", login, a.hostFile(t, "auth.json"))
	}

	t.Setenv("ACME_REFRESH", "intruder")
	t.Setenv("ACME_REFRESH_ACCOUNT", "intruder")
	a.run(t, "swap", service.RunRequest{})
	if login := a.saved(t, "one"); login.Token != "refreshed-one" || strings.Contains(a.hostFile(t, "auth.json"), "intruder") {
		t.Fatalf("another account's login: saved %+v, host %s", login, a.hostFile(t, "auth.json"))
	}
	os.Unsetenv("ACME_REFRESH_ACCOUNT")

	// A project run copies the login back from its container into the
	// account's home on the host, then offers it to the account.
	runnerInstallFakeLXC(t, `printf '%s\0' "$@" > "$ACME_RECORD/lxc-args"; echo done`)
	a.containers.refresh = map[string]string{"auth.json": `{"token":"from-container"}`}
	a.run(t, "project", service.RunRequest{ProjectID: "project", ConversationID: "project-chat"})
	a.containers.mu.Lock()
	seeded, copied := a.containers.seeded, a.containers.copiedBack
	a.containers.mu.Unlock()
	if len(seeded) != 1 || len(copied) != 1 || seeded[0].HostDir != copied[0].HostDir ||
		!strings.HasPrefix(seeded[0].ContainerDir, "/root/.acme/run-accounts/") {
		t.Fatalf("project account home: seeded %+v, copied back %+v", seeded, copied)
	}
	for _, file := range seeded[0].Files {
		if !file.HostAuthoritative || !strings.HasPrefix(file.ContainerPath, seeded[0].ContainerDir+"/") {
			t.Fatalf("account login file %+v", file)
		}
	}
	if login := a.saved(t, "one"); login.Token != "from-container" {
		t.Fatalf("login copied back from the container: saved %+v", login)
	}
	args, _ := os.ReadFile(filepath.Join(a.record, "lxc-args"))
	// The variable that would override the login is left unset, not set
	// empty, which some CLIs treat as set.
	if !strings.Contains(string(args), "ACME_HOME="+seeded[0].ContainerDir+"\x00") || strings.Contains(string(args), "ACME_API_KEY=") {
		t.Fatalf("container command = %q", args)
	}
}

// TestRunnerSavedAccountResumeStaysInItsHome checks that a resume that may
// only continue in its account's home runs only when the session is there,
// on that account.
func TestRunnerSavedAccountResumeStaysInItsHome(t *testing.T) {
	set := auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerAccountCredential("token-one", "one")},
		{ID: "two", Label: "Two", Credential: runnerAccountCredential("token-two", "two")},
	}}
	a := runnerNewAccounts(t, set, runnerAccountsPolicy("one", "two"))
	a.run(t, "first", service.RunRequest{ConversationID: "chat"})
	home, _ := a.variable("first", "ACME_HOME")
	if err := os.MkdirAll(filepath.Join(home, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "sessions", "s-1.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	resume := service.RunRequest{ConversationID: "chat", AccountID: "one", ResumeID: "s-1", RequireAccountHome: true}
	a.run(t, "resumed", resume)
	for _, tc := range []struct {
		name string
		req  service.RunRequest
	}{
		{"missing session", service.RunRequest{ConversationID: "chat", AccountID: "one", ResumeID: "s-2", RequireAccountHome: true}},
		{"another account", service.RunRequest{ConversationID: "chat", AccountID: "two", ResumeID: "s-1", RequireAccountHome: true}},
		{"no account", service.RunRequest{ConversationID: "chat", ResumeID: "s-1", RequireAccountHome: true}},
		{"unsafe session", service.RunRequest{ConversationID: "chat", AccountID: "one", ResumeID: "../s-1", RequireAccountHome: true}},
	} {
		if _, err := a.tryRun(t, "refused", tc.req); !errors.Is(err, harness.ErrUnverifiedSession) || a.recorded("refused", "env") != "" {
			t.Fatalf("%s: run = %v", tc.name, err)
		}
	}
}

// TestRunnerPlanUsageReadsEveryAccountInItsOwnHome checks plan limits per
// login: each saved account is read in a private home, with its error or a
// missing reading reported under it, and a login the CLI refreshed meanwhile
// kept; the default login is read only while no account is active, and
// only when it is signed in; an account a run is using is skipped.
func TestRunnerPlanUsageReadsEveryAccountInItsOwnHome(t *testing.T) {
	set := auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerAccountCredential("stale", "one")},
		{ID: "two", Label: "Two", Credential: runnerAccountCredential("token-two", "two")},
		{ID: "three", Label: "Three", Credential: runnerAccountCredential("token-three", "three")},
	}}
	a := runnerNewAccounts(t, set, runnerAccountsPolicy("one", "two", "three"))
	t.Setenv("ACME_USAGE_one", "24")
	t.Setenv("ACME_USAGE_three", "none")
	reader, ok := a.provider.(service.PlanUsageReader)
	if !ok {
		t.Fatal("the provider reads no plan limits")
	}
	usages := reader.ReadPlanUsage(context.Background())
	if len(usages) != 3 {
		t.Fatalf("usages = %+v", usages)
	}
	if usages[0].AccountID != "one" || usages[0].Err != nil || len(usages[0].Windows) != 1 || *usages[0].Windows[0].UsedPercent != 24 {
		t.Fatalf("account one = %+v", usages[0])
	}
	if usages[1].AccountID != "two" || usages[1].Err == nil || !strings.Contains(usages[1].Err.Error(), "no plan for two") {
		t.Fatalf("account two = %+v", usages[1])
	}
	if usages[2].AccountID != "three" || !errors.Is(usages[2].Err, runner.ErrNoPlanLimits) {
		t.Fatalf("account three = %+v", usages[2])
	}
	if login := a.saved(t, "one"); login.Token != "fresh" || !strings.Contains(a.hostFile(t, "auth.json"), "fresh") {
		t.Fatalf("refreshed login: saved %+v", login)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(os.Getenv("TMPDIR"), "remote-acme-*")); len(leftovers) != 0 {
		t.Fatalf("private usage homes left behind: %v", leftovers)
	}

	// A run on account two keeps its login from a read meanwhile.
	dir := t.TempDir()
	runnerInstallFakeCLI(t, runnerAccountsCLI+`
[ "$1" = usage ] || { read prompt; touch '`+dir+`/started'; while [ ! -e '`+dir+`/release' ]; do sleep 0.02; done; echo done; }`)
	done := make(chan error, 1)
	go func() {
		_, err := a.tryRun(t, "busy", service.RunRequest{AccountID: "two"})
		done <- err
	}()
	runnerWaitForFile(t, filepath.Join(dir, "started"))
	var read []string
	for _, usage := range reader.ReadPlanUsage(context.Background()) {
		read = append(read, usage.AccountID)
	}
	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("busy run: %v", err)
	}
	if !slices.Equal(read, []string{"one", "three"}) {
		t.Fatalf("read during a run on two: %v", read)
	}
}

// TestRunnerPlanUsageReadsTheDefaultLogin checks that the default login's
// limits are read while no account is active and the host is signed in,
// with the variables that would override the login removed.
func TestRunnerPlanUsageReadsTheDefaultLogin(t *testing.T) {
	set := auth.AccountSet{Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerAccountCredential("token-one", "one")},
	}}
	a := runnerNewAccounts(t, set, runnerAccountsPolicy("one"))
	t.Setenv("ACME_USAGE_one", "5")
	t.Setenv("ACME_USAGE_host", "7")
	reader := a.provider.(service.PlanUsageReader)
	if got := reader.ReadPlanUsage(context.Background()); len(got) != 1 || got[0].AccountID != "one" {
		t.Fatalf("usages without a host login = %+v", got)
	}
	if err := os.MkdirAll(filepath.Join(a.home, ".acme"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.home, ".acme", "auth.json"), []byte(`{"token":"host"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.home, ".acme.json"), []byte(`{"account":"host"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := reader.ReadPlanUsage(context.Background())
	if len(got) != 2 || got[1].AccountID != "" || got[1].Err != nil || *got[1].Windows[0].UsedPercent != 7 {
		t.Fatalf("usages = %+v", got)
	}
}

// TestRunnerSavedAccountsNeedAVault checks that without the platform's
// account vault the harness signs in and runs on its default login alone,
// which the deployment's authorizer decides.
func TestRunnerSavedAccountsNeedAVault(t *testing.T) {
	runnerInstallFakeCLI(t, runnerAccountsCLI)
	t.Setenv("ACME_RECORD", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	factory, err := runner.NewFactory(runnerAccountsAdapter{}, service.HostEnvironment{Home: os.Getenv("HOME"), Environ: os.Environ})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	for _, allow := range []bool{false, true} {
		runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: runnerPolicy{allow: allow}, CredentialSyncTimeout: time.Second})
		if err != nil {
			t.Fatal(err)
		}
		binding, _ := runtime.AuthBinding("acme")
		if binding.AccountsAvailable() {
			t.Fatal("saved accounts without a vault")
		}
		_, err = runnerRun(t, runtime.Lookup("acme"), service.RunRequest{Prompt: "hello"})
		if allow != (err == nil) || (!allow && !errors.Is(err, rbac.ErrDenied)) {
			t.Fatalf("allow %v: run = %v", allow, err)
		}
		if _, err := runnerRun(t, runtime.Lookup("acme"), service.RunRequest{Prompt: "hello", AccountID: "one"}); err == nil {
			t.Fatal("a run named a saved account without saved accounts")
		}
	}
}

// TestRunnerAccountWriteRestoresThePreviousLogin checks that a login is
// never left half written: when one of its files cannot be written, here
// because its temporary copy's name would be too long, the ones written
// before it get their previous contents back.
func TestRunnerAccountWriteRestoresThePreviousLogin(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".acme"), 0o700); err != nil {
		t.Fatal(err)
	}
	previous := `{"token":"previous","mcp":"kept"}`
	if err := os.WriteFile(filepath.Join(home, ".acme", "auth.json"), []byte(previous), 0o600); err != nil {
		t.Fatal(err)
	}
	factory, err := runner.NewFactory(runnerAccountsAdapter{accountFile: strings.Repeat("a", 250)}, service.HostEnvironment{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	// Opening the accounts writes the active one's login to the host.
	store := &memoryAccounts{sets: map[service.ProviderID]auth.AccountSet{"acme": {ActiveAccountID: "one", Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerAccountCredential("token-one", "one")},
	}}}}
	if _, err := catalog.Build(module.BuildDependencies{Accounts: auth.NewAccountVault(store, runnerAccountsPolicy("one")), CredentialSyncTimeout: time.Second}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(home, ".acme", "auth.json")); err != nil || string(got) != previous {
		t.Fatalf("host login after a failed write = %s, %v; want the previous login", got, err)
	}
}

// runnerWaitForFile waits until name exists.
func runnerWaitForFile(t *testing.T, name string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(name); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never appeared", name)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestRunnerSavedAccountsKeepAnOldLayoutHome checks that an account home
// laid out by a hand-written provider, which kept the CLI home one folder
// down with its login there, stays the conversation's home, while a folder
// of that name without a login does not count.
func TestRunnerSavedAccountsKeepAnOldLayoutHome(t *testing.T) {
	set := auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: runnerAccountCredential("token-one", "one")},
	}}
	a := runnerNewAccounts(t, set, runnerAccountsPolicy("one"))
	scope := func(conversation string) string {
		return filepath.Join(a.home, ".acme", "run-accounts", harnessruntime.AccountHomeScope("one", "", conversation))
	}
	old := filepath.Join(scope("old"), ".acme")
	if err := os.MkdirAll(old, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "auth.json"), []byte(`{"token":"stale"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(scope("new"), ".acme"), 0o700); err != nil {
		t.Fatal(err)
	}

	a.run(t, "old", service.RunRequest{})
	a.run(t, "new", service.RunRequest{})
	if home, _ := a.variable("old", "ACME_HOME"); home != old || !strings.Contains(a.recorded("old", "auth"), "token-one") {
		t.Fatalf("old-layout run: home %q, login %s", home, a.recorded("old", "auth"))
	}
	if home, _ := a.variable("new", "ACME_HOME"); home != scope("new") {
		t.Fatalf("new run's home = %q, want %q", home, scope("new"))
	}
}
