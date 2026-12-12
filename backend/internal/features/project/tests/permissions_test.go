package tests

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// allowAllAuthorizer lets tests that exercise lifecycle behavior, not
// authorization, call the protected entry points directly.
type allowAllAuthorizer struct{}

func (allowAllAuthorizer) Require(context.Context, coreaccess.Check) error { return nil }

// recordingAuthorizer records every check and answers with a fixed error.
type recordingAuthorizer struct {
	mu     sync.Mutex
	checks []coreaccess.Check
	err    error
}

func (a *recordingAuthorizer) Require(_ context.Context, check coreaccess.Check) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checks = append(a.checks, check)
	return a.err
}

func (a *recordingAuthorizer) recorded() []coreaccess.Check {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]coreaccess.Check(nil), a.checks...)
}

// accessTestRepository is an in-memory AccessRepository.
type accessTestRepository struct {
	mu      sync.Mutex
	members map[project.ID]map[string]bool
}

func (r *accessTestRepository) List(_ context.Context, id project.ID) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for email := range r.members[id] {
		out = append(out, email)
	}
	sort.Strings(out)
	return out, nil
}

func (r *accessTestRepository) Add(_ context.Context, id project.ID, email string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.members == nil {
		r.members = map[project.ID]map[string]bool{}
	}
	if r.members[id] == nil {
		r.members[id] = map[string]bool{}
	}
	r.members[id][email] = true
	return nil
}

func (r *accessTestRepository) Remove(_ context.Context, id project.ID, email string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.members[id], email)
	return nil
}

func (r *accessTestRepository) Set(context.Context, project.ID, []string) error { return nil }

func (r *accessTestRepository) Has(_ context.Context, id project.ID, email string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.members[id][email], nil
}

func (r *accessTestRepository) DeleteAll(context.Context, project.ID) error { return nil }

// missingProjectRepository reports every project as absent.
type missingProjectRepository struct{ *startTestRepository }

func (missingProjectRepository) Get(context.Context, project.ID) (project.Meta, error) {
	return project.Meta{}, project.ErrNotFound
}

func lifecycleCalls(l *startTestLifecycle) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.launchCalls + l.startCalls + l.restartCalls
}

type protectedCall struct {
	name string
	key  coreaccess.Key
	call func(context.Context, *service.Service, project.ID) error
}

func protectedCalls() []protectedCall {
	return []protectedCall{
		{"Start", project.PermissionLifecycleManage, func(ctx context.Context, s *service.Service, id project.ID) error {
			_, err := s.Start(ctx, id)
			return err
		}},
		{"Stop", project.PermissionLifecycleManage, func(ctx context.Context, s *service.Service, id project.ID) error {
			_, err := s.Stop(ctx, id)
			return err
		}},
		{"Restart", project.PermissionLifecycleManage, func(ctx context.Context, s *service.Service, id project.ID) error {
			_, err := s.Restart(ctx, id)
			return err
		}},
		{"RepairNetwork", project.PermissionLifecycleManage, func(ctx context.Context, s *service.Service, id project.ID) error {
			_, err := s.RepairNetwork(ctx, id)
			return err
		}},
		{"ListAccess", project.PermissionAccessManage, func(ctx context.Context, s *service.Service, id project.ID) error {
			_, err := s.ListAccess(ctx, id)
			return err
		}},
		{"AddAccess", project.PermissionAccessManage, func(ctx context.Context, s *service.Service, id project.ID) error {
			return s.AddAccess(ctx, id, "member@example.com")
		}},
		{"RemoveAccess", project.PermissionAccessManage, func(ctx context.Context, s *service.Service, id project.ID) error {
			return s.RemoveAccess(ctx, id, "member@example.com")
		}},
	}
}

func authorizationTestService(authorizer service.Authorizer) (*service.Service, *startTestRepository, *startTestLifecycle) {
	repo := &startTestRepository{meta: project.Meta{
		ID: project.ID("abcd"), Name: "project", ContainerName: "project", Status: project.StatusRunning,
	}}
	lifecycle := &startTestLifecycle{state: project.ContainerStateRunning}
	var options []service.Option
	if authorizer != nil {
		options = append(options, service.WithAuthorizer(authorizer))
	}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, &accessTestRepository{}, options...)
	return svc, repo, lifecycle
}

