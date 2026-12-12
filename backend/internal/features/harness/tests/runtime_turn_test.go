package tests

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
	"os"
	"slices"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// runtimeSavedAccount is the saved account runtimeSavedAccounts makes active.
const runtimeSavedAccount = "work"

// runtimeStepAuthorizer records each access check as a step: the first as
// "acquire" and every later one as "recheck". Checks from the denyFrom-th on
// (counting from 1) are denied; zero allows every check.
type runtimeStepAuthorizer struct {
	steps    *[]string
	checks   int
	denyFrom int
}

func (a *runtimeStepAuthorizer) Require(context.Context, rbac.Check) error {
	a.checks++
	step := "recheck"
	if a.checks == 1 {
		step = "acquire"
	}
	*a.steps = append(*a.steps, step)
	if a.denyFrom > 0 && a.checks >= a.denyFrom {
		return rbac.ErrDenied
	}
	return nil
}

// runtimeAccountStore keeps one provider's saved accounts in memory.
type runtimeAccountStore struct{ set auth.AccountSet }

func (s *runtimeAccountStore) HarnessAccounts(context.Context, service.ProviderID) (auth.AccountSet, error) {
	return s.set.Clone(), nil
}

func (s *runtimeAccountStore) SaveHarnessAccounts(_ context.Context, _ service.ProviderID, set auth.AccountSet) error {
	s.set = set.Clone()
	return nil
}

// runtimeAccountCredentials treats a credential as its own account identity
// and keeps the host login in memory.
type runtimeAccountCredentials struct{ host json.RawMessage }

func (c *runtimeAccountCredentials) ReadHost() (json.RawMessage, error) {
	if c.host == nil {
		return nil, os.ErrNotExist
	}
	return c.host, nil
}

func (c *runtimeAccountCredentials) WriteHost(credential json.RawMessage) error {
	c.host = append(json.RawMessage(nil), credential...)
	return nil
}

func (c *runtimeAccountCredentials) Validate(_ context.Context, credential json.RawMessage) (auth.ValidatedAccount, error) {
	return auth.ValidatedAccount{Credential: credential}, nil
}

func (c *runtimeAccountCredentials) Identity(credential json.RawMessage) auth.AccountIdentity {
	return auth.AccountIdentity{"account": string(credential)}
}

// runtimeNoAccountLogin is a login flow that is never started.
type runtimeNoAccountLogin struct{}

func (runtimeNoAccountLogin) Reset(context.Context) error { return nil }

func (runtimeNoAccountLogin) Prepare() (auth.AccountLogin, error) {
	return nil, errors.New("no account login in this test")
}

func (runtimeNoAccountLogin) Start(context.Context) (auth.LoginSnapshot, error) {
	return auth.LoginSnapshot{}, errors.New("no account login in this test")
}

