package tests

import (
	"context"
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

// runnerCodeAdapter signs in with a pasted code: `acme login --no-browser`
// prints a link, reads the code, and saves .acme/state/token.
type runnerCodeAdapter struct {
	runnerBridgeAdapter
	// variant changes the method to one the bridge must refuse.
	variant string
}

// runnerLoginTerminal is a fake login on a pseudo-terminal. It prints a
// sign-in link, and when a code is typed it runs answer, prints its result,
// and exits with answer's error.
type runnerLoginTerminal struct {
	reader *io.PipeReader
	writer *io.PipeWriter
	answer func(code string) error
	done   chan struct{}
	once   sync.Once
	err    error
}

// runnerLoginLauncher starts runnerLoginTerminals for the fake CLI and
// records the commands.
type runnerLoginLauncher struct {
	answer   func(code string) error
	mu       sync.Mutex
	commands []auth.Command
}

// Manifest replaces the external sign-in with a pasted code.
func (a runnerCodeAdapter) Manifest() adapter.Manifest {
	manifest := a.runnerBridgeAdapter.Manifest()
	method := adapter.SignInMethod{
		ID: "account", Label: "Acme account", Kind: adapter.AuthPastedCode,
		Instructions: "Sign in with your Acme account.",
		Login: adapter.LoginCommand{
			Args: []string{"login", "--no-browser"}, Env: []string{"ACME_PRINT_LINK=1"},
			URLPattern: `https://acme\.example/auth\?[^[:space:][:cntrl:]]+`,
		},
		Credentials: adapter.Credentials{
			Files: []string{"state/token"}, Env: []string{"ACME_FILE_LOGIN=1"}, StripEnv: []string{"ACME_API_KEY"},
		},
	}
	switch a.variant {
	case "refreshed":
		method.Credentials.Refreshed = true
	case "files-and-folder":
		method.Credentials.Directory = "state/more"
	}
	manifest.Auth.Methods = []adapter.SignInMethod{method}
	return manifest
}

// Read returns what the login prints.
func (t *runnerLoginTerminal) Read(p []byte) (int, error) { return t.reader.Read(p) }

// Write takes the typed code, answers it, and exits.
func (t *runnerLoginTerminal) Write(p []byte) (int, error) {
	code := strings.TrimSpace(string(p))
	go func() {
		err := t.answer(code)
		if err != nil {
			_, _ = io.WriteString(t.writer, "\r\nError: "+err.Error()+"\r\n")
		} else {
			_, _ = io.WriteString(t.writer, "\r\nSigned in.\r\n")
		}
		t.exit(err)
	}()
	return len(p), nil
}

// Close stops the login.
func (t *runnerLoginTerminal) Close() error {
	t.exit(errors.New("closed"))
	return nil
}

// Wait waits for the login to exit.
func (t *runnerLoginTerminal) Wait() error {
	<-t.done
	return t.err
}

// exit ends the login with err once.
func (t *runnerLoginTerminal) exit(err error) {
	t.once.Do(func() {
		t.err = err
		_ = t.writer.Close()
		close(t.done)
	})
}

// Installed reports whether command is the fake CLI.
func (l *runnerLoginLauncher) Installed(command string) bool { return command == runnerFakeCLI }

// StartTerminal records command and starts a login that prints its link.
func (l *runnerLoginLauncher) StartTerminal(_ context.Context, command auth.Command) (auth.Terminal, error) {
	l.mu.Lock()
	l.commands = append(l.commands, command)
	l.mu.Unlock()
	reader, writer := io.Pipe()
	terminal := &runnerLoginTerminal{reader: reader, writer: writer, answer: l.answer, done: make(chan struct{})}
	go func() {
		_, _ = io.WriteString(writer, "Open this URL in a browser to sign in:\r\n\r\n  https://acme.example/auth?state=abc&scope=all\r\n\r\nPaste the code and press Enter: ")
	}()
	return terminal, nil
}

// Start is not used by code sign-in.
func (l *runnerLoginLauncher) Start(context.Context, auth.Command, io.Writer) (auth.Process, error) {
	return nil, errors.New("not used")
}

// command returns the first recorded command.
func (l *runnerLoginLauncher) command(t *testing.T) auth.Command {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.commands) == 0 {
		t.Fatal("no login command started")
	}
	return l.commands[0]
}

// runnerCodeBinding builds the code harness with launcher and returns its
// sign-in binding, its host home, and its factory.
func runnerCodeBinding(t *testing.T, launcher auth.Launcher) (auth.Binding, string, module.Factory) {
	t.Helper()
	home := t.TempDir()
	factory, err := runner.NewFactory(runnerCodeAdapter{}, service.HostEnvironment{Home: home, Environ: os.Environ})
	if err != nil {
		t.Fatalf("NewFactory() = %v", err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: runnerPolicy{allow: true}, Launcher: launcher, CredentialSyncTimeout: time.Second})
	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	binding, ok := runtime.AuthBinding("acme")
	if !ok {
		t.Fatal("the code harness has no sign-in binding")
	}
	return binding, home, factory
}

