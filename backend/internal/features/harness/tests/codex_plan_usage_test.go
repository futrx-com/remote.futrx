package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// codexInstallFakeCodexUsage puts a codex command first on PATH whose app
// server answers account/rateLimits/read for the account in its CODEX_HOME,
// the way Codex's /status data would, and validates logins as
// codexFakeAppServer describes.
func codexInstallFakeCodexUsage(t *testing.T) {
	t.Helper()
	codexInstallFakeCodex(t, "exit 2")
}

func codexPlanUsageSummary(usages []service.AccountPlanUsage) []string {
	var out []string
	for _, usage := range usages {
		entry := usage.AccountID + ":"
		if usage.Err != nil {
			entry += " error=" + usage.Err.Error()
		}
		for _, window := range usage.Windows {
			entry += " " + string(window.Window) + "=" + strconv.FormatFloat(*window.UsedPercent, 'f', -1, 64)
			if window.ResetsAt != 0 {
				entry += "@" + strconv.FormatInt(window.ResetsAt, 10)
			}
		}
		out = append(out, entry)
	}
	return out
}

func TestCodexReadPlanUsageReadsEverySavedAccountInItsOwnHome(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)
	t.Setenv("OPENAI_API_KEY", "sk-test")
	codexInstallFakeCodexUsage(t)
	personal := codexTestCredential("personal", "saved")
	codexWriteCodexHostCredential(t, filepath.Join(codexHome, "auth.json"), personal)
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "personal",
		Accounts: []auth.AccountRecord{
			{ID: "personal", Label: "Personal", Credential: personal},
			{ID: "work", Label: "Work", Credential: codexTestCredential("work", "saved")},
		},
	}}
	provider := codexBuildRuntime(t, codexRuntimeOptions{store: store}).provider

	got := codexPlanUsageSummary(provider.ReadPlanUsage(context.Background()))
	want := []string{
		"personal: session=45@1790000000 weekly=8@1790500000",
		"work: error=Codex could not report usage: usage is unavailable for this workspace",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("usages = %q; want %q", got, want)
	}

	// The app server refreshed the personal login while reading; the vault
	// keeps it, the host follows it because personal is the active account,
	// and the other account is untouched.
	accounts := store.saved()
	if saved := string(accounts.Accounts[0].Credential); !strings.Contains(saved, `"refreshed"`) {
		t.Fatalf("refreshed login was not saved: %s", saved)
	}
	codexRequireCodexHostCredential(t, filepath.Join(codexHome, "auth.json"), accounts.Accounts[0].Credential)
	if saved := string(accounts.Accounts[1].Credential); saved != string(codexTestCredential("work", "saved")) {
		t.Fatalf("work account changed: %s", saved)
	}
}

func TestCodexReadPlanUsageReadsTheHostLoginOnlyWhileNoAccountIsActive(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)
	codexInstallFakeCodexUsage(t)
	codexWriteCodexHostCredential(t, filepath.Join(codexHome, "auth.json"), codexTestCredential("host", "token"))

	withoutAccounts := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{})
	if got, want := codexPlanUsageSummary(withoutAccounts.ReadPlanUsage(context.Background())), []string{": weekly=10"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("host usage = %q; want %q", got, want)
	}

	store := &codexMemoryAccountStore{accounts: auth.AccountSet{
		Accounts: []auth.AccountRecord{{ID: "work", Label: "Work", Credential: codexTestCredential("work", "saved")}},
	}}
	inactive := codexBuildRuntime(t, codexRuntimeOptions{store: store}).provider
	got := codexPlanUsageSummary(inactive.ReadPlanUsage(context.Background()))
	if len(got) != 2 || !strings.HasPrefix(got[0], "work: error=") || got[1] != ": weekly=10" {
		t.Fatalf("usages with no active account = %q", got)
	}
}

func TestCodexReadPlanUsageSkipsAHostWithoutASubscriptionLogin(t *testing.T) {
	for name, credential := range map[string]string{
		"signed out": "",
		"API key":    `{"auth_mode":"apikey","OPENAI_API_KEY":"sk-test"}`,
	} {
		t.Run(name, func(t *testing.T) {
			codexHome := t.TempDir()
			t.Setenv("CODEX_HOME", codexHome)
			codexInstallFakeCodexUsage(t)
			if credential != "" {
				codexWriteCodexHostCredential(t, filepath.Join(codexHome, "auth.json"), []byte(credential))
			}
			if usages := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{}).ReadPlanUsage(context.Background()); len(usages) != 0 {
				t.Fatalf("usages = %+v", usages)
			}
		})
	}
}

// The host login's read runs the same rate-limit read as a saved account's,
// only on the host's Codex home.
func TestCodexReadCodexRateLimitsReportsAnAppServerThatNeverAnswers(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)
	codexWriteCodexHostCredential(t, filepath.Join(codexHome, "auth.json"), codexTestCredential("host", "token"))
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "codex"), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	usages := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{}).ReadPlanUsage(ctx)
	if len(usages) != 1 {
		t.Fatalf("usages = %+v; want the host login's read", usages)
	}
	if err := usages[0].Err; err == nil ||
		(!strings.Contains(err.Error(), "closed before reporting usage") && !errors.Is(err, syscall.EPIPE)) {
		t.Fatalf("error = %v", err)
	}
}
