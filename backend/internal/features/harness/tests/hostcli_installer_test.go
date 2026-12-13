package tests

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/hostcli"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// hostcliTestManagedPrefix is the managed prefix every test installer uses.
const hostcliTestManagedPrefix = "/managed/host-clis"

// hostcliFakeRuntime is a hostcli.Runtime over in-memory executables that
// records every version probe and installation.
type hostcliFakeRuntime struct {
	exists           map[string]bool
	executablePaths  map[string]string
	versions         map[string]string
	npmInstalls      []hostcliNPMInstall
	scriptInstalls   []hostcliScriptInstall
	installErr       error
	installedOutput  string
	waitForCancel    bool
	installHook      func()
	versionBinaries  []string
	versionCalls     [][]string
	versionTimeout   []time.Duration
	blockVersionCall int
}

// hostcliNPMInstall records one InstallNPM call.
type hostcliNPMInstall struct {
	prefix     string
	npmPackage string
}

// hostcliScriptInstall records one InstallScript call.
type hostcliScriptInstall struct {
	script     string
	executable string
}

func (r *hostcliFakeRuntime) CommandExists(executablePath string) bool {
	return r.exists[executablePath]
}

func (r *hostcliFakeRuntime) ExecutablePath(binary string) string {
	return r.executablePaths[binary]
}

func (r *hostcliFakeRuntime) Version(ctx context.Context, binary string, arguments ...string) (string, error) {
	r.versionBinaries = append(r.versionBinaries, binary)
	r.versionCalls = append(r.versionCalls, append([]string(nil), arguments...))
	r.versionTimeout = append(r.versionTimeout, hostcliRemainingContextTimeout(ctx))
	if r.blockVersionCall == len(r.versionCalls) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	version, ok := r.versions[binary]
	if !ok {
		return "", errors.New("missing binary")
	}
	return version, nil
}

func (r *hostcliFakeRuntime) InstallNPM(ctx context.Context, prefix, npmPackage string) (string, error) {
	r.npmInstalls = append(r.npmInstalls, hostcliNPMInstall{prefix: prefix, npmPackage: npmPackage})
	if r.waitForCancel {
		<-ctx.Done()
		return "", ctx.Err()
	}
	if r.installHook != nil {
		r.installHook()
	}
	if r.installErr == nil {
		executable := filepath.Join(prefix, "bin", "future")
		r.versions[executable] = r.installedOutput
		r.exists[executable] = true
		r.executablePaths["future"] = executable
	}
	return "npm output", r.installErr
}

// hostcliRemainingContextTimeout returns the time left before ctx's deadline,
// or 0 without one.
func hostcliRemainingContextTimeout(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return 0
	}
	return time.Until(deadline)
}

func (r *hostcliFakeRuntime) InstallScript(_ context.Context, script, executable string) (string, error) {
	r.scriptInstalls = append(r.scriptInstalls, hostcliScriptInstall{script: script, executable: executable})
	if r.installErr == nil {
		r.versions[executable] = r.installedOutput
		r.exists[executable] = true
		r.executablePaths["future"] = executable
	}
	return "script output", r.installErr
}

func TestHostcliEnsureAllSkipsMatchingPinnedVersion(t *testing.T) {
	runtime := hostcliNewFakeRuntime("future 1.2.3")
	results, err := hostcliNewTestInstaller(runtime, time.Second).EnsureAll(context.Background(), []provisioning.Profile{hostcliTestProfile(provisioning.InstallWithNPM)})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Changed || results[0].DetectedVersion != "1.2.3" {
		t.Fatalf("results = %#v", results)
	}
	if len(runtime.npmInstalls) != 0 {
		t.Fatalf("npm installs = %#v", runtime.npmInstalls)
	}
	if len(runtime.versionCalls) != 1 || !slices.Equal(runtime.versionCalls[0], []string{"version"}) {
		t.Fatalf("version calls = %#v", runtime.versionCalls)
	}
	if len(runtime.versionBinaries) != 1 || runtime.versionBinaries[0] != hostcliTestManagedExecutable("future") {
		t.Fatalf("version binaries = %#v", runtime.versionBinaries)
	}
}

