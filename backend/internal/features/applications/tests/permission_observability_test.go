package tests

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"sync"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// captureLog redirects the standard logger for the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	var mu sync.Mutex
	log.SetOutput(writerFunc(func(p []byte) (int, error) { mu.Lock(); defer mu.Unlock(); return buffer.Write(p) }))
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &buffer
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestEvaluationFailuresAreLoggedAndDenialsAreNot(t *testing.T) {
	registry := svcMapRegistry{"notes": permApp("notes", "use")}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1")}}}
	useCheck := permCheck("notes", "use", "p1")
	ctx := permUser("u@example.com")

	output := captureLog(t)
	s := permService(registry, store, &svcRecordingHost{}, &permAuthorizer{})
	if err := s.RequireWebAccess(ctx, "notes-p"); !errors.Is(err, applications.ErrAccessDenied) {
		t.Fatal(err)
	}
	if output.Len() != 0 {
		t.Fatalf("a plain denial was logged: %q", output.String())
	}

	for _, failure := range []error{coreaccess.ErrUnknownPermission, coreaccess.ErrInvalidScope, errors.New("disk offline")} {
		output.Reset()
		auth := &permAuthorizer{errs: map[coreaccess.Check]error{useCheck: failure}}
		s := permService(registry, store, &svcRecordingHost{}, auth)
		for i := 0; i < 3; i++ {
			if err := s.RequireWebAccess(ctx, "notes-p"); !errors.Is(err, applications.ErrAccessDenied) {
				t.Fatalf("%v: err = %v, want the unchanged denial", failure, err)
			}
		}
		line := output.String()
		for _, want := range []string{"app.notes.use", "scope=project", "project=p1", failure.Error()} {
			if !strings.Contains(line, want) {
				t.Fatalf("%v: log %q lacks %q", failure, line, want)
			}
		}
		if strings.Contains(line, "u@example.com") {
			t.Fatalf("log names the user: %q", line)
		}
		if got := strings.Count(line, "\n"); got != 1 {
			t.Fatalf("%v: %d lines for 3 identical failures, want 1", failure, got)
		}
	}

	output.Reset()
	auth := &permAuthorizer{errs: map[coreaccess.Check]error{useCheck: coreaccess.ErrActorRequired}}
	if err := permService(registry, store, &svcRecordingHost{}, auth).RequireWebAccess(ctx, "notes-p"); !errors.Is(err, applications.ErrAccessUnauthenticated) || output.Len() != 0 {
		t.Fatalf("missing actor: %v, log %q", err, output.String())
	}
}

func TestRefusedBackendCallsAreAuditedAndAllowedOnesAreNot(t *testing.T) {
	registry := svcMapRegistry{"notes": permApp("notes", "use", "p:host-use")}
	store := &svcFakeStore{
		global:    []applications.Instance{permInstance("notes-g", "notes", "")},
		byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1")}},
	}
	auth := &permAuthorizer{}
	audit := &svcAuditRecorder{}
	s := permService(registry, store, &svcRecordingHost{}, auth, service.WithAudit(audit))
	ctx := permUser("U@example.com")
	caller := svcCaller("u@example.com", false)

	if _, err := s.DescribeBackend(ctx, "notes-p", caller); !errors.Is(err, applications.ErrAccessDenied) {
		t.Fatal(err)
	}
	if _, err := s.CallBackend(ctx, "notes-g", api.Request{Method: "GET", Path: "x"}, caller); !errors.Is(err, applications.ErrAccessDenied) {
		t.Fatal(err)
	}
	if len(audit.entries) != 2 {
		t.Fatalf("entries = %+v", audit.entries)
	}
	project, global := audit.entries[0], audit.entries[1]
	for _, entry := range audit.entries {
		if entry.Action != coreaudit.ActionApplicationBackendDenied || entry.OK || entry.Error == "" ||
			entry.Actor.Email != "u@example.com" || entry.Meta["applicationId"] != "notes" ||
			entry.Target.Type != coreaudit.TargetApplication || entry.Target.ID != "notes" || entry.Meta["surface"] != "backend" {
			t.Fatalf("entry = %+v", entry)
		}
	}
	if project.Meta["instanceId"] != "notes-p" || project.Meta["scope"] != "project" || project.Meta["projectId"] != "p1" || project.ProjectID != "p1" {
		t.Fatalf("project entry = %+v", project)
	}
	if global.Meta["instanceId"] != "notes-g" || global.Meta["scope"] != "global" || global.ProjectID != "" {
		t.Fatalf("global entry = %+v", global)
	}

	// Allowed calls are not audited.
	auth.mu.Lock()
	auth.allow = map[coreaccess.Check]bool{permCheck("notes", "use", "p1"): true, permCheck("notes", "host-use", ""): true}
	auth.mu.Unlock()
	for _, id := range []string{"notes-p", "notes-g"} {
		if _, err := s.CallBackend(ctx, id, api.Request{Method: "GET", Path: "x"}, caller); err != nil {
			t.Fatal(err)
		}
	}
	if len(audit.entries) != 2 {
		t.Fatalf("allowed calls were audited: %+v", audit.entries[2:])
	}
}

