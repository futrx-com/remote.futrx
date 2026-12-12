package tests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// Saving the host login validates it through the app server's account/read,
// which refreshes the login and reports its plan.
func TestCodexReadCodexAccountRefreshesAndReturnsPlanMetadata(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	codexInstallFakeCodex(t, "exit 2")
	requests := filepath.Join(t.TempDir(), "requests")
	t.Setenv("FAKE_CODEX_REQUESTS", requests)
	t.Setenv("FAKE_CODEX_EMAIL", "person@example.test")
	t.Setenv("FAKE_CODEX_PLAN", "pro")
	codexWriteCodexHostCredential(t, filepath.Join(home, "auth.json"), codexTestCredential("person", "token"))
	runtime := codexBuildRuntime(t, codexRuntimeOptions{store: &codexMemoryAccountStore{}})

	if err := runtime.binding.ImportCurrentAccount(context.Background(), "Person"); err != nil {
		t.Fatal(err)
	}
	accounts := runtime.binding.Snapshot().Accounts
	if accounts == nil || len(accounts.Items) != 1 ||
		accounts.Items[0].Email != "person@example.test" || accounts.Items[0].PlanType != "pro" {
		t.Fatalf("account = %#v", accounts)
	}
	sent, err := os.ReadFile(requests)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sent), `"method":"account/read"`) || !strings.Contains(string(sent), `"refreshToken":true`) {
		t.Fatalf("requests = %s", sent)
	}
}

func TestCodexAccountIdentityReadsTheChatGPTAccount(t *testing.T) {
	claims := `{"email":" Person@Example.TEST ","email_verified":true,"sub":"auth0|person",` +
		`"https://api.openai.com/auth":{"chatgpt_account_id":"acct-claim","chatgpt_plan_type":"plus",` +
		`"chatgpt_user_id":"user-chatgpt","user_id":"user-legacy"}}`
	legacyClaims := `{"email":"person@example.test","https://api.openai.com/auth":{"chatgpt_account_id":"acct-claim","user_id":"user-legacy"}}`
	emailClaims := `{"email":" Person@Example.TEST ","https://api.openai.com/auth":{"chatgpt_account_id":"acct-claim"}}`
	idToken := func(claims string) string {
		return "eyJhbGciOiJSUzI1NiJ9." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".signature"
	}
	padded := "eyJhbGciOiJSUzI1NiJ9." + base64.URLEncoding.EncodeToString([]byte(claims)) + ".signature"
	if !strings.Contains(padded, "=.") {
		t.Fatal("the padded token fixture must end its payload with padding")
	}
	// auth builds a Codex auth.json with the fields the real CLI writes.
	cliAuth := func(tokens string) json.RawMessage {
		return json.RawMessage(`{"auth_mode":"chatgpt","OPENAI_API_KEY":null,"tokens":` + tokens + `,"last_refresh":"2026-09-01T00:00:00Z"}`)
	}
	// The email can change, so it names the person only without a user ID.
	fromClaims := auth.AccountIdentity{"account": "acct-claim", "user": "user-chatgpt"}

	cases := []struct {
		name       string
		credential json.RawMessage
		want       auth.AccountIdentity
	}{
		{"id token claims", cliAuth(`{"id_token":"` + idToken(claims) + `","access_token":"a","refresh_token":"r"}`), fromClaims},
		{"account_id before the claim", cliAuth(`{"id_token":"` + idToken(claims) + `","account_id":"acct-token"}`),
			auth.AccountIdentity{"account": "acct-token", "user": "user-chatgpt"}},
		{"legacy user_id claim", cliAuth(`{"id_token":"` + idToken(legacyClaims) + `"}`),
			auth.AccountIdentity{"account": "acct-claim", "user": "user-legacy"}},
		{"padded payload", cliAuth(`{"id_token":"` + padded + `"}`), fromClaims},
		{"email without a user ID", cliAuth(`{"id_token":"` + idToken(emailClaims) + `"}`),
			auth.AccountIdentity{"account": "acct-claim", "email": "person@example.test"}},
		{"malformed id token keeps account_id", cliAuth(`{"id_token":"not-a-jwt","account_id":"acct-token"}`),
			auth.AccountIdentity{"account": "acct-token"}},
		{"undecodable id token", cliAuth(`{"id_token":"e30.%%%.signature"}`), nil},
		{"id token that is not JSON", cliAuth(`{"id_token":"` + idToken("not json") + `"}`), nil},
		{"no tokens", cliAuth(`null`), nil},
		{"API key", json.RawMessage(`{"auth_mode":"apikey","OPENAI_API_KEY":"sk-test"}`), nil},
		{"API key with stale tokens", json.RawMessage(`{"auth_mode":"apikey","tokens":{"account_id":"acct-token"}}`), nil},
		{"not JSON", json.RawMessage(`not json`), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := codex.AccountIdentity(tc.credential)
			if !maps.Equal(got, tc.want) {
				t.Fatalf("identity = %#v, want %#v", got, tc.want)
			}
			if got.Known() != (len(tc.want) > 0) {
				t.Fatalf("Known() = %v for %#v", got.Known(), got)
			}
		})
	}
}

