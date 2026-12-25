package tests

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

// protectedNames protects the names it holds.
type protectedNames struct {
	// mu is for the race detector, which cannot see the lock on a file.
	mu      sync.Mutex
	names   map[string]bool
	deleted project.ID
	err     error
	// environment is for terminals and services, setup for the setup script.
	environment, setup map[string]string
	released           int
	postponed          int
}

func (p *protectedNames) Postpone(project.ID) { p.postponed++ }

func (p *protectedNames) Protects(_ context.Context, _ project.ID, key string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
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
	// A damaged vault does not take the plain secrets with it.
	protected.err = errors.New("disk error")
	if _, err := svc.SetSecret(ctx, "deadbeef", "OTHER", "changed"); err != nil {
		t.Fatalf("SetSecret without an answer = %v", err)
	}
	if err := svc.Delete(ctx, "deadbeef"); err != nil || protected.deleted != "deadbeef" || !repository.deleted {
		t.Fatalf("delete = %v, protected secrets of %q", err, protected.deleted)
	}
}

// envCopies keeps the two copies of a project's variables: its .env file and
// its container's environment.
type envCopies struct {
	mu sync.Mutex
	service.SecretsRepository
	file      map[string]string
	container map[string]string
	err       error
}

func (c *envCopies) WriteWorkspaceEnv(_ string, secrets []project.Secret) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.file = map[string]string{}
	for _, secret := range secrets {
		c.file[secret.Key] = secret.Value
	}
	return nil
}

