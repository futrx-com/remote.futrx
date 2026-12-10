package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// recordingAccess grants every run and records each step it takes part in.
type recordingAccess struct {
	steps     *[]string
	accountID string
	recheck   error
}

func (a recordingAccess) acquire(context.Context, *service.RunRequest) (grant, error) {
	*a.steps = append(*a.steps, "acquire")
	return grant{
		accountID: a.accountID,
		recheck: func(context.Context) error {
			*a.steps = append(*a.steps, "recheck")
			return a.recheck
		},
		release: func() { *a.steps = append(*a.steps, "release") },
	}, nil
}

// recordingSpec returns a spec whose steps append to steps.
func recordingSpec(steps *[]string, access Access) TurnSpec {
	return TurnSpec{
		Provider: "acme",
		Access:   access,
		Prepare: func(context.Context, *Turn) error {
			*steps = append(*steps, "prepare")
			return nil
		},
		Execute: func(_ context.Context, turn *Turn) error {
			*steps = append(*steps, "execute")
			turn.Emit(service.Event{Type: service.EventRunCompleted})
			return nil
		},
	}
}

func TestRunTurnRunsTheSharedStepsInOrder(t *testing.T) {
	var steps []string
	var events []service.Event
	spec := recordingSpec(&steps, recordingAccess{steps: &steps, accountID: "work"})
	var provider service.ProviderID
	execute := spec.Execute
	spec.Execute = func(ctx context.Context, turn *Turn) error {
		provider = turn.Request.Provider
		return execute(ctx, turn)
	}
	if err := RunTurn(context.Background(), spec, service.RunRequest{}, func(e service.Event) { events = append(events, e) }); err != nil {
		t.Fatal(err)
	}
	if want := []string{"acquire", "prepare", "recheck", "execute", "release"}; !slices.Equal(steps, want) {
		t.Fatalf("steps = %v, want %v", steps, want)
	}
	if provider != "acme" {
		t.Fatalf("provider = %q, want the spec's", provider)
	}
	if len(events) != 1 || events[0].AccountID != "work" {
		t.Fatalf("events = %+v, want one tagged with the run's account", events)
	}
}

func TestRunTurnStopsWhenAccessIsRevokedDuringPreparation(t *testing.T) {
	var steps []string
	spec := recordingSpec(&steps, recordingAccess{steps: &steps, recheck: rbac.ErrDenied})
	err := RunTurn(context.Background(), spec, service.RunRequest{}, nil)
	if !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("err = %v, want the denial", err)
	}
	if slices.Contains(steps, "execute") || !slices.Contains(steps, "release") {
		t.Fatalf("steps = %v, want no execution and the account released", steps)
	}
}

func TestRunTurnRefusesAResumeWithoutAnAccountHome(t *testing.T) {
	var steps []string
	spec := recordingSpec(&steps, recordingAccess{steps: &steps})
	err := RunTurn(context.Background(), spec, service.RunRequest{RequireAccountHome: true, ResumeID: "session"}, nil)
	if !errors.Is(err, service.ErrUnverifiedSession) || slices.Contains(steps, "execute") {
		t.Fatalf("err = %v, steps = %v; want an unverified session and no execution", err, steps)
	}
}

// policy answers every permission check with allow or with ErrDenied.
type policy struct{ allow bool }

func (p policy) Require(context.Context, rbac.Check) error {
	if p.allow {
		return nil
	}
	return rbac.ErrDenied
}

func TestDefaultLoginAccess(t *testing.T) {
	for name, tc := range map[string]struct {
		allow bool
		req   service.RunRequest
		want  error
	}{
		"denied":                 {false, service.RunRequest{}, rbac.ErrDenied},
		"named account":          {true, service.RunRequest{AccountID: "work"}, auth.ErrAccountNotFound},
		"isolated home required": {true, service.RunRequest{RequireAccountHome: true}, service.ErrUnverifiedSession},
		"allowed":                {true, service.RunRequest{}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			req := tc.req
			granted, err := DefaultLoginAccess("acme", policy{allow: tc.allow}).acquire(context.Background(), &req)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if err == nil && (granted.account != nil || granted.recheck(context.Background()) != nil) {
				t.Fatalf("grant = %+v", granted)
			}
		})
	}
}

