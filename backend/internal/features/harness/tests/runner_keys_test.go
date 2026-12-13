package tests

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// runnerKeysAdapter is a bridged harness that signs in with a key: one
// secret field in ACME_API_KEY with a link to get it, a fixed ACME_MODE,
// saved keys, and ACME_OTHER_KEY stripped. A key starts with "ak-"; the
// vendor rejects "ak-bad". Its plan limit is the number after "ak-", and its
// models name the key they were listed with.
type runnerKeysAdapter struct {
	runnerBridgeAdapter
}

var (
	_ adapter.KeyValidator = runnerKeysAdapter{}
	_ adapter.QuotaReader  = runnerKeysAdapter{}
)

// runnerKeysCLI records the variables a run receives, then completes.
const runnerKeysCLI = `read prompt
printf '%s|%s|%s' "$ACME_API_KEY" "$ACME_MODE" "$ACME_OTHER_KEY" > "$ACME_RECORD/$prompt-keys"
echo done`

// Manifest signs in with a key and claims plan limits.
func (runnerKeysAdapter) Manifest() adapter.Manifest {
	manifest := runnerBridgeAdapter{}.Manifest()
	manifest.Features.Platform.Quota = true
	manifest.Auth.Methods = []adapter.SignInMethod{{
		ID: "api-key", Label: "Acme key", Kind: adapter.AuthAPIKey, Instructions: "Paste an Acme key.",
		Key: adapter.KeyForm{
			CreateURL: "https://acme.example/keys", CreateLabel: "Get an Acme key",
			Fields: []adapter.KeyField{{Label: "Acme API key", EnvVar: "ACME_API_KEY", Secret: true}},
			Env:    []string{"ACME_MODE=key"},
		},
		Credentials:   adapter.Credentials{StripEnv: []string{"ACME_OTHER_KEY"}},
		SavedAccounts: true,
	}}
	return manifest
}

// ValidateKeyFormat accepts keys that start with "ak-".
func (runnerKeysAdapter) ValidateKeyFormat(_ string, keys map[string]string) error {
	if !strings.HasPrefix(keys["ACME_API_KEY"], "ak-") {
		return auth.ErrAPIKeyRejected
	}
	return nil
}

// ValidateKey rejects "ak-bad".
func (runnerKeysAdapter) ValidateKey(_ context.Context, _ string, keys map[string]string) error {
	if keys["ACME_API_KEY"] == "ak-bad" {
		return auth.ErrAPIKeyRejected
	}
	return nil
}

// ReadQuota reads the used percent from the key.
func (runnerKeysAdapter) ReadQuota(_ context.Context, login adapter.Login) ([]service.Quota, error) {
	used, err := strconv.ParseFloat(strings.TrimPrefix(login.Keys["ACME_API_KEY"], "ak-"), 64)
	if err != nil {
		return nil, err
	}
	return []service.Quota{{Window: service.QuotaWindowSession, UsedPercent: &used}}, nil
}

// Capabilities names one model after the key it was listed with.
func (runnerKeysAdapter) Capabilities(_ context.Context, login adapter.Login) (service.Capabilities, error) {
	key := login.Keys["ACME_API_KEY"]
	return service.Capabilities{Source: service.CapabilitySourceLive, Models: []service.ModelCapability{{ID: "model-" + key, Label: key}}}, nil
}

