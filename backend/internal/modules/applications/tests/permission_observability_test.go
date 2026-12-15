package tests

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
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
	registry := svcMapRegistry{"notes": permApp("notes", "project-use")}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1")}}}
	useCheck := permCheck("notes", "project-use", "p1")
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
		for _, want := range []string{"app.notes.project-use", "scope=project", `project="p1"`, failure.Error()} {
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
	registry := svcMapRegistry{"notes": permApp("notes", "project-use", "p:platform-use")}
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
			entry.Target.Type != coreaudit.TargetApplication || entry.Target.ID != "notes" || entry.Meta["surface"] != "backend" || entry.Meta["reason"] != "permission" {
			t.Fatalf("entry = %+v", entry)
		}
	}
	if project.Meta["operation"] != "describe" || global.Meta["operation"] != "call" {
		t.Fatalf("operations = %v, %v", project.Meta["operation"], global.Meta["operation"])
	}
	if project.Meta["instanceId"] != "notes-p" || project.Meta["scope"] != "project" || project.Meta["projectId"] != "p1" || project.ProjectID != "p1" {
		t.Fatalf("project entry = %+v", project)
	}
	if global.Meta["instanceId"] != "notes-g" || global.Meta["scope"] != "global" || global.ProjectID != "" {
		t.Fatalf("global entry = %+v", global)
	}

	// Allowed calls are not audited.
	auth.mu.Lock()
	auth.allow = map[coreaccess.Check]bool{permCheck("notes", "project-use", "p1"): true, permCheck("notes", "platform-use", ""): true}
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
	app.Permissions = permDeclared("project-use")
	f.registry["reminders"] = app
	auth := &permAuthorizer{allow: map[coreaccess.Check]bool{permCheck("reminders", "project-use", "project"): true}}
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

	// The grant is issued while the user holds project-use; an allowed call is not audited.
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
		entry.Meta["applicationId"] != "reminders" || entry.Meta["surface"] != "agent-tool" || entry.Meta["operation"] != "call" || entry.Meta["reason"] != "permission" || entry.Meta["scope"] != "project" ||
		entry.Meta["instanceId"] == "" || entry.ProjectID != "project" {
		t.Fatalf("entry = %+v", entry)
	}
}

func TestApplicationOpenTargetsTheProjectOrTheApplication(t *testing.T) {
	registry := svcMapRegistry{"notes": permApp("notes", "project-use", "p:platform-use")}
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

func TestBackendAccessRefusalsAndMissingActorsAreAudited(t *testing.T) {
	adminApp := permApp("ops")
	adminApp.Backend = &service.ApplicationBackend{Access: applications.BackendAccessAdmin}
	registry := svcMapRegistry{"ops": adminApp, "notes": permApp("notes", "project-use")}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {permInstance("ops-p", "ops", "p1"), permInstance("notes-p", "notes", "p1")}}}
	audit := &svcAuditRecorder{}
	auth := &permAuthorizer{errs: map[coreaccess.Check]error{permCheck("notes", "project-use", "p1"): coreaccess.ErrActorRequired}}
	s := permService(registry, store, &svcRecordingHost{}, auth, service.WithAudit(audit))

	if _, err := s.CallBackend(permUser("u@example.com"), "ops-p", api.Request{Method: "GET", Path: "x"}, svcCaller("u@example.com", false)); !errors.Is(err, applications.ErrBackendAccess) {
		t.Fatal(err)
	}
	if _, err := s.DescribeBackend(context.Background(), "notes-p", svcCaller("", false)); !errors.Is(err, applications.ErrAccessUnauthenticated) {
		t.Fatal(err)
	}
	if len(audit.entries) != 2 {
		t.Fatalf("entries = %+v", audit.entries)
	}
	if e := audit.entries[0]; e.Meta["reason"] != "backend-access" || e.Meta["operation"] != "call" || e.Actor.Email != "u@example.com" || e.OK {
		t.Fatalf("admin refusal = %+v", e)
	}
	if e := audit.entries[1]; e.Meta["reason"] != "permission" || e.Meta["operation"] != "describe" || !e.Actor.Empty() {
		t.Fatalf("no-actor refusal = %+v", e)
	}
}

// flakyAuthorizer fails every check with an error from next.
type flakyAuthorizer struct{ next func() error }

func (a flakyAuthorizer) Require(context.Context, coreaccess.Check) error { return a.next() }

func TestEvaluationLogLimiterRelogsAfterTheIntervalAndBoundsMemory(t *testing.T) {
	registry := svcMapRegistry{"notes": permApp("notes", "project-use")}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1")}}}
	ctx := permUser("u@example.com")
	output := captureLog(t)
	lines := func() int { return strings.Count(output.String(), "\n") }

	now := time.Unix(1000, 0)
	calls := 0
	same := func() error { return errors.New("disk") }
	s := permService(registry, store, &svcRecordingHost{}, flakyAuthorizer{func() error { return same() }},
		service.WithClock(func() time.Time { return now }))
	for i := 0; i < 3; i++ {
		_ = s.RequireWebAccess(ctx, "notes-p")
	}
	if lines() != 1 {
		t.Fatalf("lines = %d, want 1", lines())
	}
	now = now.Add(applications.EvaluationLogInterval)
	_ = s.RequireWebAccess(ctx, "notes-p")
	if lines() != 2 {
		t.Fatalf("lines = %d, want a relog after the interval", lines())
	}

	// Many distinct failures stay bounded and every one is still logged once;
	// control characters and long text stay on one bounded line.
	output.Reset()
	same = func() error { calls++; return fmt.Errorf("e%d\n%s", calls, strings.Repeat("x", 2000)) }
	for i := 0; i < applications.MaxLoggedFailures+10; i++ {
		_ = s.RequireWebAccess(ctx, "notes-p")
	}
	if lines() != applications.MaxLoggedFailures+10 || strings.Contains(output.String(), strings.Repeat("x", 600)) {
		t.Fatalf("lines = %d", lines())
	}
	// Entries from before the overflow expired, so only fresh ones are dropped
	// when none has expired: the next identical failure within the interval
	// is still suppressed.
	output.Reset()
	same = func() error { return fmt.Errorf("e%d\n%s", calls, strings.Repeat("x", 2000)) }
	_ = s.RequireWebAccess(ctx, "notes-p")
	if lines() > 1 {
		t.Fatalf("lines = %d", lines())
	}
}

func TestCanceledEvaluationIsNotLogged(t *testing.T) {
	registry := svcMapRegistry{"notes": permApp("notes", "project-use")}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1")}}}
	output := captureLog(t)
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		s := permService(registry, store, &svcRecordingHost{}, flakyAuthorizer{func() error { return cause }})
		if err := s.RequireWebAccess(permUser("u@example.com"), "notes-p"); !errors.Is(err, applications.ErrAccessDenied) || output.Len() != 0 {
			t.Fatalf("%v: err=%v log=%q", cause, err, output.String())
		}
	}
}
