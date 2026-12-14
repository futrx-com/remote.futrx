package tests

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

type svcWorkspacePolicy struct {
	checks []coreaccess.Check
	err    error
}

func (p *svcWorkspacePolicy) Require(_ context.Context, check coreaccess.Check) error {
	p.checks = append(p.checks, check)
	return p.err
}

// svcAuditRecorder keeps every audit entry.
type svcAuditRecorder struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

func (r *svcAuditRecorder) Record(_ context.Context, entry coreaudit.Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, entry)
}

func TestFileManagerWebAccessRequiresFilesPermission(t *testing.T) {
	store := &svcFakeStore{
		global: []applications.Instance{{ID: "files-global", ApplicationID: "file-manager", Scope: applications.ScopeGlobal}},
		byProject: map[string][]applications.Instance{"beef": {
			{ID: "files-project", ApplicationID: "file-manager", Scope: applications.ScopeProject, ProjectID: "beef"},
		}},
	}
	for _, tc := range []struct {
		instance string
		want     coreaccess.Check
	}{
		{"files-project", coreaccess.Check{Permission: "workspace.files.use", Scope: coreaccess.ProjectScope("beef")}},
		{"files-global", coreaccess.Check{Permission: "workspace.hostfiles.use", Scope: coreaccess.PlatformScope()}},
	} {
		t.Run(tc.instance, func(t *testing.T) {
			policy := &svcWorkspacePolicy{err: coreaccess.ErrDenied}
			s := service.New(nil, store, nil, nil, nil, service.WithWorkspaceAccess(workspaceaccessservice.New(policy)))
			if err := s.RequireWebAccess(context.Background(), tc.instance); !errors.Is(err, coreaccess.ErrDenied) {
				t.Fatalf("denied RequireWebAccess = %v", err)
			}
			if len(policy.checks) != 1 || policy.checks[0] != tc.want {
				t.Fatalf("checks = %v, want %v", policy.checks, tc.want)
			}
			policy.err = nil
			if err := s.RequireWebAccess(context.Background(), tc.instance); err != nil {
				t.Fatalf("allowed RequireWebAccess = %v", err)
			}
		})
	}
}

// The IDE and the terminal exist only inside a project; anything else is open
// to whoever reached its route. Every decision on a workspace application is
// audited with the actor that asked.
func TestWorkspaceApplicationsAreCheckedAndAudited(t *testing.T) {
	store := &svcFakeStore{
		global: []applications.Instance{
			{ID: "ide-global", ApplicationID: "code-server", Scope: applications.ScopeGlobal},
			{ID: "terminal-global", ApplicationID: "terminal", Scope: applications.ScopeGlobal},
			{ID: "database", ApplicationID: "db", Scope: applications.ScopeGlobal},
		},
		byProject: map[string][]applications.Instance{"beef": {
			{ID: "ide", ApplicationID: "code-server", Scope: applications.ScopeProject, ProjectID: "beef"},
			{ID: "terminal", ApplicationID: "terminal", Scope: applications.ScopeProject, ProjectID: "beef"},
		}},
	}
	policy := &svcWorkspacePolicy{}
	audit := &svcAuditRecorder{}
	s := service.New(svcMapRegistry{"db": {ID: "db"}}, store, nil, nil, nil,
		service.WithWorkspaceAccess(workspaceaccessservice.New(policy)), service.WithAudit(audit))
	ctx := coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("User@Example.com"))

	for _, id := range []string{"ide", "terminal", "database"} {
		if err := s.RequireWebAccess(ctx, id); err != nil {
			t.Fatalf("RequireWebAccess(%s) = %v", id, err)
		}
	}
	if len(policy.checks) != 2 || policy.checks[0].Scope != coreaccess.ProjectScope("beef") || policy.checks[1].Scope != coreaccess.ProjectScope("beef") {
		t.Fatalf("checks = %+v, want the IDE's and the terminal's in the project", policy.checks)
	}
	for _, id := range []string{"ide-global", "terminal-global"} {
		if err := s.RequireWebAccess(ctx, id); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatalf("RequireWebAccess(%s) outside a project = %v, want denied", id, err)
		}
	}
	if len(policy.checks) != 2 {
		t.Fatalf("a global workspace application reached the policy: %+v", policy.checks)
	}
	if err := s.RequireWebAccess(ctx, "missing"); !errors.Is(err, applications.ErrNotFound) {
		t.Fatalf("missing instance = %v", err)
	}

	if len(audit.entries) != 4 {
		t.Fatalf("audit entries = %+v, want one per workspace application decision", audit.entries)
	}
	for index, entry := range audit.entries {
		wantOK := index < 2
		if entry.Action != coreaudit.ActionWorkspaceApplicationOpen || entry.OK != wantOK || entry.Actor.Email != "user@example.com" {
			t.Errorf("entry %d = %+v", index, entry)
		}
		if !wantOK && entry.Error != "workspace access denied" {
			t.Errorf("denied entry %d carries %q", index, entry.Error)
		}
	}
	if audit.entries[0].Target.ID != "beef" || audit.entries[0].Meta["instanceId"] != "ide" {
		t.Errorf("first entry target = %+v meta = %+v", audit.entries[0].Target, audit.entries[0].Meta)
	}

	broken := service.New(nil, &svcFakeStore{getErr: svcErr}, nil, nil, nil)
	if err := broken.RequireWebAccess(ctx, "ide"); !errors.Is(err, svcErr) {
		t.Fatalf("store failure = %v", err)
	}
}

