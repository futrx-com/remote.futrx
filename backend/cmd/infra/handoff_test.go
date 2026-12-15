package main

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/release"
)

// fakeToolchain records the Go releases a hand-off ensures.
type fakeToolchain struct {
	versions []string
}

// execCall is one recorded process replacement.
type execCall struct {
	path string
	argv []string
	env  []string
}

// handoffFixture is an installation cloned from main whose origin has a
// shell-only release 0.0.1 that predates remote-infra, an older release
// 0.1.0 and the latest release 0.2.0, each pinning its own Go.
type handoffFixture struct {
	install   string
	legacy    string
	main      string
	runner    *hosttest.Runner
	toolchain *fakeToolchain
	execs     []execCall
	out       *bytes.Buffer
}

// Ensure records version.
func (f *fakeToolchain) Ensure(_ context.Context, version string) error {
	f.versions = append(f.versions, version)
	return nil
}

// newHandoffFixture publishes the releases and clones main.
func newHandoffFixture(t *testing.T) *handoffFixture {
	t.Helper()
	origin, install := releaseCheckout(t)
	writeFile(t, filepath.Join(origin, "infra", "update.sh"), "#!/usr/bin/env bash\n", 0o755)
	runGit(t, origin, "add", "infra/update.sh")
	legacy := commit(t, origin, "shell release", "0.0.1")
	writeFile(t, filepath.Join(origin, release.InfraEntryPoint), "package main\n", 0o644)
	runGit(t, origin, "add", release.InfraEntryPoint)
	publish := func(goVersion string, tags ...string) string {
		writeFile(t, filepath.Join(origin, "infra", "versions.env"), "NODE_MAJOR=24\nGO_VERSION="+goVersion+"\n", 0o644)
		runGit(t, origin, "add", "infra/versions.env")
		return commit(t, origin, "release "+goVersion, tags...)
	}
	publish("1.24.0", "0.1.0")
	publish("1.25.0", "0.2.0")
	tip := publish("1.26.0")
	runGit(t, filepath.Dir(install), "clone", "--quiet", "--branch", "main", origin, install)
	f := &handoffFixture{install: install, legacy: legacy, main: tip, runner: hosttest.New(t), toolchain: &fakeToolchain{}}
	f.runner.On("go build").Do(buildOutput("selected remote-infra"))
	return f
}

// handoff returns the hand-off over the fixture.
func (f *handoffFixture) handoff() handoff {
	console, out, _ := testConsole()
	f.out = out
	r := gitRunner{f.runner}
	return handoff{
		checkout:   release.Checkout{Repo: git.Open(r, f.install)},
		installDir: f.install,
		runner:     r,
		console:    console,
		toolchain:  f.toolchain,
		exec: func(path string, argv []string, env []string) error {
			f.execs = append(f.execs, execCall{path, argv, env})
			return nil
		},
	}
}

func TestInstallHandsOverToTheSelectedRelease(t *testing.T) {
	f := newHandoffFixture(t)
	options := installOptions{
		hostname: "remote.example.com", installDir: f.install, servicePort: "7682", osID: "ubuntu",
		googleClientID: "client", googleClientSecret: "s3cret", skipDNSCheck: true, rebuildBaseImage: true,
	}
	selection, err := f.handoff().SelectRelease(context.Background(), "", options)
	if err != nil {
		t.Fatal(err)
	}
	if selection.Ref != "0.2.0" || !selection.Moved {
		t.Fatalf("selection = %+v, want a move to the latest release", selection)
	}
	if !slices.Equal(f.toolchain.versions, []string{"1.25.0"}) {
		t.Fatalf("ensured Go %v, want the selected release's pin 1.25.0", f.toolchain.versions)
	}
	build := f.runner.Commands()[indexOf(f.runner.Calls(), "go build")]
	if !strings.HasPrefix(build.String(), "go build -trimpath -o ") || !strings.HasSuffix(build.String(), " ./cmd/infra") ||
		build.Dir != filepath.Join(f.install, "backend") {
		t.Fatalf("build = %s in %s", build, build.Dir)
	}
	binary := filepath.Join(f.install, "backend", "remote-infra")
	if readFile(t, binary) != "selected remote-infra" {
		t.Fatal("the selected release's remote-infra was not installed beside the backend")
	}
	leftovers, _ := filepath.Glob(filepath.Join(f.install, "backend", ".remote-infra.*"))
	if len(leftovers) != 0 {
		t.Fatalf("staging left behind: %v", leftovers)
	}
	if len(f.execs) != 1 || f.execs[0].path != binary {
		t.Fatalf("execs = %+v", f.execs)
	}
	wantArgs := []string{
		binary, "install", "--hostname=remote.example.com", "--install-dir=" + f.install,
		"--service-port=7682", "--os-id=ubuntu", "--checkout-ref=0.2.0", "--skip-dns-check",
		"--google-client-id=client", "--rebuild-base-image", "--selected",
	}
	if !slices.Equal(f.execs[0].argv, wantArgs) {
		t.Fatalf("argv = %q\nwant %q", f.execs[0].argv, wantArgs)
	}
	if !slices.Contains(f.execs[0].env, "FUTRX_GOOGLE_CLIENT_SECRET=s3cret") {
		t.Fatal("the Google client secret did not reach the selected release")
	}
	if strings.Contains(strings.Join(f.execs[0].argv, " "), "s3cret") {
		t.Fatal("the Google client secret appeared in argv")
	}
}

