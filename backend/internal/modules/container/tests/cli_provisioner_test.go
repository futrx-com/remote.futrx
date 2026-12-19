package tests

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/container/service/cli"
	"github.com/futrx-com/remote.futrx.com/internal/modules/container/service/profiles"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// cliFailedInstallWaitTimeout is how long, by default, Ensure waits after an
// install for the CLI to answer with the required version.
const cliFailedInstallWaitTimeout = 90 * time.Second

// cliRuntimeResponse is the output and error of one recorded version query.
type cliRuntimeResponse struct {
	out string
	err error
}

// cliRecordingRuntime records the provisioner's CLI operations in order, and
// the time left on the deadline of each version query, install, and repair.
type cliRecordingRuntime struct {
	available      bool
	calls          []string
	versions       []cliRuntimeResponse
	commandExists  map[string]bool
	installRunning bool
	installOut     string
	installErr     error
	repairOut      string
	repairErr      error
	installHook    func()
	versionTimeout []time.Duration
	installTimeout time.Duration
	repairTimeout  time.Duration
}

func (r *cliRecordingRuntime) Available() bool { return r.available }

func (r *cliRecordingRuntime) Version(ctx context.Context, containerName, binary string, arguments ...string) (string, error) {
	call := "version " + containerName + " " + binary
	if len(arguments) > 0 {
		call += " " + strings.Join(arguments, " ")
	}
	r.calls = append(r.calls, call)
	r.versionTimeout = append(r.versionTimeout, cliRemainingTimeout(ctx))
	if len(r.versions) == 0 {
		return "", nil
	}
	response := r.versions[0]
	r.versions = r.versions[1:]
	return response.out, response.err
}

func (r *cliRecordingRuntime) CommandExists(_ context.Context, containerName, command string) bool {
	r.calls = append(r.calls, "exists "+containerName+" "+command)
	return r.commandExists[command]
}

func (r *cliRecordingRuntime) InstallRunning(_ context.Context, containerName, packageName string) bool {
	r.calls = append(r.calls, "install running "+containerName+" "+packageName)
	return r.installRunning
}

func (r *cliRecordingRuntime) InstallNPM(ctx context.Context, containerName, npmPackage string) (string, error) {
	r.calls = append(r.calls, "install npm "+containerName+" "+npmPackage)
	r.installTimeout = cliRemainingTimeout(ctx)
	if r.installHook != nil {
		r.installHook()
	}
	return r.installOut, r.installErr
}

func (r *cliRecordingRuntime) Repair(ctx context.Context, containerName, script string) (string, error) {
	r.calls = append(r.calls, "repair "+containerName+" "+script)
	r.repairTimeout = cliRemainingTimeout(ctx)
	return r.repairOut, r.repairErr
}

// cliRemainingTimeout returns the time left before ctx's deadline, or zero
// if it has none.
func cliRemainingTimeout(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return 0
	}
	return time.Until(deadline)
}

// cliAssertApproximateTimeout fails t unless got is within a second below
// want.
func cliAssertApproximateTimeout(t *testing.T, got, want time.Duration) {
	t.Helper()
	if got <= want-time.Second || got > want {
		t.Fatalf("timeout = %s, want approximately %s", got, want)
	}
}

func TestCLIEnsureReturnsImmediatelyWhenUnversionedCLIExists(t *testing.T) {
	runtime := &cliRecordingRuntime{
		available:     true,
		commandExists: map[string]bool{"agent": true},
	}
	spec := harnessprovisioning.CLISpec{Binary: "agent", PackageName: "@vendor/agent"}

	if err := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), nil).
		Ensure(context.Background(), "c1", spec); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	wantCalls := []string{"exists c1 agent"}
	if !reflect.DeepEqual(runtime.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", runtime.calls, wantCalls)
	}
}

func TestCLIEnsureReportsUnavailableRuntimeWithoutQueries(t *testing.T) {
	runtime := &cliRecordingRuntime{}

	err := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), nil).
		Ensure(context.Background(), "c1", harnessprovisioning.CLISpec{})

	if err == nil || err.Error() != "lxc not available" {
		t.Fatalf("Ensure error = %v", err)
	}
	if len(runtime.calls) != 0 {
		t.Fatalf("calls = %v, want none", runtime.calls)
	}
}

