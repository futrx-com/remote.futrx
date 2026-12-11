package tests

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// svcAccounts answers who is registered and who administers the server.
type svcAccounts struct {
	registered, admin             map[string]bool
	registeredErr, adminErr       error
	registeredAsked, adminAskedOf []string
}

func (a *svcAccounts) IsRegistered(_ context.Context, email string) (bool, error) {
	a.registeredAsked = append(a.registeredAsked, email)
	return a.registered[email], a.registeredErr
}

func (a *svcAccounts) IsAdmin(_ context.Context, email string) (bool, error) {
	a.adminAskedOf = append(a.adminAskedOf, email)
	return a.admin[email], a.adminErr
}

// svcProjectDirectory lists projects per caller: administrators see every
// project, members only theirs.
type svcProjectDirectory struct {
	all     []projectservice.Meta
	members map[string][]string
	err     error
	asked   []bool
}

func (d *svcProjectDirectory) ListVisible(_ context.Context, email string, isAdmin bool) ([]projectservice.Meta, error) {
	d.asked = append(d.asked, isAdmin)
	if d.err != nil {
		return nil, d.err
	}
	if isAdmin {
		return d.all, nil
	}
	var visible []projectservice.Meta
	for _, meta := range d.all {
		for _, id := range d.members[email] {
			if string(meta.ID) == id {
				visible = append(visible, meta)
			}
		}
	}
	return visible, nil
}

func svcVisibilityFixture() (*svcAccounts, *svcProjectDirectory) {
	accounts := &svcAccounts{
		registered: map[string]bool{"member@example.com": true, "admin@example.com": true},
		admin:      map[string]bool{"admin@example.com": true},
	}
	projects := &svcProjectDirectory{
		all: []projectservice.Meta{
			{ID: "p1", Slug: "alpha"},
			{ID: "p2", Slug: "beta"},
		},
		members: map[string][]string{"member@example.com": {"p2"}},
	}
	return accounts, projects
}

func TestWebProjectsAreTheRegisteredCallersVisibleProjects(t *testing.T) {
	accounts, projects := svcVisibilityFixture()
	s := service.New(&svcFakeRegistry{}, &svcFakeStore{}, nil, nil, nil, service.WithProjectVisibility(accounts, projects))
	ctx := context.Background()

	if !s.ProjectVisibilityAvailable() {
		t.Fatal("visibility unavailable with both directories")
	}
	member, err := s.WebProjects(ctx, svcCaller("member@example.com", false))
	if err != nil || !reflect.DeepEqual(member, []service.WebProject{{ID: "p2", Slug: "beta"}}) {
		t.Fatalf("member projects = %+v, %v", member, err)
	}
	// The administrator flag is read again rather than trusted from the caller.
	admin, err := s.WebProjects(ctx, svcCaller("admin@example.com", false))
	if err != nil || len(admin) != 2 {
		t.Fatalf("admin projects = %+v, %v", admin, err)
	}
	if _, err := s.WebProjects(ctx, svcCaller("stranger@example.com", false)); !errors.Is(err, applications.ErrNotRegistered) {
		t.Fatalf("unregistered caller = %v, want ErrNotRegistered", err)
	}
	accounts.registeredErr = svcErr
	if _, err := s.WebProjects(ctx, svcCaller("member@example.com", false)); !errors.Is(err, applications.ErrNotRegistered) {
		t.Fatalf("registration lookup failure = %v, want ErrNotRegistered", err)
	}
}

func TestVisibleProjectsReportDirectoryFailures(t *testing.T) {
	accounts, projects := svcVisibilityFixture()
	s := service.New(&svcFakeRegistry{}, &svcFakeStore{}, nil, nil, nil, service.WithProjectVisibility(accounts, projects))
	ctx := context.Background()

	visible, err := s.VisibleProjects(ctx, svcCaller("member@example.com", true))
	if err != nil || len(visible) != 1 {
		t.Fatalf("a caller's own admin claim widened what it sees: %+v %v", visible, err)
	}
	accounts.adminErr = svcErr
	if _, err := s.VisibleProjects(ctx, svcCaller("member@example.com", false)); !errors.Is(err, applications.ErrProjectAccessUnavailable) {
		t.Fatalf("admin lookup failure = %v, want ErrProjectAccessUnavailable", err)
	}
	accounts.adminErr = nil
	projects.err = svcErr
	if _, err := s.VisibleProjects(ctx, svcCaller("member@example.com", false)); !errors.Is(err, applications.ErrProjectAccessUnavailable) {
		t.Fatalf("project listing failure = %v, want ErrProjectAccessUnavailable", err)
	}
}

// The UI extensions a caller loads are the global ones and those of every
// project the caller sees; without the directories only the global ones.
func TestVisibleUIExtensionsFollowTheCallersProjects(t *testing.T) {
	accounts, projects := svcVisibilityFixture()
	store := &svcFakeStore{
		global: []service.Instance{svcInstance("global-app", "", applications.StatusRunning)},
		byProject: map[string][]service.Instance{
			"p1": {svcInstance("alpha-app", "p1", applications.StatusRunning)},
			"p2": {svcInstance("beta-app", "p2", applications.StatusRunning)},
		},
	}
	registry := &svcFakeRegistry{withUI: []string{"global-app", "alpha-app", "beta-app"}}
	ctx := context.Background()

	s := service.New(registry, store, nil, nil, nil, service.WithProjectVisibility(accounts, projects))
	ids := func(extensions []service.UIExtension) []string {
		var out []string
		for _, extension := range extensions {
			out = append(out, extension.Application.ID)
		}
		return out
	}
	member, err := s.VisibleUIExtensions(ctx, svcCaller("member@example.com", false))
	if err != nil || !reflect.DeepEqual(ids(member), []string{"global-app", "beta-app"}) {
		t.Fatalf("member extensions = %v, %v", ids(member), err)
	}
	admin, err := s.VisibleUIExtensions(ctx, svcCaller("admin@example.com", true))
	if err != nil || !reflect.DeepEqual(ids(admin), []string{"global-app", "alpha-app", "beta-app"}) {
		t.Fatalf("admin extensions = %v, %v", ids(admin), err)
	}

	projects.err = svcErr
	if _, err := s.VisibleUIExtensions(ctx, svcCaller("member@example.com", false)); !errors.Is(err, svcErr) {
		t.Fatalf("directory failure = %v", err)
	}

	without := service.New(registry, store, nil, nil, nil)
	if without.ProjectVisibilityAvailable() {
		t.Fatal("visibility available without directories")
	}
	global, err := without.VisibleUIExtensions(ctx, svcCaller("admin@example.com", true))
	if err != nil || !reflect.DeepEqual(ids(global), []string{"global-app"}) {
		t.Fatalf("extensions without directories = %v, %v", ids(global), err)
	}
}
