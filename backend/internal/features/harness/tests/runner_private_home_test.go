package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// runnerPrivateHomeAdapter is the fake harness with a home variable,
// ACME_HOME. Its export tries to point the CLI at homes that are not its
// private folders, then runs the CLI in a private home holding only a link
// to the session's folder, and reports what happened.
type runnerPrivateHomeAdapter struct {
	runnerBridgeAdapter
}

// runnerPrivateHomeReport is what runnerPrivateHomeAdapter's export saw.
type runnerPrivateHomeReport struct {
	Refused []bool
	Private string
	Lines   []string
}

// runnerEnvironmentProtocol gives the CLI env and keeps what it prints.
type runnerEnvironmentProtocol struct {
	env   []string
	lines []string
}

// Manifest names the home variable and claims native compaction.
func (runnerPrivateHomeAdapter) Manifest() adapter.Manifest {
	manifest := runnerBridgeAdapter{}.Manifest()
	manifest.Features.Handoff.NativeCompaction = true
	manifest.Home.EnvVar = "ACME_HOME"
	return manifest
}

// ExportContext tries the refused homes, then runs the CLI in a private home
// linking only the session, and returns a runnerPrivateHomeReport.
func (runnerPrivateHomeAdapter) ExportContext(ctx context.Context, req service.RunRequest, login adapter.Login) (adapter.ContextExport, error) {
	machine := login.Machine
	private, remove, err := machine.PrivateDir(ctx)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	defer remove()
	var report runnerPrivateHomeReport
	report.Private = private
	for _, home := range []string{machine.Home(), filepath.Join(private, "sessions"), "/tmp"} {
		err := machine.Converse(ctx, &runnerEnvironmentProtocol{env: []string{"ACME_HOME=" + home}}, "show")
		report.Refused = append(report.Refused, errors.Is(err, adapter.ErrInvalidManifest))
	}
	if err := machine.Link(ctx, "sessions/"+req.ResumeID, filepath.Join(private, "sessions", "fork", req.ResumeID)); err != nil {
		return adapter.ContextExport{}, err
	}
	view := &runnerEnvironmentProtocol{env: []string{"ACME_HOME=" + private}}
	if err := machine.Converse(ctx, view, "show"); err != nil {
		return adapter.ContextExport{}, err
	}
	report.Lines = view.lines
	items, err := json.Marshal(report)
	return adapter.ContextExport{Items: items}, err
}

// Start writes nothing.
func (p *runnerEnvironmentProtocol) Start() (adapter.Output, error) { return adapter.Output{}, nil }

// Decode keeps each line.
func (p *runnerEnvironmentProtocol) Decode(line []byte) (adapter.Output, error) {
	p.lines = append(p.lines, string(line))
	return adapter.Output{}, nil
}

