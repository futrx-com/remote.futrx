package tests

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	lxdlifecycle "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/lifecycle"
	"github.com/futrx-com/remote.futrx.com/internal/modules/container/service"
)

// lxdlifecycleRunnerResponse is what a fake runner returns for one call.
type lxdlifecycleRunnerResponse struct {
	out string
	err error
}

// lxdlifecycleTimeoutThenMissingRunner blocks every delete until its context
// ends and reports the instance missing for every other call, as LXD does
// when the daemon finishes a delete after the CLI gave up.
type lxdlifecycleTimeoutThenMissingRunner struct {
	calls [][]string
}

func (r *lxdlifecycleTimeoutThenMissingRunner) Available() bool { return true }

func (r *lxdlifecycleTimeoutThenMissingRunner) Run(ctx context.Context, args ...string) (string, error) {
	r.calls = append(r.calls, slices.Clone(args))
	if args[0] == "delete" {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return "Error: Instance not found", errors.New("exit 1")
}

func (r *lxdlifecycleTimeoutThenMissingRunner) RunStdin(ctx context.Context, _ io.Reader, args ...string) (string, error) {
	return r.Run(ctx, args...)
}

// lxdlifecycleRecordingRunner records each call's arguments and answers the
// calls in order with responses, then with empty success.
type lxdlifecycleRecordingRunner struct {
	available bool
	responses []lxdlifecycleRunnerResponse
	calls     [][]string
}

func (r *lxdlifecycleRecordingRunner) Available() bool { return r.available }

func (r *lxdlifecycleRecordingRunner) Run(_ context.Context, args ...string) (string, error) {
	r.calls = append(r.calls, slices.Clone(args))
	callIndex := len(r.calls) - 1
	if callIndex >= len(r.responses) {
		return "", nil
	}
	return r.responses[callIndex].out, r.responses[callIndex].err
}

func (r *lxdlifecycleRecordingRunner) RunStdin(ctx context.Context, _ io.Reader, args ...string) (string, error) {
	return r.Run(ctx, args...)
}

// lxdlifecycleDeadlineRunner records the deadline and error of the context
// of the last call.
type lxdlifecycleDeadlineRunner struct {
	lxdlifecycleRecordingRunner
	deadline time.Time
	ctxErr   error
}

func (r *lxdlifecycleDeadlineRunner) Run(ctx context.Context, args ...string) (string, error) {
	r.deadline, _ = ctx.Deadline()
	r.ctxErr = ctx.Err()
	return r.lxdlifecycleRecordingRunner.Run(ctx, args...)
}

// lxdlifecycleSlowStartRunner blocks every start until its context ends, as
// a CLI killed while the daemon still starts the container.
type lxdlifecycleSlowStartRunner struct{ lxdlifecycleRecordingRunner }

func (r *lxdlifecycleSlowStartRunner) Run(ctx context.Context, args ...string) (string, error) {
	if args[0] == "start" {
		r.calls = append(r.calls, slices.Clone(args))
		<-ctx.Done()
		return "", errors.New("signal: killed")
	}
	return r.lxdlifecycleRecordingRunner.Run(ctx, args...)
}

func TestLXDLifecycleInitUsesConfiguredTimeout(t *testing.T) {
	for _, tt := range []struct {
		name       string
		configured time.Duration
		want       time.Duration
	}{
		{name: "default", want: 10 * time.Minute},
		{name: "negative falls back", configured: -time.Minute, want: 10 * time.Minute},
		{name: "longer unpack", configured: 20 * time.Minute, want: 20 * time.Minute},
		{name: "shorter unpack", configured: 30 * time.Second, want: 30 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			runner := &lxdlifecycleDeadlineRunner{}
			client := lxdlifecycle.NewClient(runner, tt.configured)
			before := time.Now()
			if err := client.Init(context.Background(), "local:base", "project-1"); err != nil {
				t.Fatal(err)
			}
			after := time.Now()
			if runner.deadline.Before(before.Add(tt.want)) || runner.deadline.After(after.Add(tt.want)) {
				t.Fatalf("init deadline = %s, want a %s timeout", runner.deadline, tt.want)
			}
			lxdlifecycleAssertArgv(t, runner.calls, [][]string{{"init", "local:base", "project-1"}})
		})
	}
}

