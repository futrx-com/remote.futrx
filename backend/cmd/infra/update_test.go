package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/release"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/updatestatus"
)

// fakeSelector records release selections and moves nothing.
type fakeSelector struct {
	requested []string
	ref       string
	err       error
}

// recordedSteps records the convergence steps an update runs and the
// progress phase published when each started.
type recordedSteps struct {
	progressPath string
	calls        []string
	install      installOptions
}

// updateFixture is an installed 0.4.0 checkout whose origin has 0.4.1 and
// 0.5.0, under a temporary root.
type updateFixture struct {
	root     string
	install  string
	selector *fakeSelector
	steps    *recordedSteps
	progress string
	unit     string
}

// SelectRelease records requested and returns the scripted selection.
func (s *fakeSelector) SelectRelease(_ context.Context, requested string, _ selectedCommand) (release.Selection, error) {
	s.requested = append(s.requested, requested)
	ref := s.ref
	if ref == "" {
		ref = requested
	}
	return release.Selection{Ref: ref}, s.err
}

// Install records the convergence.
func (s *recordedSteps) Install(_ context.Context, options installOptions) error {
	s.install = options
	s.calls = append(s.calls, "install@"+s.phase())
	return nil
}

// UpgradeWorkspaces records the workspace upgrade.
func (s *recordedSteps) UpgradeWorkspaces(_ context.Context, ref string, includeBusy bool) error {
	s.calls = append(s.calls, "workspaces "+ref+" busy="+map[bool]string{true: "yes", false: "no"}[includeBusy]+"@"+s.phase())
	return nil
}

// DeployApplication records the application deployment.
func (s *recordedSteps) DeployApplication(_ context.Context, ref string) error {
	s.calls = append(s.calls, "deploy "+ref)
	return nil
}

// phase returns the published progress phase.
func (s *recordedSteps) phase() string {
	data, _ := os.ReadFile(s.progressPath)
	_, rest, _ := strings.Cut(string(data), `"phase":"`)
	phase, _, _ := strings.Cut(rest, `"`)
	return phase
}

// newUpdateFixture installs 0.4.0 and writes the host files the update reads.
func newUpdateFixture(t *testing.T) *updateFixture {
	t.Helper()
	// The convergence sets PATH and DEBIAN_FRONTEND; restore them afterwards.
	t.Setenv("PATH", os.Getenv("PATH"))
	t.Setenv("DEBIAN_FRONTEND", "")
	origin, install := releaseCheckout(t)
	installed := commit(t, origin, "installed", "0.4.0")
	commit(t, origin, "patch", "0.4.1")
	commit(t, origin, "minor", "0.5.0")
	runGit(t, filepath.Dir(install), "clone", "--quiet", origin, install)
	runGit(t, install, "reset", "--quiet", "--hard", installed)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "etc", "os-release"), "NAME=Ubuntu\nID=ubuntu\n", 0o644)
	f := &updateFixture{
		root: root, install: install, selector: &fakeSelector{},
		progress: filepath.Join(root, "run", "progress.json"),
		unit:     filepath.Join(root, "etc", "systemd", "system", "remote.futrx.service"),
	}
	f.steps = &recordedSteps{progressPath: f.progress}
	writeFile(t, f.unit, "[Service]\nEnvironment=BASE_URL=https://remote.example.com\n", 0o644)
	return f
}

// updater returns an updater over the fixture and its console output.
func (f *updateFixture) updater(t *testing.T, options updateOptions) (updater, *bytes.Buffer, *bytes.Buffer) {
	console, out, errOut := testConsole()
	r := gitRunner{hosttest.New(t)}
	return updater{
		console:     console,
		options:     options,
		installDir:  f.install,
		legacyDir:   filepath.Join(f.root, "opt", "remote.futrx.dev"),
		unitPaths:   []string{f.unit, f.unit + ".legacy"},
		servicePort: defaultServicePort,
		checkout:    release.Checkout{Repo: git.Open(r, f.install)},
		selector:    f.selector,
		steps:       f.steps,
		progress:    updatestatus.Progress{Path: f.progress, Now: time.Now},
		environment: hostEnvironment{installDir: f.install, root: f.root},
	}, out, errOut
}

