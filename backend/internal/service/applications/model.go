// Package applications is the policy layer for installable "apps" (applications):
// databases and other services a user installs with one click, either
// globally (its own dedicated container, shared by the whole server) or
// scoped to a single project (installed inside that project's container).
//
// The catalog of installable applications lives in the repository's applications/
// directory, embedded into the binary, and is loaded through the Registry
// port. Each installed copy is an Instance, persisted through Store
// and realized in a container through Installer.
package applications

import (
	"encoding/json"

	applicationapi "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// Scope selects where an application runs.
type Scope string

const (
	// ScopeGlobal runs the app in its own dedicated LXD container, reachable
	// by the whole server.
	ScopeGlobal Scope = "global"
	// ScopeProject installs the app inside a single project's container.
	ScopeProject Scope = "project"
)

// ApplicationContainer describes Go source shipped in backend/container/ and
// built inside the target container. The registry derives it from the source;
// application.json never declares it.
type ApplicationContainer struct {
	Commands     []string `json:"commands,omitempty"`
	SourceDigest string   `json:"sourceDigest"`
	BuildVersion string   `json:"buildVersion"`
}

// Valid reports whether s is a known scope.
func (s Scope) Valid() bool { return s == ScopeGlobal || s == ScopeProject }

// Protocol is the transport a proxy device forwards.
type Protocol string

const (
	ProtocolTCP Protocol = "tcp"
	ProtocolUDP Protocol = "udp"
)

// Port describes how an application exposes itself.
type Port struct {
	// Internal is the port the software listens on inside the container.
	Internal int `json:"internal"`
	// DefaultExternal is the preferred host port; the allocator falls back to
	// the next free port when it is taken.
	DefaultExternal int      `json:"defaultExternal"`
	Protocol        Protocol `json:"protocol"`
	// BindAddress is the host interface the proxy device listens on. Defaults
	// to 127.0.0.1 so databases are not published to the public internet.
	BindAddress string `json:"bindAddress,omitempty"`
}

// EnvVar is a configurable input an application accepts at install time.
type EnvVar struct {
	Key      string `json:"key"`
	Label    string `json:"label,omitempty"`
	Required bool   `json:"required,omitempty"`
	// Secret marks values (passwords) that must never be echoed back to the UI.
	Secret bool `json:"secret,omitempty"`
	// Default is applied when the user leaves the field blank.
	Default string `json:"default,omitempty"`
	// DefaultFile is resolved from the application's own files when the catalog
	// loads, then cleared before the manifest is served to the browser.
	DefaultFile string `json:"defaultFile,omitempty"`
	// Format selects an editor and validation for structured install inputs.
	Format string `json:"format,omitempty"`
	// Generate names a generator ("password") used to fill a blank value.
	Generate string `json:"generate,omitempty"`
}

// Healthcheck is an in-container command that reports readiness.
type Healthcheck struct {
	Command string `json:"command,omitempty"`
}

// ApplicationService is a systemd service Remote owns inside the target
// container. The manifest describes the service completely; application install
// scripts only provision application-specific files and dependencies.
type ApplicationService struct {
	Name        string               `json:"name"`
	Description string               `json:"description,omitempty"`
	Command     []string             `json:"command"`
	User        string               `json:"user,omitempty"`
	Group       string               `json:"group,omitempty"`
	Restart     string               `json:"restart,omitempty"`
	RestartSec  int                  `json:"restartSec,omitempty"`
	Environment []ServiceEnvironment `json:"environment,omitempty"`
	Hardening   ServiceHardening     `json:"hardening,omitempty"`
}

// ServiceEnvironment maps one resolved install input into the service's
// environment. Values are base64 encoded before they are written so secrets,
// whitespace, and line breaks cannot change the environment-file syntax.
type ServiceEnvironment struct {
	Key      string `json:"key"`
	FromEnv  string `json:"fromEnv"`
	Encoding string `json:"encoding"`
}

// ServiceHardening maps the portable systemd isolation settings applications
// may opt into without writing their own unit files.
type ServiceHardening struct {
	NoNewPrivileges bool   `json:"noNewPrivileges,omitempty"`
	PrivateTmp      bool   `json:"privateTmp,omitempty"`
	ProtectHome     bool   `json:"protectHome,omitempty"`
	ProtectSystem   string `json:"protectSystem,omitempty"`
}

// Connection maps an application's env vars to the canonical fields a client needs
// (user, password, database), so every server surfaces a uniform connection
// panel regardless of how it names its variables.
type Connection struct {
	// User is a static username when the application has no configurable one
	// (e.g. MySQL's "root"). UserEnv takes precedence when set.
	User string `json:"user,omitempty"`
	// UserEnv is the env var holding the username (e.g. POSTGRES_USER).
	UserEnv string `json:"userEnv,omitempty"`
	// PasswordEnv is the env var holding the password.
	PasswordEnv string `json:"passwordEnv,omitempty"`
	// DatabaseEnv is the env var holding the default database, if any.
	DatabaseEnv string `json:"databaseEnv,omitempty"`
}

// HostTool is an executable an application needs on the Remote host itself, next to
// the server process, rather than inside a container. Remote ships no tool of
// its own and keeps no package list: the application supplies the download and the
// checksum it must have, so installing Remote never pulls in a dependency only
// one optional application cares about, and a host that installs nothing keeps
// exactly the software it started with.
//
// The download is fetched over HTTPS and rejected unless it hashes to the
// declared SHA-256, so the application — not the network, and not a package mirror —
// decides what ends up on the host.
type HostTool struct {
	// Name is the executable's filename once installed. It is also how a
	// consumer looks the tool up, so it must be a plain name: no slashes.
	Name string `json:"name"`
	// Version is recorded in the install path, so upgrading an application installs
	// beside the old copy instead of overwriting a binary in use.
	Version string `json:"version"`
	// Downloads is keyed by host architecture as Go names it ("amd64",
	// "arm64"). A host whose architecture is absent cannot install the application.
	Downloads map[string]HostToolDownload `json:"downloads"`
	// VersionArgs runs the installed binary to prove it works before the
	// install is reported as successful. Defaults to ["version"].
	VersionArgs []string `json:"versionArgs,omitempty"`
}

// HostToolDownload is one architecture's artifact.
type HostToolDownload struct {
	// URL must be https. It is fetched verbatim; no mirror is substituted.
	URL string `json:"url"`
	// SHA256 is the hex digest of the bytes at URL, before decompression.
	SHA256 string `json:"sha256"`
	// Compression is "", "gzip" or "bzip2" — how the artifact wraps the single
	// executable. Archives holding more than one file are deliberately not
	// supported: one application, one binary, one checksum to read.
	Compression string `json:"compression,omitempty"`
}

// ApplicationUI describes the browser-side extension an application ships in its ui/
// directory. It is what lets an application contribute to the Remote UI itself —
// a button, a panel, a popup — instead of only installing software in a
// container. Every path is relative to applications/<id>/ui/ and is validated at
// catalog load time, so a broken reference fails loudly rather than 404ing
// in the browser.
type ApplicationUI struct {
	// Entry is the ES module whose default export is called with the
	// extension API when the SPA loads the application's UI.
	Entry string `json:"entry,omitempty"`
	// Styles are stylesheets injected into the document, in order.
	Styles []string `json:"styles,omitempty"`
	// Views are HTML fragments the entry module fetches by name, keyed by the
	// name it asks for (e.g. "popup" -> "views/popup.html").
	Views map[string]string `json:"views,omitempty"`
}

// WebTarget contains only the routing identity of a running project web app.
// Caller/project authorization belongs to the transport; secrets never leave here.
type WebTarget struct {
	Subdomain  string
	InstanceID string
	ProjectID  string
	Port       int
}

// ApplicationSocket lets the signed-in browser open WebSocket connections to a
// project application's service through Remote, on Remote's own origin:
// /api/projects/<project>/applications/<instance>/socket[/<path>]. Backend
// routes carry no WebSocket, so a live view or terminal-like surface declares
// the port its service listens on here. Remote authorizes the caller as it
// does every other application route, then relays the connection; the service
// still decides what the connection may do, and Remote strips the caller's
// cookies before forwarding.
type ApplicationSocket struct {
	Port int `json:"port"`
}

// ApplicationWeb exposes a project application's HTTP service through Remote.
// The launch route /apps/<project-slug>/<application-id>/ redirects to an
// isolated <subdomain>--<project-slug>.<public-host> origin when named,
// A nonempty Subdomain is required for a public web origin.
type ApplicationWeb struct {
	Port      int    `json:"port"`
	Subdomain string `json:"subdomain,omitempty"`
}

// ApplicationSource says where a catalog entry came from. It is decided by the
// registry that loaded the entry; application.json cannot declare it, so a
// package cannot describe itself as built in.
type ApplicationSource string

const (
	// SourceBuiltin marks an application compiled into the server binary.
	SourceBuiltin ApplicationSource = "builtin"
	// SourceUploaded marks an application that came from a package an administrator
	// uploaded, and that can therefore be removed again.
	SourceUploaded ApplicationSource = "uploaded"
)

// Application is one catalog entry loaded from applications/<id>/application.json.
type Application struct {
	// HostTools are executables this application needs on the Remote host, each one
	// downloaded and checksum-verified from the application's own declaration.
	HostTools   []HostTool `json:"hostTools,omitempty"`
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Category    string     `json:"category,omitempty"`
	Version     string     `json:"version,omitempty"`
	// Icon is either a built-in icon key the frontend knows ("database",
	// "cache", …) or a path to an image inside the application's own ui/ directory
	// ("ui/assets/logo.svg"), which lets an application ship its own mark.
	Icon string `json:"icon,omitempty"`
	// Source is filled in by the registry, not accepted from application.json:
	// it says whether this entry is built into the server or came from an
	// uploaded package, which is what tells the UI whether it can be removed.
	Source ApplicationSource `json:"source,omitempty"`
	Scopes []Scope           `json:"scopes"`
	Port   Port              `json:"port"`
	Env    []EnvVar          `json:"env,omitempty"`

	// GloballyInstalledInsideContainers decides where a global install lands:
	// true installs a project instance into every existing project container,
	// false installs one global instance into a dedicated container. A manifest
	// that omits it gets true.
	GloballyInstalledInsideContainers bool `json:"globallyInstalledInsideContainers"`

	// Service is the complete systemd service Remote realizes and controls in
	// the target container.
	Service *ApplicationService `json:"service,omitempty"`
	Web     *ApplicationWeb     `json:"web,omitempty"`
	// Socket declares the service port Remote relays browser WebSockets to.
	Socket *ApplicationSocket `json:"socket,omitempty"`
	// Preinstall optionally runs before everything else an install does,
	// including the build of backend/container/, so it can retire what an
	// earlier version left in the container before the new version lands.
	Preinstall string `json:"preinstall,omitempty"`
	// Install is the install-script filename relative to the application directory.
	Install string `json:"install"`
	// Uninstall optionally removes application-owned files from a project container.
	Uninstall   string      `json:"uninstall,omitempty"`
	Healthcheck Healthcheck `json:"healthcheck,omitempty"`
	// Connection maps env vars to canonical user/password/database fields.
	Connection Connection `json:"connection,omitempty"`
	// Base is the LXD image alias used when this app runs as a dedicated
	// (global) container. Empty defaults to the platform default.
	Base string `json:"base,omitempty"`
	// UI is set when the application ships a ui/ directory. Nil means the application has
	// no browser-side extension and the SPA loads nothing for it.
	UI *ApplicationUI `json:"ui,omitempty"`
	// Backend is set when the application ships a backend/ executable. The
	// current layout uses backend/main.go; backend/api/ remains a legacy entry.
	// Nil means the
	// application has no Go backend and nothing is compiled or run for it.
	Backend *ApplicationBackend `json:"backend,omitempty"`
	// Publishers are the event families this application's backend may emit.
	// Their names are local to the application; Remote qualifies them with the
	// application ID so one package cannot claim another package's namespace.
	Publishers []applicationapi.PublisherDeclaration `json:"publishers,omitempty"`
	// Subscriptions are the canonical event families delivered to this
	// application's backend while an installed copy is running.
	Subscriptions []applicationapi.Subscription `json:"subscriptions,omitempty"`
	// Container is set when the application ships backend/container/. Nil means
	// it has no core-built container program.
	Container *ApplicationContainer `json:"container,omitempty"`
	// Skills names the agent skills this application ships. Like UI, it is filled in
	// by the registry from the application's own skills/ directory rather than
	// declared in application.json: each subdirectory holding a SKILL.md is one
	// skill, published into the project workspace when the application is installed
	// and taken back when it is uninstalled.
	Skills []string `json:"skills,omitempty"`
}

// NeedsContainer reports whether this application has a declarative service,
// custom infrastructure, or a core-built container program to provision.
func (application Application) NeedsContainer() bool {
	return application.Install != "" || application.Container != nil || application.Service != nil
}

// ServiceName returns the declared systemd unit name, or empty when the
// application has no supervised service.
func (application Application) ServiceName() string {
	if application.Service == nil {
		return ""
	}
	return application.Service.Name
}

// containerBuildVersion returns the identity of the core-built container
// programs carried by this catalog entry. Applications with only a custom
// install script have no independently tracked container build.
func (application Application) containerBuildVersion() string {
	if application.Container == nil {
		return ""
	}
	return application.Container.BuildVersion
}

// NeedsPort reports whether this application exposes its provisioned component.
func (application Application) NeedsPort() bool {
	return application.NeedsContainer() && application.Port.Internal > 0
}

// MarshalJSON writes the capabilities inferred from the application layout so
// clients do not have to duplicate the inference rules.
func (application Application) MarshalJSON() ([]byte, error) {
	type wire Application // sheds this method, so encoding does not recurse
	return json.Marshal(struct {
		wire
		NeedsContainer bool `json:"needsContainer"`
		NeedsPort      bool `json:"needsPort"`
	}{
		wire:           wire(application),
		NeedsContainer: application.NeedsContainer(),
		NeedsPort:      application.NeedsPort(),
	})
}

// SupportsScope reports whether the application may be installed at the given scope.
func (application Application) SupportsScope(s Scope) bool {
	for _, sc := range application.Scopes {
		if sc == s {
			return true
		}
	}
	return false
}

// InstanceStatus is the coarse lifecycle state of an installed app.
type InstanceStatus string

const (
	StatusInstalling InstanceStatus = "installing"
	StatusRunning    InstanceStatus = "running"
	StatusStopped    InstanceStatus = "stopped"
	StatusError      InstanceStatus = "error"
)

// Instance is one installed copy of an application.
type Instance struct {
	ID            string `json:"id"`
	ApplicationID string `json:"applicationId"`
	// ApplicationVersion is the application.json version this copy was last installed
	// from. It is what makes an upgrade detectable: when the catalog's version
	// for the application no longer matches, the install script has to run again.
	// Empty means the instance predates version tracking, which is treated as
	// "unknown, so re-install" — install scripts are idempotent, and assuming
	// the container already holds the new version would be a guess.
	ApplicationVersion string `json:"applicationVersion,omitempty"`
	// ContainerBuildVersion identifies the backend/container source installed
	// alongside ApplicationVersion. It changes when that source changes even if
	// an author forgets to bump application.json.
	ContainerBuildVersion string `json:"containerBuildVersion,omitempty"`
	Name                  string `json:"name"`
	Scope                 Scope  `json:"scope"`
	// ProjectID is set only for ScopeProject instances.
	ProjectID string `json:"projectId,omitempty"`
	// ContainerName is the LXD container the app runs in: a dedicated
	// futrx-app-* container for global scope, or the project's container.
	ContainerName string `json:"containerName"`
	// DeviceName is the LXD proxy device that exposes the app on the host.
	DeviceName   string   `json:"deviceName"`
	InternalPort int      `json:"internalPort"`
	ExternalPort int      `json:"externalPort"`
	BindAddress  string   `json:"bindAddress"`
	Protocol     Protocol `json:"protocol"`
	// Env holds the resolved install inputs (including generated secrets).
	Env       map[string]string `json:"env,omitempty"`
	Status    InstanceStatus    `json:"status"`
	Error     string            `json:"error,omitempty"`
	CreatedAt int64             `json:"createdAt"`
	UpdatedAt int64             `json:"updatedAt"`
}

// View is the API-safe projection of an Instance: secret env values are
// redacted, non-secret ones are kept.
type View struct {
	Instance
	// EnvPublic contains only non-secret env values, keyed by var name.
	EnvPublic map[string]string `json:"envPublic,omitempty"`
}

// UpgradeOutcome is what happened to one instance when its application's version
// moved. It is reported rather than logged: an upgrade re-runs an install
// script inside a container someone is using, so its result is something the
// administrator who triggered it has to be able to read.
type UpgradeOutcome struct {
	InstanceID string `json:"instanceId"`
	Name       string `json:"name"`
	Scope      Scope  `json:"scope"`
	ProjectID  string `json:"projectId,omitempty"`
	// From is the version the instance had recorded; empty for an instance
	// installed before versions were tracked.
	From string `json:"fromVersion,omitempty"`
	To   string `json:"toVersion"`
	// Error is set when the re-install failed. The instance is left in the
	// error state with its old version recorded, so the next upload — or a
	// manual start — tries again rather than skipping it as already current.
	Error string `json:"error,omitempty"`
}

// Credentials is the full connection detail for an installed instance,
// including secret env values (e.g. the generated database password). It is
// only returned through endpoints that have authorized the caller.
type Credentials struct {
	ContainerName string `json:"containerName"`
	// LXDHost is the bridge DNS name other containers connect to, at
	// InternalPort: "<containerName>.lxd".
	LXDHost      string `json:"lxdHost"`
	InternalPort int    `json:"internalPort"`
	ExternalPort int    `json:"externalPort"`
	BindAddress  string `json:"bindAddress"`
	// Canonical fields resolved from the application's Connection descriptor, so the
	// UI can show a uniform user/password/database for every server.
	Username string            `json:"username,omitempty"`
	Password string            `json:"password,omitempty"`
	Database string            `json:"database,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
}