func TestCodexNewAuthReconcilesHostLoginWithActiveAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	hostPath := filepath.Join(home, "auth.json")
	saved := codexTestCredential("personal", "saved")
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "personal",
		Accounts:        []auth.AccountRecord{{ID: "personal", Label: "Personal", Credential: saved}},
	}}

	// The CLI may have refreshed the active account's login since it was
	// saved, so a login for the same account stays.
	refreshed := codexTestCredential("personal", "refreshed")
	codexWriteCodexHostCredential(t, hostPath, refreshed)
	codexNewTestAuth(t, store)
	codexRequireCodexHostCredential(t, hostPath, refreshed)

	codexWriteCodexHostCredential(t, hostPath, codexTestCredential("other", "other"))
	codexNewTestAuth(t, store)
	codexRequireCodexHostCredential(t, hostPath, saved)

	if err := os.Remove(hostPath); err != nil {
		t.Fatal(err)
	}
	codexNewTestAuth(t, store)
	codexRequireCodexHostCredential(t, hostPath, saved)
}

func TestCodexActivateAccountValidatesBeforeReplacingCurrentCredential(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	hostPath := filepath.Join(home, "auth.json")
	oldCredential := codexTestCredential("old", "old")
	newCredential := codexTestCredential("new", "new")
	codexWriteCodexHostCredential(t, hostPath, oldCredential)
	codexInstallFakeCodex(t, "exit 2")
	t.Setenv("FAKE_CODEX_PLAN", "pro")
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "old",
		Accounts: []auth.AccountRecord{
			{ID: "old", Label: "Old", Credential: oldCredential},
			{ID: "new", Label: "New", Credential: newCredential},
		},
	}}
	runtime := codexBuildRuntime(t, codexRuntimeOptions{store: store})
	if err := runtime.binding.ActivateAccount(context.Background(), "new"); err != nil {
		t.Fatal(err)
	}
	codexRequireCodexHostCredential(t, hostPath, newCredential)
	snapshot := runtime.binding.Snapshot().Accounts
	if snapshot == nil || snapshot.ActiveAccountID != "new" || !snapshot.Items[1].Active || snapshot.Items[1].PlanType != "pro" {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "access_token") {
		t.Fatalf("credential leaked through account snapshot: %s", encoded)
	}
}

// A chat on the host login holds it, so switching accounts waits for the run;
// a switch whose validation fails keeps the current login. Only a chat on the
// host login, which runs while no saved account is active, holds it.
func TestCodexActivateAccountFailureAndRunLeasePreserveCurrentCredential(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	hostPath := filepath.Join(home, "auth.json")
	oldCredential := codexTestCredential("old", "old")
	codexWriteCodexHostCredential(t, hostPath, oldCredential)
	codexInstallFakeCodex(t, "exit 2")
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{
		Accounts: []auth.AccountRecord{
			{ID: "old", Label: "Old", Credential: oldCredential},
			{ID: "new", Label: "New", Credential: codexTestCredential("new", "new")},
		},
	}}
	runtime := codexBuildRuntime(t, codexRuntimeOptions{store: store})
	release := codexHoldHostRun(t, runtime.provider)
	if err := runtime.binding.ActivateAccount(context.Background(), "new"); !errors.Is(err, auth.ErrAccountInUse) {
		release()
		t.Fatalf("activate during run error = %v", err)
	}
	release()
	t.Setenv("FAKE_CODEX_VALIDATE_ERROR", "expired credential")
	if err := runtime.binding.ActivateAccount(context.Background(), "new"); err == nil || err.Error() != "validate Codex account: expired credential" {
		t.Fatalf("invalid activation error = %v", err)
	}
	codexRequireCodexHostCredential(t, hostPath, oldCredential)
	if active := runtime.binding.Snapshot().Accounts.ActiveAccountID; active != "" {
		t.Fatalf("failed switch changed the active account to %q", active)
	}
}

