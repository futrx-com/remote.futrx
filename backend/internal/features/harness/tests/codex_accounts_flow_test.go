package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// codexFakeCodexLogin prints the device prompt the way the real CLI does and
// then writes a login for ChatGPT account acct-$FAKE_CODEX_ACCOUNT (default
// $FAKE_CODEX_TOKEN) to FAKE_CODEX_TARGET, or to the isolated CODEX_HOME when
// no target is given. FAKE_CODEX_TARGET=none writes nothing.
// FAKE_CODEX_EXTRA_TARGET also gets a login for the same account with the
// access token "external". The CODEX_HOME it was given is recorded in
// FAKE_CODEX_HOME_RECORD.
const codexFakeCodexLogin = `
printf '%s' "$CODEX_HOME" > "$FAKE_CODEX_HOME_RECORD"
printf '\033[94mhttps://auth.openai.com/codex/device\033[0m\n'
printf '\033[94mABCD-12345\033[0m\n'
if [ -n "$FAKE_CODEX_WAIT_FOR" ]; then
  while [ ! -e "$FAKE_CODEX_WAIT_FOR" ]; do sleep 0.02; done
fi
target="${FAKE_CODEX_TARGET:-$CODEX_HOME/auth.json}"
if [ "$target" != "none" ]; then
  mkdir -p "$(dirname "$target")"
  printf '{"auth_mode":"chatgpt","tokens":{"account_id":"acct-%s","access_token":"%s"}}' \
    "${FAKE_CODEX_ACCOUNT:-$FAKE_CODEX_TOKEN}" "$FAKE_CODEX_TOKEN" > "$target"
fi
if [ -n "$FAKE_CODEX_EXTRA_TARGET" ]; then
  mkdir -p "$(dirname "$FAKE_CODEX_EXTRA_TARGET")"
  printf '{"auth_mode":"chatgpt","tokens":{"account_id":"acct-%s","access_token":"external"}}' \
    "${FAKE_CODEX_ACCOUNT:-$FAKE_CODEX_TOKEN}" > "$FAKE_CODEX_EXTRA_TARGET"
fi
if [ -n "$FAKE_CODEX_MESSAGE" ]; then
  printf '%s\n' "$FAKE_CODEX_MESSAGE"
fi
exit "${FAKE_CODEX_EXIT:-0}"
`

type codexLoginHarness struct {
	provider     *codex.Provider
	binding      auth.Binding
	store        *codexMemoryAccountStore
	activePath   string
	homeRecord   string
	validatedLog string
}

// codexNewCodexLoginHarness installs a fake codex first on PATH, points the
// host credential at a temporary CODEX_HOME, and builds Codex with saved
// accounts. The fake app server validates credentials by reading the account
// back, so each account gets a distinct email; a login whose access token is
// "rejected" fails validation.
func codexNewCodexLoginHarness(t *testing.T) *codexLoginHarness {
	t.Helper()
	codexInstallFakeCodex(t, codexFakeCodexLogin)
	t.Setenv("HOME", filepath.Join(t.TempDir(), "host-home"))
	canonicalHome := filepath.Join(t.TempDir(), ".codex")
	t.Setenv("CODEX_HOME", canonicalHome)
	homeRecord := filepath.Join(t.TempDir(), "codex-home")
	t.Setenv("FAKE_CODEX_HOME_RECORD", homeRecord)
	validatedLog := filepath.Join(t.TempDir(), "validated")
	t.Setenv("FAKE_CODEX_VALIDATED", validatedLog)

	store := &codexMemoryAccountStore{}
	runtime := codexBuildRuntime(t, codexRuntimeOptions{store: store})
	return &codexLoginHarness{
		provider:     runtime.provider,
		binding:      runtime.binding,
		store:        store,
		activePath:   filepath.Join(canonicalHome, "auth.json"),
		homeRecord:   homeRecord,
		validatedLog: validatedLog,
	}
}

// login runs one account login to completion and returns its final state and
// the isolated directory it used.
func (h *codexLoginHarness) login(t *testing.T, token, label, accountID string) (auth.LoginSnapshot, string) {
	t.Helper()
	t.Setenv("FAKE_CODEX_TOKEN", token)
	if err := os.Remove(h.homeRecord); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	snapshot, err := h.binding.StartAccountLogin(context.Background(), label, accountID)
	if err != nil {
		t.Fatalf("start account login: %v", err)
	}
	if snapshot.URL != "https://auth.openai.com/codex/device" || snapshot.UserCode != "ABCD-12345" {
		t.Fatalf("login snapshot = %#v", snapshot)
	}
	state := codexWaitForCodexLogin(t, h.binding)
	home, err := os.ReadFile(h.homeRecord)
	if err != nil {
		t.Fatal(err)
	}
	return state, filepath.Dir(string(home))
}