func TestUpdateClassifiesAPatchAsApplication(t *testing.T) {
	f := newUpdateFixture(t)
	u, _, _ := f.updater(t, updateOptions{ref: "0.4.1"})
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.steps.calls, []string{"deploy 0.4.1"}) || len(f.selector.requested) != 0 {
		t.Fatalf("calls = %v, selections = %v; want an application deployment only", f.steps.calls, f.selector.requested)
	}
}

func TestUpdateApplicationKindDefaultsToTheLatestRelease(t *testing.T) {
	f := newUpdateFixture(t)
	u, _, _ := f.updater(t, updateOptions{kind: release.KindApplication})
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.steps.calls, []string{"deploy 0.5.0"}) {
		t.Fatalf("calls = %v; an explicit kind must win over the classification", f.steps.calls)
	}
}

func TestUpdateConvergesAMinorReleaseAndRecyclesWorkspaces(t *testing.T) {
	f := newUpdateFixture(t)
	u, out, _ := f.updater(t, updateOptions{includeBusy: true})
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.selector.requested, []string{"0.5.0"}) {
		t.Fatalf("selections = %v, want the classified latest release", f.selector.requested)
	}
	want := []string{"install@host-convergence", "workspaces 0.5.0 busy=yes@workspace-migration"}
	if !slices.Equal(f.steps.calls, want) {
		t.Fatalf("calls = %v, want %v", f.steps.calls, want)
	}
	if !strings.Contains(readFile(t, f.progress), `"message":"Preparing workspace migration"`) {
		t.Fatalf("progress = %s", readFile(t, f.progress))
	}
	options := f.steps.install
	if options.hostname != "remote.example.com" || options.checkoutRef != "0.5.0" || options.osID != "ubuntu" ||
		!options.skipDNSCheck || !options.rebuildBaseImage || !options.selected || options.installDir != f.install {
		t.Fatalf("install options = %+v", options)
	}
	if !strings.HasSuffix(out.String(), "\n✓ update complete\n") {
		t.Fatalf("output = %q", out.String())
	}
	if !strings.HasPrefix(os.Getenv("PATH"), filepath.Join(f.install, "data", "host-clis", "bin")+":") {
		t.Fatalf("PATH = %s; the managed host CLIs must come first", os.Getenv("PATH"))
	}
}

func TestUpdateSkippingWorkspacesFinishes(t *testing.T) {
	f := newUpdateFixture(t)
	u, _, _ := f.updater(t, updateOptions{kind: release.KindInfrastructure, ref: "0.5.0", skipWorkspaces: true, hostname: "other.example.com"})
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.steps.calls, []string{"install@host-convergence"}) {
		t.Fatalf("calls = %v", f.steps.calls)
	}
	if f.steps.install.rebuildBaseImage || f.steps.install.hostname != "other.example.com" {
		t.Fatalf("install options = %+v", f.steps.install)
	}
	progress := readFile(t, f.progress)
	if !strings.Contains(progress, `"phase":"finishing","message":"Finishing the infrastructure update"`) {
		t.Fatalf("progress = %s", progress)
	}
}

func TestUpdateSelectedSkipsSelectionUnlessTheRefIsMissing(t *testing.T) {
	f := newUpdateFixture(t)
	u, _, _ := f.updater(t, updateOptions{kind: release.KindInfrastructure, ref: "0.4.0", selected: true, skipWorkspaces: true})
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.selector.requested) != 0 || f.steps.install.checkoutRef != "0.4.0" {
		t.Fatalf("selections = %v, install ref %s", f.selector.requested, f.steps.install.checkoutRef)
	}

	// A legacy hand-off marked the checkout selected without a ref.
	f.selector.ref = "0.5.0"
	u, _, _ = f.updater(t, updateOptions{kind: release.KindInfrastructure, selected: true, skipWorkspaces: true})
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.selector.requested, []string{""}) || f.steps.install.checkoutRef != "0.5.0" {
		t.Fatalf("selections = %v, install ref %s", f.selector.requested, f.steps.install.checkoutRef)
	}
}

