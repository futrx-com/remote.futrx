package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// runnerDeviceAccountsAdapter is the accounts harness signing in with a
// device code: `acme login --device` prints a link and a code, and saves
// the login once the user approves it.
type runnerDeviceAccountsAdapter struct {
	runnerAccountsAdapter
	// timeout, when set, is how long a login may wait for approval.
	timeout time.Duration
}

// Manifest turns the accounts harness's pasted code into a device code.
func (a runnerDeviceAccountsAdapter) Manifest() adapter.Manifest {
	manifest := a.runnerAccountsAdapter.Manifest()
	method := &manifest.Auth.Methods[0]
	method.Kind = adapter.AuthDeviceCode
	method.Login.Args = []string{"login", "--device"}
	method.Login.URLPattern = `https://acme\.example/device\S*`
	method.Login.CodePattern = `[A-Z]{4}-[A-Z]{4}`
	method.Login.ReadyTimeout = 5 * time.Second
	method.Login.Timeout = a.timeout
	if method.Login.Timeout == 0 {
		method.Login.Timeout = time.Minute
	}
	return manifest
}

// deviceLogin starts an account login for a new account named label, or
// for accountID, checks the link and code it shows, approves it as
// approved, and returns how it ended.
func (a *runnerAccounts) deviceLogin(t *testing.T, label, accountID, approved string) auth.LoginSnapshot {
	t.Helper()
	snapshot, err := a.binding.StartAccountLogin(context.Background(), label, accountID)
	if err != nil {
		t.Fatalf("StartAccountLogin(%q) = %v", label, err)
	}
	if !snapshot.Active || snapshot.AwaitingCode || snapshot.URL != "https://acme.example/device" || snapshot.UserCode != "ABCD-EFGH" {
		t.Fatalf("login snapshot = %+v", snapshot)
	}
	if err := os.WriteFile(filepath.Join(a.record, "approved"), []byte(approved), 0o600); err != nil {
		t.Fatal(err)
	}
	return runnerWaitForLogin(t, a.binding).Login
}

