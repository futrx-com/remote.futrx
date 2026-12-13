package adapter

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Auth is how a harness signs in: one or more methods the user picks from,
// such as a subscription login, an API key, or a cloud provider. No methods
// means the CLI needs no sign-in. The platform runs the login, stores saved
// accounts and keys, places credentials in each run's home or environment,
// and copies refreshed ones back. An adapter that can check a file-based
// login beyond its files existing implements CredentialChecker; one with an
// API-key method implements KeyValidator.
type Auth struct {
	// Methods are offered in this order; the first is the default.
	Methods []SignInMethod
}

// SignInMethod is one way to sign in, and where its login lives.
type SignInMethod struct {
	// ID is stable, such as "subscription" or "api-key"; runs, accounts,
	// and Login.Method name it.
	ID    string
	Label string
	Kind  AuthKind
	// Instructions tell the user how signing in works.
	Instructions string
	// Login is the CLI's login command, for AuthDeviceCode and
	// AuthPastedCode.
	Login LoginCommand
	// Key is the form, for AuthAPIKey.
	Key         KeyForm
	Credentials Credentials
	// SavedAccounts lets users keep several logins of this method, each run
	// in its own home (file-based logins) or with its own keys (AuthAPIKey).
	SavedAccounts bool
}

// AuthKind names how a method signs in, such as AuthDeviceCode or
// AuthAPIKey.
type AuthKind string

// LoginCommand is the CLI command that signs in, how to find the sign-in
// link and code in what it prints, and how long the platform waits for it.
// A zero duration uses the platform's default.
type LoginCommand struct {
	// Args follow the binary, such as {"login", "--device-auth"}.
	Args []string
	// Env adds NAME=value pairs the login needs, such as one that makes the
	// CLI print its full sign-in link.
	Env []string
	// URLPattern matches the sign-in link the command prints.
	URLPattern string
	// CodePattern matches the device code the command prints. AuthDeviceCode
	// needs it.
	CodePattern string
	// ReadyTimeout bounds the wait for the link and code to appear.
	ReadyTimeout time.Duration
	// Timeout bounds the whole login.
	Timeout time.Duration
	// CodeTTL is how long a device code stays valid, for AuthDeviceCode. It
	// must be shorter than Timeout.
	CodeTTL time.Duration
}

// KeyForm is what an AuthAPIKey method asks for: where to get the
// credentials, the fields to fill, and fixed variables that select the
// method. Each field reaches every run in its own variable.
type KeyForm struct {
	// CreateURL is an HTTPS page where the user gets the credentials, and
	// CreateLabel names that link. Both or neither are set.
	CreateURL   string
	CreateLabel string
	Fields      []KeyField
	// Env adds fixed NAME=value pairs to runs of this method, such as one
	// that points the CLI at a cloud provider.
	Env []string
}

// KeyField is one value of a KeyForm, such as an API key or a region.
type KeyField struct {
	Label string
	// EnvVar is the variable runs receive the value in.
	EnvVar string
	// Secret values, such as keys, go to the secret store and are never
	// shown again; others, such as a region, are plain settings.
	Secret bool
}

// Credentials says where a file-based login lives, relative to the CLI
// home, and which variables would override a method's login.
type Credentials struct {
	// Files are credential files relative to the CLI home, such as
	// "auth.json".
	Files []string
	// Directory is a credential folder relative to the CLI home, for CLIs
	// that keep an unknown set of files.
	Directory string
	// Refreshed means runs rewrite the login, so the platform copies it back
	// to the account after each run and lets one run at a time write it.
	Refreshed bool
	// StripEnv lists variables that would override this method's login,
	// such as "ANTHROPIC_API_KEY" for a subscription login. The platform
	// removes them from every run, login, and probe that uses the method.
	StripEnv []string
	// Env adds NAME=value pairs to every run, login, and probe that uses
	// the method, such as one that makes the CLI keep its login in Files
	// rather than the system keyring.
	Env []string
	// SeedOnLaunch also copies the login into every project container when
	// it starts, not only before a run, so the CLI is signed in in the
	// container's own terminal too.
	SeedOnLaunch bool
	// LegacyDevices are disk devices an earlier Remote shared the login
	// with, removed from a container before the login is copied in.
	LegacyDevices []string
	// Settings are files of the CLI's own configuration, relative to the
	// CLI home, that the login needs to be used, such as Kimi's config.toml,
	// where `kimi login` records the provider and models it signed in to.
	// While the host holds the login, the platform publishes them into a
	// project container before every run there, the host's copy winning,
	// and never copies them back, so a project cannot change them for the
	// host or other projects. They are not part of the login: signing in
	// does not need them to exist.
	Settings []string
}

