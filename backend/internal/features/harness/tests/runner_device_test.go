package tests

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// runnerDeviceAdapter signs in with a device code: `acme login` prints a
// link and a code, and once the user approves it saves a file in the
// credentials folder, which runs refresh.
type runnerDeviceAdapter struct {
	runnerBridgeAdapter
}

// runnerDeviceLauncher starts runnerDeviceProcesses for the fake CLI and
// records the commands. Each prints output, then waits for approve and
// exits with finish's error.
type runnerDeviceLauncher struct {
	output  string
	finish  func() error
	approve chan struct{}

	mu       sync.Mutex
	commands []auth.Command
}

// runnerDeviceProcess is a running fake device login.
type runnerDeviceProcess struct {
	done chan struct{}
	err  error
}

// runnerDeviceOutput is what the fake login prints, in the shape of
// `kimi login` 2.7.3.
const runnerDeviceOutput = "\nOpening browser for Acme device login: https://acme.example/device?user_code=ABCD-EFGH\n" +
	"If the browser did not open, paste the URL above and enter code: ABCD-EFGH\nCode expires in 60s.\n"

// Manifest replaces the external sign-in with a device code whose login
// is a folder that runs refresh, in a home ACME_HOME moves.
func (runnerDeviceAdapter) Manifest() adapter.Manifest {
	manifest := runnerBridgeAdapter{}.Manifest()
	manifest.Home.EnvVar = "ACME_HOME"
	manifest.UnlocksOnboarding = true
	manifest.Auth.Methods = []adapter.SignInMethod{{
		ID: "subscription", Label: "Acme subscription", Kind: adapter.AuthDeviceCode,
		Instructions: "Starts `acme login` on the host.",
		Login: adapter.LoginCommand{
			Args:         []string{"login"},
			URLPattern:   `https://acme\.example/device\S*`,
			CodePattern:  `[A-Z]{4}-[A-Z]{4}`,
			ReadyTimeout: 5 * time.Second, Timeout: time.Minute, CodeTTL: 50 * time.Second,
		},
		Credentials: adapter.Credentials{Directory: "credentials", AuthPolicy: adapter.FileOAuth()},
	}}
	return manifest
}

// Installed reports whether command is the fake CLI.
func (l *runnerDeviceLauncher) Installed(command string) bool { return command == runnerFakeCLI }

// StartTerminal is not used by device-code sign-in.
func (l *runnerDeviceLauncher) StartTerminal(context.Context, auth.Command) (auth.Terminal, error) {
	return nil, errors.New("not used")
}

// Start records command and starts a login that prints its link and code.
func (l *runnerDeviceLauncher) Start(ctx context.Context, command auth.Command, output io.Writer) (auth.Process, error) {
	l.mu.Lock()
	l.commands = append(l.commands, command)
	l.mu.Unlock()
	process := &runnerDeviceProcess{done: make(chan struct{})}
	go func() {
		_, _ = io.WriteString(output, l.output)
		select {
		case <-l.approve:
			process.err = l.finish()
		case <-ctx.Done():
			process.err = ctx.Err()
		}
		close(process.done)
	}()
	return process, nil
}

// command returns the first recorded command.
func (l *runnerDeviceLauncher) command(t *testing.T) auth.Command {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.commands) == 0 {
		t.Fatal("no login command started")
	}
	return l.commands[0]
}

// Wait waits for the login to exit.
func (p *runnerDeviceProcess) Wait() error {
	<-p.done
	return p.err
}

// runnerDeviceBinding builds the device harness for host with launcher and
// returns its sign-in binding and factory.
func runnerDeviceBinding(t *testing.T, host service.HostEnvironment, launcher auth.Launcher) (auth.Binding, module.Factory) {
	t.Helper()
	factory, err := runner.NewFactory(runnerDeviceAdapter{}, host)
	if err != nil {
		t.Fatalf("NewFactory() = %v", err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: runnerPolicy{allow: true}, Launcher: launcher})
	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	binding, ok := runtime.AuthBinding("acme")
	if !ok {
		t.Fatal("the device harness has no sign-in binding")
	}
	return binding, factory
}

// runnerWaitForLogin waits until the binding's login is no longer active
// and returns its snapshot.
func runnerWaitForLogin(t *testing.T, binding auth.Binding) auth.Snapshot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if snapshot := binding.Snapshot(); !snapshot.Login.Active {
			return snapshot
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the login never ended")
	return auth.Snapshot{}
}

