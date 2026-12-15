package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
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

// codexChatLogin is a renewable login with a dated access token.
func codexChatLogin(account string) json.RawMessage {
	return bytes.Replace(concurrentCodexLogin(time.Now().Add(time.Hour)), []byte("acct-one"), []byte("acct-"+account), 1)
}

// claudeChatLogin includes an access token in addition to the test profile.
func claudeChatLogin(account, email string) json.RawMessage {
	return bytes.Replace(claudeTestClaudeCredential("saved", account, email), []byte(`"refreshToken":"saved"`), fmt.Appendf(nil, `"accessToken":"fresh","expiresAt":%d,"refreshToken":"saved","scopes":["user:inference"]`, time.Now().Add(time.Hour).UnixMilli()), 1)
}

// TestConcurrentLoginReservation holds twelve chats open across a renewal.
// Even the first caller gets a non-renewable copy.
func TestConcurrentLoginReservation(t *testing.T) {
	h := authNewAccountFakes(authTwoAccounts(), authTestCredential("w", "t1"))
	h.authorizer = authScopedAccountUse{}
	var calls atomic.Int32
	next := authTestCredential("w", "t2")
	access := authTestCredential("w", "access")
	h.open(t, func(c *auth.AccountConfig) {
		c.ExclusiveRotation = true
		c.AccessOnly = func(raw json.RawMessage, _ time.Time) (json.RawMessage, bool) {
			return access, bytes.Equal(raw, next)
		}
		c.Renew = func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
			calls.Add(1)
			return next, nil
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
	var first, reader result
	for n := range count {
		res := <-ready
		if res.err != nil {
			t.Fatal(res.err)
		}
		defer res.release()
		if !res.run.AccessOnly || !bytes.Equal(res.run.Credential, access) {
			t.Fatal("chat received a renewable login")
		}
		if n == 0 {
			first = res
		} else {
			reader = res
		}
	}
	if calls.Load() != 1 || h.store.saveCount() != 1 {
		t.Fatal("expected one renewal and one save")
	}
	denied := rbac.ContextWithActor(ctx, rbac.UserActor("home@example.com"))
	if _, _, err := h.service.AcquireRunInHome(denied, "work", "denied"); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("permission check: %v", err)
	}
	if h.service.WithIdleIsolatedAccount("work", func() {}) {
		t.Fatal("probe used a busy account")
	}
	for _, home := range []string{first.home, reader.home, ""} {
		wait, stop := context.WithTimeout(ctx, 20*time.Millisecond)
		_, _, err := h.service.AcquireRunInHome(wait, "work", home)
		stop()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("conflicting home %q: %v", home, err)
		}
	}
	first.release()
	first.release()
	if h.service.WithIdleIsolatedAccount("work", func() {}) {
		t.Fatal("probe overlapped an access-only run")
	}
	if err := h.service.CaptureRunCredential(ctx, reader.run, authTestCredential("w", "stale")); err != nil {
		t.Fatal(err)
	}
	current, finish, err := h.service.AcquireRunInHome(ctx, "work", first.home)
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	if !current.AccessOnly || !bytes.Equal(current.Credential, access) {
		t.Fatal("reused home did not receive access-only credentials")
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
	if _, _, err := h.service.AcquireRunInHome(ctx, "work", "first"); !errors.Is(err, auth.ErrRenewalRequired) {
		t.Fatalf("expected renewal error, got %v", err)
	}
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
		if err != nil || bytes.Contains(data, []byte("single-use")) || !bytes.Contains(data, []byte("access_token")) {
			t.Fatalf("unexpected login for %s: %v", chat, err)
		}
	}
	release()
	if !bytes.Equal(store.accounts.Accounts[0].Credential, full) {
		t.Fatal("concurrent run replaced the saved login")
	}
}

// centralLoginConfig treats t1 as expired. Only projected access is ever
// returned to a chat, including after a replacement from a reconnect.
func centralLoginConfig(renew func(context.Context, json.RawMessage) (json.RawMessage, error)) func(*auth.AccountConfig) {
	return func(c *auth.AccountConfig) {
		c.ExclusiveRotation = true
		c.AccessOnly = func(raw json.RawMessage, _ time.Time) (json.RawMessage, bool) {
			if bytes.Equal(raw, authTestCredential("w", "t1")) {
				return nil, false
			}
			return bytes.Replace(raw, []byte(`"token"`), []byte(`"access"`), 1), true
		}
		c.Renew = renew
	}
}