func TestLXDLifecycleStartUsesLaunchTimeout(t *testing.T) {
	runner := &lxdlifecycleDeadlineRunner{}
	const budget = 4 * time.Minute
	before := time.Now()
	if err := lxdlifecycle.NewClient(runner, budget).Start(context.Background(), "project-1"); err != nil {
		t.Fatal(err)
	}
	if runner.deadline.Before(before.Add(budget)) || runner.deadline.After(time.Now().Add(budget)) {
		t.Fatalf("start deadline = %s, want configured %s", runner.deadline, budget)
	}
}

func TestLXDLifecycleTimedOutStartWaitsForDaemonWithoutStartingTwice(t *testing.T) {
	runner := &lxdlifecycleSlowStartRunner{lxdlifecycleRecordingRunner{available: true, responses: []lxdlifecycleRunnerResponse{
		{}, {out: "Status: STOPPED"}, {out: "Status: RUNNING"},
	}}}
	if err := lxdlifecycle.NewClient(runner, time.Millisecond).Start(context.Background(), "project-1"); err != nil {
		t.Fatal(err)
	}
	lxdlifecycleAssertArgv(t, runner.calls, [][]string{{"start", "project-1"}, {"info", "project-1"}, {"info", "project-1"}})
}

func TestLXDLifecycleCanceledStartPreservesCallerError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runner := &lxdlifecycleSlowStartRunner{}
	err := lxdlifecycle.NewClient(runner, 0).Start(ctx, "project-1")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("start error = %v", err)
	}
	lxdlifecycleAssertArgv(t, runner.calls, [][]string{{"start", "project-1"}})
}

func TestLXDLifecycleInitPreservesCallerDeadlineAndCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	wantDeadline, _ := ctx.Deadline()
	runner := &lxdlifecycleDeadlineRunner{}
	client := lxdlifecycle.NewClient(runner, 20*time.Minute)
	if err := client.Init(ctx, "local:base", "project-1"); err != nil {
		t.Fatal(err)
	}
	if !runner.deadline.Equal(wantDeadline) {
		t.Fatalf("init deadline = %s, want caller deadline %s", runner.deadline, wantDeadline)
	}
	cancel()
	_ = client.Init(ctx, "local:base", "project-1")
	if !errors.Is(runner.ctxErr, context.Canceled) {
		t.Fatalf("runner context error = %v, want context.Canceled", runner.ctxErr)
	}
}

func TestLXDLifecycleClientStateMapsLXCOutput(t *testing.T) {
	failure := lxdlifecycleRunnerResponse{out: "daemon unavailable", err: errors.New("exit 1")}
	tests := []struct {
		name      string
		available bool
		responses []lxdlifecycleRunnerResponse
		want      service.ContainerState
		wantErr   string
		wantCalls int
	}{
		{name: "unavailable", want: service.ContainerStateUnknown},
		{name: "running", available: true, responses: []lxdlifecycleRunnerResponse{{out: "Name: c1\nStatus: RUNNING\n"}}, want: service.ContainerStateRunning, wantCalls: 1},
		{name: "stopped", available: true, responses: []lxdlifecycleRunnerResponse{{out: "Status: stopped"}}, want: service.ContainerStateStopped, wantCalls: 1},
		{name: "frozen", available: true, responses: []lxdlifecycleRunnerResponse{{out: "Status: Frozen"}}, want: service.ContainerStateFrozen, wantCalls: 1},
		{name: "unrecognized", available: true, responses: []lxdlifecycleRunnerResponse{{out: "Status: EVACUATED"}}, want: service.ContainerStateUnknown, wantCalls: 1},
		{name: "missing status", available: true, responses: []lxdlifecycleRunnerResponse{{out: "Name: c1"}}, want: service.ContainerStateUnknown, wantCalls: 1},
		{name: "not found", available: true, responses: []lxdlifecycleRunnerResponse{{out: "Error: Instance not found", err: errors.New("exit 1")}}, want: service.ContainerStateMissing, wantCalls: 1},
		{name: "does not exist", available: true, responses: []lxdlifecycleRunnerResponse{{out: "Instance doesn't exist", err: errors.New("exit 1")}}, want: service.ContainerStateMissing, wantCalls: 1},
		{
			name:      "one failed read is retried",
			available: true,
			responses: []lxdlifecycleRunnerResponse{failure, {out: "Status: RUNNING"}},
			want:      service.ContainerStateRunning,
			wantCalls: 2,
		},
		{
			name:      "runtime error",
			available: true,
			responses: []lxdlifecycleRunnerResponse{failure, failure},
			want:      service.ContainerStateUnknown,
			wantErr:   "lxc info: exit 1; output: daemon unavailable",
			wantCalls: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &lxdlifecycleRecordingRunner{available: tt.available, responses: tt.responses}
			got, err := lxdlifecycle.NewClient(runner, 0).State(context.Background(), "c1")

			if got != tt.want {
				t.Fatalf("State() state = %q, want %q", got, tt.want)
			}
			lxdlifecycleAssertError(t, err, tt.wantErr)

			var wantCalls [][]string
			for range tt.wantCalls {
				wantCalls = append(wantCalls, []string{"info", "c1"})
			}
			lxdlifecycleAssertArgv(t, runner.calls, wantCalls)
		})
	}
}