func TestCLIEnsureKeepsNPMInstallSequenceAndTimeout(t *testing.T) {
	runtime := &cliRecordingRuntime{
		available: true,
		versions: []cliRuntimeResponse{
			{out: "agent 1.2.2"},
			{out: "agent 1.2.3"},
		},
		commandExists: map[string]bool{"npm": true},
	}
	spec := harnessprovisioning.CLISpec{
		Name:               "agent",
		Binary:             "agent",
		VersionArgs:        []string{"version"},
		PackageName:        "@vendor/agent",
		Version:            "1.2.3",
		CheckVersion:       true,
		VerifyAfterInstall: true,
		InstallTimeout:     5 * time.Minute,
	}
	provisioner := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), func([]harnessprovisioning.Profile) (string, error) {
		t.Fatal("repair recipe called for npm install")
		return "", nil
	})

	if err := provisioner.Ensure(context.Background(), "c1", spec); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	wantCalls := []string{
		"version c1 agent version",
		"install running c1 @vendor/agent",
		"exists c1 npm",
		"install npm c1 @vendor/agent@1.2.3",
		"version c1 agent version",
	}
	if !reflect.DeepEqual(runtime.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", runtime.calls, wantCalls)
	}
	cliAssertApproximateTimeout(t, runtime.installTimeout, spec.InstallTimeout)
}

func TestCLIEnsureWaitsForAnInstalledCLIToAnswer(t *testing.T) {
	runtime := &cliRecordingRuntime{
		available: true,
		versions: []cliRuntimeResponse{
			{out: "agent 1.2.2"},
			{err: context.DeadlineExceeded},
			{out: "agent 1.2.3"},
		},
		commandExists: map[string]bool{"npm": true},
	}
	spec := harnessprovisioning.CLISpec{
		Binary: "agent", PackageName: "@vendor/agent", Version: "1.2.3",
		CheckVersion: true, VerifyAfterInstall: true, InstallTimeout: 5 * time.Minute,
	}
	provisioner := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), nil).
		WithTiming(cli.Timing{InstallWait: cliFailedInstallWaitTimeout, PollInterval: time.Millisecond})

	if err := provisioner.Ensure(context.Background(), "c1", spec); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	wantCalls := []string{
		"version c1 agent",
		"install running c1 @vendor/agent",
		"exists c1 npm",
		"install npm c1 @vendor/agent@1.2.3",
		"version c1 agent",
		"version c1 agent",
	}
	if !reflect.DeepEqual(runtime.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", runtime.calls, wantCalls)
	}
	cliAssertApproximateTimeout(t, runtime.versionTimeout[1], cliFailedInstallWaitTimeout)
}

func TestCLIEnsureReportsAnInstalledCLIThatNeverAnswers(t *testing.T) {
	runtime := &cliRecordingRuntime{
		available:     true,
		versions:      []cliRuntimeResponse{{out: "agent 1.2.2"}},
		commandExists: map[string]bool{"npm": true},
	}
	spec := harnessprovisioning.CLISpec{
		Name: "agent", Binary: "agent", PackageName: "@vendor/agent", Version: "1.2.3",
		CheckVersion: true, VerifyAfterInstall: true, InstallTimeout: 5 * time.Minute,
	}
	provisioner := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), nil).
		WithTiming(cli.Timing{InstallWait: 20 * time.Millisecond, PollInterval: time.Millisecond})

	err := provisioner.Ensure(context.Background(), "c1", spec)
	if err == nil || !strings.Contains(err.Error(), "install agent in c1 completed but the required version is unavailable") ||
		!errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Ensure = %v", err)
	}
}

func TestCLIEnsureWaitsForRunningInstallBeforeStartingAnother(t *testing.T) {
	runtime := &cliRecordingRuntime{
		available:      true,
		versions:       []cliRuntimeResponse{{out: "agent 1.2.2"}, {out: "agent 1.2.3"}},
		installRunning: true,
	}
	spec := harnessprovisioning.CLISpec{
		Binary:         "agent",
		PackageName:    "@vendor/agent",
		Version:        "1.2.3",
		CheckVersion:   true,
		WaitTimeout:    2 * time.Minute,
		InstallTimeout: 5 * time.Minute,
	}

	if err := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), nil).
		Ensure(context.Background(), "c1", spec); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	wantCalls := []string{
		"version c1 agent",
		"install running c1 @vendor/agent",
		"version c1 agent",
	}
	if !reflect.DeepEqual(runtime.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", runtime.calls, wantCalls)
	}
	cliAssertApproximateTimeout(t, runtime.versionTimeout[1], spec.WaitTimeout)
}

