package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

type rotatingHarness struct {
	runnerAccountsAdapter
	offline bool
}

func (a rotatingHarness) Manifest() adapter.Manifest {
	m := a.runnerAccountsAdapter.Manifest()
	policy := adapter.ManagedOAuth()
	policy.OfflineDiscovery = a.offline
	m.Auth.Methods[0].Credentials.AuthPolicy = policy
	return m
}

// Simulate a CLI that renews a single-use token before returning a catalog error.
func (rotatingHarness) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	if login.Machine == nil {
		return service.Capabilities{Source: service.CapabilitySourceFallback}, nil
	}
	_, err := login.Machine.Output(ctx, "usage")
	return service.Capabilities{Warning: login.Machine.Home()}, err
}

func rotatingAccount(token string) auth.AccountSet {
	return auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{{ID: "one", Label: "One", Credential: runnerAccountCredential(token, "one")}}}
}

func TestManagedCatalogRotationSurvivesProbeFailure(t *testing.T) {
	a := runnerNewAccountsOf(t, rotatingHarness{}, rotatingAccount("stale"), runnerAccountsPolicy("one"))
	t.Setenv("ACME_USAGE_one", "")
	caps, err := a.provider.(service.CapabilityProvider).Capabilities(t.Context(), service.CapabilityRequest{ContainerName: "project-a"})
	if err == nil || caps.Warning == "" || !strings.HasPrefix(caps.Warning, os.TempDir()+string(os.PathSeparator)) {
		t.Fatalf("expected failing private probe, got %+v, %v", caps, err)
	}
	if _, err := os.Stat(caps.Warning); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("probe home was not removed")
	}
	if a.saved(t, "one").Token != "fresh" || !strings.Contains(a.hostFile(t, "auth.json"), "fresh") {
		t.Fatal("rotation did not reach vault and host")
	}
	a.run(t, "next", service.RunRequest{ConversationID: "other-chat"})
	if !strings.Contains(a.recorded("next", "auth"), "fresh") {
		t.Fatal("next chat received the expired token")
	}
}

func TestManagedCatalogOfflineAndDenied(t *testing.T) {
	for _, offline := range []bool{true, false} {
		a := runnerNewAccountsOf(t, rotatingHarness{offline: offline}, rotatingAccount("stale"), runnerAccountsPolicy())
		caps, err := a.provider.(service.CapabilityProvider).Capabilities(t.Context(), service.CapabilityRequest{ContainerName: "other"})
		if (err == nil) != offline || caps.Source != service.CapabilitySourceFallback || a.saved(t, "one").Token != "stale" {
			t.Fatalf("offline=%t: %+v, %v", offline, caps, err)
		}
	}
}

func TestManagedRotationAfterFailedProjectRun(t *testing.T) {
	a := runnerNewAccountsOf(t, rotatingHarness{}, rotatingAccount("old"), runnerAccountsPolicy("one"))
	runnerInstallFakeLXC(t, `cat >/dev/null; echo "fail:boom"`)
	for _, token := range []string{"renewed", "rejected"} {
		a.containers.refresh = map[string]string{"auth.json": `{"token":"` + token + `"}`}
		if _, err := a.tryRun(t, "failure", service.RunRequest{ProjectID: "project"}); err == nil {
			t.Fatal("failed run lost its error")
		}
		if a.saved(t, "one").Token != "renewed" {
			t.Fatal("failed to preserve the last validated rotation")
		}
	}
}

func TestManagedRotationCanceledTurnAndBusyCatalog(t *testing.T) {
	a := runnerNewAccountsOf(t, rotatingHarness{}, rotatingAccount("old"), runnerAccountsPolicy("one"))
	runnerInstallFakeCLI(t, strings.Replace(runnerAccountsCLI, "  echo done ;;", `  touch "$ACME_RECORD/rotated"
  exec sleep 20 ;;`, 1))
	t.Setenv("ACME_REFRESH", "renewed")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	dir := t.TempDir()
	go func() {
		done <- a.provider.Run(ctx, service.RunRequest{Prompt: "held", ConversationID: "held", Cwd: dir}, nil)
	}()
	runnerWaitForFile(t, filepath.Join(a.record, "rotated"))
	caps, err := a.provider.(service.CapabilityProvider).Capabilities(t.Context(), service.CapabilityRequest{ContainerName: "other"})
	if !errors.Is(err, auth.ErrAccountInUse) || caps.Source != service.CapabilitySourceFallback {
		t.Fatalf("busy catalog: %+v, %v", caps, err)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("turn did not stop")
	}
	if a.saved(t, "one").Token != "renewed" {
		t.Fatal("canceling discarded the rotation")
	}
}