func TestCentralLoginCancelledWaiter(t *testing.T) {
	started, finish := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	h := authNewAccountHarness(t, authTwoAccounts(), authTestCredential("w", "t1"), centralLoginConfig(func(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-finish:
			return authTestCredential("w", "t2"), nil
		}
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	request, cancelFirst := context.WithCancel(ctx)
	defer cancelFirst()
	result := make(chan error, 1)
	go func() {
		_, release, err := h.service.AcquireRunInHome(request, "work", "first")
		if release != nil {
			release()
		}
		result <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancelFirst()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if h.service.WithIdleIsolatedAccount("work", func() {}) {
		t.Fatal("probe overlapped abandoned renewal")
	}
	_, end, err := h.service.AcquireRunInHome(ctx, "home", "other")
	if err != nil {
		t.Fatal("unrelated account blocked", err)
	}
	end()
	close(finish)
	run, release, err := h.service.AcquireRunInHome(ctx, "work", "second")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if calls.Load() != 1 || !run.AccessOnly || !bytes.Contains(run.Credential, []byte("t2")) {
		t.Fatal("spent the original token twice or lost the replacement")
	}
	h.requireHost(t, authTestCredential("w", "t2"))
}

func TestCentralLoginSaveRetry(t *testing.T) {
	var calls atomic.Int32
	h := authNewAccountHarness(t, authTwoAccounts(), authTestCredential("w", "t1"), centralLoginConfig(func(context.Context, json.RawMessage) (json.RawMessage, error) {
		calls.Add(1)
		return authTestCredential("w", "t2"), nil
	}))
	h.store.failSaves(errors.New("disk full"))
	ctx := t.Context()
	if _, _, err := h.service.AcquireRunInHome(ctx, "work", "first"); !errors.Is(err, auth.ErrRenewalRequired) {
		t.Fatalf("unsaved login escaped: %v", err)
	}
	h.requireHost(t, authTestCredential("w", "t1"))
	if h.service.WithIdleIsolatedAccount("work", func() {}) {
		t.Fatal("probe received spent refresh token")
	}
	h.store.failSaves(nil)
	_, release, err := h.service.AcquireRunInHome(ctx, "work", "retry")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if calls.Load() != 1 {
		t.Fatal("tried to spend the old token twice")
	}
	h.requireHost(t, authTestCredential("w", "t2"))
}

func TestCentralLoginRejectsInvalidRenewal(t *testing.T) {
	for _, tc := range []struct {
		name string
		next json.RawMessage
		err  error
	}{
		{"error", nil, errors.New("provider text with single-use secret")},
		{"same", authTestCredential("w", "t1"), nil},
		{"wrong identity", authTestCredential("h", "t2"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := authNewAccountHarness(t, authTwoAccounts(), authTestCredential("w", "t1"), centralLoginConfig(func(context.Context, json.RawMessage) (json.RawMessage, error) { return tc.next, tc.err }))
			_, _, err := h.service.AcquireRunInHome(t.Context(), "work", "first")
			if err != auth.ErrRenewalRequired || h.store.saveCount() != 0 {
				t.Fatalf("unexpected renewal result %v", err)
			}
			h.requireHost(t, authTestCredential("w", "t1"))
		})
	}
}

// TestCentralLoginLiveUpdate holds two chats open, makes their access go
// stale, and starts a third chat to trigger an exchange. No prompt restarts.
func TestCentralLoginLiveUpdate(t *testing.T) {
	var expired atomic.Bool
	var calls atomic.Int32
	h := authNewAccountHarness(t, authTwoAccounts(), authTestCredential("w", "t1"), func(c *auth.AccountConfig) {
		c.ExclusiveRotation = true
		c.AccessOnly = func(raw json.RawMessage, _ time.Time) (json.RawMessage, bool) {
			if bytes.Equal(raw, authTestCredential("w", "t2")) {
				return []byte(`"new-access"`), true
			}
			return []byte(`"old-access"`), !expired.Load()
		}
		c.Renew = func(context.Context, json.RawMessage) (json.RawMessage, error) {
			calls.Add(1)
			return authTestCredential("w", "t2"), nil
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	applied := make(chan bool, 2)
	for _, home := range []string{"one", "two"} {
		run, end, err := h.service.AcquireRunInHome(ctx, "work", home)
		if err != nil {
			t.Fatal(err)
		}
		defer end()
		stop, err := h.service.WatchAccess(ctx, run, func(ctx context.Context, old, next auth.RunCredential) error {
			applied <- old.AccessOnly && next.AccessOnly && string(old.Credential) == `"old-access"` && string(next.Credential) == `"new-access"` && h.store.saveCount() == 1
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
	}
	expired.Store(true)
	third, end, err := h.service.AcquireRunInHome(ctx, "work", "three")
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	if calls.Load() != 1 || string(third.Credential) != `"new-access"` {
		t.Fatal("third home used old access")
	}
	for range 2 {
		select {
		case valid := <-applied:
			if !valid {
				t.Fatal("invalid delivery")
			}
		case <-ctx.Done():
			t.Fatal("missed update")
		}
	}
}

// TestCentralLoginTimer lets one long turn reach the renewal window.
// No new chat or user action prompts the refresh.
func TestCentralLoginTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		expires := time.Now().Add(6 * time.Minute)
		var calls atomic.Int32
		h := authNewAccountHarness(t, authTwoAccounts(), authTestCredential("w", "t1"), func(c *auth.AccountConfig) {
			c.ExclusiveRotation = true
			c.AccessOnly = func(raw json.RawMessage, through time.Time) (json.RawMessage, bool) {
				if bytes.Equal(raw, authTestCredential("w", "t2")) {
					return []byte(`"new"`), true
				}
				return []byte(`"old"`), through.Before(expires)
			}
			c.Renew = func(context.Context, json.RawMessage) (json.RawMessage, error) {
				calls.Add(1)
				return authTestCredential("w", "t2"), nil
			}
		})
		run, release, err := h.service.AcquireRunInHome(t.Context(), "work", "long")
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		var delivered atomic.Int32
		stop, err := h.service.WatchAccess(t.Context(), run, func(ctx context.Context, _, next auth.RunCredential) error {
			if string(next.Credential) == `"new"` && next.AccessOnly {
				delivered.Add(1)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		defer stop()
		synctest.Wait()
		time.Sleep(55 * time.Second)
		synctest.Wait()
		if calls.Load() != 0 {
			t.Fatal("renewed too early")
		}
		time.Sleep(35 * time.Second)
		synctest.Wait()
		if calls.Load() != 1 || delivered.Load() != 1 {
			t.Fatal("did not refresh the running chat")
		}
	})
}

// TestCentralLoginReconnectWins finishes an old exchange after a fresh
// login was saved. Waiting chats should use the new login immediately.
func TestCentralLoginReconnectWins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started, finish := make(chan struct{}), make(chan struct{})
		h := authNewAccountHarness(t, authTwoAccounts(), authTestCredential("w", "t1"), centralLoginConfig(func(context.Context, json.RawMessage) (json.RawMessage, error) {
			close(started)
			<-finish
			return authTestCredential("w", "t2"), nil
		}))
		result := make(chan bool, 1)
		go func() {
			run, release, err := h.service.AcquireRunInHome(t.Context(), "work", "held")
			if release != nil {
				release()
			}
			result <- err == nil && run.AccessOnly && bytes.Contains(run.Credential, []byte("t3"))
		}()
		<-started
		next := authTestCredential("w", "t3")
		login := h.startLogin(t, "", "work")
		login.finishWith(next, nil)
		if _, err := h.service.FinishLogin(nil, ""); err != nil {
			t.Fatal(err)
		}
		if !<-result {
			t.Fatal("lost the reconnected login")
		}
		close(finish)
		synctest.Wait()
		if h.store.saveCount() != 1 {
			t.Fatal("stale replacement committed")
		}
		h.requireHost(t, next)
	})
}

// TestCentralKimiRegion keeps a second region from hiding an expired
// global login or changing the identity used for rotation.
func TestCentralKimiRegion(t *testing.T) {
	now := time.Now()
	a := kimi.Adapter{}
	login, err := a.ReadLogin("subscription", map[string][]byte{
		kimiAccountsFile:           kimiAccountsCredential("active", now.Add(time.Hour)),
		"credentials/another.json": kimiAccountsCredential("other", now.Add(2*time.Hour)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.AccountIdentity("subscription", login)["user"] != "active" {
		t.Fatal("wrong regional identity")
	}
	if _, ok := a.AccessOnly(login, now.Add(5*time.Minute)); ok {
		t.Fatal("another regional login hid expiry")
	}
}

// TestCentralCodexRenewal requests one exchange in a separate app server.
// Both turns must start with the replacement, without a second exchange.
func TestCentralCodexRenewal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	codexInstallFakeCodex(t, "exit 2")
	requests := filepath.Join(t.TempDir(), "requests")
	t.Setenv("FAKE_CODEX_REQUESTS", requests)
	token := kimiAccountsToken(map[string]any{"exp": time.Now().Add(time.Hour).Unix()})
	t.Setenv("FAKE_CODEX_REFRESH", token[:len(token)-len("signature")])
	full := json.RawMessage(`{"auth_mode":"chatgpt","tokens":{"account_id":"acct-one","access_token":"signature","refresh_token":"single-use"}}`)
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{{ID: "one", Label: "One", Credential: full}}}}
	provider := codexBuildRuntime(t, codexRuntimeOptions{store: store}).provider
	for _, chat := range []string{"first", "second"} {
		if err := provider.Run(t.Context(), service.RunRequest{ConversationID: chat, AccountID: "one", Cwd: t.TempDir(), Prompt: "hello"}, nil); err != nil {
			t.Fatal(err)
		}
		scope := harnessruntime.AccountHomeScope("one", "", chat)
		data, err := os.ReadFile(filepath.Join(home, "run-accounts", scope, "auth.json"))
		if err != nil || bytes.Contains(data, []byte("single-use")) || !bytes.Contains(data, []byte(token)) {
			t.Fatalf("wrong credential in %s: %v", chat, err)
		}
	}
	data, err := os.ReadFile(requests)
	if err != nil || bytes.Count(data, []byte(`"refreshToken":true`)) != 1 || bytes.Count(data, []byte(`"method":"turn/start"`)) != 2 {
		t.Fatal("expected one exchange and two prompts")
	}
}