func TestHandoffStaysWhenTheCheckoutDoesNotMove(t *testing.T) {
	f := newHandoffFixture(t)
	runGit(t, f.install, "reset", "--quiet", "--hard", "0.1.0")
	selection, err := f.handoff().SelectRelease(context.Background(), "0.1.0", updateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if selection.Moved || len(f.execs) != 0 || len(f.toolchain.versions) != 0 || f.runner.Ran("go build") {
		t.Fatalf("an unmoved selection handed over: %+v, execs %v", selection, f.execs)
	}
}

func TestUpdateHandsOverWithItsOptions(t *testing.T) {
	f := newHandoffFixture(t)
	options := updateOptions{hostname: "remote.example.com", includeBusy: true}
	if _, err := f.handoff().SelectRelease(context.Background(), "0.1.0", options); err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(f.install, "backend", "remote-infra"),
		"update", "--kind=infrastructure", "--ref=0.1.0", "--include-busy", "--selected", "remote.example.com",
	}
	if len(f.execs) != 1 || !slices.Equal(f.execs[0].argv, want) {
		t.Fatalf("execs = %+v, want argv %q", f.execs, want)
	}
	if !slices.Equal(f.toolchain.versions, []string{"1.24.0"}) {
		t.Fatalf("ensured Go %v, want 1.24.0", f.toolchain.versions)
	}
}

func TestSelectedArgsParseBack(t *testing.T) {
	install := installOptions{hostname: "h.example.com", installDir: "/opt/r", servicePort: "7682", osID: "debian", googleClientID: "id", skipDNSCheck: true}
	parsed, err := parseInstallOptions(install.selectedArgs("0.2.0")[1:], "secret")
	if err != nil {
		t.Fatal(err)
	}
	install.checkoutRef, install.selected, install.googleClientSecret = "0.2.0", true, "secret"
	if parsed != install {
		t.Fatalf("install options round trip = %+v, want %+v", parsed, install)
	}

	update := updateOptions{hostname: "h.example.com", skipWorkspaces: true}
	reparsed, err := parseUpdateOptions(update.selectedArgs("0.2.0")[1:])
	if err != nil {
		t.Fatal(err)
	}
	update.ref, update.kind, update.selected = "0.2.0", release.KindInfrastructure, true
	if reparsed != update {
		t.Fatalf("update options round trip = %+v, want %+v", reparsed, update)
	}
}

// TestSelectedContractAcceptsEarlierFlags pins the flags earlier releases
// pass to `install --selected` and `update --selected`; a newer remote-infra
// must keep accepting all of them.
func TestSelectedContractAcceptsEarlierFlags(t *testing.T) {
	if _, err := parseInstallOptions([]string{
		"--hostname=h", "--install-dir=/opt/r", "--service-port=7682", "--os-id=ubuntu",
		"--checkout-ref=0.2.0", "--skip-dns-check", "--google-client-id=id", "--rebuild-base-image", "--selected",
	}, ""); err != nil {
		t.Fatalf("install --selected contract: %v", err)
	}
	if _, err := parseUpdateOptions([]string{
		"--kind=infrastructure", "--ref=0.2.0", "--include-busy", "--skip-workspaces", "--selected", "h.example.com",
	}); err != nil {
		t.Fatalf("update --selected contract: %v", err)
	}
}