// Without an authorizer the IDE admits only trusted system work, and the
// terminal and file manager are denied.
func TestWorkspaceApplicationsFailClosedWithoutWorkspaceAccess(t *testing.T) {
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"beef": {
		{ID: "ide", ApplicationID: "code-server", Scope: applications.ScopeProject, ProjectID: "beef"},
		{ID: "terminal", ApplicationID: "terminal", Scope: applications.ScopeProject, ProjectID: "beef"},
	}}}
	s := service.New(nil, store, nil, nil, nil)
	user := coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("user@example.com"))
	if err := s.RequireWebAccess(user, "ide"); err == nil {
		t.Fatal("the IDE admitted a user without an authorizer")
	}
	if err := s.RequireWebAccess(coreaccess.ContextWithSystemActor(context.Background()), "ide"); err != nil {
		t.Fatalf("the IDE refused the system actor: %v", err)
	}
	if err := s.RequireWebAccess(user, "terminal"); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("terminal without an authorizer = %v", err)
	}
}

// AuthorizeWeb marks each kind of permission failure with the feature's own
// access error and keeps the permission error's message.
func TestAuthorizeWebClassifiesPermissionFailures(t *testing.T) {
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"beef": {
		{ID: "terminal", ApplicationID: "terminal", Scope: applications.ScopeProject, ProjectID: "beef"},
	}}}
	for _, tc := range []struct {
		failure error
		want    error
	}{
		{coreaccess.ErrActorRequired, applications.ErrAccessUnauthenticated},
		{coreaccess.ErrDenied, applications.ErrAccessDenied},
		{coreaccess.ErrRoleNotFound, applications.ErrAccessNotFound},
		{coreaccess.ErrRoleInUse, applications.ErrAccessConflict},
		{coreaccess.ErrInvalidRole, applications.ErrAccessInvalid},
		{coreaccess.ErrInvalidScope, applications.ErrAccessInvalid},
		{coreaccess.ErrInvalidEffect, applications.ErrAccessInvalid},
		{coreaccess.ErrUnknownPermission, applications.ErrAccessInvalid},
		{coreaccess.ErrUserNotRegistered, applications.ErrAccessInvalid},
	} {
		failure := fmt.Errorf("checking terminal: %w", tc.failure)
		s := service.New(nil, store, nil, nil, nil,
			service.WithWorkspaceAccess(workspaceaccessservice.New(&svcWorkspacePolicy{err: failure})))
		err := s.AuthorizeWeb(context.Background(), "terminal")
		if !errors.Is(err, tc.want) || !errors.Is(err, tc.failure) {
			t.Errorf("%v classified as %v, want %v", tc.failure, err, tc.want)
			continue
		}
		if err.Error() != failure.Error() {
			t.Errorf("classified message = %q, want %q", err.Error(), failure.Error())
		}
	}

	allowed := service.New(nil, store, nil, nil, nil,
		service.WithWorkspaceAccess(workspaceaccessservice.New(&svcWorkspacePolicy{})))
	if err := allowed.AuthorizeWeb(context.Background(), "terminal"); err != nil {
		t.Fatalf("allowed = %v", err)
	}
	if err := allowed.AuthorizeWeb(context.Background(), "missing"); !errors.Is(err, applications.ErrNotFound) {
		t.Fatalf("missing instance = %v, want it unchanged", err)
	}
	for _, kind := range []error{
		applications.ErrAccessUnauthenticated, applications.ErrAccessDenied, applications.ErrAccessNotFound,
		applications.ErrAccessConflict, applications.ErrAccessInvalid,
	} {
		if err := allowed.AuthorizeWeb(context.Background(), "missing"); errors.Is(err, kind) {
			t.Fatalf("an unclassified error was marked %v", kind)
		}
	}
}