// TestRunnerPastedCodeSignIn checks a whole browser sign-in: the link the
// CLI prints is shown, the pasted code reaches the CLI, and the saved login
// file makes the harness signed in. The login runs with the host home, the
// method's variables, and without variables that would override it.
func TestRunnerPastedCodeSignIn(t *testing.T) {
	var home string
	launcher := &runnerLoginLauncher{answer: func(code string) error {
		if code != "4/abc-code" {
			return errors.New("invalid code")
		}
		path := filepath.Join(home, ".acme", "state", "token")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		return os.WriteFile(path, []byte(`{"refresh_token":"r"}`), 0o600)
	}}
	binding, hostHome, factory := runnerCodeBinding(t, launcher)
	home = hostHome
	if factory.Descriptor().Auth != module.AuthManagedCode || binding.Flow() != auth.FlowCode || binding.Authenticated() {
		t.Fatalf("descriptor auth %q, flow %q, signed in %v", factory.Descriptor().Auth, binding.Flow(), binding.Authenticated())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	started, err := binding.StartCode(ctx)
	if err != nil || started.URL != "https://acme.example/auth?state=abc&scope=all" {
		t.Fatalf("StartCode() = %+v, %v", started, err)
	}
	if snapshot := binding.Snapshot(); !snapshot.Login.AwaitingCode || snapshot.Login.URL != started.URL {
		t.Fatalf("snapshot while waiting = %+v", snapshot)
	}
	command := launcher.command(t)
	if command.Name != runnerFakeCLI || !slices.Equal(command.Args, []string{"login", "--no-browser"}) {
		t.Fatalf("login command = %s %q", command.Name, command.Args)
	}
	environment := command.Env([]string{"HOME=/elsewhere", "ACME_API_KEY=secret", "PATH=/bin"})
	for _, want := range []string{"HOME=" + home, "ACME_FILE_LOGIN=1", "ACME_PRINT_LINK=1", "PATH=/bin"} {
		if !slices.Contains(environment, want) {
			t.Errorf("login environment %q lacks %q", environment, want)
		}
	}
	if slices.ContainsFunc(environment, func(entry string) bool {
		return strings.HasPrefix(entry, "ACME_API_KEY=") || entry == "HOME=/elsewhere"
	}) {
		t.Errorf("login environment kept an overridden variable: %q", environment)
	}

	if err := binding.SubmitCode(ctx, "  4/abc-code \n"); err != nil {
		t.Fatalf("SubmitCode() = %v", err)
	}
	if !binding.Authenticated() || !binding.Snapshot().Authenticated {
		t.Fatal("the saved login does not count as signed in")
	}
}

// TestRunnerPastedCodeSignInFailures checks a rejected code, a login that
// saves nothing, an empty code, and a server without a launcher.
func TestRunnerPastedCodeSignInFailures(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rejecting := &runnerLoginLauncher{answer: func(string) error { return errors.New("invalid_grant: code expired") }}
	binding, _, _ := runnerCodeBinding(t, rejecting)
	if _, err := binding.StartCode(ctx); err != nil {
		t.Fatal(err)
	}
	if err := binding.SubmitCode(ctx, ""); !errors.Is(err, runner.ErrCodeRequired) {
		t.Fatalf("SubmitCode(empty) = %v", err)
	}
	err := binding.SubmitCode(ctx, "old-code")
	if err == nil || !strings.Contains(err.Error(), "Acme did not accept the code") || !strings.Contains(err.Error(), "invalid_grant: code expired") {
		t.Fatalf("SubmitCode(rejected) = %v", err)
	}
	if binding.Authenticated() {
		t.Fatal("a rejected code signed in")
	}

	forgetful := &runnerLoginLauncher{answer: func(string) error { return nil }}
	binding, _, _ = runnerCodeBinding(t, forgetful)
	if _, err := binding.StartCode(ctx); err != nil {
		t.Fatal(err)
	}
	if err := binding.SubmitCode(ctx, "code"); err == nil || !strings.Contains(err.Error(), "without saving a login") {
		t.Fatalf("SubmitCode(nothing saved) = %v", err)
	}

	binding, _, _ = runnerCodeBinding(t, nil)
	if _, err := binding.StartCode(ctx); !errors.Is(err, runner.ErrCLINotInstalled) {
		t.Fatalf("StartCode(no launcher) = %v", err)
	}
	if err := binding.SubmitCode(ctx, "code"); !errors.Is(err, runner.ErrNoSignIn) {
		t.Fatalf("SubmitCode(no sign-in) = %v", err)
	}
}

// TestRunnerPastedCodeLoginReachesProjects checks that the login file is
// copied from the host home into the container home before every run,
// replacing the container's copy and skipped when the host has none.
func TestRunnerPastedCodeLoginReachesProjects(t *testing.T) {
	_, home, factory := runnerCodeBinding(t, nil)
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	credentials := catalog.Profiles()[0].Credentials
	if credentials.Name != "acme" || credentials.ContainerDir != "/root/.acme/state" || len(credentials.Files) != 1 {
		t.Fatalf("credentials = %+v", credentials)
	}
	file := credentials.Files[0]
	if file.HostPath != filepath.Join(home, ".acme", "state", "token") || file.ContainerPath != "/root/.acme/state/token" ||
		file.Mode != "600" || !file.HostAuthoritative || file.PushRequired || file.PullRequired {
		t.Fatalf("credential file = %+v", file)
	}
}

// TestRunnerPastedCodeHostRunsKeepTheLogin checks that host runs use the
// method's variables and drop ones that would override the login.
func TestRunnerPastedCodeHostRunsKeepTheLogin(t *testing.T) {
	runnerInstallFakeCLI(t, `cat >/dev/null; echo "text:env $ACME_FILE_LOGIN/${ACME_API_KEY:-none}"; echo done`)
	t.Setenv("ACME_API_KEY", "secret")
	factory, err := runner.NewFactory(runnerCodeAdapter{}, service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: runnerPolicy{allow: true}})
	if err != nil {
		t.Fatal(err)
	}
	events, err := runnerRun(t, runtime.Lookup("acme"), service.RunRequest{Prompt: "hello"})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if !slices.ContainsFunc(events, func(event service.Event) bool { return event.Text == "env 1/none" }) {
		t.Fatalf("events = %+v", events)
	}
}

