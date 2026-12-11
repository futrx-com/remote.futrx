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
	"github.com/futrx-com/remote.futrx.com/internal/shared/output"
)

// DeviceStatus is a device-code sign-in's status as its status routes send
// it: whether the host is signed in, and the login in progress.
type DeviceStatus struct {
	Authenticated bool             `json:"authenticated"`
	DeviceLogin   auth.DeviceState `json:"deviceLogin,omitempty"`
}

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
// method: a managed code sign-in for AuthPastedCode, a managed device-code
// sign-in for AuthDeviceCode, and external otherwise. ok is false when the
// manifest has no sign-in.
func signInBinding(manifest adapter.Manifest, host service.HostEnvironment, launcher auth.Launcher) (binding auth.Binding, ok bool) {
	if len(manifest.Auth.Methods) == 0 {
		return auth.Binding{}, false
	}
	method := manifest.Auth.Methods[0]
	switch method.Kind {
	case adapter.AuthPastedCode:
		return auth.NewCodeBinding(manifest.ID, codeService(manifest, method, host, launcher)), true
	case adapter.AuthDeviceCode:
		return auth.NewDeviceBinding(manifest.ID, deviceService(manifest, method, host, launcher)), true
	default:
		return auth.NewExternalBinding(manifest.ID), true
	}
}

// codeService returns the sign-in service of a pasted-code method. It runs
// the method's login command on the host on a pseudo-terminal, shows the
// sign-in link it prints, and types the code the user pastes. The host is
// signed in while its login is in the host CLI home (loginPresent).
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
		Authenticated:  func() bool { return loginPresent(home, method.Credentials) },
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

// deviceService returns the sign-in service of a device-code method. It
// runs the method's login command on the host, shows the link and code it
// prints until the code expires, and reports the login complete once it is
// in the host CLI home (loginPresent). Durations the method leaves unset
// use the platform's defaults; the code lives as long as the login.
func deviceService(manifest adapter.Manifest, method adapter.SignInMethod, host service.HostEnvironment, launcher auth.Launcher) *auth.DeviceService[DeviceStatus] {
	if launcher == nil {
		launcher = noLauncher{}
	}
	home := hostCLIHome(manifest, host)
	signedIn := func() bool { return loginPresent(home, method.Credentials) }
	command := strings.Join(append([]string{manifest.Install.Binary}, method.Login.Args...), " ")
	timeout := orDefault(method.Login.Timeout, defaultLoginTimeout)
	label := manifest.Label
	return auth.NewDeviceService(auth.DeviceConfig[DeviceStatus]{
		Command:         manifest.Install.Binary,
		Args:            slices.Clone(method.Login.Args),
		Env:             func(base []string) []string { return loginEnvironment(base, manifest, method, host) },
		Launcher:        launcher,
		NotFound:        fmt.Errorf("%w: %s", ErrCLINotInstalled, manifest.Install.Binary),
		StartErrorLabel: command,
		ReadyTimeout:    orDefault(method.Login.ReadyTimeout, defaultLoginReadyTimeout),
		LoginTimeout:    timeout,
		LoginTTL:        orDefault(method.Login.CodeTTL, timeout),
		// The manifest is validated, so the patterns compile.
		URLPattern:    regexp.MustCompile(method.Login.URLPattern),
		CodePattern:   regexp.MustCompile(method.Login.CodePattern),
		Authenticated: signedIn,
		BuildStatus: func() auth.DeviceStatusBuilder[DeviceStatus] {
			authenticated := signedIn()
			return func(state auth.DeviceState) DeviceStatus {
				return DeviceStatus{Authenticated: authenticated, DeviceLogin: state}
			}
		},
		ResolveCompletion: func(err error, _ string) auth.DeviceCompletion {
			switch {
			case signedIn():
				return auth.DeviceCompletion{Completed: true}
			case err != nil:
				return auth.DeviceCompletion{Error: fmt.Sprintf("%s failed: %s", command, output.TruncateHead(err.Error(), loginErrorBytes))}
			default:
				return auth.DeviceCompletion{Error: fmt.Sprintf("%s login ended before authentication completed.", label)}
			}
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

// loginPresent reports whether the login credentials describe is in home:
// every credential file is a non-empty regular file, and the credential
// folder holds at least one regular file. A login kept nowhere is never
// present.
func loginPresent(home string, credentials adapter.Credentials) bool {
	if len(credentials.Files) == 0 && credentials.Directory == "" {
		return false
	}
	for _, file := range credentials.Files {
		info, err := os.Stat(filepath.Join(home, file))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	if credentials.Directory == "" {
		return true
	}
	entries, err := os.ReadDir(filepath.Join(home, credentials.Directory))
	if err != nil {
		return false
	}
	return slices.ContainsFunc(entries, func(entry os.DirEntry) bool { return entry.Type().IsRegular() })
}

// hostCLIHome returns the CLI home on the host: the server's own value of
// the manifest's home variable when it sets one, as the CLI itself would
// use, and otherwise Home.Dir in the server user's home.
func hostCLIHome(manifest adapter.Manifest, host service.HostEnvironment) string {
	if manifest.Home.EnvVar != "" {
		if home := lookupVariable(host.Variables(), manifest.Home.EnvVar); home != "" {
			return home
		}
	}
	home := host.Home
	if home == "" {
		home = containerUserHome
	}
	return filepath.Join(home, manifest.Home.Dir)
}

// lookupVariable returns the last value environment gives name, or empty.
func lookupVariable(environment []string, name string) string {
	value := ""
	for _, entry := range environment {
		if found, ok := strings.CutPrefix(entry, name+"="); ok {
			value = found
		}
	}
	return value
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
