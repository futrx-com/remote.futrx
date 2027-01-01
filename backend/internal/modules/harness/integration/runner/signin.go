package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	output "github.com/futrx-com/remote.futrx.com/internal/core/output"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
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

// hostSignIn is a harness's sign-in on the host: the managed login of its
// first method, if any, and, once opened, the saved accounts whose pending
// login takes the login command over.
type hostSignIn struct {
	harness  adapter.RemoteHarnessAdapter
	manifest adapter.Manifest
	method   adapter.SignInMethod
	host     service.HostEnvironment
	// code, device, and keys are the managed login of a pasted-code, a
	// device-code, or an api-key method; at most one is set. keys is set
	// once the bridge is built, with the platform's key store.
	code   *auth.CodeService
	device *auth.DeviceService[DeviceStatus]
	keys   *auth.APIKeyService
	// accounts is set once the saved accounts are open, or nil.
	accounts *auth.AccountService
}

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

// newHostSignIn returns the host sign-in of harness, whose manifest is
// manifest, starting login commands with launcher.
func newHostSignIn(harness adapter.RemoteHarnessAdapter, manifest adapter.Manifest, host service.HostEnvironment, launcher auth.Launcher) *hostSignIn {
	s := &hostSignIn{harness: harness, manifest: manifest, host: host}
	if len(manifest.Auth.Methods) == 0 {
		return s
	}
	s.method = manifest.Auth.Methods[0]
	switch s.method.Kind {
	case adapter.AuthPastedCode:
		s.code = codeService(s, launcher)
	case adapter.AuthDeviceCode:
		s.device = deviceService(s, launcher)
	}
	return s
}

// binding returns the auth binding of the first sign-in method: a managed
// code sign-in for AuthPastedCode and a managed device-code sign-in for
// AuthDeviceCode (see managed), managed keys for AuthAPIKey, and external
// otherwise. ok is false when the manifest has no sign-in.
func (s *hostSignIn) binding() (binding auth.Binding, ok bool) {
	switch {
	case len(s.manifest.Auth.Methods) == 0:
		return auth.Binding{}, false
	case s.method.Kind == adapter.AuthImported:
		return auth.NewImportBinding(s.manifest.ID, s.accounts), true
	case s.code != nil:
		return s.managed(auth.NewCodeBinding(s.manifest.ID, s.code)), true
	case s.device != nil:
		return s.managed(auth.NewDeviceBinding(s.manifest.ID, s.device)), true
	case s.keys != nil:
		// The key service brings its named keys itself.
		return auth.NewAPIKeyBinding(s.manifest.ID, s.keys), true
	default:
		return auth.NewExternalBinding(s.manifest.ID), true
	}
}

// managed returns binding, a managed sign-in, with the saved accounts when
// they are open, and with the warning of a login the CLI cannot use when
// the adapter can tell.
func (s *hostSignIn) managed(binding auth.Binding) auth.Binding {
	if s.accounts != nil {
		binding = binding.WithAccounts(s.accounts)
	}
	if _, ok := s.harness.(adapter.CredentialChecker); ok {
		binding = binding.WithWarning(s.warning)
	}
	return binding
}

// warning returns why the host's login cannot be used when the adapter's
// CredentialChecker says it holds one the CLI will not take, such as an
// API key where a subscription is needed; empty when it is usable or
// there is none.
func (s *hostSignIn) warning() string {
	err := s.checkLogin()
	if err == nil || errors.Is(err, adapter.ErrNotSignedIn) {
		return ""
	}
	return err.Error()
}

// signedIn reports whether the host CLI home holds a usable login: the
// adapter's CredentialChecker decides when it has one, and otherwise the
// login's files being there (loginPresent).
func (s *hostSignIn) signedIn() bool {
	if _, ok := s.harness.(adapter.CredentialChecker); !ok {
		return loginPresent(s.manifest, s.method, s.host)
	}
	return s.checkLogin() == nil
}

// checkLogin asks the adapter's CredentialChecker about the host's login.
func (s *hostSignIn) checkLogin() error {
	checker, ok := s.harness.(adapter.CredentialChecker)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), loginCheckTimeout)
	defer cancel()
	machine := hostMachine(s.manifest, s.method, s.host, s.host.Home)
	return checker.CheckLogin(ctx, adapter.Login{Method: s.method.ID, Machine: machine})
}

