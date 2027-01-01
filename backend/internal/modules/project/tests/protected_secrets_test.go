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
	mu          sync.Mutex
	names       map[string]bool
	deleted     project.ID
	err         error
	environment map[string]string
	postponed   int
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

func (p *protectedNames) Guide(context.Context, project.ID) (string, error) { return "", p.err }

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

func TestVariableReviewChecksTheAgeWithoutChangingVariables(t *testing.T) {
	ctx := context.Background()
	svc, copies, _ := protectedProject(t, project.ContainerStateRunning)
	stored, err := svc.ListSecrets(ctx, "deadbeef")
	if err != nil || len(stored) != 2 {
		t.Fatalf("list variables: %v", err)
	}
	first := min(stored[0].UpdatedAt, stored[1].UpdatedAt)
	for before, want := range map[int64]bool{first: false, first + 1: true} {
		if got, err := svc.HasVariablesBefore(ctx, "deadbeef", before); err != nil || got != want {
			t.Fatalf("found older variables = %v, %v", got, err)
		}
	}
	after, err := svc.ListSecrets(ctx, "deadbeef")
	if err != nil || !slices.Equal(stored, after) || copies.file["TOKEN"] != "a real value" || copies.container["TOKEN"] != "a real value" {
		t.Fatal("review changed the stored variables or their copies")
	}
}

func TestRefreshKeepsProtectedNamesWhenVariablesChange(t *testing.T) {
	ctx := context.Background()
	svc, copies, protected := protectedProject(t, project.ContainerStateRunning)
	if err := svc.RefreshEnvironment(ctx, "deadbeef", nil); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"PLAIN": "readable", "TOKEN": "placeholder", "TOKEN_URL": "https://remote.test/x"}
	if !maps.Equal(copies.file, want) || !maps.Equal(copies.container, want) {
		t.Fatalf(".env = %v, container = %v", copies.file, copies.container)
	}
	// Changing a plain secret later keeps the protected ones in place.
	if _, err := svc.SetSecret(ctx, "deadbeef", "OTHER", "readable too"); err != nil {
		t.Fatal(err)
	}
	if copies.file["TOKEN"] != "placeholder" || copies.container["TOKEN"] != "placeholder" || copies.file["OTHER"] == "" {
		t.Fatalf(".env after another change = %v", copies.file)
	}
	// Deleting a plain variable must preserve a placeholder of the same name.
	if err := svc.DeleteSecret(ctx, "deadbeef", "TOKEN"); err != nil || copies.container["TOKEN"] != "placeholder" || copies.file["TOKEN"] != "placeholder" {
		t.Fatalf("container after deleting the plain copy = %v, %v", copies.container, err)
	}
	// A name that is in use again is not removed, however late that comes.
	if err := svc.RefreshEnvironment(ctx, "deadbeef", []string{"OTHER", "GONE"}); err != nil || copies.container["OTHER"] == "" {
		t.Fatalf("a variable in use was removed: %v", err)
	}
	// Deleting the protected secret removes both variables.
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
	without := service.New(&startTestRepository{meta: project.Meta{ID: "deadbeef", ContainerName: "project"}}, service.ContainerDependencies{}, nil, nil)
	if got, err := without.ContainerAddresses(ctx, "deadbeef"); err != nil || len(got) != 0 {
		t.Errorf("addresses without a probe = %v, %v", got, err)
	}

}

func TestSetupCanUseProtectedSecrets(t *testing.T) {
	ctx := coreaccess.ContextWithSystemActor(context.Background())
	var got map[string]string
	setup := setupFunc(func(_ context.Context, _ string, env map[string]string) error {
		got = env
		return nil
	})
	repository := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusMissing}}
	svc := service.New(repository, service.ContainerDependencies{
		Lifecycle: &startTestLifecycle{state: project.ContainerStateMissing}, Setup: setup,
	}, setupSecrets{values: []project.Secret{{Key: "PLAIN", Value: "readable"}}}, nil)
	svc.SetProtectedSecrets(&protectedNames{environment: map[string]string{"TOKEN": "placeholder", "TOKEN_URL": "https://remote.test/x"}})
	if _, err := svc.Start(ctx, "abcd"); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"PLAIN": "readable", "TOKEN": "placeholder", "TOKEN_URL": "https://remote.test/x"}; !maps.Equal(got, want) {
		t.Fatalf("setup got %v", got)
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