func TestProtectedEntryPointsRequireTheirPermissionAtProjectScope(t *testing.T) {
	for _, test := range protectedCalls() {
		t.Run(test.name, func(t *testing.T) {
			authorizer := &recordingAuthorizer{}
			svc, _, _ := authorizationTestService(authorizer)

			if err := test.call(context.Background(), svc, "abcd"); err != nil {
				t.Fatalf("%s() error = %v", test.name, err)
			}
			checks := authorizer.recorded()
			want := coreaccess.Check{Permission: test.key, Scope: coreaccess.ProjectScope("abcd")}
			if len(checks) != 1 || checks[0] != want {
				t.Fatalf("checks = %#v, want exactly %#v", checks, want)
			}
		})
	}
}

func TestDeniedCallsStopBeforeAnySideEffect(t *testing.T) {
	for _, test := range protectedCalls() {
		t.Run(test.name, func(t *testing.T) {
			membersRepo := &accessTestRepository{}
			repo := &startTestRepository{meta: project.Meta{ID: "abcd", Status: project.StatusRunning, ContainerName: "project"}}
			lifecycle := &startTestLifecycle{state: project.ContainerStateRunning}
			svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, membersRepo, service.WithAuthorizer(&recordingAuthorizer{err: coreaccess.ErrDenied}))

			err := test.call(context.Background(), svc, "abcd")
			if !errors.Is(err, coreaccess.ErrDenied) {
				t.Fatalf("%s() error = %v, want ErrDenied", test.name, err)
			}
			if repo.meta.Status != project.StatusRunning {
				t.Fatalf("status = %q, want the project untouched", repo.meta.Status)
			}
			if calls := lifecycleCalls(lifecycle); calls != 0 {
				t.Fatalf("container lifecycle was called %d times after a denial", calls)
			}
			members, _ := membersRepo.List(context.Background(), "abcd")
			if len(members) != 0 {
				t.Fatalf("members = %v, want the access list untouched", members)
			}
		})
	}
}

func TestAuthorizationPrecedesDomainErrors(t *testing.T) {
	// A caller who may not manage a project must not learn whether it exists.
	svc := service.New(
		missingProjectRepository{&startTestRepository{}},
		service.ContainerDependencies{}, nil, &accessTestRepository{},
		service.WithAuthorizer(&recordingAuthorizer{err: coreaccess.ErrDenied}),
	)

	for _, test := range protectedCalls() {
		err := test.call(context.Background(), svc, "beef")
		if !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatalf("%s() on a missing project error = %v, want ErrDenied", test.name, err)
		}
	}
}

func TestMalformedIdentifiersKeepTheirErrorAndSkipAuthorization(t *testing.T) {
	for _, test := range protectedCalls() {
		t.Run(test.name, func(t *testing.T) {
			authorizer := &recordingAuthorizer{}
			svc, _, _ := authorizationTestService(authorizer)

			if err := test.call(context.Background(), svc, "../x"); !errors.Is(err, project.ErrInvalidID) {
				t.Fatalf("%s() error = %v, want ErrInvalidID", test.name, err)
			}
			if len(authorizer.recorded()) != 0 {
				t.Fatal("a malformed id reached the authorizer")
			}
		})
	}
}

func TestServiceWithoutAnAuthorizerFailsClosed(t *testing.T) {
	system := coreaccess.ContextWithSystemActor(context.Background())
	user := coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("member@example.com"))

	for _, test := range protectedCalls() {
		t.Run(test.name, func(t *testing.T) {
			svc, _, _ := authorizationTestService(nil)

			if err := test.call(context.Background(), svc, "abcd"); !errors.Is(err, coreaccess.ErrActorRequired) {
				t.Fatalf("no actor: error = %v, want ErrActorRequired", err)
			}
			if err := test.call(user, svc, "abcd"); !errors.Is(err, coreaccess.ErrDenied) {
				t.Fatalf("human actor: error = %v, want ErrDenied", err)
			}
			if err := test.call(system, svc, "abcd"); err != nil {
				t.Fatalf("system actor: error = %v, want nil", err)
			}
		})
	}
}