// environment returns base for the method's login command: that of the
// pending account login, which writes to its private home, or the host's.
func (s *hostSignIn) environment(base []string) []string {
	if s.accounts != nil {
		if environment, ok := s.accounts.LoginEnv(base); ok {
			return environment
		}
	}
	return loginEnvironment(base, s.manifest, s.method, s.host)
}

// resolve hands the outcome of a pending account login to the account
// service; a host login keeps the sign-in service's own check.
func (s *hostSignIn) resolve(exitErr error, loginOutput string) (bool, error) {
	if s.accounts == nil {
		return false, nil
	}
	return s.accounts.FinishLogin(exitErr, loginOutput)
}

// resetLogin makes way for an account login. A code login is stopped: it
// never ends by itself once abandoned. A device-code login ends when its
// code expires, so one still running, for the host or an account, keeps
// the login command and the account login waits.
func (s *hostSignIn) resetLogin(ctx context.Context) error {
	if s.device != nil {
		if s.device.LoginState().Active {
			return fmt.Errorf("a %s %w", s.manifest.Label, auth.ErrAccountLoginInProgress)
		}
		return nil
	}
	return s.code.Cancel(ctx)
}

// replacesPendingLogin reports whether a new account login replaces a
// pending one: a code login's, since stopping it reports no outcome, but
// not a device-code login's, which always reports one.
func (s *hostSignIn) replacesPendingLogin() bool {
	return s.device == nil
}

// startLogin starts the method's login command, which takes its
// environment from the pending account login, and returns its state: the
// sign-in link and, for a device-code login, the code to enter there.
func (s *hostSignIn) startLogin(ctx context.Context) (auth.LoginSnapshot, error) {
	if s.device != nil {
		state, err := s.device.StartDeviceLogin(ctx)
		return auth.LoginSnapshot{
			Active: state.Active, URL: state.VerificationURI, UserCode: state.UserCode,
			StartedAt: state.StartedAt, ExpiresAt: state.ExpiresAt,
			Completed: state.Completed, Error: state.Error,
		}, err
	}
	if _, err := s.code.Start(ctx); err != nil {
		return auth.LoginSnapshot{}, err
	}
	state := s.code.Status().Login
	return auth.LoginSnapshot{
		Active: state.Active, URL: state.AuthURL, AwaitingCode: state.AwaitingCode, PlanPrompt: state.PlanPrompt,
		StartedAt: state.StartedAt, Completed: state.Completed, Error: state.Error,
	}, nil
}

// broadcast sends the sign-in's status to its subscribers again, after the
// saved accounts changed.
func (s *hostSignIn) broadcast() {
	if s.device != nil {
		s.device.Broadcast()
		return
	}
	s.code.Broadcast()
}

