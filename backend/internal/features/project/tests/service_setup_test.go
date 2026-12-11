package tests

import (
	"context"
	"errors"
	"slices"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

type setupFunc func(context.Context, string, map[string]string) error

func (f setupFunc) Ensure(ctx context.Context, name string, env map[string]string) error {
	return f(ctx, name, env)
}

type setupSecrets struct {
	service.SecretsRepository
	values []service.Secret
	err    error
}

func (s setupSecrets) List(context.Context, service.ID) ([]service.Secret, error) {
	return s.values, s.err
}

type setupEnvironment struct{ calls *[]string }

func (e setupEnvironment) ApplyDiff(context.Context, string, map[string]string, []string) error {
	*e.calls = append(*e.calls, "environment")
	return nil
}

type setupLifecycle struct {
	*startTestLifecycle
	calls *[]string
}

func (l setupLifecycle) Ensure(ctx context.Context, meta service.Meta) error {
	*l.calls = append(*l.calls, "container")
	return l.startTestLifecycle.Ensure(ctx, meta)
}

type setupRepository struct{ *startTestRepository }

func (r setupRepository) Create(ctx context.Context, meta service.Meta) (service.Meta, error) {
	meta.ID, meta.ContainerName = "abcd", "project"
	return r.startTestRepository.Create(ctx, meta)
}

func TestProjectSetupReceivesSecretsAfterContainerPreparation(t *testing.T) {
	for _, operation := range []string{"create", "start", "upgrade"} {
		t.Run(operation, func(t *testing.T) {
			var calls []string
			repo := setupRepository{&startTestRepository{meta: service.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusMissing}}}
			lifecycle := setupLifecycle{&startTestLifecycle{state: project.ContainerStateMissing}, &calls}
			setup := setupFunc(func(_ context.Context, name string, env map[string]string) error {
				calls = append(calls, "setup")
				if name != "project" || env["NPM_TOKEN"] != "test-private-token" || env["MULTILINE_KEY"] != "line1\nline2" {
					t.Fatalf("setup did not receive project environment: name=%q, keys=%d", name, len(env))
				}
				return nil
			})
			secrets := setupSecrets{values: []service.Secret{{Key: "NPM_TOKEN", Value: "test-private-token"}, {Key: "MULTILINE_KEY", Value: "line1\nline2"}}}
			svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle, Environment: setupEnvironment{&calls}, Setup: setup}, secrets, nil)
			var result service.Meta
			var err error
			switch operation {
			case "create":
				result, err = svc.Create(coreaccess.ContextWithSystemActor(context.Background()), service.CreateInput{Name: "project"}, "")
			case "start":
				result, err = svc.Start(coreaccess.ContextWithSystemActor(context.Background()), "abcd")
			case "upgrade":
				result, err = svc.Upgrade(coreaccess.ContextWithSystemActor(context.Background()), "abcd", false)
			}
			if err != nil || result.Status != project.StatusRunning {
				t.Fatalf("%s = %+v, %v", operation, result, err)
			}
			if !slices.Equal(calls, []string{"container", "environment", "setup"}) {
				t.Fatalf("setup order = %q", calls)
			}
		})
	}
}

func TestSetupFailurePersistsAndStartOrRestartRetries(t *testing.T) {
	for _, retry := range []string{"start", "restart"} {
		t.Run(retry, func(t *testing.T) {
			repo := &startTestRepository{meta: service.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusMissing}}
			lifecycle := &startTestLifecycle{state: project.ContainerStateMissing}
			want := errors.New("setup.sh failed: dependency unavailable")
			attempts := 0
			setup := setupFunc(func(context.Context, string, map[string]string) error {
				attempts++
				if attempts == 1 {
					return want
				}
				return nil
			})
			svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle, Setup: setup}, nil, nil)
			got, err := svc.Start(coreaccess.ContextWithSystemActor(context.Background()), "abcd")
			if !errors.Is(err, want) || got.Status != project.StatusError || repo.meta.ErrorMsg != want.Error() {
				t.Fatalf("failure was not persisted: %+v, %v", got, err)
			}
			if lifecycle.state != project.ContainerStateRunning {
				t.Fatal("failed setup destroyed the repairable container")
			}
			if retry == "start" {
				got, err = svc.Start(coreaccess.ContextWithSystemActor(context.Background()), "abcd")
			} else {
				got, err = svc.Restart(coreaccess.ContextWithSystemActor(context.Background()), "abcd")
			}
			if err != nil || got.Status != project.StatusRunning || got.ErrorMsg != "" || attempts != 2 {
				t.Fatalf("retry = %+v, %v, attempts=%d", got, err, attempts)
			}
		})
	}
}