func TestHostcliEnsureAllInstallsNPMModesAtExactPin(t *testing.T) {
	for _, mode := range []provisioning.InstallMode{
		provisioning.InstallWithNPM,
		provisioning.InstallWithImageRepair,
	} {
		t.Run(string(mode), func(t *testing.T) {
			runtime := hostcliNewFakeRuntime("future 1.2.2")
			runtime.installedOutput = "future version 1.2.3"
			results, err := hostcliNewTestInstaller(runtime, time.Second).EnsureAll(context.Background(), []provisioning.Profile{hostcliTestProfile(mode)})
			if err != nil {
				t.Fatal(err)
			}
			wantInstall := hostcliNPMInstall{prefix: hostcliTestManagedPrefix, npmPackage: "future-cli@1.2.3"}
			if len(runtime.npmInstalls) != 1 || runtime.npmInstalls[0] != wantInstall {
				t.Fatalf("npm installs = %#v", runtime.npmInstalls)
			}
			if len(results) != 1 || !results[0].Changed || results[0].DetectedVersion != "1.2.3" {
				t.Fatalf("results = %#v", results)
			}
		})
	}
}

func TestHostcliEnsureAllRunsPinnedScriptPolicy(t *testing.T) {
	profile := hostcliTestProfile(provisioning.InstallWithScript)
	profile.CLI.PackageName = ""
	profile.CLI.InstallScript = "install future 1.2.3"
	runtime := hostcliNewFakeRuntime("")
	runtime.installedOutput = "1.2.3"
	if _, err := hostcliNewTestInstaller(runtime, time.Second).EnsureAll(context.Background(), []provisioning.Profile{profile}); err != nil {
		t.Fatal(err)
	}
	wantInstall := hostcliScriptInstall{script: profile.CLI.InstallScript, executable: hostcliTestManagedExecutable("future")}
	if len(runtime.scriptInstalls) != 1 || runtime.scriptInstalls[0] != wantInstall {
		t.Fatalf("script installs = %#v", runtime.scriptInstalls)
	}
	if len(runtime.npmInstalls) != 0 {
		t.Fatalf("npm installs = %#v", runtime.npmInstalls)
	}
}

func TestHostcliEnsureAllRejectsSuccessfulInstallWithWrongVersion(t *testing.T) {
	runtime := hostcliNewFakeRuntime("future 1.2.2")
	runtime.installedOutput = "future 1.2.4"
	_, err := hostcliNewTestInstaller(runtime, time.Second).EnsureAll(context.Background(), []provisioning.Profile{hostcliTestProfile(provisioning.InstallWithNPM)})
	if err == nil || !strings.Contains(err.Error(), "managed executable") ||
		!strings.Contains(err.Error(), `detected "1.2.4", want "1.2.3"`) {
		t.Fatalf("error = %v", err)
	}
}

func TestHostcliEnsureAllRejectsPATHThatDoesNotSelectManagedExecutable(t *testing.T) {
	runtime := hostcliNewFakeRuntime("future 1.2.3")
	runtime.executablePaths["future"] = "/legacy/bin/future"

	_, err := hostcliNewTestInstaller(runtime, time.Second).EnsureAll(
		context.Background(),
		[]provisioning.Profile{hostcliTestProfile(provisioning.InstallWithNPM)},
	)
	if err == nil || !strings.Contains(err.Error(), `managed executable "/managed/host-clis/bin/future"`) ||
		!strings.Contains(err.Error(), `PATH resolves "future" to "/legacy/bin/future"`) {
		t.Fatalf("error = %v", err)
	}
	if len(runtime.npmInstalls) != 0 {
		t.Fatalf("installer should not reinstall a current managed executable: %#v", runtime.npmInstalls)
	}
}

func TestHostcliEnsureAllMigratesLegacyPATHExecutableIntoManagedPrefix(t *testing.T) {
	runtime := hostcliNewFakeRuntime("")
	runtime.executablePaths["future"] = "/usr/bin/future"
	runtime.versions["/usr/bin/future"] = "future 1.2.2"
	runtime.exists["/usr/bin/future"] = true
	runtime.installedOutput = "future 1.2.3"

	results, err := hostcliNewTestInstaller(runtime, time.Second).EnsureAll(
		context.Background(),
		[]provisioning.Profile{hostcliTestProfile(provisioning.InstallWithNPM)},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || !results[0].Changed || runtime.executablePaths["future"] != hostcliTestManagedExecutable("future") {
		t.Fatalf("results = %#v, executable = %q", results, runtime.executablePaths["future"])
	}
}

func TestHostcliEnsureAllReturnsProviderScopedInstallFailure(t *testing.T) {
	runtime := hostcliNewFakeRuntime("")
	runtime.installErr = errors.New("registry unavailable")
	_, err := hostcliNewTestInstaller(runtime, time.Second).EnsureAll(context.Background(), []provisioning.Profile{hostcliTestProfile(provisioning.InstallWithNPM)})
	if err == nil || !strings.Contains(err.Error(), `converge host agent "future-agent"`) ||
		!strings.Contains(err.Error(), "registry unavailable") {
		t.Fatalf("error = %v", err)
	}
}

func TestHostcliEnsureAllSupportsExistenceOnlyPolicies(t *testing.T) {
	profile := hostcliTestProfile(provisioning.InstallWithNPM)
	profile.CLI.CheckVersion = false
	runtime := hostcliNewFakeRuntime("")
	runtime.exists[hostcliTestManagedExecutable("future")] = true
	runtime.executablePaths["future"] = hostcliTestManagedExecutable("future")
	results, err := hostcliNewTestInstaller(runtime, time.Second).EnsureAll(context.Background(), []provisioning.Profile{profile})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Changed {
		t.Fatalf("results = %#v", results)
	}
	if results[0].VersionChecked || results[0].DetectedVersion != "" {
		t.Fatalf("existence-only result claims a version check: %#v", results[0])
	}
}

func TestHostcliEnsureAllBoundsEachInstallation(t *testing.T) {
	profile := hostcliTestProfile(provisioning.InstallWithNPM)
	profile.CLI.InstallTimeout = 20 * time.Millisecond
	runtime := hostcliNewFakeRuntime("")
	runtime.waitForCancel = true
	started := time.Now()
	_, err := hostcliNewTestInstaller(runtime, time.Second).EnsureAll(context.Background(), []provisioning.Profile{profile})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline exceeded", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("timed installation took %s", elapsed)
	}
}