// Send refuses input.
func (p *runnerEnvironmentProtocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// Environment returns the variables the protocol gives the CLI.
func (p *runnerEnvironmentProtocol) Environment() []string { return p.env }

// TestRunnerConversationRunsInAPrivateHome checks that a conversation may
// point the CLI's home variable at one of its own private folders, and
// nowhere else: not the real home, not a folder inside a private one, not an
// arbitrary folder. In the private home the CLI sees only the session Link
// placed there, under the replaced variable. Removing the private home
// removes the link and leaves the session.
func TestRunnerConversationRunsInAPrivateHome(t *testing.T) {
	runnerInstallFakeCLI(t, `[ "$1" = show ] || exit 0
echo "$ACME_HOME"
cat "$ACME_HOME/sessions/fork/s1/note"
ls "$ACME_HOME/sessions"
ls "$ACME_HOME/sessions/fork"`)
	hostHome := t.TempDir()
	home := filepath.Join(hostHome, ".acme")
	for _, session := range []string{"s1", "other"} {
		if err := os.MkdirAll(filepath.Join(home, "sessions", session), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "sessions", session, "note"), []byte("note of "+session+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	factory, err := runner.NewFactory(runnerPrivateHomeAdapter{}, service.HostEnvironment{Home: hostHome, Environ: os.Environ})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: runnerPolicy{allow: true}, CredentialSyncTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	events, err := runnerRun(t, runtime.Lookup("acme"), service.RunRequest{ContextOperation: service.ReadContext, ResumeID: "s1", Fork: true})
	if err != nil {
		t.Fatalf("Run(read context) = %v", err)
	}
	var report runnerPrivateHomeReport
	if len(events) == 0 || json.Unmarshal(events[0].Data, &report) != nil {
		t.Fatalf("events = %+v", events)
	}
	if len(report.Refused) != 3 || !report.Refused[0] || !report.Refused[1] || !report.Refused[2] {
		t.Errorf("a conversation set the home variable outside its private folders: refused = %v", report.Refused)
	}
	want := []string{report.Private, "note of s1", "fork", "s1"}
	if strings.Join(report.Lines, "|") != strings.Join(want, "|") {
		t.Errorf("the CLI in the private home saw %q, want %q", report.Lines, want)
	}
	if _, err := os.Stat(report.Private); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the private home is still there: %v", err)
	}
	for _, session := range []string{"s1", "other"} {
		if _, err := os.Stat(filepath.Join(home, "sessions", session, "note")); err != nil {
			t.Errorf("session %s was touched: %v", session, err)
		}
	}
}

// TestRunnerMachineLinksOnlyIntoPrivateDirs checks that Link places a link
// to a path inside the home within a private folder, creating its parent
// folders, and refuses every other link or target without creating anything.
func TestRunnerMachineLinksOnlyIntoPrivateDirs(t *testing.T) {
	machine, home, outside := runnerNewHostMachine(t)
	ctx := context.Background()
	dir, remove, err := machine.PrivateDir(ctx)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "sessions", "fork", "a")
	if err := machine.Link(ctx, "sessions/a", link); err != nil {
		t.Fatalf("Link() = %v", err)
	}
	if target, err := os.Readlink(link); err != nil || target != filepath.Join(home, "sessions", "a") {
		if resolved, _ := filepath.EvalSymlinks(filepath.Join(home, "sessions", "a")); target != resolved {
			t.Fatalf("link = %q, %v", target, err)
		}
	}
	if content, err := machine.ReadFile(ctx, filepath.Join(link, "s1.jsonl"), 0); err != nil || string(content) != "first\nsecond\n" {
		t.Fatalf("ReadFile(through the link) = %q, %v", content, err)
	}
	if err := machine.Link(ctx, "sessions/a", link); err == nil {
		t.Error("Link() replaced an existing link")
	}
	if err := os.Symlink(outside, filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	for _, refused := range []struct{ target, link string }{
		{"link", filepath.Join(dir, "secret")},                  // target leaves the home through a link
		{"../escape", filepath.Join(dir, "escape")},             // target climbs out of the home
		{".", filepath.Join(dir, "home")},                       // the home itself
		{"sessions/a", filepath.Join(home, "sessions", "copy")}, // link inside the home
		{"sessions/a", "relative/link"},                         // relative link
		{"sessions/a", dir},                                     // the private folder itself
		{"sessions/a", filepath.Join(dir, "..", "escape")},      // link climbs out of the folder
		{"sessions/a", filepath.Join(dir, "out", "x", "a")},     // link's parent leaves through a link
	} {
		if err := machine.Link(ctx, refused.target, refused.link); err == nil {
			t.Errorf("Link(%q, %q) succeeded", refused.target, refused.link)
		}
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 1 {
		t.Fatalf("Link() created something outside: %v, %v", entries, err)
	}
	if _, err := os.Lstat(filepath.Join(home, "sessions", "copy")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Link() created a link in the home: %v", err)
	}
	remove()
	if _, err := os.Stat(filepath.Join(home, "sessions", "a", "s1.jsonl")); err != nil {
		t.Fatalf("removing the private folder touched the linked folder: %v", err)
	}
	if err := machine.Link(ctx, "sessions/a", link); err == nil {
		t.Fatal("Link() linked into a removed private folder")
	}
}
