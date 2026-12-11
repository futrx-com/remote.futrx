package runner

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// noLauncher stands in when the platform gave the bridge no way to start
// login commands: the CLI counts as not installed, so a sign-in reports that
// instead of failing later.
type noLauncher struct{}

// Installed reports false: nothing can be started.
func (noLauncher) Installed(string) bool { return false }

// StartTerminal refuses to start command.
func (noLauncher) StartTerminal(context.Context, auth.Command) (auth.Terminal, error) {
	return nil, ErrNoLauncher
}

// Start refuses to start command.
func (noLauncher) Start(context.Context, auth.Command, io.Writer) (auth.Process, error) {
	return nil, ErrNoLauncher
}

// signInBinding returns the auth binding of the manifest's first sign-in
// method: external for AuthExternal, and a managed code sign-in for
// AuthPastedCode. ok is false when the manifest has no sign-in.
func signInBinding(manifest adapter.Manifest, host service.HostEnvironment, launcher auth.Launcher) (binding auth.Binding, ok bool) {
	if len(manifest.Auth.Methods) == 0 {
		return auth.Binding{}, false
	}
	method := manifest.Auth.Methods[0]
	if method.Kind != adapter.AuthPastedCode {
		return auth.NewExternalBinding(manifest.ID), true
	}
	return auth.NewCodeBinding(manifest.ID, codeService(manifest, method, host, launcher)), true
}

// codeService returns the sign-in service of a pasted-code method. It runs
// the method's login command on the host on a pseudo-terminal, shows the
// sign-in link it prints, and types the code the user pastes. The host is
// signed in while every credential file exists in the host CLI home.
func codeService(manifest adapter.Manifest, method adapter.SignInMethod, host service.HostEnvironment, launcher auth.Launcher) *auth.CodeService {
	if launcher == nil {
		launcher = noLauncher{}
	}
	home := hostCLIHome(manifest, host)
	label := manifest.Label
	return auth.NewCodeService(auth.CodeConfig{
		Command:  manifest.Install.Binary,
		Args:     slices.Clone(method.Login.Args),
		Env:      func(base []string) []string { return loginEnvironment(base, manifest, method, host) },
		Launcher: launcher,
		// The manifest is validated, so the pattern compiles.
		URLPattern:     regexp.MustCompile(method.Login.URLPattern),
		LoginTimeout:   orDefault(method.Login.Timeout, defaultLoginTimeout),
		URLReadTimeout: orDefault(method.Login.ReadyTimeout, defaultLoginReadyTimeout),
		ExitTimeout:    loginExitTimeout,
		Authenticated:  func() bool { return loginFilesPresent(home, method.Credentials.Files) },
		NotFound:       fmt.Errorf("%w: %s", ErrCLINotInstalled, manifest.Install.Binary),
		CodeRequired:   ErrCodeRequired,
		NoSession:      ErrNoSignIn,
		Errors: auth.CodeErrorFormatters{
			URLReadTimeout: func(wait time.Duration, _ string) error {
				return fmt.Errorf("%s did not show a sign-in link within %s. Start sign-in again", label, wait)
			},
			ExitBeforeURL: func(err error, _ string) error {
				return fmt.Errorf("%s stopped before showing a sign-in link (%v). Start sign-in again", label, err)
			},
			ExitTimeout: func(wait time.Duration, _ string) error {
				return fmt.Errorf("%s did not finish signing in within %s after the code. Start sign-in again", label, wait)
			},
			Exit: func(err error, output string) error {
				return fmt.Errorf("%s did not accept the code (%v): %s", label, err, lastLine(output))
			},
			MissingCredentials: func(string) error {
				return fmt.Errorf("%s finished without saving a login. Start sign-in again", label)
			},
		},
	})
}

// loginEnvironment returns base for a host login of method: HOME set to the
// host home, the home variable set when the manifest has one, the stripped
// variables removed, and the method's login variables set.
func loginEnvironment(base []string, manifest adapter.Manifest, method adapter.SignInMethod, host service.HostEnvironment) []string {
	environment := cliEnvironment(base, manifest, method, host)
	if host.Home != "" {
		environment = setVariable(environment, "HOME="+host.Home)
	}
	for _, entry := range method.Login.Env {
		environment = setVariable(environment, entry)
	}
	return environment
}

// cliEnvironment returns base for any command of the CLI on the host that
// uses method: the stripped variables removed, the home variable set when
// the manifest has one, and the method's credential variables set.
func cliEnvironment(base []string, manifest adapter.Manifest, method adapter.SignInMethod, host service.HostEnvironment) []string {
	stripped := map[string]bool{}
	for _, name := range method.Credentials.StripEnv {
		stripped[name] = true
	}
	var environment []string
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if !stripped[name] {
			environment = append(environment, entry)
		}
	}
	if manifest.Home.EnvVar != "" {
		environment = setVariable(environment, manifest.Home.EnvVar+"="+hostCLIHome(manifest, host))
	}
	for _, entry := range method.Credentials.Env {
		environment = setVariable(environment, entry)
	}
	return environment
}

// setVariable returns environment with entry, a NAME=value pair, in place of
// any earlier value of NAME.
func setVariable(environment []string, entry string) []string {
	name, _, _ := strings.Cut(entry, "=")
	out := make([]string, 0, len(environment)+1)
	for _, existing := range environment {
		if !strings.HasPrefix(existing, name+"=") {
			out = append(out, existing)
		}
	}
	return append(out, entry)
}

// loginFilesPresent reports whether every file, relative to home, is a
// non-empty regular file.
func loginFilesPresent(home string, files []string) bool {
	if len(files) == 0 {
		return false
	}
	for _, file := range files {
		info, err := os.Stat(filepath.Join(home, file))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	return true
}

// hostCLIHome returns the CLI home on the host.
func hostCLIHome(manifest adapter.Manifest, host service.HostEnvironment) string {
	home := host.Home
	if home == "" {
		home = containerUserHome
	}
	return filepath.Join(home, manifest.Home.Dir)
}

// orDefault returns value, or fallback when value is zero.
func orDefault(value, fallback time.Duration) time.Duration {
	if value > 0 {
		return value
	}
	return fallback
}

// lastLine returns the last non-empty line of output, which is where a CLI
// says why a login failed.
func lastLine(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