func TestCLIEnsureUsesRepairRecipeWhenNPMIsMissing(t *testing.T) {
	configured := []harnessprovisioning.Profile{{ID: "agent"}}
	runtime := &cliRecordingRuntime{
		available:     true,
		versions:      []cliRuntimeResponse{{out: "agent 1.2.2"}},
		commandExists: map[string]bool{"npm": false},
	}
	spec := harnessprovisioning.CLISpec{
		Name:           "agent",
		Binary:         "agent",
		PackageName:    "@vendor/agent",
		Version:        "1.2.3",
		CheckVersion:   true,
		InstallTimeout: 5 * time.Minute,
	}
	recipeCalls := 0
	provisioner := cli.NewProvisioner(runtime, profiles.NewCatalog(configured), func(got []harnessprovisioning.Profile) (string, error) {
		recipeCalls++
		if !reflect.DeepEqual(got, configured) {
			t.Fatalf("recipe profiles = %#v, want %#v", got, configured)
		}
		return "repair-script", nil
	})

	if err := provisioner.Ensure(context.Background(), "c1", spec); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if recipeCalls != 1 {
		t.Fatalf("recipe calls = %d, want 1", recipeCalls)
	}
	wantCalls := []string{
		"version c1 agent",
		"install running c1 @vendor/agent",
		"exists c1 npm",
		"repair c1 repair-script",
	}
	if !reflect.DeepEqual(runtime.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", runtime.calls, wantCalls)
	}
	cliAssertApproximateTimeout(t, runtime.repairTimeout, spec.InstallTimeout)
}

func TestCLIEnsureImageRepairModeBypassesNPMProbe(t *testing.T) {
	runtime := &cliRecordingRuntime{
		available: true,
		versions:  []cliRuntimeResponse{{out: "agent 1.2.2"}},
	}
	spec := harnessprovisioning.CLISpec{
		Binary:         "agent",
		PackageName:    "@vendor/agent",
		Version:        "1.2.3",
		CheckVersion:   true,
		InstallMode:    harnessprovisioning.InstallWithImageRepair,
		InstallTimeout: 8 * time.Minute,
	}
	provisioner := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), func([]harnessprovisioning.Profile) (string, error) {
		return "repair-script", nil
	})

	if err := provisioner.Ensure(context.Background(), "c1", spec); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	wantCalls := []string{
		"version c1 agent",
		"install running c1 @vendor/agent",
		"repair c1 repair-script",
	}
	if !reflect.DeepEqual(runtime.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", runtime.calls, wantCalls)
	}
	cliAssertApproximateTimeout(t, runtime.repairTimeout, spec.InstallTimeout)
}

func TestCLIEnsurePreservesRepairPreparationError(t *testing.T) {
	recipeErr := errors.New("recipe failed")
	runtime := &cliRecordingRuntime{
		available:     true,
		versions:      []cliRuntimeResponse{{out: "agent 1.2.2"}},
		commandExists: map[string]bool{"npm": false},
	}
	spec := harnessprovisioning.CLISpec{
		Binary:         "agent",
		PackageName:    "@vendor/agent",
		Version:        "1.2.3",
		CheckVersion:   true,
		InstallTimeout: time.Minute,
	}

	err := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), func([]harnessprovisioning.Profile) (string, error) {
		return "", recipeErr
	}).Ensure(context.Background(), "c1", spec)

	if err == nil || err.Error() != "prepare agent CLI repair: recipe failed" {
		t.Fatalf("Ensure error = %v", err)
	}
	if !errors.Is(err, recipeErr) {
		t.Fatalf("Ensure error = %v, want wrapped recipe error", err)
	}
}

func TestCLIEnsureFailedInstallWaitsForConcurrentSuccess(t *testing.T) {
	installErr := errors.New("npm failed")
	runtime := &cliRecordingRuntime{
		available:      true,
		versions:       []cliRuntimeResponse{{out: "agent 1.2.2"}, {out: "agent 1.2.3"}},
		commandExists:  map[string]bool{"npm": true},
		installOut:     "failed",
		installErr:     installErr,
		installRunning: false,
	}
	spec := harnessprovisioning.CLISpec{
		Binary:         "agent",
		PackageName:    "@vendor/agent",
		Version:        "1.2.3",
		CheckVersion:   true,
		InstallTimeout: 5 * time.Minute,
	}

	if err := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), nil).
		Ensure(context.Background(), "c1", spec); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	wantCalls := []string{
		"version c1 agent",
		"install running c1 @vendor/agent",
		"exists c1 npm",
		"install npm c1 @vendor/agent@1.2.3",
		"version c1 agent",
	}
	if !reflect.DeepEqual(runtime.calls, wantCalls) {
		t.Fatalf("calls = %#v, want %#v", runtime.calls, wantCalls)
	}
	cliAssertApproximateTimeout(t, runtime.versionTimeout[1], cliFailedInstallWaitTimeout)
}