func TestRefusedAgentToolCallsAreAudited(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	app := f.registry["reminders"]
	app.Permissions = permDeclared("use")
	f.registry["reminders"] = app
	auth := &permAuthorizer{allow: map[coreaccess.Check]bool{permCheck("reminders", "use", "project"): true}}
	audit := &svcAuditRecorder{}
	s := service.New(f.registry, f.store, nil, nil, nil, service.WithBackendHost(f.host), service.WithAuthorizer(auth), service.WithAudit(audit),
		service.WithAgentRuntime(context.Background(), f.dependencies()), service.WithAgentToolURL("https://remote.test"))
	t.Cleanup(s.Close)
	access, err := s.IssueApplicationTools(context.Background(), runservice.ApplicationToolRequest{
		Actor: runservice.Actor{Email: "Owner@example.com"}, ChatID: "chat", ProjectID: "project",
	})
	if err != nil || access.Env["REMOTE_APPLICATION_GRANT"] == "" {
		t.Fatalf("issue: %+v %v", access, err)
	}
	token := access.Env["REMOTE_APPLICATION_GRANT"]

	// The grant is issued while the user holds use; an allowed call is not audited.
	if _, err := s.CallAgentApplication(context.Background(), token, "reminders", api.Request{Method: "POST", Path: "c"}); err != nil {
		t.Fatal(err)
	}
	if len(audit.entries) != 0 {
		t.Fatalf("allowed agent call audited: %+v", audit.entries)
	}

	// Then the permission is revoked: the call is refused and audited.
	auth.mu.Lock()
	auth.allow = nil
	auth.mu.Unlock()
	if _, err := s.CallAgentApplication(context.Background(), token, "reminders", api.Request{Method: "POST", Path: "c"}); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("err = %v", err)
	}
	if len(audit.entries) != 1 {
		t.Fatalf("entries = %+v", audit.entries)
	}
	entry := audit.entries[0]
	if entry.Action != coreaudit.ActionApplicationBackendDenied || entry.OK || entry.Actor.Email != "owner@example.com" ||
		entry.Meta["applicationId"] != "reminders" || entry.Meta["surface"] != "agent-tool" || entry.Meta["scope"] != "project" ||
		entry.Meta["instanceId"] == "" || entry.ProjectID != "project" {
		t.Fatalf("entry = %+v", entry)
	}
}

func TestApplicationOpenTargetsTheProjectOrTheApplication(t *testing.T) {
	registry := svcMapRegistry{"notes": permApp("notes", "use", "p:host-use")}
	store := &svcFakeStore{
		global:    []applications.Instance{permInstance("notes-g", "notes", "")},
		byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1")}},
	}
	audit := &svcAuditRecorder{}
	s := permService(registry, store, &svcRecordingHost{}, &permAuthorizer{}, service.WithAudit(audit))
	ctx := permUser("u@example.com")
	_ = s.RequireWebAccess(ctx, "notes-p")
	_ = s.RequireWebAccess(ctx, "notes-g")
	if len(audit.entries) != 2 {
		t.Fatalf("entries = %+v", audit.entries)
	}
	project, global := audit.entries[0], audit.entries[1]
	if project.Action != coreaudit.ActionApplicationOpen || project.Target != (coreaudit.Target{Type: coreaudit.TargetProject, ID: "p1"}) ||
		project.Meta["instanceId"] != "notes-p" || project.Meta["scope"] != "project" {
		t.Fatalf("project = %+v", project)
	}
	if global.Action != coreaudit.ActionApplicationOpen || global.Target != (coreaudit.Target{Type: coreaudit.TargetApplication, ID: "notes"}) ||
		global.Meta["instanceId"] != "notes-g" || global.Meta["scope"] != "global" {
		t.Fatalf("global = %+v", global)
	}
}