func TestSetupDoesNotRunWhenSecretLoadingFails(t *testing.T) {
	repo := &startTestRepository{meta: service.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusRunning}}
	want := errors.New("secret store unavailable")
	setup := setupFunc(func(context.Context, string, map[string]string) error {
		t.Fatal("setup ran without its environment")
		return nil
	})
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: &startTestLifecycle{state: project.ContainerStateRunning}, Setup: setup}, setupSecrets{err: want}, nil)
	got, err := svc.Start(coreaccess.ContextWithSystemActor(context.Background()), "abcd")
	if !errors.Is(err, want) || got.Status != project.StatusError {
		t.Fatalf("missing secret error = %+v, %v", got, err)
	}
}

func TestStartRepairsFailedUpgradeWithoutReplacingContainer(t *testing.T) {
	repo := &startTestRepository{meta: service.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusRunning}}
	transitions := make(chan string, 4)
	lifecycle := &startTestLifecycle{state: project.ContainerStateRunning, transitionCalls: transitions}
	attempts := 0
	setup := setupFunc(func(context.Context, string, map[string]string) error {
		attempts++
		if attempts == 1 {
			return project.ErrSetupFailed
		}
		return nil
	})
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle, Setup: setup}, nil, nil)
	if _, err := svc.Upgrade(coreaccess.ContextWithSystemActor(context.Background()), "abcd", false); !errors.Is(err, project.ErrSetupFailed) {
		t.Fatalf("upgrade error = %v", err)
	}
	if transition := <-transitions; transition != "delete" {
		t.Fatalf("upgrade transition = %s", transition)
	}
	// Backend restart reconciliation must not erase the project failure merely
	// because the replacement container is running.
	if err := svc.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if repo.meta.Status != project.StatusError || repo.meta.ErrorMsg == "" {
		t.Fatal("reconcile hid setup failure")
	}
	restored := 0
	svc.SetContainerRestorer(func(_ context.Context, id string) error {
		if id != "abcd" || attempts < 2 {
			t.Fatal("applications restored before project setup")
		}
		restored++
		return nil
	})
	for range 2 {
		got, err := svc.Start(coreaccess.ContextWithSystemActor(context.Background()), "abcd")
		if err != nil || got.Status != project.StatusRunning || got.ErrorMsg != "" {
			t.Fatalf("Start = %+v, %v", got, err)
		}
	}
	if restored != 1 {
		t.Fatalf("restoration calls = %d", restored)
	}
	select {
	case transition := <-transitions:
		t.Fatalf("retry changed existing container: %s", transition)
	default:
	}
}

func TestStartReportsApplicationRecoveryFailure(t *testing.T) {
	repo := &startTestRepository{meta: service.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusError}}
	lifecycle := &startTestLifecycle{state: project.ContainerStateRunning}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil)
	want := errors.New("restore failed")
	svc.SetContainerRestorer(func(context.Context, string) error { return want })
	got, err := svc.Start(coreaccess.ContextWithSystemActor(context.Background()), "abcd")
	if !errors.Is(err, want) || got.Status != project.StatusError {
		t.Fatalf("Start = %+v, %v", got, err)
	}
}

func (setupSecrets) WriteWorkspaceEnv(string, []service.Secret) error { return nil }
