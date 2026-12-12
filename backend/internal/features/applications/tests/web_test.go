package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

func TestWebPortRequiresRunningDeclaredProjectInstallation(t *testing.T) {
	store := &svcFakeStore{byProject: map[string][]applications.Instance{
		"p1": {{ID: "editor-1", ApplicationID: "editor", ProjectID: "p1", Scope: applications.ScopeProject, Status: applications.StatusStopped}},
		"p2": {{ID: "editor-2", ApplicationID: "editor", ProjectID: "p2", Scope: applications.ScopeProject, Status: applications.StatusRunning}},
	}}
	registry := &svcSingleRegistry{application: service.Application{ID: "editor", Web: &service.ApplicationWeb{Port: 8400}}}
	s := service.New(registry, store, nil, nil, nil)
	for _, tc := range []struct {
		projectID, applicationID string
		wantPort                 int
		wantOK                   bool
	}{
		{"p1", "editor", 0, false},
		{"p2", "editor", 8400, true},
		{"p2", "missing", 0, false},
		{"p3", "editor", 0, false},
	} {
		port, ok, err := s.WebPort(context.Background(), tc.projectID, tc.applicationID)
		if err != nil || port != tc.wantPort || ok != tc.wantOK {
			t.Errorf("WebPort(%q, %q) = %d, %v, %v", tc.projectID, tc.applicationID, port, ok, err)
		}
	}
}

func TestNamedWebTargetUsesProjectAndRejectsAmbiguity(t *testing.T) {
	ctx := context.Background()
	first := applications.Instance{ID: "first", ApplicationID: "editor", ProjectID: "p1", Scope: applications.ScopeProject, Status: applications.StatusRunning}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {first}}}
	registry := &svcSingleRegistry{application: service.Application{ID: "editor", Web: &service.ApplicationWeb{Port: 8400, Subdomain: "code"}}}
	s := service.New(registry, store, nil, nil, nil)
	for _, tc := range []struct {
		project, label string
		want           bool
	}{
		{"p1", "code", true}, {"p2", "code", false}, {"p1", "wrong", false},
	} {
		_, ok, err := s.ProjectWebTargetBySubdomain(ctx, tc.project, tc.label)
		if err != nil || ok != tc.want {
			t.Fatal(tc, ok, err)
		}
	}
	second := first
	second.ID = "second"
	store.byProject["p1"] = []applications.Instance{first, second}
	if _, ok, _ := s.ProjectWebTargetBySubdomain(ctx, "p1", "code"); ok {
		t.Fatal("ambiguous label accepted")
	}
	first.Status = applications.StatusStopped
	store.byProject["p1"] = []applications.Instance{first}
	if _, ok, _ := s.ProjectWebTargetBySubdomain(ctx, "p1", "code"); ok {
		t.Fatal("stopped app accepted")
	}
}

// One installation's web identity is resolved from the store by instance id,
// and only a running project installation of a web application has one.
func TestWebTargetResolvesOnlyRunningProjectWebInstallations(t *testing.T) {
	ctx := context.Background()
	store := &svcFakeStore{
		global: []applications.Instance{{ID: "global", ApplicationID: "editor", Scope: applications.ScopeGlobal, Status: applications.StatusRunning}},
		byProject: map[string][]applications.Instance{"p1": {
			{ID: "running", ApplicationID: "editor", ProjectID: "p1", Scope: applications.ScopeProject, Status: applications.StatusRunning},
			{ID: "stopped", ApplicationID: "editor", ProjectID: "p1", Scope: applications.ScopeProject, Status: applications.StatusStopped},
			{ID: "unknown", ApplicationID: "gone", ProjectID: "p1", Scope: applications.ScopeProject, Status: applications.StatusRunning},
		}},
	}
	registry := &svcSingleRegistry{application: service.Application{ID: "editor", Web: &service.ApplicationWeb{Port: 8400, Subdomain: "code"}}}
	s := service.New(registry, store, nil, nil, nil)

	target, ok, err := s.WebTarget(ctx, "running")
	if err != nil || !ok || target != (service.WebTarget{Subdomain: "code", InstanceID: "running", ProjectID: "p1", Port: 8400}) {
		t.Fatalf("running target = %+v %v %v", target, ok, err)
	}
	for _, id := range []string{"global", "stopped", "unknown", "missing"} {
		if _, ok, err := s.WebTarget(ctx, id); ok || err != nil {
			t.Errorf("WebTarget(%s) = %v, %v; want no target", id, ok, err)
		}
	}
	if target, ok, err := s.ProjectWebTarget(ctx, "p1", "editor"); err != nil || !ok || target.InstanceID != "running" {
		t.Fatalf("project target = %+v %v %v", target, ok, err)
	}

	noWeb := service.New(&svcSingleRegistry{application: service.Application{ID: "editor"}}, store, nil, nil, nil)
	if _, ok, _ := noWeb.WebTarget(ctx, "running"); ok {
		t.Fatal("an application without a web service has a web target")
	}

	broken := service.New(registry, &svcFakeStore{getErr: svcErr, listProjectErr: svcErr}, nil, nil, nil)
	if _, _, err := broken.WebTarget(ctx, "running"); !errors.Is(err, svcErr) {
		t.Fatalf("WebTarget store failure = %v", err)
	}
	if _, _, err := broken.ProjectWebTarget(ctx, "p1", "editor"); !errors.Is(err, svcErr) {
		t.Fatalf("ProjectWebTarget store failure = %v", err)
	}
	if _, _, err := broken.WebPort(ctx, "p1", "editor"); !errors.Is(err, svcErr) {
		t.Fatalf("WebPort store failure = %v", err)
	}
	if _, _, err := broken.ProjectWebTargetBySubdomain(ctx, "p1", "code"); !errors.Is(err, svcErr) {
		t.Fatalf("ProjectWebTargetBySubdomain store failure = %v", err)
	}
}

