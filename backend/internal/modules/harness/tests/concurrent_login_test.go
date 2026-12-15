package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/kimi"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

// concurrentKeeper is a saved login that can also be used without renewal.
type concurrentKeeper interface {
	adapter.AccountKeeper
	adapter.ConcurrentLogin
}

// concurrentCodexLogin puts expiry only on the access token.
func concurrentCodexLogin(expiry time.Time) []byte {
	token := kimiAccountsToken(map[string]any{"exp": expiry.Unix()})
	return fmt.Appendf(nil, `{"auth_mode":"chatgpt","tokens":{"account_id":"acct-one","id_token":"identity","access_token":%q,"refresh_token":"single-use"}}`, token)
}

func TestConcurrentLoginFiles(t *testing.T) {
	now := time.Now()
	expires := now.Add(time.Hour)
	kimiFile := fmt.Appendf(nil, `{"access_token":"shared","refresh_token":"single-use","expires_at":%d,"expires_in":7200}`, expires.Unix())
	for _, tc := range []struct {
		name   string
		keeper concurrentKeeper
		files  map[string][]byte
		target string
		want   string
	}{
		{"Claude", claude.Adapter{}, map[string][]byte{
			".credentials.json": fmt.Appendf(nil, `{"claudeAiOauth":{"accessToken":"shared","refreshToken":"single-use","expiresAt":%d,"scopes":["user:inference"]},"organizationUuid":"org"}`, expires.UnixMilli()),
			".claude.json":      []byte(`{"oauthAccount":{"emailAddress":"demo@example.test"}}`),
		}, ".credentials.json", "shared"},
		{"Codex", codex.Adapter{}, map[string][]byte{"auth.json": concurrentCodexLogin(expires)}, "auth.json", kimiAccountsToken(map[string]any{"exp": expires.Unix()})},
		{"Kimi", kimi.Adapter{}, map[string][]byte{
			kimiAccountsFile: kimiFile, "credentials/second.json": kimiFile, "credentials/other": []byte("single-use"),
		}, kimiAccountsFile, "shared"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			full, err := tc.keeper.ReadLogin("subscription", tc.files)
			if err != nil {
				t.Fatal(err)
			}
			original := bytes.Clone(full)
			login, ok := tc.keeper.AccessOnly(full, now.Add(5*time.Minute))
			if !ok || !bytes.Equal(original, full) {
				t.Fatal("could not make an independent access-only login")
			}
			// A reused chat home may still have a complete login from an older turn.
			files, err := tc.keeper.WriteLogin("subscription", tc.files, login)
			if err != nil || !bytes.Contains(files[tc.target], []byte(tc.want)) {
				t.Fatalf("access token missing: %v", err)
			}
			for name, data := range files {
				if bytes.Contains(data, []byte("single-use")) {
					t.Fatalf("retained a refresh token in %s", name)
				}
			}
			if data, ok := tc.keeper.AccessOnly(full, expires); ok || len(data) != 0 {
				t.Fatal("accepted a token at the expiry boundary")
			}
			for _, bad := range []json.RawMessage{nil, []byte("invalid"), []byte("{}")} {
				if data, ok := tc.keeper.AccessOnly(bad, now); ok || len(data) != 0 {
					t.Fatal("accepted an invalid login")
				}
			}
		})
	}
}