// TestInstallSelectsUnlessTheRefIsSelected pins how install treats an older
// installer's hand-off: infra/install.sh maps FUTRX_INSTALL_CHECKOUT_SELECTED=1
// with FUTRX_CHECKOUT_REF to --selected --checkout-ref, and a selected marker
// without a ref still selects the latest release.
func TestInstallSelectsUnlessTheRefIsSelected(t *testing.T) {
	for _, tc := range []struct {
		options installOptions
		want    bool
	}{
		{installOptions{}, true},
		{installOptions{checkoutRef: "0.2.0"}, true},
		{installOptions{selected: true}, true},
		{installOptions{selected: true, checkoutRef: "0.2.0"}, false},
	} {
		if got := tc.options.needsSelection(); got != tc.want {
			t.Errorf("%+v needsSelection = %v, want %v", tc.options, got, tc.want)
		}
	}
}

// TestUpdateHandsAReleaseBeforeRemoteInfraToItsShellUpdater pins a rollback
// to a release without backend/cmd/infra: the checkout moves to it and its
// own infra/update.sh runs the way that release's updater re-executed itself,
// with nothing built.
func TestUpdateHandsAReleaseBeforeRemoteInfraToItsShellUpdater(t *testing.T) {
	f := newHandoffFixture(t)
	f.runner.Have("bash")
	t.Setenv("FUTRX_UPDATE_SELECTED_REF", "stale")
	t.Setenv("FUTRX_UPDATE_PROGRESS_PATH", "/run/progress.json")
	options := updateOptions{hostname: "remote.example.com", kind: release.KindInfrastructure, ref: "0.0.1", includeBusy: true, skipWorkspaces: true}
	selection, err := f.handoff().SelectRelease(context.Background(), "0.0.1", options)
	if err != nil {
		t.Fatal(err)
	}
	if !selection.Legacy || runGit(t, f.install, "rev-parse", "HEAD") != f.legacy {
		t.Fatalf("selection = %+v; want the checkout moved to the shell release", selection)
	}
	if f.runner.Ran("go build") || len(f.toolchain.versions) != 0 {
		t.Fatal("a release without remote-infra was built")
	}
	if !strings.Contains(f.out.String(), "0.0.1 predates remote-infra; handing over to its shell updater") {
		t.Fatalf("output = %q", f.out.String())
	}
	want := []string{"/usr/bin/bash", filepath.Join(f.install, "infra", "update.sh"), "remote.example.com", "--include-busy", "--skip-workspaces"}
	if len(f.execs) != 1 || f.execs[0].path != "/usr/bin/bash" || !slices.Equal(f.execs[0].argv, want) {
		t.Fatalf("execs = %+v, want argv %q", f.execs, want)
	}
	env := f.execs[0].env
	for _, entry := range []string{"FUTRX_UPDATE_REEXECED=1", "FUTRX_UPDATE_SELECTED_REF=0.0.1", "FUTRX_UPDATE_PROGRESS_PATH=/run/progress.json"} {
		if !slices.Contains(env, entry) {
			t.Errorf("environment lacks %s", entry)
		}
	}
	if slices.Contains(env, "FUTRX_UPDATE_SELECTED_REF=stale") {
		t.Error("the inherited selected ref was not replaced")
	}
}

// TestInstallRefusesAReleaseBeforeRemoteInfraWithoutMoving pins that install
// names the release's own installer and leaves the checkout where it was.
func TestInstallRefusesAReleaseBeforeRemoteInfraWithoutMoving(t *testing.T) {
	f := newHandoffFixture(t)
	f.runner.Have("bash")
	options := installOptions{hostname: "remote.example.com", installDir: f.install, servicePort: "7682", osID: "ubuntu", skipDNSCheck: true}
	_, err := f.handoff().SelectRelease(context.Background(), "0.0.1", options)
	if err == nil {
		t.Fatal("install accepted a release without remote-infra")
	}
	wantCommand := "curl -fsSL https://raw.githubusercontent.com/futrx-com/remote.futrx/" + f.legacy +
		"/infra/install.sh | sudo bash -s -- remote.example.com --ref=" + f.legacy + " --skip-dns-check"
	if !strings.Contains(err.Error(), "0.0.1 predates remote-infra") || !strings.Contains(err.Error(), wantCommand) {
		t.Fatalf("err = %v\nwant it to name %s", err, wantCommand)
	}
	if head := runGit(t, f.install, "rev-parse", "HEAD"); head != f.main {
		t.Fatalf("refusal moved the checkout to %s", head)
	}
	if len(f.execs) != 0 || f.runner.Ran("go build") {
		t.Fatalf("refusal handed over: %+v", f.execs)
	}
}
