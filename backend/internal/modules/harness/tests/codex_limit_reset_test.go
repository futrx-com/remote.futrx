package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

// codexResetProvider returns a Codex provider over the fake app server with
// the active saved account "saver", whose plan has resets.
func codexResetProvider(t *testing.T) service.LimitResetter {
	t.Helper()
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)
	codexInstallFakeCodexUsage(t)
	saver := codexTestCredential("saver", "saved")
	codexWriteCodexHostCredential(t, filepath.Join(codexHome, "auth.json"), saver)
	runtime := codexBuildRuntime(t, codexRuntimeOptions{store: &codexMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "saver",
		Accounts:        []auth.AccountRecord{{ID: "saver", Label: "Saver", Credential: saver}},
	}}})
	resetter, ok := runtime.provider.(service.LimitResetter)
	if !ok {
		t.Fatal("the Codex provider cannot use limit resets")
	}
	return resetter
}

func TestCodexReadPlanUsageListsTheResetsSavedUpOnAPlan(t *testing.T) {
	resetter := codexResetProvider(t)
	reader := resetter.(service.PlanUsageReader)

	usages := reader.ReadPlanUsage(context.Background())
	if len(usages) != 1 || usages[0].Err != nil || len(usages[0].Windows) != 1 {
		t.Fatalf("usages = %+v", usages)
	}
	want := &service.LimitResets{Available: 2, Items: []service.LimitReset{
		{ID: "credit-1", Title: "Referral reset", ExpiresAt: 4000000000},
		{ID: "credit-2"},
	}}
	if got := usages[0].Resets; !reflect.DeepEqual(got, want) {
		t.Fatalf("resets = %+v; want %+v", got, want)
	}

	// The count still stands when the details cannot be read.
	t.Setenv("FAKE_CODEX_RESET_DETAILS_ERROR", "1")
	usages = reader.ReadPlanUsage(context.Background())
	if len(usages) != 1 || usages[0].Err != nil || len(usages[0].Windows) != 1 ||
		!reflect.DeepEqual(usages[0].Resets, &service.LimitResets{Available: 2}) {
		t.Fatalf("usages without details = %+v", usages)
	}
}

func TestCodexUseLimitResetSendsTheAttemptAndReadsThePlanAgain(t *testing.T) {
	resetter := codexResetProvider(t)
	requests := filepath.Join(t.TempDir(), "requests")
	t.Setenv("FAKE_CODEX_REQUESTS", requests)

	result, err := resetter.UseLimitReset(context.Background(), "saver", service.LimitResetRequest{ResetID: "credit-1", AttemptID: "attempt-1"})
	if err != nil || result.Outcome != service.LimitResetUsed {
		t.Fatalf("UseLimitReset() = %+v, %v", result, err)
	}
	if result.Usage == nil || result.Usage.AccountID != "saver" || result.Usage.Err != nil || len(result.Usage.Windows) != 1 {
		t.Fatalf("usage after the reset = %+v", result.Usage)
	}
	sent, readErr := os.ReadFile(requests)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if want := `"params":{"creditId":"credit-1","idempotencyKey":"attempt-1"}`; strings.Count(string(sent), "rateLimitResetCredit/consume") != 1 || !strings.Contains(string(sent), want) {
		t.Fatalf("requests = %s; want one consume with %s", sent, want)
	}
}

func TestCodexUseLimitResetReportsWhatWentWrong(t *testing.T) {
	resetter := codexResetProvider(t)
	request := service.LimitResetRequest{AttemptID: "attempt-1"}

	t.Setenv("FAKE_CODEX_RESET_OUTCOME", "nothingToReset")
	if result, err := resetter.UseLimitReset(context.Background(), "saver", request); err != nil || result.Outcome != service.LimitResetNotNeeded {
		t.Fatalf("nothing to reset = %+v, %v", result, err)
	}
	t.Setenv("FAKE_CODEX_RESET_OUTCOME", "something new")
	if _, err := resetter.UseLimitReset(context.Background(), "saver", request); !errors.Is(err, codex.ErrUnknownResetOutcome) {
		t.Fatalf("unknown outcome = %v", err)
	}
	// An unconfirmed reset may have gone through, so the plan is read again.
	t.Setenv("FAKE_CODEX_RESET_ERROR", "upstream timed out")
	result, err := resetter.UseLimitReset(context.Background(), "saver", request)
	if err == nil || !strings.Contains(err.Error(), "upstream timed out") || result.Usage == nil {
		t.Fatalf("failed reset = %+v, %v", result, err)
	}
	if _, err := resetter.UseLimitReset(context.Background(), "gone", request); !errors.Is(err, auth.ErrAccountNotFound) {
		t.Fatalf("unknown account = %v", err)
	}
	// The host login is not what chats use while a saved account is active.
	if _, err := resetter.UseLimitReset(context.Background(), "", request); !errors.Is(err, service.ErrLimitResetBusy) {
		t.Fatalf("host login beside an active account = %v", err)
	}
}

func TestCodexUseLimitResetRefusesAnAccountInUse(t *testing.T) {
	resetter := codexResetProvider(t)
	folder := t.TempDir()
	requests, release := filepath.Join(folder, "requests"), filepath.Join(folder, "release")
	t.Setenv("FAKE_CODEX_REQUESTS", requests)
	t.Setenv("FAKE_CODEX_RESET_RELEASE", release)

	first := make(chan error, 1)
	go func() {
		_, err := resetter.UseLimitReset(context.Background(), "saver", service.LimitResetRequest{AttemptID: "attempt-1"})
		first <- err
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if sent, _ := os.ReadFile(requests); strings.Contains(string(sent), "rateLimitResetCredit/consume") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the first reset never reached Codex")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := resetter.UseLimitReset(context.Background(), "saver", service.LimitResetRequest{AttemptID: "attempt-2"}); !errors.Is(err, service.ErrLimitResetBusy) {
		t.Errorf("second reset = %v", err)
	}
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-first; err != nil {
		t.Fatalf("first reset = %v", err)
	}
}

func TestCodexLimitResetsNeedAMachine(t *testing.T) {
	if _, err := (codex.Adapter{}).ReadPlanLimits(context.Background(), adapter.Login{}); !errors.Is(err, codex.ErrNoMachine) {
		t.Fatalf("ReadPlanLimits() = %v", err)
	}
	if _, err := (codex.Adapter{}).UseLimitReset(context.Background(), adapter.Login{}, service.LimitResetRequest{}); !errors.Is(err, codex.ErrNoMachine) {
		t.Fatalf("UseLimitReset() = %v", err)
	}
}