// signInMethodIDPattern is the shape of a sign-in method ID.
var signInMethodIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// deviceNamePattern is the shape of a container disk device name.
var deviceNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// problems returns every rule a breaks: unique method IDs, and each
// method's own rules.
func (a Auth) problems() []string {
	var problems []string
	seen := map[string]bool{}
	for _, method := range a.Methods {
		if !signInMethodIDPattern.MatchString(method.ID) || seen[method.ID] {
			problems = append(problems, fmt.Sprintf("sign-in method ID %q must be unique, lowercase letters, digits, and '-'", method.ID))
		}
		seen[method.ID] = true
		problems = append(problems, method.problems()...)
	}
	return problems
}

// has reports whether a has a method of one of kinds.
func (a Auth) has(kinds ...AuthKind) bool {
	return slices.ContainsFunc(a.Methods, func(method SignInMethod) bool { return slices.Contains(kinds, method.Kind) })
}

// keepsFileAccounts reports whether a file-based method of a keeps saved
// accounts.
func (a Auth) keepsFileAccounts() bool {
	return slices.ContainsFunc(a.Methods, func(method SignInMethod) bool { return method.SavedAccounts && method.fileBased() })
}

// environment returns every variable a method sets or removes: key fields,
// fixed key variables, and stripped variables.
func (a Auth) environment() []string {
	var names []string
	for _, method := range a.Methods {
		for _, field := range method.Key.Fields {
			names = append(names, field.EnvVar)
		}
		for _, entry := range method.Key.Env {
			name, _, _ := strings.Cut(entry, "=")
			names = append(names, name)
		}
		names = append(names, method.Credentials.StripEnv...)
		for _, entry := range method.Credentials.Env {
			name, _, _ := strings.Cut(entry, "=")
			names = append(names, name)
		}
	}
	return names
}

// problems returns every rule m breaks for its Kind.
func (m SignInMethod) problems() []string {
	var problems []string
	name := fmt.Sprintf("sign-in method %q", m.ID)
	if strings.TrimSpace(m.Label) == "" || strings.TrimSpace(m.Instructions) == "" {
		problems = append(problems, name+" needs a Label and Instructions")
	}
	if m.Kind != AuthAPIKey && m.Key.set() {
		problems = append(problems, fmt.Sprintf("%s: a %s method has no key form", name, m.Kind))
	}
	switch m.Kind {
	case AuthDeviceCode, AuthPastedCode:
		problems = append(problems, m.Login.problems(name, m.Kind)...)
		if !m.Credentials.storedInHome() {
			problems = append(problems, name+" needs Credentials.Files or Credentials.Directory")
		}
	case AuthAPIKey:
		problems = append(problems, m.Key.problems(name, m.Credentials.StripEnv)...)
		if m.Login.set() {
			problems = append(problems, name+": an api-key method runs no login command")
		}
		if m.Credentials.storedInHome() || m.Credentials.Refreshed {
			problems = append(problems, name+": an api-key method keeps no credential files")
		}
	case AuthExternal:
		if m.Login.set() || m.SavedAccounts {
			problems = append(problems, name+": an external method has no login command or saved accounts")
		}
	default:
		problems = append(problems, fmt.Sprintf("%s has unknown kind %q", name, m.Kind))
	}
	return append(problems, m.Credentials.problems(name)...)
}

// fileBased reports whether m's login is kept in files a login command
// writes.
func (m SignInMethod) fileBased() bool {
	return m.Kind == AuthDeviceCode || m.Kind == AuthPastedCode
}

// set reports whether any field of c is filled in.
func (c LoginCommand) set() bool {
	return len(c.Args) > 0 || len(c.Env) > 0 || c.URLPattern != "" || c.CodePattern != "" ||
		c.ReadyTimeout != 0 || c.Timeout != 0 || c.CodeTTL != 0
}

// problems returns what c lacks for kind: arguments, a sign-in link
// pattern, and for device codes a code pattern, each a valid expression;
// NAME=value environment entries; and durations that are not negative, with
// a device code that expires before the login times out.
func (c LoginCommand) problems(name string, kind AuthKind) []string {
	var problems []string
	if len(c.Args) == 0 {
		problems = append(problems, name+" needs Login.Args")
	}
	for _, entry := range c.Env {
		if !assignment(entry) {
			problems = append(problems, fmt.Sprintf("%s: Login.Env entry %q is not NAME=value", name, entry))
		}
	}
	if c.URLPattern == "" {
		problems = append(problems, name+" needs Login.URLPattern")
	} else if _, err := regexp.Compile(c.URLPattern); err != nil {
		problems = append(problems, fmt.Sprintf("%s: Login.URLPattern: %v", name, err))
	}
	if kind == AuthDeviceCode && c.CodePattern == "" {
		problems = append(problems, name+" needs Login.CodePattern")
	}
	if c.CodePattern != "" {
		if _, err := regexp.Compile(c.CodePattern); err != nil {
			problems = append(problems, fmt.Sprintf("%s: Login.CodePattern: %v", name, err))
		}
	}
	if c.ReadyTimeout < 0 || c.Timeout < 0 || c.CodeTTL < 0 {
		problems = append(problems, name+": Login durations cannot be negative")
	}
	if kind != AuthDeviceCode && c.CodeTTL != 0 {
		problems = append(problems, name+": Login.CodeTTL is only for device-code sign-in")
	}
	if c.CodeTTL > 0 && c.Timeout > 0 && c.CodeTTL >= c.Timeout {
		problems = append(problems, name+": Login.CodeTTL must be shorter than Login.Timeout")
	}
	return problems
}