func TestProjectSocketTargetRequiresARunningProjectSocket(t *testing.T) {
	ctx := context.Background()
	store := &svcFakeStore{
		global: []applications.Instance{{ID: "global", ApplicationID: "live", Scope: applications.ScopeGlobal, Status: applications.StatusRunning}},
		byProject: map[string][]applications.Instance{"p1": {
			{ID: "running", ApplicationID: "live", ProjectID: "p1", Scope: applications.ScopeProject, Status: applications.StatusRunning},
			{ID: "stopped", ApplicationID: "live", ProjectID: "p1", Scope: applications.ScopeProject, Status: applications.StatusStopped},
		}},
	}
	registry := &svcSingleRegistry{application: service.Application{ID: "live", Socket: &service.ApplicationSocket{Port: 7681}}}
	s := service.New(registry, store, nil, nil, nil)

	target, ok, err := s.ProjectSocketTarget(ctx, "running")
	if err != nil || !ok || target != (service.SocketTarget{InstanceID: "running", ProjectID: "p1", Port: 7681}) {
		t.Fatalf("socket target = %+v %v %v", target, ok, err)
	}
	for _, id := range []string{"global", "stopped", "missing"} {
		if _, ok, err := s.ProjectSocketTarget(ctx, id); ok || err != nil {
			t.Errorf("ProjectSocketTarget(%s) = %v, %v", id, ok, err)
		}
	}
	noSocket := service.New(&svcSingleRegistry{application: service.Application{ID: "live"}}, store, nil, nil, nil)
	if _, ok, _ := noSocket.ProjectSocketTarget(ctx, "running"); ok {
		t.Fatal("an application without a socket has a socket target")
	}
	broken := service.New(registry, &svcFakeStore{getErr: svcErr}, nil, nil, nil)
	if _, _, err := broken.ProjectSocketTarget(ctx, "running"); !errors.Is(err, svcErr) {
		t.Fatalf("socket store failure = %v", err)
	}
}

func TestBrowserViewerUsesTheRunningBrowserInstallation(t *testing.T) {
	ctx := context.Background()
	token := "browser-token"
	store := &svcFakeStore{byProject: map[string][]applications.Instance{
		"p1": {
			{ID: "stopped", ApplicationID: "browser", ProjectID: "p1", Scope: applications.ScopeProject, Status: applications.StatusStopped},
			{ID: "running", ApplicationID: "browser", ProjectID: "p1", Scope: applications.ScopeProject, Status: applications.StatusRunning,
				Env: map[string]string{api.BrowserAccessTokenKey: token}},
		},
		"p2": {{ID: "other", ApplicationID: "editor", ProjectID: "p2", Scope: applications.ScopeProject, Status: applications.StatusRunning}},
	}}
	s := service.New(&svcFakeRegistry{}, store, nil, nil, nil)

	viewer, err := s.BrowserViewer(ctx, "p1", "user@example.com", "laptop")
	if err != nil || viewer != api.BrowserViewerID(token, "user@example.com", "laptop") {
		t.Fatalf("viewer = %q, %v", viewer, err)
	}
	if viewer, err := s.BrowserViewer(ctx, "p2", "user@example.com", "laptop"); err != nil || viewer != "" {
		t.Fatalf("project without a browser = %q, %v", viewer, err)
	}
	broken := service.New(&svcFakeRegistry{}, &svcFakeStore{listProjectErr: svcErr}, nil, nil, nil)
	if _, err := broken.BrowserViewer(ctx, "p1", "user@example.com", "laptop"); !errors.Is(err, svcErr) {
		t.Fatalf("browser viewer store failure = %v", err)
	}
}

func TestValidWebSubdomainIsOneLabelWithoutTheReservedSeparator(t *testing.T) {
	for label, want := range map[string]bool{
		"code": true, "a": true, "my-app2": true, "0x": true,
		"": false, "-code": false, "code-": false, "Code": false, "a--b": false, "a.b": false,
		"a234567890123456789012345678901234567890123456789012345678901234": false,
	} {
		if got := service.ValidWebSubdomain(label); got != want {
			t.Errorf("ValidWebSubdomain(%q) = %v, want %v", label, got, want)
		}
	}
}