func TestHostcliEnsureAllBoundsVersionChecks(t *testing.T) {
	for name, testCase := range map[string]struct {
		blockedCall int
		wantError   bool
	}{
		"initial probe":             {blockedCall: 1},
		"post-install verification": {blockedCall: 2, wantError: true},
	} {
		t.Run(name, func(t *testing.T) {
			runtime := hostcliNewFakeRuntime("future 1.2.2")
			runtime.installedOutput = "future 1.2.3"
			runtime.blockVersionCall = testCase.blockedCall
			installer := hostcliNewTestInstaller(runtime, 20*time.Millisecond)
			started := time.Now()
			_, err := installer.EnsureAll(context.Background(), []provisioning.Profile{hostcliTestProfile(provisioning.InstallWithNPM)})
			if (err != nil) != testCase.wantError {
				t.Fatalf("error = %v, want error %t", err, testCase.wantError)
			}
			if elapsed := time.Since(started); elapsed > time.Second {
				t.Fatalf("version-check failure took %s", elapsed)
			}
		})
	}
}

func TestHostcliEnsureAllRejectsNonPositiveVersionTimeout(t *testing.T) {
	_, err := hostcli.New(hostcliNewFakeRuntime("future 1.2.3"), 0, hostcliTestManagedPrefix).EnsureAll(
		context.Background(),
		[]provisioning.Profile{hostcliTestProfile(provisioning.InstallWithNPM)},
	)
	if err == nil || !strings.Contains(err.Error(), "version timeout must be positive") {
		t.Fatalf("error = %v", err)
	}
}

func TestHostcliEnsureAllRejectsUnsafeManagedPrefix(t *testing.T) {
	for _, prefix := range []string{"", ".", "/"} {
		_, err := hostcli.New(hostcliNewFakeRuntime(""), time.Second, prefix).EnsureAll(
			context.Background(),
			[]provisioning.Profile{hostcliTestProfile(provisioning.InstallWithNPM)},
		)
		if err == nil || !strings.Contains(err.Error(), "managed prefix must be an absolute path below root") {
			t.Fatalf("prefix %q error = %v", prefix, err)
		}
	}
}

func TestHostcliEnsureAllRejectsBinaryOutsideManagedBinDirectory(t *testing.T) {
	for _, binary := range []string{"", ".", "..", "../future", "/usr/bin/future"} {
		profile := hostcliTestProfile(provisioning.InstallWithNPM)
		profile.CLI.Binary = binary
		_, err := hostcliNewTestInstaller(hostcliNewFakeRuntime(""), time.Second).EnsureAll(
			context.Background(),
			[]provisioning.Profile{profile},
		)
		if err == nil || !strings.Contains(err.Error(), "binary must be a plain file name") {
			t.Fatalf("binary %q error = %v", binary, err)
		}
	}
}

func TestHostcliEnsureAllGivesPostInstallVerificationAnIndependentDeadline(t *testing.T) {
	runtime := hostcliNewFakeRuntime("future 1.2.2")
	runtime.installedOutput = "future 1.2.3"
	runtime.installHook = func() {
		time.Sleep(150 * time.Millisecond)
	}
	profile := hostcliTestProfile(provisioning.InstallWithNPM)
	profile.CLI.InstallTimeout = 200 * time.Millisecond
	installer := hostcliNewTestInstaller(runtime, time.Second)

	if _, err := installer.EnsureAll(context.Background(), []provisioning.Profile{profile}); err != nil {
		t.Fatal(err)
	}
	if got := runtime.versionTimeout[1]; got < 500*time.Millisecond {
		t.Fatalf("post-install version timeout = %s, want an independent deadline", got)
	}
}