func TestCredentialReservationWaitsForLatestLogin(t *testing.T) {
	h := authNewAccountHarness(t, authTwoAccounts(), authTestCredential("w", "t1"), func(c *auth.AccountConfig) { c.ExclusiveRotation = true })
	ctx := t.Context()
	first, release, err := h.service.AcquireRun(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if h.service.WithIdleIsolatedAccount("work", func() {}) {
		t.Fatal("probe entered a busy login")
	}
	if err := h.service.ActivateAccount(ctx, "work"); !errors.Is(err, auth.ErrAccountInUse) {
		t.Fatalf("activated a busy account: %v", err)
	}
	other, finish, err := h.service.AcquireRun(ctx, "home")
	if err != nil || other.AccountID != "home" {
		t.Fatalf("independent login blocked: %v", err)
	}
	finish()
	wait, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	if _, _, err := h.service.AcquireRun(wait, "work"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("queued login got %v", err)
	}
	next := authTestCredential("w", "t2")
	if err := h.service.CaptureRunCredential(ctx, first, next); err != nil {
		t.Fatal(err)
	}
	release()
	release()
	h.service.WithIdleIsolatedAccount("work", func() {
		wait, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
		defer cancel()
		if _, _, err := h.service.AcquireRun(wait, "work"); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("overlapped with probe: %v", err)
		}
	})
	current, end, err := h.service.AcquireRun(ctx, "work")
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	if !bytes.Equal(current.Credential, next) {
		t.Fatal("next run received stale credentials")
	}
}

func TestManagedRotationRejectsLaunchSeeding(t *testing.T) {
	m := rotatingHarness{}.Manifest()
	m.Auth.Methods[0].Credentials.SeedOnLaunch = true
	if err := m.Validate(); err == nil || !strings.Contains(err.Error(), "exclusive rotation") {
		t.Fatalf("unsafe policy accepted: %v", err)
	}
}

// TestManagedRotationConcurrentChats models a single-use refresh token.
// Every turn spends exactly the version it sees and publishes the next.
func TestManagedRotationConcurrentChats(t *testing.T) {
	h := authNewAccountHarness(t, authTwoAccounts(), authTestCredential("w", "t1"), func(c *auth.AccountConfig) { c.ExclusiveRotation = true })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const chats = 12
	done := make(chan error, chats)
	for range chats {
		go func() {
			current, release, err := h.service.AcquireRun(ctx, "work")
			if err != nil {
				done <- err
				return
			}
			defer release()
			var fields struct{ Token string }
			if err := json.Unmarshal(current.Credential, &fields); err != nil {
				done <- err
				return
			}
			done <- h.service.CaptureRunCredential(ctx, current, authTestCredential("w", fields.Token+"x"))
		}()
	}
	for range chats {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	h.requireHost(t, authTestCredential("w", "t1"+strings.Repeat("x", chats)))
}

func TestManagedRotationBuiltins(t *testing.T) {
	for _, a := range []adapter.RemoteHarnessAdapter{claude.Adapter{}, codex.Adapter{}, kimi.Adapter{}} {
		m := a.Manifest()
		method := m.Auth.Methods[0]
		if !method.SavedAccounts || method.Credentials.AuthPolicy != adapter.ManagedOAuth() || method.Credentials.SeedOnLaunch {
			t.Fatalf("%s must reserve and reconcile its saved account", m.ID)
		}
	}
}

func TestManagedRotationCanceledBeforeAcquisition(t *testing.T) {
	h := authNewAccountHarness(t, authTwoAccounts(), authTestCredential("w", "t1"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := h.service.AcquireRun(ctx, "work"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled acquisition: %v", err)
	}
	if !h.service.WithIdleIsolatedAccount("work", func() {}) {
		t.Fatal("cancellation left a reservation behind")
	}
}