// runtimeSavedAccounts opens the "acme" CLI's saved accounts with
// runtimeSavedAccount active, checking access with authorizer.
func runtimeSavedAccounts(t *testing.T, authorizer auth.AccountAuthorizer) *auth.AccountService {
	t.Helper()
	store := &runtimeAccountStore{set: auth.AccountSet{
		ActiveAccountID: runtimeSavedAccount,
		Accounts: []auth.AccountRecord{{
			ID:         runtimeSavedAccount,
			Label:      "Work",
			Credential: json.RawMessage(`"work-login"`),
		}},
	}}
	accounts, err := auth.NewAccountVault(store, authorizer).Open(context.Background(), auth.AccountConfig{
		Provider:    "acme",
		Label:       "Acme",
		Credentials: &runtimeAccountCredentials{},
		Login:       runtimeNoAccountLogin{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return accounts
}

// runtimeAccountReserved reports whether a run still holds the saved
// account: plan-usage reads leave an account alone while a run uses it.
func runtimeAccountReserved(accounts *auth.AccountService) bool {
	return !accounts.WithIdleIsolatedAccount(runtimeSavedAccount, func() {})
}

// runtimeRecordingSpec returns a spec whose steps append to steps. Both steps
// also check that the run still holds the saved account in accounts.
func runtimeRecordingSpec(t *testing.T, steps *[]string, accounts *auth.AccountService) harnessruntime.TurnSpec {
	return harnessruntime.TurnSpec{
		Provider: "acme",
		Access:   harnessruntime.SavedAccountAccess("acme", accounts, nil),
		Prepare: func(context.Context, *harnessruntime.Turn) error {
			*steps = append(*steps, "prepare")
			if !runtimeAccountReserved(accounts) {
				t.Error("the account was released before preparation")
			}
			return nil
		},
		Execute: func(_ context.Context, turn *harnessruntime.Turn) error {
			*steps = append(*steps, "execute")
			if !runtimeAccountReserved(accounts) {
				t.Error("the account was released before execution")
			}
			turn.Emit(service.Event{Type: service.EventRunCompleted})
			return nil
		},
	}
}

// runtimeRecordRelease appends "release" to steps once the run gave the saved
// account back.
func runtimeRecordRelease(steps *[]string, accounts *auth.AccountService) {
	if !runtimeAccountReserved(accounts) {
		*steps = append(*steps, "release")
	}
}

func TestRuntimeRunTurnRunsTheSharedStepsInOrder(t *testing.T) {
	var steps []string
	var events []service.Event
	accounts := runtimeSavedAccounts(t, &runtimeStepAuthorizer{steps: &steps})
	spec := runtimeRecordingSpec(t, &steps, accounts)
	var provider service.ProviderID
	execute := spec.Execute
	spec.Execute = func(ctx context.Context, turn *harnessruntime.Turn) error {
		provider = turn.Request.Provider
		return execute(ctx, turn)
	}
	err := harnessruntime.RunTurn(context.Background(), spec, service.RunRequest{}, func(e service.Event) { events = append(events, e) })
	if err != nil {
		t.Fatal(err)
	}
	runtimeRecordRelease(&steps, accounts)
	if want := []string{"acquire", "prepare", "recheck", "execute", "release"}; !slices.Equal(steps, want) {
		t.Fatalf("steps = %v, want %v", steps, want)
	}
	if provider != "acme" {
		t.Fatalf("provider = %q, want the spec's", provider)
	}
	if len(events) != 1 || events[0].AccountID != runtimeSavedAccount {
		t.Fatalf("events = %+v, want one tagged with the run's account", events)
	}
}

func TestRuntimeRunTurnStopsWhenAccessIsRevokedDuringPreparation(t *testing.T) {
	var steps []string
	accounts := runtimeSavedAccounts(t, &runtimeStepAuthorizer{steps: &steps, denyFrom: 2})
	spec := runtimeRecordingSpec(t, &steps, accounts)
	err := harnessruntime.RunTurn(context.Background(), spec, service.RunRequest{}, nil)
	if !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("err = %v, want the denial", err)
	}
	runtimeRecordRelease(&steps, accounts)
	if slices.Contains(steps, "execute") || !slices.Contains(steps, "release") {
		t.Fatalf("steps = %v, want no execution and the account released", steps)
	}
}

func TestRuntimeRunTurnRefusesAResumeWithoutAnAccountHome(t *testing.T) {
	var steps []string
	accounts := runtimeSavedAccounts(t, &runtimeStepAuthorizer{steps: &steps})
	spec := runtimeRecordingSpec(t, &steps, accounts)
	req := service.RunRequest{RequireAccountHome: true, AccountID: runtimeSavedAccount, ResumeID: "session"}
	err := harnessruntime.RunTurn(context.Background(), spec, req, nil)
	if !errors.Is(err, harness.ErrUnverifiedSession) || slices.Contains(steps, "execute") {
		t.Fatalf("err = %v, steps = %v; want an unverified session and no execution", err, steps)
	}
	if !slices.Contains(steps, "prepare") {
		t.Fatalf("steps = %v; want the access granted, so RunTurn itself refused the resume", steps)
	}
}

// runtimePolicy answers every permission check with allow or with ErrDenied.
type runtimePolicy struct{ allow bool }

func (p runtimePolicy) Require(context.Context, rbac.Check) error {
	if p.allow {
		return nil
	}
	return rbac.ErrDenied
}

// runtimeObservedTurn is what a turn's Prepare and Execute saw.
type runtimeObservedTurn struct {
	prepared, executed bool
	request            service.RunRequest
	account            *auth.RunCredential
	apiKey             string
	events             []service.Event
}

// runtimeObservingSpec returns a spec running with access whose steps record
// the turn in observed. Execute emits one event.
func runtimeObservingSpec(access harnessruntime.Access, observed *runtimeObservedTurn) harnessruntime.TurnSpec {
	return harnessruntime.TurnSpec{
		Provider: "acme",
		Access:   access,
		Prepare: func(_ context.Context, turn *harnessruntime.Turn) error {
			observed.prepared = true
			observed.request, observed.account, observed.apiKey = turn.Request, turn.Account, turn.APIKey
			return nil
		},
		Execute: func(_ context.Context, turn *harnessruntime.Turn) error {
			observed.executed = true
			turn.Emit(service.Event{Type: service.EventRunCompleted})
			return nil
		},
	}
}

// DefaultLoginAccess refuses before preparation, or grants the default login
// with no saved account and a recheck that passes.
func TestRuntimeDefaultLoginAccess(t *testing.T) {
	for name, tc := range map[string]struct {
		allow bool
		req   service.RunRequest
		want  error
	}{
		"denied":                 {false, service.RunRequest{}, rbac.ErrDenied},
		"named account":          {true, service.RunRequest{AccountID: "work"}, auth.ErrAccountNotFound},
		"isolated home required": {true, service.RunRequest{RequireAccountHome: true}, harness.ErrUnverifiedSession},
		"allowed":                {true, service.RunRequest{}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			var observed runtimeObservedTurn
			spec := runtimeObservingSpec(harnessruntime.DefaultLoginAccess("acme", runtimePolicy{allow: tc.allow}), &observed)
			err := harnessruntime.RunTurn(context.Background(), spec, tc.req, func(e service.Event) {
				observed.events = append(observed.events, e)
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if err != nil && observed.prepared {
				t.Fatalf("access refused only after preparation: %v", err)
			}
			if err == nil && (observed.account != nil || !observed.executed) {
				t.Fatalf("turn = %+v", observed)
			}
			if err == nil && (len(observed.events) != 1 || observed.events[0].AccountID != "") {
				t.Fatalf("events = %+v, want one on the default login", observed.events)
			}
		})
	}
}

// runtimeKeyRunner hands out one key and records the accounts it checks
// again.
type runtimeKeyRunner struct {
	key       auth.RunAPIKey
	ok        bool
	rechecked []string
}

func (k *runtimeKeyRunner) APIKeyForRun(context.Context, string) (auth.RunAPIKey, bool, error) {
	return k.key, k.ok, nil
}

func (k *runtimeKeyRunner) RequireRunAccess(_ context.Context, accountID string) error {
	k.rechecked = append(k.rechecked, accountID)
	return nil
}

func TestRuntimeAPIKeyAccess(t *testing.T) {
	missing := errors.New("no key")
	run := func(access harnessruntime.Access, req service.RunRequest) (runtimeObservedTurn, error) {
		var observed runtimeObservedTurn
		err := harnessruntime.RunTurn(context.Background(), runtimeObservingSpec(access, &observed), req, func(e service.Event) {
			observed.events = append(observed.events, e)
		})
		return observed, err
	}
	if observed, err := run(harnessruntime.APIKeyAccess(&runtimeKeyRunner{}, missing), service.RunRequest{}); !errors.Is(err, missing) || observed.prepared {
		t.Fatalf("no key: err = %v, prepared = %v", err, observed.prepared)
	}
	if observed, err := run(harnessruntime.APIKeyAccess(nil, missing), service.RunRequest{}); !errors.Is(err, missing) || observed.prepared {
		t.Fatalf("no key service: err = %v, prepared = %v", err, observed.prepared)
	}
	keys := &runtimeKeyRunner{key: auth.RunAPIKey{AccountID: "team", Key: "sk-test"}, ok: true}
	if observed, err := run(harnessruntime.APIKeyAccess(keys, missing), service.RunRequest{RequireAccountHome: true}); !errors.Is(err, harness.ErrUnverifiedSession) || observed.prepared {
		t.Fatalf("isolated home required: err = %v, prepared = %v", err, observed.prepared)
	}
	observed, err := run(harnessruntime.APIKeyAccess(keys, missing), service.RunRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if observed.request.AccountID != "team" || observed.apiKey != "sk-test" || len(observed.events) != 1 || observed.events[0].AccountID != "team" {
		t.Fatalf("request account %q, key %q, events %+v", observed.request.AccountID, observed.apiKey, observed.events)
	}
	if !observed.executed || !slices.Equal(keys.rechecked, []string{"team"}) {
		t.Fatalf("executed = %v, checked %v", observed.executed, keys.rechecked)
	}
}

// runtimeRecordingCollector records the credential specs it is asked to copy
// back.
type runtimeRecordingCollector struct{ synced []string }

func (c *runtimeRecordingCollector) SyncFromContainer(_ context.Context, container string, spec provisioning.CredentialSpec) error {
	c.synced = append(c.synced, container+":"+spec.Name)
	return nil
}

// A turn's credential write-back copies back only after a successful run in
// a project container: the account home's login for an isolated run, and
// otherwise the host login or the CLI's own sync.
func TestRuntimeCredentialWriteBack(t *testing.T) {
	inBox := harnessruntime.Target{Container: &harnessruntime.ContainerCommandSpec{ContainerName: "box"}}
	account := &auth.RunCredential{AccountID: "work"}
	home := &harnessruntime.AccountHome{
		Credentials:    provisioning.CredentialSpec{Name: "account"},
		ReadCredential: func() (json.RawMessage, error) { return json.RawMessage(`{}`), nil },
	}
	for name, tc := range map[string]struct {
		turn     harnessruntime.Turn
		runErr   error
		syncHost bool
		want     []string
	}{
		"failed run":             {harnessruntime.Turn{Target: inBox}, errors.New("failed"), false, nil},
		"host run":               {harnessruntime.Turn{}, nil, false, nil},
		"project run":            {harnessruntime.Turn{Target: inBox}, nil, false, []string{"box:host"}},
		"project run, own sync":  {harnessruntime.Turn{Target: inBox}, nil, true, []string{"custom:box"}},
		"isolated project run":   {harnessruntime.Turn{Target: inBox, Account: account, AccountHome: home}, nil, false, []string{"box:account"}},
		"isolated run, the host": {harnessruntime.Turn{Account: account, AccountHome: home}, nil, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			collector := &runtimeRecordingCollector{}
			w := &harnessruntime.CredentialWriteBack{Collector: collector, HostCredentials: provisioning.CredentialSpec{Name: "host"}}
			if tc.syncHost {
				w.SyncHost = func(_ context.Context, container string) error {
					collector.synced = append(collector.synced, "custom:"+container)
					return nil
				}
			}
			spec := harnessruntime.TurnSpec{
				Provider: "acme",
				Access:   harnessruntime.DefaultLoginAccess("acme", runtimePolicy{allow: true}),
				Prepare: func(_ context.Context, turn *harnessruntime.Turn) error {
					turn.Target, turn.Account, turn.AccountHome = tc.turn.Target, tc.turn.Account, tc.turn.AccountHome
					return nil
				},
				Execute:   func(context.Context, *harnessruntime.Turn) error { return tc.runErr },
				WriteBack: w,
			}
			if err := harnessruntime.RunTurn(context.Background(), spec, service.RunRequest{}, nil); !errors.Is(err, tc.runErr) {
				t.Fatalf("run error = %v, want %v", err, tc.runErr)
			}
			if !slices.Equal(collector.synced, tc.want) {
				t.Fatalf("synced %v, want %v", collector.synced, tc.want)
			}
		})
	}
}