func TestCLIEnsurePreservesInstallFailureTextAndCause(t *testing.T) {
	installErr := errors.New("npm failed")
	ctx, cancel := context.WithCancel(context.Background())
	runtime := &cliRecordingRuntime{
		available:     true,
		versions:      []cliRuntimeResponse{{out: "agent 1.2.2"}, {out: "agent 1.2.2"}},
		commandExists: map[string]bool{"npm": true},
		installOut:    "npm output",
		installErr:    installErr,
		installHook:   cancel,
	}
	spec := harnessprovisioning.CLISpec{
		Name:           "agent",
		Binary:         "agent",
		PackageName:    "@vendor/agent",
		Version:        "1.2.3",
		ReportVersion:  true,
		CheckVersion:   true,
		InstallTimeout: 5 * time.Minute,
	}

	err := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), nil).Ensure(ctx, "c1", spec)

	want := "install agent 1.2.3 in c1: npm failed; output: npm output"
	if err == nil || err.Error() != want {
		t.Fatalf("Ensure error = %v, want %q", err, want)
	}
	if !errors.Is(err, installErr) {
		t.Fatalf("Ensure error = %v, want wrapped install error", err)
	}
}

func TestCLIEnsureInstallLabelReportsVersionOnlyWhenRequested(t *testing.T) {
	tests := []struct {
		name          string
		reportVersion bool
		want          string
	}{
		{name: "without version", want: "install agent in c1: npm failed; output: npm output"},
		{name: "with version", reportVersion: true, want: "install agent 1.2.3 in c1: npm failed; output: npm output"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runtime := &cliRecordingRuntime{
				available:     true,
				versions:      []cliRuntimeResponse{{out: "agent 1.2.2"}},
				commandExists: map[string]bool{"npm": true},
				installOut:    "npm output",
				installErr:    errors.New("npm failed"),
			}
			spec := harnessprovisioning.CLISpec{
				Name:           "agent",
				Binary:         "agent",
				PackageName:    "@vendor/agent",
				Version:        "1.2.3",
				ReportVersion:  tt.reportVersion,
				CheckVersion:   true,
				InstallTimeout: time.Minute,
			}
			provisioner := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), nil).
				WithTiming(cli.Timing{InstallWait: time.Millisecond, PollInterval: time.Millisecond})

			if err := provisioner.Ensure(context.Background(), "c1", spec); err == nil || err.Error() != tt.want {
				t.Fatalf("Ensure error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestCLIEnsureTreatsVersionOutputAsReadyOnlyAtOrAboveThePin(t *testing.T) {
	tests := []struct {
		name    string
		actual  string
		minimum string
		want    bool
	}{
		{name: "output at pin", actual: "agent-cli 0.144.1", minimum: "0.144.1", want: true},
		{name: "prefixed version", actual: "opencode v2.6.4", minimum: "2.6.4", want: true},
		{name: "older prefixed version", actual: "opencode v2.6.3", minimum: "2.6.4", want: false},
		{name: "output above pin", actual: "2.1.207 (Agent CLI)", minimum: "2.1.206", want: true},
		{name: "older patch", actual: "agent-cli 0.144.0", minimum: "0.144.1", want: false},
		{name: "same-core prerelease", actual: "agent-cli 0.144.1-alpha.2", minimum: "0.144.1", want: false},
		{name: "newer prerelease core", actual: "agent-cli 0.145.0-alpha.2", minimum: "0.144.1", want: true},
		{name: "unparseable", actual: "agent unknown", minimum: "0.144.1", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A ready CLI ends Ensure after the version query; any other
			// answer goes on to install the pin.
			runtime := &cliRecordingRuntime{
				available:     true,
				versions:      []cliRuntimeResponse{{out: tt.actual}},
				commandExists: map[string]bool{"npm": true},
			}
			spec := harnessprovisioning.CLISpec{
				Binary:         "agent",
				PackageName:    "@vendor/agent",
				Version:        tt.minimum,
				CheckVersion:   true,
				InstallTimeout: time.Minute,
			}

			if err := cli.NewProvisioner(runtime, profiles.NewCatalog(nil), nil).
				Ensure(context.Background(), "c1", spec); err != nil {
				t.Fatalf("Ensure: %v", err)
			}
			if got := len(runtime.calls) == 1; got != tt.want {
				t.Fatalf("version %q against pin %q: ready = %v, want %v (calls %q)",
					tt.actual, tt.minimum, got, tt.want, runtime.calls)
			}
		})
	}
}