// codexWaitForCodexLogin waits for the binding's login to finish and returns
// its final state.
func codexWaitForCodexLogin(t *testing.T, binding auth.Binding) auth.LoginSnapshot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for binding.Snapshot().Login.Active {
		if time.Now().After(deadline) {
			t.Fatal("Codex login did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return binding.Snapshot().Login
}

func (h *codexLoginHarness) activeCredential(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(h.activePath)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (h *codexLoginHarness) account(t *testing.T, label string) auth.AccountRecord {
	t.Helper()
	saved := h.store.saved()
	for _, record := range saved.Accounts {
		if record.Label == label {
			return record
		}
	}
	t.Fatalf("account %q not saved: %#v", label, saved)
	return auth.AccountRecord{}
}

// validated returns every login the fake app server was asked to validate,
// in order.
func (h *codexLoginHarness) validated(t *testing.T) []string {
	t.Helper()
	return codexReadLines(t, h.validatedLog)
}

func TestCodexAccountLoginWorkflowAddsAndSwitchesAccounts(t *testing.T) {
	h := codexNewCodexLoginHarness(t)

	state, personalRoot := h.login(t, "personal", "Personal", "")
	if !state.Completed || state.Error != "" {
		t.Fatalf("personal login = %#v", state)
	}
	state, companyRoot := h.login(t, "company", "Company", "")
	if !state.Completed || state.Error != "" {
		t.Fatalf("company login = %#v", state)
	}

	personal, company := h.account(t, "Personal"), h.account(t, "Company")
	saved := h.store.saved()
	if len(saved.Accounts) != 2 || personal.ID == company.ID {
		t.Fatalf("saved accounts = %#v", saved)
	}
	if saved.ActiveAccountID != company.ID {
		t.Fatalf("active account = %q, want the newest login %q", saved.ActiveAccountID, company.ID)
	}
	if personal.Email != "personal@example.test" || company.Email != "company@example.test" || company.PlanType != "plus" {
		t.Fatalf("account metadata = %#v / %#v", personal, company)
	}
	if !strings.Contains(string(personal.Credential), `"acct-personal"`) || !strings.Contains(string(company.Credential), `"acct-company"`) {
		t.Fatalf("saved credentials = %s / %s", personal.Credential, company.Credential)
	}
	if active := h.activeCredential(t); active != string(company.Credential) {
		t.Fatalf("host credential = %s, want the company credential", active)
	}
	for _, root := range []string{personalRoot, companyRoot} {
		codexRequireRemoved(t, root)
	}

	snapshot := h.binding.Snapshot().Accounts
	if snapshot == nil || len(snapshot.Items) != 2 || snapshot.ActiveAccountID != company.ID {
		t.Fatalf("accounts snapshot = %#v", snapshot)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "tokens") || strings.Contains(string(encoded), "credential") {
		t.Fatalf("accounts snapshot leaked a credential: %s", encoded)
	}

	if err := h.binding.ActivateAccount(context.Background(), personal.ID); err != nil {
		t.Fatal(err)
	}
	if active := h.store.saved().ActiveAccountID; active != personal.ID {
		t.Fatalf("active account after switch = %q", active)
	}
	if active := h.activeCredential(t); active != string(personal.Credential) {
		t.Fatalf("host credential after switch = %s", active)
	}
}

func TestCodexAccountLoginReconnectUpdatesTheSameAccount(t *testing.T) {
	h := codexNewCodexLoginHarness(t)
	if state, _ := h.login(t, "first", "Personal", ""); !state.Completed {
		t.Fatalf("first login = %#v", state)
	}
	original := h.account(t, "Personal")

	// Signing in again to the same ChatGPT account issues new tokens.
	t.Setenv("FAKE_CODEX_ACCOUNT", "first")
	state, _ := h.login(t, "second", "", original.ID)
	if !state.Completed || state.Error != "" {
		t.Fatalf("reconnect = %#v", state)
	}
	if saved := h.store.saved(); len(saved.Accounts) != 1 {
		t.Fatalf("reconnect created another account: %#v", saved)
	}
	updated := h.account(t, "Personal")
	if updated.ID != original.ID || !strings.Contains(string(updated.Credential), `"second"`) {
		t.Fatalf("reconnected account = %#v", updated)
	}
	if active := h.activeCredential(t); active != string(updated.Credential) {
		t.Fatalf("host credential = %s", active)
	}
}

func TestCodexAccountLoginWithoutCredentialExplainsWhereItLooked(t *testing.T) {
	h := codexNewCodexLoginHarness(t)
	if state, _ := h.login(t, "personal", "Personal", ""); !state.Completed {
		t.Fatalf("setup login = %#v", state)
	}
	before := h.activeCredential(t)
	saved := h.store.saved()

	t.Setenv("FAKE_CODEX_TARGET", "none")
	t.Setenv("FAKE_CODEX_MESSAGE", "Error: device code expired before it was authorized")
	state, root := h.login(t, "company", "Company", "")
	if state.Completed {
		t.Fatalf("login without credentials completed: %#v", state)
	}
	for _, want := range []string{
		"Codex login completed without writing credentials",
		filepath.Join(root, ".codex", "auth.json"),
		h.activePath,
		"codex output:",
		"Error: device code expired before it was authorized",
	} {
		if !strings.Contains(state.Error, want) {
			t.Errorf("error %q does not mention %q", state.Error, want)
		}
	}
	if strings.Contains(state.Error, "\x1b") {
		t.Errorf("error kept terminal escape sequences: %q", state.Error)
	}
	codexRequireRemoved(t, root)
	if after := h.store.saved(); len(after.Accounts) != len(saved.Accounts) || after.ActiveAccountID != saved.ActiveAccountID {
		t.Fatalf("failed login changed saved accounts: %#v", after)
	}
	if after := h.activeCredential(t); after != before {
		t.Fatalf("failed login changed the host credential: %s", after)
	}

	// The failed attempt must not block the next one.
	t.Setenv("FAKE_CODEX_TARGET", "")
	t.Setenv("FAKE_CODEX_MESSAGE", "")
	if state, _ := h.login(t, "company", "Company", ""); !state.Completed || state.Error != "" {
		t.Fatalf("retry after failure = %#v", state)
	}
}

func TestCodexAccountLoginCommandFailureSavesNothing(t *testing.T) {
	h := codexNewCodexLoginHarness(t)
	t.Setenv("FAKE_CODEX_TARGET", "none")
	t.Setenv("FAKE_CODEX_EXIT", "1")
	t.Setenv("FAKE_CODEX_MESSAGE", "Error logging in: access denied")

	state, _ := h.login(t, "company", "Company", "")
	if state.Completed || !strings.HasPrefix(state.Error, "codex login failed: exit status 1") ||
		!strings.Contains(state.Error, "access denied") {
		t.Fatalf("login state = %#v", state)
	}
	if saved := h.store.saved(); len(saved.Accounts) != 0 || len(h.validated(t)) != 0 {
		t.Fatalf("failed command saved or validated an account: %#v", saved)
	}
	if _, err := os.Stat(h.activePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed command wrote a host credential: %v", err)
	}
}

// A Codex build that pins CODEX_HOME (for example a Snap) writes the host
// credential instead of the isolated one. The login must still be captured,
// and the previously active account must stay intact in the vault.
func TestCodexAccountLoginCapturesCodexThatIgnoresIsolatedHome(t *testing.T) {
	h := codexNewCodexLoginHarness(t)
	if state, _ := h.login(t, "personal", "Personal", ""); !state.Completed {
		t.Fatalf("setup login = %#v", state)
	}
	personal := h.account(t, "Personal")

	t.Setenv("FAKE_CODEX_TARGET", h.activePath)
	state, _ := h.login(t, "company", "Company", "")
	if !state.Completed || state.Error != "" {
		t.Fatalf("login state = %#v", state)
	}
	company := h.account(t, "Company")
	if saved := h.store.saved(); saved.ActiveAccountID != company.ID || !strings.Contains(string(company.Credential), `"acct-company"`) {
		t.Fatalf("saved accounts = %#v", saved)
	}
	if kept := h.account(t, "Personal"); string(kept.Credential) != string(personal.Credential) {
		t.Fatalf("personal credential changed to %s", kept.Credential)
	}
	if active := h.activeCredential(t); active != string(company.Credential) {
		t.Fatalf("host credential = %s", active)
	}
}

func TestCodexRejectedLoginRestoresHostCredentialWrittenByCodex(t *testing.T) {
	h := codexNewCodexLoginHarness(t)
	if state, _ := h.login(t, "personal", "Personal", ""); !state.Completed {
		t.Fatalf("setup login = %#v", state)
	}
	before := h.activeCredential(t)

	t.Setenv("FAKE_CODEX_TARGET", h.activePath)
	state, _ := h.login(t, "rejected", "Company", "")
	if state.Completed || state.Error != "Codex did not recognize a ChatGPT account" {
		t.Fatalf("login state = %#v", state)
	}
	if after := h.activeCredential(t); after != before {
		t.Fatalf("host credential = %s, want the previous %s", after, before)
	}
	if saved := h.store.saved(); len(saved.Accounts) != 1 {
		t.Fatalf("rejected login saved an account: %#v", saved)
	}
}

// While an account login may still write the host login, a chat on the host
// login and a second login wait; once it finishes, chats run again.
func TestCodexAccountLoginHoldsRunsAndOtherLoginsUntilItFinishes(t *testing.T) {
	h := codexNewCodexLoginHarness(t)
	release := filepath.Join(t.TempDir(), "release")
	t.Setenv("FAKE_CODEX_WAIT_FOR", release)
	t.Setenv("FAKE_CODEX_TOKEN", "company")
	chat := service.RunRequest{ConversationID: "chat-1", Cwd: t.TempDir(), Prompt: "hello"}

	if _, err := h.binding.StartAccountLogin(context.Background(), "Company", ""); err != nil {
		t.Fatal(err)
	}
	if err := h.provider.Run(context.Background(), chat, nil); !errors.Is(err, auth.ErrAccountLoginInProgress) {
		t.Fatalf("run during an account login error = %v", err)
	}
	if _, err := h.binding.StartAccountLogin(context.Background(), "Other", ""); err == nil {
		t.Fatal("a second account login started while one was in progress")
	}

	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if state := codexWaitForCodexLogin(t, h.binding); !state.Completed || state.Error != "" {
		t.Fatalf("login state = %#v", state)
	}
	if err := h.provider.Run(context.Background(), chat, nil); err != nil {
		t.Fatalf("run after login: %v", err)
	}
}

func TestCodexAccountLoginRejectsInvalidRequestsBeforeStartingCodex(t *testing.T) {
	h := codexNewCodexLoginHarness(t)
	if state, _ := h.login(t, "personal", "Personal", ""); !state.Completed {
		t.Fatalf("setup login = %#v", state)
	}
	personal := h.account(t, "Personal")
	cases := []struct {
		name, label, accountID string
		want                   error
	}{
		{"blank label", "  ", "", auth.ErrAccountLabelRequired},
		{"duplicate label", "personal", "", auth.ErrAccountLabelConflict},
		{"unknown account", "Other", "missing", auth.ErrAccountNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := h.binding.StartAccountLogin(context.Background(), tc.label, tc.accountID); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if h.binding.Snapshot().Login.Active {
				t.Fatal("a rejected request left a login running")
			}
			// A pending account login would hold every account change.
			if err := h.binding.ActivateAccount(context.Background(), personal.ID); err != nil {
				t.Fatalf("a rejected request left an account login pending: %v", err)
			}
		})
	}
}

func TestCodexSnapCommandNameFollowsSymlinksIntoSnapBin(t *testing.T) {
	root := t.TempDir()
	// Detection only follows the links to snapd's command folder, so the
	// Snap command itself need not exist.
	snapCommand := "/snap/bin/codex"
	for _, dir := range []string{filepath.Join(root, "usr", "local", "bin"), filepath.Join(root, "opt")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	absoluteLink := filepath.Join(root, "usr", "local", "bin", "codex")
	if err := os.Symlink(snapCommand, absoluteLink); err != nil {
		t.Fatal(err)
	}
	relativeLink := filepath.Join(root, "opt", "codex")
	if err := os.Symlink("../usr/local/bin/codex", relativeLink); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(root, "opt", "plain-codex")
	if err := os.WriteFile(plain, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	loopA, loopB := filepath.Join(root, "opt", "loop-a"), filepath.Join(root, "opt", "loop-b")
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Fatal(err)
	}

	for _, binary := range []string{snapCommand, absoluteLink, relativeLink} {
		path, ok := codex.SnapCredentialPath(binary, "/home/person")
		if !ok || path != "/home/person/snap/codex/current/auth.json" {
			t.Errorf("SnapCredentialPath(%s) = %q, %v", binary, path, ok)
		}
	}
	for _, binary := range []string{plain, loopA, filepath.Join(root, "missing")} {
		if path, ok := codex.SnapCredentialPath(binary, "/home/person"); ok {
			t.Errorf("SnapCredentialPath(%s) = %q, want no Snap", binary, path)
		}
	}
}