// TestHostcliMatchSemanticVersionRecognizesCLIOutputForms checks how
// EnsureAll reads a version probe's output. Output holding the pinned version
// needs no install. Otherwise the CLI is installed; the installed CLI prints
// the same output and verification is off, so the result still reports the
// last version the output names, or none.
func TestHostcliMatchSemanticVersionRecognizesCLIOutputForms(t *testing.T) {
	for name, testCase := range map[string]struct {
		input        string
		want         string
		wantMatch    bool
		wantDetected string
	}{
		"plain":           {input: "claude 1.2.3 (Claude Code)", want: "1.2.3", wantMatch: true, wantDetected: "1.2.3"},
		"prerelease":      {input: "codex-cli 1.2.3-beta.1", want: "1.2.3-beta.1", wantMatch: true, wantDetected: "1.2.3-beta.1"},
		"v prefix":        {input: "v1.2.3", want: "1.2.3", wantMatch: true, wantDetected: "1.2.3"},
		"warning version": {input: "runtime 22.19.0 warning\nfuture 1.2.3", want: "1.2.3", wantMatch: true, wantDetected: "1.2.3"},
		"mismatch":        {input: "runtime 22.19.0 warning\nfuture 1.2.2", want: "1.2.3", wantDetected: "1.2.2"},
		"no version":      {input: "no version", want: "1.2.3"},
	} {
		t.Run(name, func(t *testing.T) {
			runtime := hostcliNewFakeRuntime(testCase.input)
			runtime.installedOutput = testCase.input
			profile := hostcliTestProfile(provisioning.InstallWithNPM)
			profile.CLI.Version = testCase.want
			profile.CLI.VerifyAfterInstall = false
			results, err := hostcliNewTestInstaller(runtime, time.Second).EnsureAll(context.Background(), []provisioning.Profile{profile})
			if err != nil {
				t.Fatal(err)
			}
			if len(results) != 1 {
				t.Fatalf("results = %#v", results)
			}
			matched, detected := !results[0].Changed, results[0].DetectedVersion
			if matched != testCase.wantMatch || detected != testCase.wantDetected {
				t.Fatalf("version output %q against %q = (match %t, %q), want (match %t, %q)",
					testCase.input, testCase.want, matched, detected, testCase.wantMatch, testCase.wantDetected)
			}
			if installed := len(runtime.npmInstalls) != 0; installed == testCase.wantMatch {
				t.Fatalf("installs = %#v, want an install only without a match", runtime.npmInstalls)
			}
		})
	}
}

// hostcliNewFakeRuntime returns a runtime whose managed "future" executable
// prints version, or that has none when version is empty.
func hostcliNewFakeRuntime(version string) *hostcliFakeRuntime {
	runtime := &hostcliFakeRuntime{
		exists:          make(map[string]bool),
		executablePaths: make(map[string]string),
		versions:        make(map[string]string),
	}
	if version != "" {
		executable := hostcliTestManagedExecutable("future")
		runtime.exists[executable] = true
		runtime.executablePaths["future"] = executable
		runtime.versions[executable] = version
	}
	return runtime
}

// hostcliNewTestInstaller returns an installer over runtime under the test
// managed prefix.
func hostcliNewTestInstaller(runtime hostcli.Runtime, versionTimeout time.Duration) *hostcli.Installer {
	return hostcli.New(runtime, versionTimeout, hostcliTestManagedPrefix)
}

// hostcliTestManagedExecutable returns binary's path in the managed bin folder.
func hostcliTestManagedExecutable(binary string) string {
	return filepath.Join(hostcliTestManagedPrefix, "bin", binary)
}

// hostcliTestProfile returns a "future-agent" profile pinned to 1.2.3 that
// installs with mode.
func hostcliTestProfile(mode provisioning.InstallMode) provisioning.Profile {
	return provisioning.Profile{
		ID: "future-agent",
		CLI: provisioning.CLISpec{
			Name:               "Future Agent",
			ImageLabel:         "future-agent",
			Binary:             "future",
			VersionArgs:        []string{"version"},
			PackageName:        "future-cli",
			Version:            "1.2.3",
			ReportVersion:      true,
			CheckVersion:       true,
			VerifyAfterInstall: true,
			InstallMode:        mode,
			InstallTimeout:     time.Minute,
		},
	}
}