func TestLXDLifecycleClientStateGivesEachReadItsOwnDeadline(t *testing.T) {
	runner := &lxdlifecycleDeadlineRunner{lxdlifecycleRecordingRunner: lxdlifecycleRecordingRunner{
		available: true,
		responses: []lxdlifecycleRunnerResponse{{out: "Status: RUNNING"}},
	}}
	before := time.Now()
	if _, err := lxdlifecycle.NewClient(runner, 0).State(context.Background(), "c1"); err != nil {
		t.Fatal(err)
	}
	const want = 15 * time.Second
	if runner.deadline.Before(before.Add(want)) || runner.deadline.After(time.Now().Add(want)) {
		t.Fatalf("state read deadline = %s, want a %s timeout", runner.deadline, want)
	}
}

func TestLXDLifecycleClientStateStopsRetryingWhenTheCallerGivesUp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runner := &lxdlifecycleRecordingRunner{available: true, responses: []lxdlifecycleRunnerResponse{
		{err: context.Canceled},
		{out: "Status: RUNNING"},
	}}
	state, err := lxdlifecycle.NewClient(runner, 0).State(ctx, "c1")
	if state != service.ContainerStateUnknown || !errors.Is(err, context.Canceled) {
		t.Fatalf("State() = %q, %v; want unknown and context.Canceled", state, err)
	}
	lxdlifecycleAssertArgv(t, runner.calls, [][]string{{"info", "c1"}})
}

func TestLXDLifecycleClientReadsLocalDiskDeviceFromLXDQuery(t *testing.T) {
	runner := &lxdlifecycleRecordingRunner{available: true, responses: []lxdlifecycleRunnerResponse{{out: `{
        "devices":{"workspace":{"type":"disk","source":"/host/project","path":"/workspace"}}
    }`}}}
	source, path, exists, err := lxdlifecycle.NewClient(runner, 0).Disk(context.Background(), "project-1", "workspace")
	if err != nil {
		t.Fatal(err)
	}
	if !exists || source != "/host/project" || path != "/workspace" {
		t.Fatalf("Disk() = %q, %q, %t", source, path, exists)
	}
	lxdlifecycleAssertArgv(t, runner.calls, [][]string{{"query", "/1.0/instances/project-1"}})
}

func TestLXDLifecycleClientPullDirectoryTreatsMissingProviderHomeAsEmpty(t *testing.T) {
	for _, output := range []string{"Error: file does not exist", "Error: Not Found"} {
		t.Run(output, func(t *testing.T) {
			runner := &lxdlifecycleRecordingRunner{available: true, responses: []lxdlifecycleRunnerResponse{{
				out: output, err: errors.New("exit 1"),
			}}}
			pulled, err := lxdlifecycle.NewClient(runner, 0).PullDirectory(context.Background(), "project-1", "/root/.kimi-code", "/host/staging")
			if err != nil || pulled {
				t.Fatalf("PullDirectory() = %t, %v", pulled, err)
			}
			lxdlifecycleAssertArgv(t, runner.calls, [][]string{{
				"file", "pull", "--recursive", "project-1/root/.kimi-code", "/host/staging",
			}})
		})
	}
}

func TestLXDLifecycleClientMountedPreservesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runner := &lxdlifecycleRecordingRunner{available: true, responses: []lxdlifecycleRunnerResponse{{err: errors.New("signal: killed")}}}
	mounted, err := lxdlifecycle.NewClient(runner, 0).Mounted(ctx, "project-1", "/workspace")
	if mounted || !errors.Is(err, context.Canceled) {
		t.Fatalf("Mounted() = %t, %v, want cancellation", mounted, err)
	}
}

func TestLXDLifecycleClientMountedDistinguishesAnOrdinaryDirectory(t *testing.T) {
	runner := &lxdlifecycleRecordingRunner{available: true, responses: []lxdlifecycleRunnerResponse{{err: errors.New("exit 1")}}}
	mounted, err := lxdlifecycle.NewClient(runner, 0).Mounted(context.Background(), "project-1", "/workspace")
	if err != nil || mounted {
		t.Fatalf("Mounted() = %t, %v", mounted, err)
	}
	lxdlifecycleAssertArgv(t, runner.calls, [][]string{{"exec", "project-1", "--", "mountpoint", "-q", "/workspace"}})
}

func TestLXDLifecycleClientLifecycleCommandsAndErrorMappings(t *testing.T) {
	exitError := errors.New("exit 1")
	tests := []struct {
		name      string
		available bool
		responses []lxdlifecycleRunnerResponse
		invoke    func(*lxdlifecycle.Client) error
		wantCalls [][]string
		wantErr   string
	}{
		{
			name:      "init",
			available: true,
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Init(context.Background(), "local:remote-base", "project-1")
			},
			wantCalls: [][]string{{"init", "local:remote-base", "project-1"}},
		},
		{
			name:      "init error",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "launch failed", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Init(context.Background(), "local:remote-base", "project-1")
			},
			wantCalls: [][]string{{"init", "local:remote-base", "project-1"}},
			wantErr:   "lxc init: exit 1; output: launch failed",
		},
		{
			name:      "attach read-write disk",
			available: true,
			invoke: func(client *lxdlifecycle.Client) error {
				return client.AttachDisk(context.Background(), "project-1", "workspace", "/host/project-1", "/workspace", false)
			},
			wantCalls: [][]string{{
				"config", "device", "add", "project-1", "workspace", "disk",
				"source=/host/project-1", "path=/workspace",
			}},
		},
		{
			name:      "attach read-only disk",
			available: true,
			invoke: func(client *lxdlifecycle.Client) error {
				return client.AttachDisk(context.Background(), "project-1", "credentials", "/host/credentials", "/credentials", true)
			},
			wantCalls: [][]string{{
				"config", "device", "add", "project-1", "credentials", "disk",
				"source=/host/credentials", "path=/credentials", "readonly=true",
			}},
		},
		{
			name:      "attach disk error",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "device failed", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.AttachDisk(context.Background(), "project-1", "workspace", "/host/project-1", "/workspace", false)
			},
			wantCalls: [][]string{{
				"config", "device", "add", "project-1", "workspace", "disk",
				"source=/host/project-1", "path=/workspace",
			}},
			wantErr: "lxc config device add workspace: exit 1; output: device failed",
		},
		{
			name:      "autostart already enabled",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: " true\n"}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.EnsureBootAutostart(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"config", "get", "project-1", "boot.autostart"}},
		},
		{
			name:      "enable autostart",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "false"}, {}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.EnsureBootAutostart(context.Background(), "project-1")
			},
			wantCalls: [][]string{
				{"config", "get", "project-1", "boot.autostart"},
				{"config", "set", "project-1", "boot.autostart", "true"},
			},
		},
		{
			name:      "enable autostart error",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "false"}, {out: "set failed", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.EnsureBootAutostart(context.Background(), "project-1")
			},
			wantCalls: [][]string{
				{"config", "get", "project-1", "boot.autostart"},
				{"config", "set", "project-1", "boot.autostart", "true"},
			},
			wantErr: "set boot.autostart: exit 1; output: set failed",
		},
		{
			name:      "start",
			available: true,
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Start(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"start", "project-1"}},
		},
		{
			name:      "start already running",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "Instance is already running", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Start(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"start", "project-1"}},
		},
		{
			name:      "start error",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "daemon unavailable", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Start(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"start", "project-1"}},
			wantErr:   "lxc start: exit 1; output: daemon unavailable",
		},
		{
			name:      "stop",
			available: true,
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Stop(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"stop", "project-1"}},
		},
		{
			name:      "stop missing",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "Instance not found", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Stop(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"stop", "project-1"}},
		},
		{
			name:      "stop already stopped",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "Instance is already stopped", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Stop(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"stop", "project-1"}},
		},
		{
			name:      "stop escalates to force on graceful failure",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "context deadline exceeded", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Stop(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"stop", "project-1"}, {"stop", "--force", "project-1"}},
		},
		{
			name:      "stop error when force also fails",
			available: true,
			responses: []lxdlifecycleRunnerResponse{
				{out: "daemon unavailable", err: exitError},
				{out: "daemon unavailable", err: exitError},
			},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Stop(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"stop", "project-1"}, {"stop", "--force", "project-1"}},
			wantErr:   "lxc stop: exit 1; output: daemon unavailable (force follow-up: daemon unavailable)",
		},
		{
			name:      "restart forces",
			available: true,
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Restart(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"restart", "--force", "project-1"}},
		},
		{
			name:      "restart error",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "daemon unavailable", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Restart(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"restart", "--force", "project-1"}},
			wantErr:   "lxc restart --force: exit 1; output: daemon unavailable",
		},
		{
			name: "delete unavailable",
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Delete(context.Background(), "project-1")
			},
		},
		{
			name:      "delete",
			available: true,
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Delete(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"delete", "--force", "project-1"}},
		},
		{
			name:      "delete missing",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "Instance not found", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Delete(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"delete", "--force", "project-1"}},
		},
		{
			name:      "delete error",
			available: true,
			responses: []lxdlifecycleRunnerResponse{{out: "daemon unavailable", err: exitError}},
			invoke: func(client *lxdlifecycle.Client) error {
				return client.Delete(context.Background(), "project-1")
			},
			wantCalls: [][]string{{"delete", "--force", "project-1"}},
			wantErr:   "lxc delete: exit 1; output: daemon unavailable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &lxdlifecycleRecordingRunner{available: tt.available, responses: tt.responses}
			err := tt.invoke(lxdlifecycle.NewClient(runner, 0))
			lxdlifecycleAssertError(t, err, tt.wantErr)
			lxdlifecycleAssertArgv(t, runner.calls, tt.wantCalls)
		})
	}
}

func TestLXDLifecycleClientDeleteReconcilesACompletedDeleteAfterClientTimeout(t *testing.T) {
	runner := &lxdlifecycleTimeoutThenMissingRunner{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()

	if err := lxdlifecycle.NewClient(runner, 0).Delete(ctx, "project-1"); err != nil {
		t.Fatalf("Delete() error = %v, want completed daemon delete to succeed", err)
	}
	lxdlifecycleAssertArgv(t, runner.calls, [][]string{
		{"delete", "--force", "project-1"},
		{"info", "project-1"},
	})
}

// lxdlifecycleAssertError fails the test unless err is nil when want is
// empty, or has exactly the message want.
func lxdlifecycleAssertError(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
}

// lxdlifecycleAssertArgv fails the test unless got holds exactly the calls
// in want, in order.
func lxdlifecycleAssertArgv(t *testing.T, got, want [][]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("argv call count = %d, want %d\n got: %q\nwant: %q", len(got), len(want), got, want)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("argv call %d:\n got: %q\nwant: %q", i, got[i], want[i])
		}
	}
}