// TestRunnerDeviceCodeSignIn checks a whole device-code sign-in: the
// descriptor, the login command and its environment, the link and code
// shown until the code expires, the raw status, and the saved login file
// making the host signed in.
func TestRunnerDeviceCodeSignIn(t *testing.T) {
	home := t.TempDir()
	launcher := &runnerDeviceLauncher{output: runnerDeviceOutput, approve: make(chan struct{}), finish: func() error {
		folder := filepath.Join(home, ".acme", "credentials")
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(folder, "acme-code.json"), []byte(`{"refresh_token":"r"}`), 0o600)
	}}
	binding, factory := runnerDeviceBinding(t, service.HostEnvironment{Home: home, Environ: os.Environ}, launcher)
	descriptor := factory.Descriptor()
	if descriptor.Auth != module.AuthManagedDevice || descriptor.AuthInstructions != "Starts `acme login` on the host." ||
		!descriptor.SatisfiesAccessGate || binding.Flow() != auth.FlowDevice || binding.Authenticated() {
		t.Fatalf("descriptor %+v, flow %q, signed in %v", descriptor, binding.Flow(), binding.Authenticated())
	}
	raw, err := json.Marshal(binding.Status())
	if err != nil || string(raw) != `{"authenticated":false,"deviceLogin":{"active":false}}` {
		t.Fatalf("status before sign-in = %s, %v", raw, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	before := time.Now()
	state, err := binding.StartDevice(ctx)
	if err != nil || !state.Active || state.VerificationURI != "https://acme.example/device?user_code=ABCD-EFGH" || state.UserCode != "ABCD-EFGH" {
		t.Fatalf("StartDevice() = %+v, %v", state, err)
	}
	if expires := time.Unix(state.ExpiresAt, 0); expires.Before(before.Add(49*time.Second)) || expires.After(before.Add(52*time.Second)) {
		t.Fatalf("code expires at %v, want about 50s after %v", expires, before)
	}
	if again, err := binding.StartDevice(ctx); err != nil || again.UserCode != state.UserCode || len(launcher.commands) != 1 {
		t.Fatalf("StartDevice() while active = %+v, %v after %d commands", again, err, len(launcher.commands))
	}
	command := launcher.command(t)
	if command.Name != runnerFakeCLI || !slices.Equal(command.Args, []string{"login"}) {
		t.Fatalf("login command = %s %q", command.Name, command.Args)
	}
	environment := command.Env([]string{"HOME=/elsewhere", "ACME_HOME=/elsewhere/.acme", "PATH=/bin"})
	for _, want := range []string{"HOME=" + home, "ACME_HOME=" + filepath.Join(home, ".acme"), "PATH=/bin"} {
		if !slices.Contains(environment, want) {
			t.Errorf("login environment %q lacks %q", environment, want)
		}
	}
	if snapshot := binding.Snapshot(); snapshot.Login.URL != state.VerificationURI || snapshot.Login.UserCode != "ABCD-EFGH" || snapshot.Authenticated {
		t.Fatalf("snapshot while waiting = %+v", snapshot)
	}

	close(launcher.approve)
	snapshot := runnerWaitForLogin(t, binding)
	if !snapshot.Login.Completed || snapshot.Login.Error != "" || !snapshot.Authenticated || !binding.Authenticated() {
		t.Fatalf("snapshot after approval = %+v", snapshot)
	}
	status, ok := binding.Status().(runner.DeviceStatus)
	if !ok || !status.Authenticated || !status.DeviceLogin.Completed {
		t.Fatalf("status after approval = %#v", binding.Status())
	}
}

// TestRunnerDeviceCodeSignInFailures checks a login that fails, one that
// ends without saving a login, and a server without a launcher.
func TestRunnerDeviceCodeSignInFailures(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, tc := range []struct {
		finish func() error
		want   string
	}{
		{func() error { return errors.New("exit status 2") }, runnerFakeCLI + " login failed: exit status 2"},
		{func() error { return nil }, "Acme login ended before authentication completed."},
	} {
		launcher := &runnerDeviceLauncher{output: runnerDeviceOutput, approve: make(chan struct{}), finish: tc.finish}
		binding, _ := runnerDeviceBinding(t, service.HostEnvironment{Home: t.TempDir()}, launcher)
		if _, err := binding.StartDevice(ctx); err != nil {
			t.Fatal(err)
		}
		close(launcher.approve)
		if snapshot := runnerWaitForLogin(t, binding); snapshot.Login.Completed || snapshot.Login.Error != tc.want || snapshot.Authenticated {
			t.Errorf("snapshot = %+v, want error %q", snapshot, tc.want)
		}
	}

	binding, _ := runnerDeviceBinding(t, service.HostEnvironment{Home: t.TempDir()}, nil)
	if _, err := binding.StartDevice(ctx); !errors.Is(err, runner.ErrCLINotInstalled) {
		t.Fatalf("StartDevice(no launcher) = %v", err)
	}
}

// TestRunnerHostHomeFollowsTheServer checks that when the server sets the
// manifest's home variable, the login, its status, and the folder copied
// into projects use that home, as the CLI itself would.
func TestRunnerHostHomeFollowsTheServer(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "acme-state")
	host := service.HostEnvironment{Home: t.TempDir(), Environ: func() []string {
		return []string{"PATH=/bin", "ACME_HOME=" + custom}
	}}
	launcher := &runnerDeviceLauncher{output: runnerDeviceOutput, approve: make(chan struct{}), finish: func() error { return nil }}
	binding, factory := runnerDeviceBinding(t, host, launcher)
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	if folder := catalog.Profiles()[0].Credentials.Directory; folder == nil || folder.HostPath != filepath.Join(custom, "credentials") {
		t.Fatalf("credential folder = %+v", folder)
	}
	if err := os.MkdirAll(filepath.Join(custom, "credentials"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(custom, "credentials", "token"), []byte("t"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !binding.Authenticated() {
		t.Fatal("the login in the server's home does not count")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := binding.StartDevice(ctx); err != nil {
		t.Fatal(err)
	}
	environment := launcher.command(t).Env(host.Variables())
	if !slices.Contains(environment, "ACME_HOME="+custom) || strings.Contains(strings.Join(environment, "\n"), ".acme") {
		t.Fatalf("login environment = %q", environment)
	}
	close(launcher.approve)
	runnerWaitForLogin(t, binding)
}