// TestRunnerRefusesSignInItCannotRunYet checks that saved accounts of a
// device-code login or of a login kept in a folder, a login kept in both
// files and a folder, and API keys are refused rather than half wired.
func TestRunnerRefusesSignInItCannotRunYet(t *testing.T) {
	if _, err := runner.NewFactory(runnerCodeAdapter{variant: "files-and-folder"}, service.HostEnvironment{}); !errors.Is(err, runner.ErrUnsupportedSignIn) {
		t.Errorf("NewFactory(files-and-folder) = %v, want ErrUnsupportedSignIn", err)
	}
	for _, variant := range []string{"device-code", "folder"} {
		if _, err := runner.NewFactory(runnerUnsupportedAccountsAdapter{variant: variant}, service.HostEnvironment{}); !errors.Is(err, runner.ErrUnsupportedSignIn) {
			t.Errorf("NewFactory(saved accounts of a %s login) = %v, want ErrUnsupportedSignIn", variant, err)
		}
	}
	if _, err := runner.NewFactory(runnerKeyAdapter{}, service.HostEnvironment{}); !errors.Is(err, runner.ErrUnsupportedSignIn) {
		t.Errorf("NewFactory(api key) = %v, want ErrUnsupportedSignIn", err)
	}
}

// runnerUnsupportedAccountsAdapter keeps saved accounts of a login the
// bridge cannot run them for yet: a device code, or a folder.
type runnerUnsupportedAccountsAdapter struct {
	runnerAccountsAdapter
	variant string
}

// Manifest turns the accounts harness's login into a device code or a
// folder.
func (a runnerUnsupportedAccountsAdapter) Manifest() adapter.Manifest {
	manifest := a.runnerAccountsAdapter.Manifest()
	method := &manifest.Auth.Methods[0]
	switch a.variant {
	case "device-code":
		method.Kind = adapter.AuthDeviceCode
		method.Login.CodePattern = `[A-Z0-9]{4}-[A-Z0-9]{4}`
	case "folder":
		method.Credentials.Files, method.Credentials.Directory = nil, "state"
		manifest.Home.Beside = nil
	}
	return manifest
}

// runnerKeyAdapter signs in with an API key, which the bridge cannot run
// yet.
type runnerKeyAdapter struct {
	runnerBridgeAdapter
}

// Manifest replaces the external sign-in with an API key.
func (runnerKeyAdapter) Manifest() adapter.Manifest {
	manifest := runnerBridgeAdapter{}.Manifest()
	manifest.Auth.Methods = []adapter.SignInMethod{{
		ID: "api-key", Label: "Acme API key", Kind: adapter.AuthAPIKey, Instructions: "Paste a key.",
		Key: adapter.KeyForm{Fields: []adapter.KeyField{{Label: "Key", EnvVar: "ACME_API_KEY", Secret: true}}},
	}}
	return manifest
}

// ValidateKeyFormat accepts every key.
func (runnerKeyAdapter) ValidateKeyFormat(string, map[string]string) error { return nil }

// ValidateKey accepts every key.
func (runnerKeyAdapter) ValidateKey(context.Context, string, map[string]string) error { return nil }

// TestRunnerRefreshedFilesKeepTheNewerCopy checks that the files of a login
// runs refresh are copied into projects only when the host's copy is newer,
// since a run may have refreshed the container's.
func TestRunnerRefreshedFilesKeepTheNewerCopy(t *testing.T) {
	factory, err := runner.NewFactory(runnerCodeAdapter{variant: "refreshed"}, service.HostEnvironment{Home: t.TempDir()})
	if err != nil {
		t.Fatalf("NewFactory(refreshed) = %v", err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	files := catalog.Profiles()[0].Credentials.Files
	if len(files) != 1 || files[0].HostAuthoritative || files[0].ContainerPath != "/root/.acme/state/token" {
		t.Fatalf("credential files = %+v", files)
	}
}