// TestRunnerAPIKeySignIn checks an api-key harness through the bridge: the
// descriptor shows where to get the key; a run without one says how to add
// it; a key is checked before it is saved; each saved key reaches its runs
// with the method's fixed variable and without the stripped one, is
// listed with, and has its plan limits read.
func TestRunnerAPIKeySignIn(t *testing.T) {
	runnerInstallFakeCLI(t, runnerKeysCLI)
	record := t.TempDir()
	t.Setenv("ACME_RECORD", record)
	t.Setenv("ACME_OTHER_KEY", "leaked")
	factory, err := runner.NewFactory(runnerKeysAdapter{}, service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ})
	if err != nil {
		t.Fatalf("NewFactory() = %v", err)
	}
	descriptor := factory.Descriptor()
	if descriptor.Auth != module.AuthManagedAPIKey || descriptor.APIKeyAuth == nil || descriptor.APIKeyAuth.CreateURL != "https://acme.example/keys" ||
		descriptor.APIKeyAuth.CreateLabel != "Get an Acme key" || descriptor.APIKeyAuth.CredentialLabel != "Acme API key" {
		t.Fatalf("descriptor = %+v", descriptor)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	policy := runnerAccountsPolicy("first", "second")
	accounts := &memoryAccounts{sets: map[service.ProviderID]auth.AccountSet{}}
	runtime, err := catalog.Build(module.BuildDependencies{
		APIKeys: &authAPIKeyTestStore{keys: map[service.ProviderID]string{}}, Accounts: auth.NewAccountVault(accounts, policy),
		AccountAuthorizer: policy, CredentialSyncTimeout: time.Second,
	})
	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	provider := runtime.Lookup("acme")
	binding, _ := runtime.AuthBinding("acme")
	ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com"))
	run := func(prompt string, req service.RunRequest) ([]service.Event, error) {
		req.Provider, req.ConversationID, req.Prompt, req.Cwd = "acme", prompt, prompt, t.TempDir()
		var events []service.Event
		err := provider.Run(ctx, req, func(event service.Event) { events = append(events, event) })
		return events, err
	}

	if _, err := run("nokey", service.RunRequest{}); !errors.Is(err, runner.ErrNoAPIKey) || !strings.Contains(err.Error(), "Acme API key is not configured") {
		t.Fatalf("Run(no key) = %v", err)
	}
	if binding.Flow() != auth.FlowAPIKey || binding.Authenticated() || !binding.AccountsAvailable() {
		t.Fatalf("binding flow %q, signed in %v, accounts %v", binding.Flow(), binding.Authenticated(), binding.AccountsAvailable())
	}
	for _, rejected := range []string{"not-a-key", "ak-bad"} {
		if err := binding.SetAPIKeyAccount(ctx, "Broken", "", rejected); !errors.Is(err, auth.ErrAPIKeyRejected) {
			t.Fatalf("SetAPIKeyAccount(%q) = %v", rejected, err)
		}
	}
	if err := binding.SetAPIKeyAccount(ctx, "First", "", "ak-40"); err != nil {
		t.Fatal(err)
	}
	if err := binding.SetAPIKeyAccount(ctx, "Second", "", "ak-70"); err != nil {
		t.Fatal(err)
	}
	snapshot := *binding.Snapshot().Accounts
	if len(snapshot.Items) != 2 || !binding.Authenticated() {
		t.Fatalf("accounts = %+v", snapshot)
	}
	first, second := snapshot.Items[0].ID, snapshot.Items[1].ID
	policy.uses[first], policy.uses[second] = true, true

	events, err := run("first", service.RunRequest{AccountID: first})
	if err != nil {
		t.Fatalf("Run(first) = %v", err)
	}
	if got, _ := os.ReadFile(record + "/first-keys"); string(got) != "ak-40|key|" {
		t.Fatalf("first run's variables = %q", got)
	}
	if slices.ContainsFunc(events, func(event service.Event) bool { return event.AccountID != first }) {
		t.Fatalf("an event of the first run names another account: %+v", events)
	}
	if _, err := run("second", service.RunRequest{AccountID: second}); err != nil {
		t.Fatalf("Run(second) = %v", err)
	}
	if got, _ := os.ReadFile(record + "/second-keys"); string(got) != "ak-70|key|" {
		t.Fatalf("second run's variables = %q", got)
	}

	caps, err := provider.Capabilities(ctx, service.CapabilityRequest{})
	if err != nil || len(caps.Models) != 1 || caps.Models[0].ID != "model-ak-70" {
		t.Fatalf("Capabilities() = %+v, %v; want the active key's", caps, err)
	}
	usages := provider.(service.PlanUsageReader).ReadPlanUsage(ctx)
	used := map[string]float64{}
	for _, usage := range usages {
		if usage.Err != nil || len(usage.Windows) != 1 {
			t.Fatalf("usage = %+v", usage)
		}
		used[usage.AccountID] = *usage.Windows[0].UsedPercent
	}
	if len(used) != 2 || used[first] != 40 || used[second] != 70 {
		t.Fatalf("plan usage = %v", used)
	}
}
