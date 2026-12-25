package tests

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

// protectedNames protects the names it holds.
type protectedNames struct {
	names   map[string]bool
	deleted project.ID
	err     error
	// environment is for terminals and services, setup for the setup script.
	environment, setup map[string]string
	released           int
}

func (p *protectedNames) Protects(_ context.Context, _ project.ID, key string) (bool, error) {
	return p.names[key], p.err
}

func (p *protectedNames) Environment(context.Context, project.ID) (map[string]string, error) {
	return p.environment, p.err
}

func (p *protectedNames) GrantSetup(context.Context, project.ID) (map[string]string, func(), error) {
	return p.setup, func() { p.released++ }, p.err
}

func (p *protectedNames) DeleteProject(_ context.Context, id project.ID) error {
	p.deleted = id
	return errors.New("logged, and the project is still deleted")
}

func TestAPlainSecretCannotTakeTheNameOfAProtectedOne(t *testing.T) {
	ctx := context.Background()
	repository := &deleteTestRepository{meta: project.Meta{ID: "deadbeef"}}
	svc := service.New(repository, service.ContainerDependencies{}, newSecretStore(t, t.TempDir()), nil, service.WithAuthorizer(allowAllAuthorizer{}))
	protected := &protectedNames{names: map[string]bool{"TOKEN": true}}
	svc.SetProtectedSecrets(protected)

	if _, err := svc.SetSecret(ctx, "deadbeef", "TOKEN", "readable"); !errors.Is(err, project.ErrSecretProtected) {
		t.Fatalf("SetSecret = %v, want ErrSecretProtected", err)
	}
	if _, err := svc.SetSecret(ctx, "deadbeef", "OTHER", "readable"); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]bool{"TOKEN": false, "OTHER": true} {
		if got, err := svc.HasSecret(ctx, "deadbeef", key); err != nil || got != want {
			t.Errorf("HasSecret(%s) = %v, %v", key, got, err)
		}
	}
	protected.err = errors.New("disk error")
	if _, err := svc.SetSecret(ctx, "deadbeef", "OTHER", "changed"); !errors.Is(err, protected.err) {
		t.Fatalf("SetSecret without an answer = %v", err)
	}
	if err := svc.Delete(ctx, "deadbeef"); err != nil || protected.deleted != "deadbeef" || !repository.deleted {
		t.Fatalf("delete = %v, protected secrets of %q", err, protected.deleted)
	}
}

// envCopies keeps the two copies of a project's variables: its .env file and
// its container's environment.
type envCopies struct {
	service.SecretsRepository
	file      map[string]string
	container map[string]string
	err       error
}

func (c *envCopies) WriteWorkspaceEnv(_ string, secrets []project.Secret) error {
	c.file = map[string]string{}
	for _, secret := range secrets {
		c.file[secret.Key] = secret.Value
	}
	return nil
}

func (c *envCopies) ApplyDiff(_ context.Context, _ string, set map[string]string, unset []string) error {
	if c.err != nil {
		return c.err
	}
	maps.Copy(c.container, set)
	for _, name := range unset {
		delete(c.container, name)
	}
	return nil
}

// probeAnswers is a container network probe.
type probeAnswers struct{ asked []string }

func (p *probeAnswers) Addresses(_ context.Context, name string) ([]string, error) {
	p.asked = append(p.asked, name)
	return []string{"10.10.0.7"}, nil
}

func (p *probeAnswers) RequestStatus(_ context.Context, name, url string) (int, error) {
	p.asked = append(p.asked, name+" "+url)
	return 404, nil
}

// protectedProject is a project with one plain secret, and TOKEN protected.
func protectedProject(t *testing.T, state service.ContainerState) (*service.Service, *envCopies, *protectedNames) {
	t.Helper()
	copies := &envCopies{SecretsRepository: newSecretStore(t, t.TempDir()), container: map[string]string{}}
	protected := &protectedNames{names: map[string]bool{}}
	repository := &startTestRepository{meta: project.Meta{ID: "deadbeef", ContainerName: "project", Cwd: "/projects/one", Status: project.StatusRunning}}
	svc := service.New(repository, service.ContainerDependencies{
		Lifecycle: &startTestLifecycle{state: state}, Environment: copies, Probe: &probeAnswers{},
	}, copies, nil, service.WithAuthorizer(allowAllAuthorizer{}))
	svc.SetProtectedSecrets(protected)
	for key, value := range map[string]string{"PLAIN": "readable", "TOKEN": "a real value"} {
		if _, err := svc.SetSecret(context.Background(), "deadbeef", key, value); err != nil {
			t.Fatal(err)
		}
	}
	protected.environment = map[string]string{"TOKEN": "placeholder", "TOKEN_URL": "https://remote.test/x"}
	return svc, copies, protected
}