func TestUpdateReadsTheLegacyUnitAndFailsWithoutAHostname(t *testing.T) {
	f := newUpdateFixture(t)
	os.Rename(f.unit, f.unit+".legacy")
	u, _, _ := f.updater(t, updateOptions{kind: release.KindInfrastructure, skipWorkspaces: true})
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.steps.install.hostname != "remote.example.com" {
		t.Fatalf("hostname = %q, want the legacy unit's", f.steps.install.hostname)
	}

	os.Remove(f.unit + ".legacy")
	u, _, errOut := f.updater(t, updateOptions{kind: release.KindInfrastructure, skipWorkspaces: true})
	var status exitStatus
	if err := u.Run(context.Background()); !errors.As(err, &status) {
		t.Fatalf("err = %v, want an exit status", err)
	}
	if !strings.Contains(errOut.String(), "could not detect hostname from") || !strings.Contains(errOut.String(), "infra/update.sh <hostname>") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestUpdateMigratesALegacyInstallFirst(t *testing.T) {
	f := newUpdateFixture(t)
	legacy := filepath.Join(f.root, "opt", "remote.futrx.dev")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(f.install, legacy); err != nil {
		t.Fatal(err)
	}
	u, _, _ := f.updater(t, updateOptions{ref: "0.4.1"})
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if target, _ := filepath.EvalSymlinks(legacy); target != f.install {
		t.Fatalf("legacy path resolves to %q, want %q", target, f.install)
	}
}

func TestUpdateRequiresAnInstalledCheckout(t *testing.T) {
	f := newUpdateFixture(t)
	f.install = filepath.Join(f.root, "missing")
	u, _, _ := f.updater(t, updateOptions{})
	if err := u.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "is not an installed git checkout") {
		t.Fatalf("err = %v", err)
	}
}

func TestUpdateWithoutAReleaseFails(t *testing.T) {
	f := newUpdateFixture(t)
	f.selector.err = release.ErrNoRelease
	u, _, errOut := f.updater(t, updateOptions{kind: release.KindInfrastructure})
	if err := u.Run(context.Background()); err == nil || !strings.Contains(errOut.String(), "no complete numeric release tag is available for update") {
		t.Fatalf("err = %v, stderr = %q", err, errOut.String())
	}
}

func TestParseUpdateOptions(t *testing.T) {
	options, err := parseUpdateOptions([]string{"remote.example.com", "--ref=0.5.0", "--include-busy"})
	if err != nil || options != (updateOptions{hostname: "remote.example.com", ref: "0.5.0", includeBusy: true}) {
		t.Fatalf("options = %+v, %v", options, err)
	}
	for _, args := range [][]string{{"--surprise"}, {"a.example.com", "b.example.com"}, {"--kind=everything"}} {
		if _, err := parseUpdateOptions(args); err == nil {
			t.Errorf("parseUpdateOptions(%q) accepted bad arguments", args)
		}
	}
}