// set reports whether any field of f is filled in.
func (f KeyForm) set() bool {
	return f.CreateURL != "" || f.CreateLabel != "" || len(f.Fields) > 0 || len(f.Env) > 0
}

// problems returns what f breaks: a link that is absolute HTTPS and
// labelled, or absent; at least one field, each labelled with its own
// variable that the method does not strip; and NAME=value fixed variables.
func (f KeyForm) problems(name string, stripped []string) []string {
	var problems []string
	if f.CreateURL != "" || f.CreateLabel != "" {
		link, err := url.ParseRequestURI(strings.TrimSpace(f.CreateURL))
		if err != nil || link.Scheme != "https" || link.Host == "" || strings.TrimSpace(f.CreateLabel) == "" {
			problems = append(problems, name+": Key.CreateURL must be an absolute HTTPS link with a CreateLabel")
		}
	}
	if len(f.Fields) == 0 {
		problems = append(problems, name+" needs at least one Key field")
	}
	variables := map[string]bool{}
	for _, field := range f.Fields {
		if strings.TrimSpace(field.Label) == "" || !environmentNamePattern.MatchString(field.EnvVar) ||
			variables[field.EnvVar] || slices.Contains(stripped, field.EnvVar) {
			problems = append(problems, fmt.Sprintf("%s: key field %q needs a label and its own variable", name, field.EnvVar))
		}
		variables[field.EnvVar] = true
	}
	for _, entry := range f.Env {
		if !assignment(entry) {
			problems = append(problems, fmt.Sprintf("%s: Key.Env entry %q is not NAME=value", name, entry))
		}
	}
	return problems
}

// storedInHome reports whether the login is kept in files in the CLI home.
func (c Credentials) storedInHome() bool {
	return len(c.Files) > 0 || c.Directory != ""
}

// problems returns the paths of c that leave the CLI home, the variable
// names that are not names, Env entries that are not NAME=value or set a
// stripped variable, and a Refreshed login with nothing to copy back.
func (c Credentials) problems(name string) []string {
	var problems []string
	for _, file := range c.Files {
		if !relativePath(file) {
			problems = append(problems, fmt.Sprintf("%s: credential file %q must be relative to the CLI home", name, file))
		}
	}
	if c.Directory != "" && !relativePath(c.Directory) {
		problems = append(problems, fmt.Sprintf("%s: credential directory %q must be relative to the CLI home", name, c.Directory))
	}
	for _, variable := range c.StripEnv {
		if !environmentNamePattern.MatchString(variable) {
			problems = append(problems, fmt.Sprintf("%s: Credentials.StripEnv entry %q is not a variable name", name, variable))
		}
	}
	for _, entry := range c.Env {
		variable, _, _ := strings.Cut(entry, "=")
		if !assignment(entry) || slices.Contains(c.StripEnv, variable) {
			problems = append(problems, fmt.Sprintf("%s: Credentials.Env entry %q is not NAME=value of a variable it keeps", name, entry))
		}
	}
	if c.Refreshed && !c.storedInHome() {
		problems = append(problems, name+": Credentials.Refreshed needs credential files to copy back")
	}
	if c.SeedOnLaunch && !c.storedInHome() {
		problems = append(problems, name+": Credentials.SeedOnLaunch needs credential files to copy")
	}
	for _, device := range c.LegacyDevices {
		if !deviceNamePattern.MatchString(device) {
			problems = append(problems, fmt.Sprintf("%s: Credentials.LegacyDevices entry %q is not a device name", name, device))
		}
	}
	for _, file := range c.Settings {
		inLogin := slices.Contains(c.Files, file) || (c.Directory != "" && (file == c.Directory || strings.HasPrefix(file, c.Directory+"/")))
		if !relativePath(file) || inLogin {
			problems = append(problems, fmt.Sprintf("%s: Credentials.Settings entry %q must be a file relative to the CLI home, outside the login", name, file))
		}
	}
	return problems
}

// assignment reports whether entry is NAME=value with a valid name.
func assignment(entry string) bool {
	name, _, ok := strings.Cut(entry, "=")
	return ok && environmentNamePattern.MatchString(name)
}