func TestCodexImportCurrentAccountLabelsAreBoundedAndUnique(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	codexInstallFakeCodex(t, "exit 2")
	store := &codexMemoryAccountStore{}
	runtime := codexBuildRuntime(t, codexRuntimeOptions{store: store})
	if err := runtime.binding.ImportCurrentAccount(context.Background(), "Personal"); err == nil || err.Error() != "Codex is not signed in" {
		t.Fatalf("import while signed out error = %v", err)
	}

	codexWriteCodexHostCredential(t, filepath.Join(home, "auth.json"), codexTestCredential("personal", "token"))
	if err := runtime.binding.ImportCurrentAccount(context.Background(), "  Personal  "); err != nil {
		t.Fatal(err)
	}
	for label, want := range map[string]error{
		"personal":              auth.ErrAccountLabelConflict,
		strings.Repeat("x", 65): auth.ErrAccountLabelInvalid,
		"   ":                   auth.ErrAccountLabelRequired,
	} {
		if err := runtime.binding.ImportCurrentAccount(context.Background(), label); !errors.Is(err, want) {
			t.Errorf("import %q error = %v, want %v", label, err, want)
		}
	}
	snapshot := runtime.binding.Snapshot().Accounts
	if snapshot == nil || len(snapshot.Items) != 1 || snapshot.Items[0].Label != "Personal" || !snapshot.Items[0].Active {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "access_token") {
		t.Fatalf("credential leaked through account snapshot: %s", encoded)
	}
}

// codexTestCredential returns a ChatGPT auth.json for the ChatGPT account
// acct-<account>; token tells refreshed copies of one login apart.
func codexTestCredential(account, token string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"auth_mode":"chatgpt","tokens":{"account_id":"acct-%s","access_token":%q}}`, account, token))
}

// codexNewTestAuth builds Codex, with its sign-in, for the host
// codexTestHost reads, with saved accounts kept in store.
func codexNewTestAuth(t *testing.T, store auth.AccountStore) auth.Binding {
	t.Helper()
	return codexBuildRuntime(t, codexRuntimeOptions{store: store}).binding
}

// codexHoldHostRun starts a chat on the host login whose turn waits until the
// returned release is called, and returns once the turn has started. Release
// fails the test when the chat failed.
func codexHoldHostRun(t *testing.T, provider service.Provider) (release func()) {
	t.Helper()
	dir := t.TempDir()
	started, released := filepath.Join(dir, "started"), filepath.Join(dir, "released")
	t.Setenv("FAKE_CODEX_TURN_STARTED", started)
	t.Setenv("FAKE_CODEX_TURN_RELEASE", released)
	done := make(chan error, 1)
	go func() {
		done <- provider.Run(context.Background(), service.RunRequest{
			ConversationID: "held-chat", Cwd: dir, Prompt: "hello",
		}, nil)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("held chat ended before its turn started: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("held chat did not start its turn")
		}
		time.Sleep(10 * time.Millisecond)
	}
	var once sync.Once
	return func() {
		t.Helper()
		once.Do(func() {
			if err := os.WriteFile(released, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatalf("held chat: %v", err)
			}
			t.Setenv("FAKE_CODEX_TURN_STARTED", "")
			t.Setenv("FAKE_CODEX_TURN_RELEASE", "")
		})
	}
}

// codexInterruptedLauncher stands in for a login command that overwrites the
// host login and then fails to start, so the account login is aborted. It
// records the CODEX_HOME the login pointed the command at.
type codexInterruptedLauncher struct {
	hostPath string
	written  json.RawMessage
	home     string
}

func (l *codexInterruptedLauncher) Installed(string) bool { return true }

func (l *codexInterruptedLauncher) StartTerminal(context.Context, auth.Command) (auth.Terminal, error) {
	return nil, errors.New("no terminal")
}

func (l *codexInterruptedLauncher) Start(_ context.Context, command auth.Command, _ io.Writer) (auth.Process, error) {
	if command.Env != nil {
		for _, entry := range command.Env(nil) {
			if home, ok := strings.CutPrefix(entry, "CODEX_HOME="); ok {
				l.home = home
			}
		}
	}
	if err := os.WriteFile(l.hostPath, l.written, 0o600); err != nil {
		return nil, err
	}
	return nil, errors.New("codex login could not start")
}

func codexWriteCodexHostCredential(t *testing.T, path string, credential json.RawMessage) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, credential, 0o600); err != nil {
		t.Fatal(err)
	}
}

func codexRequireCodexHostCredential(t *testing.T, path string, want json.RawMessage) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("credential at %s = %s, want %s", path, got, want)
	}
}

func codexRequireRemoved(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s was left behind: %v", path, err)
	}
}

// codexMemoryAccountStore is safe for the login goroutine that saves a
// finished account login while a test reads the saved set.
type codexMemoryAccountStore struct {
	mu       sync.Mutex
	accounts auth.AccountSet
}

func (s *codexMemoryAccountStore) HarnessAccounts(context.Context, service.ProviderID) (auth.AccountSet, error) {
	return s.saved(), nil
}

func (s *codexMemoryAccountStore) SaveHarnessAccounts(_ context.Context, _ service.ProviderID, accounts auth.AccountSet) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts = accounts.Clone()
	return nil
}

func (s *codexMemoryAccountStore) saved() auth.AccountSet {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.accounts.Clone()
}