func TestAccessManagementKeepsItsDomainInvariantsAfterAuthorization(t *testing.T) {
	svc, _, _ := authorizationTestService(allowAllAuthorizer{})

	if err := svc.AddAccess(context.Background(), "abcd", "  "); err == nil ||
		!strings.Contains(err.Error(), "empty email") {
		t.Fatalf("AddAccess(empty email) error = %v, want the domain validation error", err)
	}
	if err := svc.AddAccess(context.Background(), "abcd", "Member@Example.com"); err != nil {
		t.Fatal(err)
	}
	members, err := svc.ListAccess(context.Background(), "abcd")
	if err != nil || len(members) != 1 || members[0] != "member@example.com" {
		t.Fatalf("ListAccess() = %v, %v; want the normalized member", members, err)
	}
}

func TestPermissionDefinitionsRegisterCleanly(t *testing.T) {
	registry, err := coreaccess.NewRegistry(service.PermissionDefinitions())
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	for _, key := range []coreaccess.Key{project.PermissionLifecycleManage, project.PermissionAccessManage} {
		definition, ok := registry.Lookup(key)
		if !ok {
			t.Fatalf("%s was not registered", key)
		}
		if definition.Baseline != coreaccess.BaselineProjectMember || !definition.Delegable ||
			len(definition.Scopes) != 1 || definition.Scopes[0] != coreaccess.ScopeProject {
			t.Fatalf("%s = %#v, want a delegable project-scoped member-baseline permission", key, definition)
		}
	}
}

func TestBoundPermissionRejectsMalformedIDWithoutConsultingAuthorizer(t *testing.T) {
	authorizer := &recordingAuthorizer{}
	svc, _, _ := authorizationTestService(authorizer)
	ctx := coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("u@example.com"))

	for name, bound := range map[string]func(context.Context, project.ID) error{
		"lifecycle": func(ctx context.Context, id project.ID) error { _, err := svc.Stop(ctx, id); return err },
		"access":    func(ctx context.Context, id project.ID) error { _, err := svc.ListAccess(ctx, id); return err },
	} {
		for _, id := range []project.ID{"", "../x", "a/b"} {
			if err := bound(ctx, id); !errors.Is(err, project.ErrInvalidID) {
				t.Fatalf("%s(%q): error = %v, want ErrInvalidID", name, id, err)
			}
		}
	}
	if n := len(authorizer.recorded()); n != 0 {
		t.Fatalf("authorizer was called %d times; want 0 (malformed IDs must not reach it)", n)
	}
}

func TestBoundPermissionWithoutInjectedAuthorizerDenies(t *testing.T) {
	svc := service.New(nil, service.ContainerDependencies{}, nil, &accessTestRepository{})

	for name, bound := range map[string]func(context.Context, project.ID) error{
		"lifecycle": func(ctx context.Context, id project.ID) error { _, err := svc.Stop(ctx, id); return err },
		"access":    func(ctx context.Context, id project.ID) error { _, err := svc.ListAccess(ctx, id); return err },
	} {
		if err := bound(coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("u@example.com")), "abcd"); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatalf("%s: user error = %v, want ErrDenied", name, err)
		}
		if err := bound(context.Background(), "abcd"); !errors.Is(err, coreaccess.ErrActorRequired) {
			t.Fatalf("%s: anonymous error = %v, want ErrActorRequired", name, err)
		}
	}
}

func TestProjectCreationChecksPlatformPermissionBeforeProvisioning(t *testing.T) {
	a := &recordingAuthorizer{err: coreaccess.ErrDenied}
	s := service.New(nil, service.ContainerDependencies{}, nil, nil, service.WithAuthorizer(a))
	if _, err := s.Create(context.Background(), service.CreateInput{Name: "Denied"}, "member@example.com"); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("Create: %v", err)
	}
	if len(a.checks) != 1 || a.checks[0] != (coreaccess.Check{Permission: project.PermissionCreate, Scope: coreaccess.PlatformScope()}) {
		t.Fatalf("checks = %v", a.checks)
	}
	// Nil dependencies would panic if any repository/provisioning work ran.
	s = service.New(nil, service.ContainerDependencies{}, nil, nil)
	if _, err := s.Create(context.Background(), service.CreateInput{Name: "No actor"}, "member@example.com"); !errors.Is(err, coreaccess.ErrActorRequired) {
		t.Fatalf("missing actor: %v", err)
	}
}