// codeService returns the sign-in service of s's pasted-code method. It
// runs the method's login command on the host on a pseudo-terminal, shows
// the sign-in link it prints, and types the code the user pastes. The host
// is signed in while it holds a usable login (hostSignIn.signedIn). A
// pending account login writes to its own home instead, and its outcome
// goes to the account service.
func codeService(s *hostSignIn, launcher auth.Launcher) *auth.CodeService {
	if launcher == nil {
		launcher = noLauncher{}
	}
	manifest, method := s.manifest, s.method
	label := manifest.Label
	var readPlans func(string) []string
	if reader, ok := s.harness.(adapter.LoginPlanReader); ok {
		readPlans = reader.LoginPlans
	}
	return auth.NewCodeService(auth.CodeConfig{
		ReadPlans:         readPlans,
		Command:           manifest.Install.Binary,
		Args:              slices.Clone(method.Login.Args),
		Env:               s.environment,
		ResolveCompletion: s.resolve,
		Launcher:          launcher,
		// The manifest is validated, so the pattern compiles.
		URLPattern:     regexp.MustCompile(method.Login.URLPattern),
		LoginTimeout:   orDefault(method.Login.Timeout, defaultLoginTimeout),
		URLReadTimeout: orDefault(method.Login.ReadyTimeout, defaultLoginReadyTimeout),
		ExitTimeout:    loginExitTimeout,
		Authenticated:  s.signedIn,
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

// deviceService returns the sign-in service of s's device-code method. It
// runs the method's login command on the host, shows the link and code it
// prints until the code expires, and reports the login complete once the
// host holds it (hostSignIn.signedIn). A pending account login writes to
// its own home instead, and its outcome goes to the account service.
// Durations the method leaves unset use the platform's defaults; the code
// lives as long as the login.
func deviceService(s *hostSignIn, launcher auth.Launcher) *auth.DeviceService[DeviceStatus] {
	if launcher == nil {
		launcher = noLauncher{}
	}
	manifest, method := s.manifest, s.method
	signedIn := s.signedIn
	command := strings.Join(append([]string{manifest.Install.Binary}, method.Login.Args...), " ")
	timeout := orDefault(method.Login.Timeout, defaultLoginTimeout)
	label := manifest.Label
	return auth.NewDeviceService(auth.DeviceConfig[DeviceStatus]{
		Command:         manifest.Install.Binary,
		Args:            slices.Clone(method.Login.Args),
		Env:             s.environment,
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
		ResolveCompletion: func(err error, loginOutput string) auth.DeviceCompletion {
			if handled, loginErr := s.resolve(err, loginOutput); handled {
				if loginErr != nil {
					return auth.DeviceCompletion{Error: loginErr.Error()}
				}
				return auth.DeviceCompletion{Completed: true}
			}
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
// uses method in the default home: the stripped variables removed, the
// home variable set when the manifest has one, and the method's credential
// variables set. A CLI that keeps files beside its home keeps the home
// variable as the server has it, since setting it would move them.
func cliEnvironment(base []string, manifest adapter.Manifest, method adapter.SignInMethod, host service.HostEnvironment) []string {
	environment := withoutVariables(base, method.Credentials.StripEnv)
	if manifest.Home.EnvVar != "" && len(manifest.Home.Beside) == 0 {
		environment = setVariable(environment, manifest.Home.EnvVar+"="+hostCLIHome(manifest, host))
	}
	for _, entry := range method.Credentials.Env {
		environment = setVariable(environment, entry)
	}
	return environment
}

// homeEnvironment returns base for any command of the CLI on the host that
// uses method in the CLI home home, such as an isolated account home: the
// stripped variables removed, the home variable set to home, or HOME to the
// user home holding it for a CLI found through HOME (Home.ViaHOME), and the
// method's credential variables set.
func homeEnvironment(base []string, manifest adapter.Manifest, method adapter.SignInMethod, home string) []string {
	variable := manifest.Home.EnvVar + "=" + home
	if manifest.Home.ViaHOME {
		variable = "HOME=" + userHomeOf(manifest, home, filepath.Dir)
	}
	environment := setVariable(withoutVariables(base, method.Credentials.StripEnv), variable)
	for _, entry := range method.Credentials.Env {
		environment = setVariable(environment, entry)
	}
	return environment
}

// withoutVariables returns base without the variables names lists.
func withoutVariables(base, names []string) []string {
	var environment []string
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if !slices.Contains(names, name) {
			environment = append(environment, entry)
		}
	}
	return environment
}

// reservedVariables returns the variables a project secret may not set for
// method's runs, and a conversation may not add: HOME, the home variable,
// and the method's stripped, credential, and key variables.
func reservedVariables(manifest adapter.Manifest, method adapter.SignInMethod) []string {
	reserved := append([]string{"HOME"}, method.Credentials.StripEnv...)
	if manifest.Home.EnvVar != "" {
		reserved = append(reserved, manifest.Home.EnvVar)
	}
	for _, entry := range append(slices.Clone(method.Credentials.Env), method.Key.Env...) {
		name, _, _ := strings.Cut(entry, "=")
		reserved = append(reserved, name)
	}
	for _, field := range method.Key.Fields {
		reserved = append(reserved, field.EnvVar)
	}
	return reserved
}

// hostMachine returns a Machine of the host's default CLI home, starting
// commands in workDir, with the environment of method's commands there.
func hostMachine(manifest adapter.Manifest, method adapter.SignInMethod, host service.HostEnvironment, workDir string) *Machine {
	if workDir == "" {
		workDir = containerUserHome
	}
	target := harnessruntime.Target{Dir: workDir, Env: cliEnvironment(host.Variables(), manifest, method, host)}
	machine := NewMachine(target, manifest.Install.Binary, hostCLIHome(manifest, host), workDir)
	machine.reserve(manifest, method)
	return machine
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

// loginPresent reports whether the host holds method's login: every
// credential file is a non-empty regular file, and the credential folder
// holds at least one regular file. A login kept nowhere is never present.
func loginPresent(manifest adapter.Manifest, method adapter.SignInMethod, host service.HostEnvironment) bool {
	credentials := method.Credentials
	if len(credentials.Files) == 0 && credentials.Directory == "" {
		return false
	}
	home := hostCLIHome(manifest, host)
	files := hostLoginFiles(manifest, method, host)
	for _, file := range credentials.Files {
		info, err := os.Stat(files.paths[file])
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