func TestReplacingAReadableSecretLeavesItsValueNowhere(t *testing.T) {
	ctx := context.Background()
	svc, copies, protected := protectedProject(t, project.ContainerStateRunning)
	if copies.file["TOKEN"] != "a real value" || copies.container["TOKEN"] != "a real value" {
		t.Fatal("the value was not readable to begin with")
	}

	// Until the placeholder is in the container, the stored value stays.
	copies.err = errors.New("lxd did not answer")
	if err := svc.ReplaceSecrets(ctx, "deadbeef", []string{"TOKEN"}); !errors.Is(err, copies.err) {
		t.Fatalf("ReplaceSecrets = %v", err)
	}
	if kept, err := svc.HasSecret(ctx, "deadbeef", "TOKEN"); err != nil || !kept {
		t.Fatalf("the stored value is gone: %v", err)
	}

	copies.err = nil
	if err := svc.ReplaceSecrets(ctx, "deadbeef", []string{"TOKEN"}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"PLAIN": "readable", "TOKEN": "placeholder", "TOKEN_URL": "https://remote.test/x"}
	if !maps.Equal(copies.file, want) || !maps.Equal(copies.container, want) {
		t.Fatalf(".env = %v, container = %v", copies.file, copies.container)
	}
	secrets, err := svc.ReadableSecrets(ctx, "deadbeef")
	if err != nil || len(secrets) != 1 || secrets[0].Key != "PLAIN" {
		t.Fatalf("still stored: %v, %v", secrets, err)
	}

	// Changing a plain secret later keeps the protected ones in place.
	if _, err := svc.SetSecret(ctx, "deadbeef", "OTHER", "readable too"); err != nil {
		t.Fatal(err)
	}
	if copies.file["TOKEN"] != "placeholder" || copies.container["TOKEN"] != "placeholder" || copies.file["OTHER"] == "" {
		t.Fatalf(".env after another change = %v", copies.file)
	}
	// Turning use outside agent runs off removes both variables.
	protected.environment = nil
	if err := svc.RefreshEnvironment(ctx, "deadbeef", []string{"TOKEN", "TOKEN_URL"}); err != nil {
		t.Fatal(err)
	}
	want = map[string]string{"PLAIN": "readable", "OTHER": "readable too"}
	if !maps.Equal(copies.file, want) || !maps.Equal(copies.container, want) {
		t.Fatalf(".env = %v, container = %v", copies.file, copies.container)
	}
}

func TestAMissingContainerIsNotRefreshed(t *testing.T) {
	svc, copies, _ := protectedProject(t, project.ContainerStateMissing)
	copies.err = errors.New("there is no such container")
	if err := svc.RefreshEnvironment(context.Background(), "deadbeef", nil); err != nil {
		t.Fatalf("RefreshEnvironment = %v", err)
	}
	if copies.file["TOKEN"] != "placeholder" {
		t.Fatalf(".env = %v", copies.file)
	}
}

func TestTheContainerProbeIsAskedAboutTheProjectsContainer(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := protectedProject(t, project.ContainerStateRunning)
	if got, err := svc.ContainerAddresses(ctx, "deadbeef"); err != nil || !slices.Equal(got, []string{"10.10.0.7"}) {
		t.Errorf("addresses = %v, %v", got, err)
	}
	if got, err := svc.RequestFromContainer(ctx, "deadbeef", "https://remote.test/"); err != nil || got != 404 {
		t.Errorf("status = %d, %v", got, err)
	}
	without := service.New(&startTestRepository{meta: project.Meta{ID: "deadbeef", ContainerName: "project"}}, service.ContainerDependencies{}, nil, nil)
	if got, err := without.ContainerAddresses(ctx, "deadbeef"); err != nil || len(got) != 0 {
		t.Errorf("addresses without a probe = %v, %v", got, err)
	}
	if _, err := without.RequestFromContainer(ctx, "deadbeef", "https://remote.test/"); err == nil {
		t.Error("a request without a probe succeeded")
	}
}

func TestSetupCanUseProtectedSecretsWhileItRuns(t *testing.T) {
	ctx := coreaccess.ContextWithSystemActor(context.Background())
	for _, fails := range []bool{false, true} {
		protected := &protectedNames{setup: map[string]string{"TOKEN": "placeholder", "TOKEN_URL": "https://remote.test/x"}}
		setup := setupFunc(func(_ context.Context, _ string, env map[string]string) error {
			if env["TOKEN"] != "placeholder" || env["TOKEN_URL"] == "" || env["PLAIN"] != "readable" {
				t.Errorf("setup got %v", env)
			}
			if protected.released != 0 {
				t.Error("the access ended before setup did")
			}
			if fails {
				return errors.New("setup.sh failed")
			}
			return nil
		})
		repository := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusMissing}}
		svc := service.New(repository, service.ContainerDependencies{
			Lifecycle: &startTestLifecycle{state: project.ContainerStateMissing}, Setup: setup,
		}, setupSecrets{values: []project.Secret{{Key: "PLAIN", Value: "readable"}}}, nil)
		svc.SetProtectedSecrets(protected)
		if _, err := svc.Start(ctx, "abcd"); (err != nil) != fails {
			t.Fatalf("start = %v", err)
		}
		if protected.released != 1 {
			t.Fatalf("access released %d times", protected.released)
		}
	}
}