// TestConcurrentLoginReservation holds twelve chats open across a renewal.
// A reader can outlive the original owner without preventing a new owner.
func TestConcurrentLoginReservation(t *testing.T) {
	h := authNewAccountFakes(authTwoAccounts(), authTestCredential("w", "t1"))
	h.authorizer = authScopedAccountUse{}
	h.open(t, func(c *auth.AccountConfig) {
		c.ExclusiveRotation = true
		c.AccessOnly = func(raw json.RawMessage, _ time.Time) (json.RawMessage, bool) {
			return authTestCredential("w", "access"), true
		}
	})
	ctx, cancel := context.WithTimeout(rbac.ContextWithActor(t.Context(), rbac.UserActor("work@example.com")), 3*time.Second)
	defer cancel()
	type result struct {
		run     auth.RunCredential
		release func()
		err     error
		home    string
	}
	const count = 12
	ready := make(chan result, count)
	for n := range count {
		go func() {
			home := fmt.Sprint(n)
			run, release, err := h.service.AcquireRunInHome(ctx, "", home)
			ready <- result{run, release, err, home}
		}()
	}
	var owner, reader result
	owners := 0
	for range count {
		res := <-ready
		if res.err != nil {
			t.Fatal(res.err)
		}
		defer res.release()
		if res.run.AccessOnly {
			reader = res
			if !bytes.Equal(reader.run.Credential, authTestCredential("w", "access")) {
				t.Fatal("reader was given a full login")
			}
		} else {
			owner = res
			owners++
		}
	}
	if owners != 1 {
		t.Fatalf("got %d renewal owners", owners)
	}
	denied := rbac.ContextWithActor(ctx, rbac.UserActor("home@example.com"))
	if _, _, err := h.service.AcquireRunInHome(denied, "work", "denied"); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("permission check: %v", err)
	}
	if h.service.WithIdleIsolatedAccount("work", func() {}) {
		t.Fatal("probe used a busy account")
	}
	for _, home := range []string{owner.home, reader.home, ""} {
		wait, stop := context.WithTimeout(ctx, 20*time.Millisecond)
		_, _, err := h.service.AcquireRunInHome(wait, "work", home)
		stop()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("conflicting home %q: %v", home, err)
		}
	}
	next := authTestCredential("w", "t2")
	if err := h.service.CaptureRunCredential(ctx, owner.run, next); err != nil {
		t.Fatal(err)
	}
	owner.release()
	owner.release()
	if h.service.WithIdleIsolatedAccount("work", func() {}) {
		t.Fatal("probe overlapped an access-only run")
	}
	if err := h.service.CaptureRunCredential(ctx, reader.run, authTestCredential("w", "stale")); err != nil {
		t.Fatal(err)
	}
	current, finish, err := h.service.AcquireRunInHome(ctx, "work", owner.home)
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	if current.AccessOnly || !bytes.Equal(current.Credential, next) {
		t.Fatal("next owner did not receive the renewed login")
	}
	h.requireHost(t, next)
}

func TestConcurrentLoginExpiry(t *testing.T) {
	login := concurrentCodexLogin(time.Now().Add(4 * time.Minute))
	set := authTwoAccounts()
	set.Accounts[0].Credential = login
	h := authNewAccountHarness(t, set, login, func(c *auth.AccountConfig) {
		c.ExclusiveRotation = true
		c.AccessOnly = codex.Adapter{}.AccessOnly
	})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, release, err := h.service.AcquireRunInHome(ctx, "work", "first")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, _, err = h.service.AcquireRunInHome(ctx, "work", "next"); !errors.Is(err, auth.ErrRenewalRequired) {
		t.Fatalf("expected renewal error, got %v", err)
	}
	release()
	if !h.service.WithIdleIsolatedAccount("work", func() {}) {
		t.Fatal("rejected login leaked a reservation")
	}
}

// TestConcurrentLoginCodexRunner reaches turn/start in another home while
// the first CLI is still blocked, including when a fork must wait.
func TestConcurrentLoginCodexRunner(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	codexInstallFakeCodex(t, "exit 2")
	full := concurrentCodexLogin(time.Now().Add(time.Hour))
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{{ID: "one", Label: "One", Credential: full}}}}
	provider := codexBuildRuntime(t, codexRuntimeOptions{store: store}).provider
	release := codexHoldHostRun(t, provider)
	defer release()
	t.Setenv("FAKE_CODEX_TURN_RELEASE", "")
	marker := filepath.Join(t.TempDir(), "second")
	t.Setenv("FAKE_CODEX_TURN_STARTED", marker)
	req := service.RunRequest{ConversationID: "other-chat", NativeConversationID: "held-chat", AccountID: "one", Cwd: t.TempDir(), Prompt: "hello"}
	wait, stop := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer stop()
	if err := provider.Run(wait, req, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("native fork used the first home: %v", err)
	}
	req.NativeConversationID = ""
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := provider.Run(ctx, req, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("second CLI did not start a turn")
	}
	for _, chat := range []string{"held-chat", "other-chat"} {
		scope := harnessruntime.AccountHomeScope("one", "", chat)
		data, err := os.ReadFile(filepath.Join(home, "run-accounts", scope, "auth.json"))
		if err != nil || bytes.Contains(data, []byte("single-use")) != (chat == "held-chat") {
			t.Fatalf("unexpected login for %s: %v", chat, err)
		}
	}
	release()
	if !bytes.Equal(store.accounts.Accounts[0].Credential, full) {
		t.Fatal("concurrent run replaced the saved login")
	}
}