func (c *envCopies) ApplyDiff(_ context.Context, _ string, set map[string]string, unset []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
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

func (p *probeAnswers) Request(_ context.Context, name, url string) error {
	p.asked = append(p.asked, name+" "+url)
	return nil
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

	protect := func(readable []project.Secret) ([]string, error) {
		if len(readable) != 2 || readable[1].Key != "TOKEN" || readable[1].Value != "a real value" {
			t.Errorf("offered %d secrets", len(readable))
		}
		return []string{"TOKEN"}, nil
	}

	// Until the placeholder is in the container, the stored value stays.
	copies.err = errors.New("lxd did not answer")
	if err := svc.MoveSecrets(ctx, "deadbeef", protect); !errors.Is(err, copies.err) {
		t.Fatalf("MoveSecrets = %v", err)
	}
	copies.err = nil
	protected.err = errors.New("disk error")
	if err := svc.MoveSecrets(ctx, "deadbeef", protect); !errors.Is(err, protected.err) {
		t.Fatalf("MoveSecrets with a damaged vault = %v", err)
	}
	protected.err = nil
	// It is brought up to date later, even if nothing is left to move then.
	if protected.postponed != 2 {
		t.Fatalf("postponed %d times", protected.postponed)
	}
	refused := errors.New("not stored")
	if err := svc.MoveSecrets(ctx, "deadbeef", func([]project.Secret) ([]string, error) { return []string{"TOKEN"}, refused }); !errors.Is(err, refused) {
		t.Fatalf("MoveSecrets of a value that was not stored = %v", err)
	}
	if kept, err := svc.HasSecret(ctx, "deadbeef", "TOKEN"); err != nil || !kept {
		t.Fatalf("the stored value is gone: %v", err)
	}

	if err := svc.MoveSecrets(ctx, "deadbeef", protect); err != nil {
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
	// Nor does deleting a plain one of the same name, as after a move that
	// stopped halfway.
	if err := svc.DeleteSecret(ctx, "deadbeef", "TOKEN"); err != nil || copies.container["TOKEN"] != "placeholder" || copies.file["TOKEN"] != "placeholder" {
		t.Fatalf("container after deleting the plain copy = %v, %v", copies.container, err)
	}
	// A name that is in use again is not removed, however late that comes.
	if err := svc.RefreshEnvironment(ctx, "deadbeef", []string{"OTHER", "GONE"}); err != nil || copies.container["OTHER"] == "" {
		t.Fatalf("a variable in use was removed: %v", err)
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
	if err := svc.RequestFromContainer(ctx, "deadbeef", "https://remote.test/"); err != nil {
		t.Error(err)
	}
	without := service.New(&startTestRepository{meta: project.Meta{ID: "deadbeef", ContainerName: "project"}}, service.ContainerDependencies{}, nil, nil)
	if got, err := without.ContainerAddresses(ctx, "deadbeef"); err != nil || len(got) != 0 {
		t.Errorf("addresses without a probe = %v, %v", got, err)
	}
	if err := without.RequestFromContainer(ctx, "deadbeef", "https://remote.test/"); err == nil {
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

func TestNothingChangesASecretWhileItMoves(t *testing.T) {
	ctx := context.Background()
	svc, copies, protected := protectedProject(t, project.ContainerStateRunning)
	changed := make(chan error, 3)
	err := svc.MoveSecrets(ctx, "deadbeef", func([]project.Secret) ([]string, error) {
		go func() {
			_, err := svc.SetSecret(ctx, "deadbeef", "TOKEN", "a newer value")
			changed <- err
		}()
		go func() { changed <- svc.RefreshEnvironment(ctx, "deadbeef", nil) }()
		go func() { _, err := svc.SetSecret(ctx, "deadbeef", "OTHER", "readable"); changed <- err }()
		select {
		case <-changed:
			t.Error("a change did not wait for the move")
		case <-time.After(50 * time.Millisecond):
		}
		// A caller who gives up stops waiting.
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if err := svc.DeleteSecret(canceled, "deadbeef", "TOKEN"); !errors.Is(err, context.Canceled) {
			t.Errorf("a canceled change = %v", err)
		}
		protected.mu.Lock()
		defer protected.mu.Unlock()
		protected.names["TOKEN"] = true
		return []string{"TOKEN"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	refused := 0
	for range 3 {
		if err := <-changed; errors.Is(err, project.ErrSecretProtected) {
			refused++
		} else if err != nil {
			t.Error(err)
		}
	}
	// The one who was a moment late is told, instead of storing a value that
	// agents can read again.
	if refused != 1 || copies.container["TOKEN"] != "placeholder" || copies.file["TOKEN"] != "placeholder" || copies.container["OTHER"] != "readable" {
		t.Fatalf("%d refused, container = %v, .env = %v", refused, copies.container, copies.file)
	}
}

func TestPlainSecretsWorkWhileTheVaultIsDamaged(t *testing.T) {
	ctx := context.Background()
	svc, copies, protected := protectedProject(t, project.ContainerStateRunning)
	protected.err = errors.New("the file is damaged")
	if _, err := svc.SetSecret(ctx, "deadbeef", "OTHER", "readable too"); err != nil {
		t.Fatal(err)
	}
	if copies.file["OTHER"] != "readable too" || copies.container["OTHER"] != "readable too" {
		t.Fatalf(".env = %v, container = %v", copies.file, copies.container)
	}
	if err := svc.DeleteSecret(ctx, "deadbeef", "PLAIN"); err != nil {
		t.Fatal(err)
	}
	if _, left := copies.file["PLAIN"]; left {
		t.Fatal("a deleted secret is still in .env")
	}
	// Nothing may count as up to date, though.
	if err := svc.RefreshEnvironment(ctx, "deadbeef", nil); !errors.Is(err, protected.err) {
		t.Fatalf("RefreshEnvironment = %v", err)
	}
}

func TestAProjectStartsWhileTheVaultIsDamaged(t *testing.T) {
	ctx := coreaccess.ContextWithSystemActor(context.Background())
	copies := &envCopies{container: map[string]string{}}
	ran := false
	repository := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusMissing}}
	svc := service.New(repository, service.ContainerDependencies{
		Lifecycle: &startTestLifecycle{state: project.ContainerStateMissing}, Environment: copies,
		Setup: setupFunc(func(_ context.Context, _ string, env map[string]string) error {
			ran = env["PLAIN"] == "readable"
			return nil
		}),
	}, setupSecrets{values: []project.Secret{{Key: "PLAIN", Value: "readable"}}}, nil)
	svc.SetProtectedSecrets(&protectedNames{err: errors.New("the file is damaged")})
	if _, err := svc.Start(ctx, "abcd"); err != nil {
		t.Fatalf("start = %v", err)
	}
	if !ran || copies.container["PLAIN"] != "readable" {
		t.Fatalf("setup ran with its plain secret: %v, container = %v", ran, copies.container)
	}
}

func TestANewContainerThatMissedItsVariablesGetsThemLater(t *testing.T) {
	ctx := coreaccess.ContextWithSystemActor(context.Background())
	copies := &envCopies{container: map[string]string{}, err: errors.New("lxd did not answer")}
	protected := &protectedNames{}
	repository := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusMissing}}
	svc := service.New(repository, service.ContainerDependencies{
		Lifecycle: &startTestLifecycle{state: project.ContainerStateMissing}, Environment: copies,
	}, setupSecrets{values: []project.Secret{{Key: "PLAIN", Value: "readable"}}}, nil)
	svc.SetProtectedSecrets(protected)
	if _, err := svc.Start(ctx, "abcd"); err != nil || protected.postponed != 1 {
		t.Fatalf("start = %v, postponed %d times", err, protected.postponed)
	}
}

func TestAnotherProcessWaitsForAChangeOfTheVariables(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	// Two stores over one folder are what two processes have.
	server, update := newSecretStore(t, dir), newSecretStore(t, dir)
	release, err := server.LockChanges(ctx, "deadbeef")
	if err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 60*time.Millisecond)
	defer cancel()
	if _, err := update.LockChanges(short, "deadbeef"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a second lock = %v", err)
	}
	if other, err := update.LockChanges(ctx, "cafecafe"); err != nil {
		t.Fatalf("another project = %v", err)
	} else {
		other()
	}
	release()
	again, err := update.LockChanges(ctx, "deadbeef")
	if err != nil {
		t.Fatal(err)
	}
	// Deleting the project removes the file, and the next lock still counts.
	if err := update.DeleteAll(ctx, "deadbeef"); err != nil {
		t.Fatal(err)
	}
	defer again()
	first, err := server.LockChanges(ctx, "deadbeef")
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	short, cancel = context.WithTimeout(ctx, 60*time.Millisecond)
	defer cancel()
	if _, err := update.LockChanges(short, "deadbeef"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a lock after a new file = %v", err)
	}
}