// keyRunner hands out one key and records the accounts it checks again.
type keyRunner struct {
	key       auth.RunAPIKey
	ok        bool
	rechecked []string
}

func (k *keyRunner) APIKeyForRun(context.Context, string) (auth.RunAPIKey, bool, error) {
	return k.key, k.ok, nil
}

func (k *keyRunner) RequireRunAccess(_ context.Context, accountID string) error {
	k.rechecked = append(k.rechecked, accountID)
	return nil
}

func TestAPIKeyAccess(t *testing.T) {
	missing := errors.New("no key")
	if _, err := APIKeyAccess(&keyRunner{}, missing).acquire(context.Background(), &service.RunRequest{}); !errors.Is(err, missing) {
		t.Fatalf("no key: err = %v", err)
	}
	if _, err := APIKeyAccess(nil, missing).acquire(context.Background(), &service.RunRequest{}); !errors.Is(err, missing) {
		t.Fatalf("no key service: err = %v", err)
	}
	keys := &keyRunner{key: auth.RunAPIKey{AccountID: "team", Key: "sk-test"}, ok: true}
	if _, err := APIKeyAccess(keys, missing).acquire(context.Background(), &service.RunRequest{RequireAccountHome: true}); !errors.Is(err, service.ErrUnverifiedSession) {
		t.Fatalf("isolated home required: err = %v", err)
	}
	req := service.RunRequest{}
	granted, err := APIKeyAccess(keys, missing).acquire(context.Background(), &req)
	if err != nil {
		t.Fatal(err)
	}
	if req.AccountID != "team" || granted.apiKey != "sk-test" || granted.accountID != "team" {
		t.Fatalf("request account %q, grant %+v", req.AccountID, granted)
	}
	if err := granted.recheck(context.Background()); err != nil || !slices.Equal(keys.rechecked, []string{"team"}) {
		t.Fatalf("recheck = %v, checked %v", err, keys.rechecked)
	}
}

// recordingCollector records the credential specs it is asked to copy back.
type recordingCollector struct{ synced []string }

func (c *recordingCollector) SyncFromContainer(_ context.Context, container string, spec provisioning.CredentialSpec) error {
	c.synced = append(c.synced, container+":"+spec.Name)
	return nil
}

func TestCredentialWriteBack(t *testing.T) {
	inBox := Target{Container: &ContainerCommandSpec{ContainerName: "box"}}
	account := &auth.RunCredential{AccountID: "work"}
	home := &AccountHome{
		Credentials:    provisioning.CredentialSpec{Name: "account"},
		ReadCredential: func() (json.RawMessage, error) { return json.RawMessage(`{}`), nil },
	}
	for name, tc := range map[string]struct {
		turn     Turn
		runErr   error
		syncHost bool
		want     []string
	}{
		"failed run":             {Turn{Target: inBox}, errors.New("failed"), false, nil},
		"host run":               {Turn{}, nil, false, nil},
		"project run":            {Turn{Target: inBox}, nil, false, []string{"box:host"}},
		"project run, own sync":  {Turn{Target: inBox}, nil, true, []string{"custom:box"}},
		"isolated project run":   {Turn{Target: inBox, Account: account, AccountHome: home}, nil, false, []string{"box:account"}},
		"isolated run, the host": {Turn{Account: account, AccountHome: home}, nil, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			collector := &recordingCollector{}
			w := &CredentialWriteBack{Collector: collector, HostCredentials: provisioning.CredentialSpec{Name: "host"}}
			if tc.syncHost {
				w.SyncHost = func(_ context.Context, container string) error {
					collector.synced = append(collector.synced, "custom:"+container)
					return nil
				}
			}
			turn := tc.turn
			w.after(&turn, tc.runErr)
			if !slices.Equal(collector.synced, tc.want) {
				t.Fatalf("synced %v, want %v", collector.synced, tc.want)
			}
		})
	}
}