// TestUpdateAcceptsTheUpdateShContract pins what infra/update.sh forwards:
// older backends run `update.sh --ref=<tag>` and operators run
// `update.sh [hostname] [--ref=X] [--include-busy] [--skip-workspaces]`,
// which the script passes on after --kind=infrastructure. Updaters before the
// Go updater carried the selected ref in FUTRX_UPDATE_SELECTED_REF instead.
func TestUpdateAcceptsTheUpdateShContract(t *testing.T) {
	for _, tc := range []struct {
		args      []string
		inherited string
		want      updateOptions
	}{
		{args: []string{"--kind=infrastructure", "--ref=0.5.0"}, want: updateOptions{kind: release.KindInfrastructure, ref: "0.5.0"}},
		{
			args: []string{"--kind=infrastructure", "remote.example.com", "--ref=0.5.0", "--include-busy", "--skip-workspaces"},
			want: updateOptions{kind: release.KindInfrastructure, hostname: "remote.example.com", ref: "0.5.0", includeBusy: true, skipWorkspaces: true},
		},
		{args: []string{"--kind=infrastructure"}, inherited: "0.4.1", want: updateOptions{kind: release.KindInfrastructure, ref: "0.4.1"}},
		{args: []string{"--kind=infrastructure", "--ref=0.5.0"}, inherited: "0.4.1", want: updateOptions{kind: release.KindInfrastructure, ref: "0.5.0"}},
		{args: []string{"--kind=application", "--ref=0.4.1"}, want: updateOptions{kind: release.KindApplication, ref: "0.4.1"}},
	} {
		options, err := parseUpdateOptions(tc.args)
		if err != nil {
			t.Fatalf("parseUpdateOptions(%q): %v", tc.args, err)
		}
		if got := options.inheritSelectedRef(tc.inherited); got != tc.want {
			t.Errorf("options(%q, inherited %q) = %+v, want %+v", tc.args, tc.inherited, got, tc.want)
		}
	}
}

func TestHostEnvironmentRejectsAnUnsupportedDistribution(t *testing.T) {
	root := t.TempDir()
	environment := hostEnvironment{installDir: "/opt/remote.futrx", root: root}
	if _, err := environment.distribution(); err == nil {
		t.Fatal("a host without os-release was accepted")
	}
	writeFile(t, filepath.Join(root, "etc", "os-release"), "ID=fedora\n", 0o644)
	if _, err := environment.distribution(); err == nil || !strings.Contains(err.Error(), "detected: fedora") {
		t.Fatalf("err = %v", err)
	}
	writeFile(t, filepath.Join(root, "etc", "os-release"), "ID=\"debian\"\n", 0o644)
	if id, err := environment.distribution(); err != nil || id != "debian" {
		t.Fatalf("distribution = %q, %v", id, err)
	}
}

// TestOptionsRejectAnIPAddressAsHostname pins install.sh's check in the Go
// option parsing: an explicit hostname must be a DNS name.
func TestOptionsRejectAnIPAddressAsHostname(t *testing.T) {
	for _, hostname := range []string{"192.0.2.1", "[2001:db8::1]", "2001:db8::1"} {
		_, err := parseInstallOptions([]string{"--hostname=" + hostname, "--install-dir=/opt/remote.futrx"}, "")
		if err == nil || !strings.Contains(err.Error(), "hostname must be a DNS name, not an IP address (got: "+hostname+")") {
			t.Errorf("install --hostname=%s: err = %v", hostname, err)
		}
		if _, err := parseUpdateOptions([]string{hostname, "--ref=0.5.0"}); err == nil || !strings.Contains(err.Error(), "not an IP address") {
			t.Errorf("update %s: err = %v", hostname, err)
		}
	}
	for _, hostname := range []string{"remote.example.com", "1.2.3.4.example.com"} {
		if _, err := parseInstallOptions([]string{"--hostname=" + hostname, "--install-dir=/opt/remote.futrx"}, ""); err != nil {
			t.Errorf("install --hostname=%s: %v", hostname, err)
		}
		if _, err := parseUpdateOptions([]string{hostname}); err != nil {
			t.Errorf("update %s: %v", hostname, err)
		}
	}
}

func TestInfrastructureUpdatePreservesLocalMode(t *testing.T) {
	f := newUpdateFixture(t)
	writeFile(t, f.unit, "[Service]\nEnvironment=BASE_URL=https://remote.localhost\n", 0o644)
	u, _, _ := f.updater(t, updateOptions{kind: release.KindInfrastructure, skipWorkspaces: true})
	if err := u.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !f.steps.install.local || f.steps.install.hostname != localHostname {
		t.Fatalf("local update lost its mode: %+v", f.steps.install)
	}
	u.options.hostname = "public.example.com"
	if _, err := u.hostname(); err == nil {
		t.Fatal("local installation could become public during update")
	}
}
