package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

// membershipAccess answers HasAccess from a fixed set of "<project>/<email>"
// pairs.
type membershipAccess struct {
	members map[string]bool
}

func (a membershipAccess) HasAccess(_ context.Context, id project.ID, email string) (bool, error) {
	return a.members[string(id)+"/"+email], nil
}

func TestProjectMembershipAdaptsTheProjectService(t *testing.T) {
	membership := projectMembership{projects: membershipAccess{members: map[string]bool{"beefcafe/member@example.com": true}}}

	for name, test := range map[string]struct {
		project, email string
		want           bool
	}{
		"a member":                       {"beefcafe", "member@example.com", true},
		"email case and padding ignored": {"beefcafe", "  Member@Example.com ", true},
		"another project":                {"deadbeef", "member@example.com", false},
		"a non-member":                   {"beefcafe", "other@example.com", false},
		"an empty email":                 {"beefcafe", " ", false},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := membership.HasAccess(context.Background(), test.project, test.email)
			if err != nil || got != test.want {
				t.Fatalf("HasAccess() = %v, %v; want %v", got, err, test.want)
			}
		})
	}

	got, err := (projectMembership{}).HasAccess(context.Background(), "beefcafe", "member@example.com")
	if err != nil || got {
		t.Fatalf("HasAccess() without a project service = %v, %v; want false", got, err)
	}
}

func TestPermissionCatalogRegistersEveryProjectPermission(t *testing.T) {
	registry, err := rbac.NewRegistry(permissionDefinitions()...)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []rbac.Key{
		project.PermissionLifecycleManage, project.PermissionAccessManage,
		rbac.PermissionAssignmentsManage, rbac.PermissionRolesManage,
		harnessauth.PermissionAccountUse, harnessauth.PermissionAccountsManage,
	} {
		if _, ok := registry.Lookup(key); !ok {
			t.Errorf("%s is not registered by the composition root", key)
		}
	}
}

// An empty policy starts; a corrupt policy file or an unregistered permission
// key refuses to.
type testIdentity struct{}

func (testIdentity) IsAdmin(context.Context, string) (bool, error)      { return false, nil }
func (testIdentity) IsRegistered(context.Context, string) (bool, error) { return true, nil }

func TestPermissionServiceStartupValidatesThePolicy(t *testing.T) {
	build := func(t *testing.T, content string) error {
		t.Helper()
		dir := t.TempDir()
		if content != "" {
			if err := os.WriteFile(filepath.Join(dir, "permissions.json"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		_, err := newPermissionService(context.Background(), dir, testIdentity{}, nil)
		return err
	}

	if err := build(t, ""); err != nil {
		t.Fatalf("empty policy error = %v, want start", err)
	}
	if err := build(t, "{not json"); err == nil {
		t.Fatal("corrupt permissions.json started, want refusal")
	}
	unknown := `{"version":1,"assignments":[{"id":"a1","createdBy":"admin@example.com","createdAt":1,"userEmail":"a@example.com","permission":"nope.thing.do","effect":"allow","scope":{"kind":"platform"}}]}`
	if err := build(t, unknown); !errors.Is(err, rbac.ErrInvalidState) {
		t.Fatalf("unknown permission key error = %v, want ErrInvalidState", err)
	}
}

// staticCatalog is an application catalog of fixed entries.
type staticCatalog []applicationsservice.Application

func (c staticCatalog) List() []applicationsservice.Application { return c }
func (c staticCatalog) Get(string) (applicationsservice.Application, bool) {
	return applicationsservice.Application{}, false
}
func (staticCatalog) UIAsset(string, string) ([]byte, bool) { return nil, false }

func TestBootRegistersCatalogPermissionsAndKeepsStoredRules(t *testing.T) {
	dir := t.TempDir()
	// A rule stored for an application that is not installed starts inert.
	stored := `{"version":1,"assignments":[{"id":"a1","createdBy":"admin@example.com","createdAt":1,"userEmail":"a@example.com","permission":"app.gone.export","effect":"allow","scope":{"kind":"platform"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "permissions.json"), []byte(stored), 0o600); err != nil {
		t.Fatal(err)
	}
	service, err := newPermissionService(context.Background(), dir, testIdentity{}, nil)
	if err != nil {
		t.Fatalf("a rule for an uninstalled application refused startup: %v", err)
	}

	catalog := staticCatalog{{
		ID: "example", Name: "Example", Version: "1",
		Permissions: []applicationsservice.ApplicationPermission{{Action: "export", Description: "Export.", Scope: "project"}},
	}}
	var output bytes.Buffer
	log.SetOutput(&output)
	defer log.SetOutput(os.Stderr)
	if err := registerApplicationPermissions(service, catalog); err != nil {
		t.Fatal(err)
	}
	if want := "registered 1 permission keys from 1 applications declaring permissions"; !strings.Contains(output.String(), want) {
		t.Fatalf("boot log = %q, want it to contain %q", output.String(), want)
	}
	definitions, err := service.Definitions(rbac.ContextWithSystemActor(context.Background()))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, definition := range definitions {
		found = found || definition.Key == "app.example.export"
	}
	if !found {
		t.Fatal("boot did not register app.example.export")
	}
}