// TestRunnerDeviceCodeSavedAccounts checks saved accounts of a device-code
// login through the bridge: each account login runs the login command in a
// private home and shows its link and code; an approved login is
// validated, saved, and made active, a denied one saves nothing and says
// why, a second account login waits while one runs, and with no account
// login pending the command signs the host in, with account logins
// waiting for it.
func TestRunnerDeviceCodeSavedAccounts(t *testing.T) {
	a := runnerNewAccountsOf(t, runnerDeviceAccountsAdapter{}, auth.AccountSet{}, runnerAccountsPolicy())
	t.Setenv("ACME_API_KEY", "key")
	if a.binding.Flow() != auth.FlowDevice {
		t.Fatalf("flow = %q", a.binding.Flow())
	}

	if login := a.deviceLogin(t, "Personal", "", "personal"); !login.Completed || login.Error != "" {
		t.Fatalf("personal login = %+v", login)
	}
	printLink, _ := a.variable("login", "ACME_PRINT_LINK")
	_, keyKept := a.variable("login", "ACME_API_KEY")
	loginHome, _ := a.variable("login", "ACME_HOME")
	if printLink != "1" || keyKept || !strings.HasPrefix(loginHome, os.Getenv("TMPDIR")) {
		t.Fatalf("account login: ACME_PRINT_LINK %q, ACME_API_KEY kept %v, ACME_HOME %q", printLink, keyKept, loginHome)
	}
	snapshot := *a.binding.Snapshot().Accounts
	if len(snapshot.Items) != 1 || snapshot.Items[0].Email != "personal@example.test" || a.active() != snapshot.Items[0].ID ||
		!strings.Contains(a.hostFile(t, "auth.json"), `"token":"personal"`) {
		t.Fatalf("accounts %+v, active %q", snapshot, a.active())
	}
	personal := snapshot.Items[0].ID

	// A second account login waits for the running one.
	if _, err := a.binding.StartAccountLogin(context.Background(), "Work", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.binding.StartAccountLogin(context.Background(), "Other", ""); !errors.Is(err, auth.ErrAccountLoginInProgress) {
		t.Fatalf("a second account login = %v, want ErrAccountLoginInProgress", err)
	}
	if err := os.WriteFile(filepath.Join(a.record, "approved"), []byte("work"), 0o600); err != nil {
		t.Fatal(err)
	}
	if login := runnerWaitForLogin(t, a.binding).Login; !login.Completed {
		t.Fatalf("work login = %+v", login)
	}
	if snapshot := *a.binding.Snapshot().Accounts; len(snapshot.Items) != 2 || snapshot.Items[1].Label != "Work" {
		t.Fatalf("accounts = %+v", snapshot)
	}

	// A denied login saves nothing and says why.
	login := a.deviceLogin(t, "Denied", "", "denied")
	if login.Completed || !strings.Contains(login.Error, "login failed") || !strings.Contains(login.Error, "the code was denied") {
		t.Fatalf("denied login = %+v", login)
	}
	if snapshot := *a.binding.Snapshot().Accounts; len(snapshot.Items) != 2 {
		t.Fatalf("accounts after a denied login = %+v", snapshot)
	}
	// Reconnecting must sign in as the same account.
	if login := a.deviceLogin(t, "", personal, "intruder"); login.Completed || !strings.Contains(login.Error, "not saved") {
		t.Fatalf("reconnect as another account = %+v", login)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(os.Getenv("TMPDIR"), "remote-acme-*")); len(leftovers) != 0 {
		t.Fatalf("private login homes left behind: %v", leftovers)
	}

	// With no account login pending, the command signs the host in.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := a.binding.StartDevice(ctx); err != nil {
		t.Fatal(err)
	}
	// An account login waits for the host's too: it would share its command.
	if _, err := a.binding.StartAccountLogin(context.Background(), "Other", ""); !errors.Is(err, auth.ErrAccountLoginInProgress) {
		t.Fatalf("an account login during the host's = %v, want ErrAccountLoginInProgress", err)
	}
	if err := os.WriteFile(filepath.Join(a.record, "approved"), []byte("host"), 0o600); err != nil {
		t.Fatal(err)
	}
	if login := runnerWaitForLogin(t, a.binding).Login; !login.Completed {
		t.Fatalf("host login = %+v", login)
	}
	hostHome, _ := a.variable("login", "HOME")
	movedHome, moved := a.variable("login", "ACME_HOME")
	if hostHome != a.home || moved || !strings.Contains(a.hostFile(t, "auth.json"), `"token":"host"`) {
		t.Fatalf("host login: HOME %q, ACME_HOME %q, host login %s", hostHome, movedHome, a.hostFile(t, "auth.json"))
	}
	if snapshot := *a.binding.Snapshot().Accounts; len(snapshot.Items) != 2 {
		t.Fatalf("a host login changed the saved accounts: %+v", snapshot)
	}
}

// TestRunnerDeviceCodeAccountLoginEndsWithItsCode checks that an account
// login nobody approves ends when its code expires, freeing the way for
// the next one.
func TestRunnerDeviceCodeAccountLoginEndsWithItsCode(t *testing.T) {
	a := runnerNewAccountsOf(t, runnerDeviceAccountsAdapter{timeout: 500 * time.Millisecond}, auth.AccountSet{}, runnerAccountsPolicy())
	if _, err := a.binding.StartAccountLogin(context.Background(), "Abandoned", ""); err != nil {
		t.Fatal(err)
	}
	if login := runnerWaitForLogin(t, a.binding).Login; login.Completed || login.Error == "" {
		t.Fatalf("abandoned login = %+v", login)
	}
	if login := a.deviceLogin(t, "Next", "", "next"); !login.Completed {
		t.Fatalf("the next login = %+v", login)
	}
	if snapshot := *a.binding.Snapshot().Accounts; len(snapshot.Items) != 1 || snapshot.Items[0].Label != "Next" {
		t.Fatalf("accounts = %+v", snapshot)
	}
}
