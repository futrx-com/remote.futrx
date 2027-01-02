package service

import (
	"encoding/json"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// Application is one catalog entry loaded from applications/<id>/application.json.
type Application struct {
	Private bool `json:"private,omitempty"`
	// hostBinary holds immutable, validated executable bytes, never manifest data.
	hostBinary []byte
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
	// Source is assigned by the catalog. Stored releases retain the API label
	// "uploaded" so clients can identify removable entries.
	Source ApplicationSource    `json:"source,omitempty"`
	Scopes []applications.Scope `json:"scopes"`
	Port   Port                 `json:"port"`
	Env    []EnvVar             `json:"env,omitempty"`

	// GloballyInstalledInsideContainers decides where a global install lands:
	// true installs a project instance into every existing project container,
	// false installs one global instance into a dedicated container. A manifest
	// that omits it gets true.
	GloballyInstalledInsideContainers bool `json:"globallyInstalledInsideContainers"`

	// Service is the complete systemd service Remote realizes and controls in
	// the target container.
	Service *ApplicationService `json:"service,omitempty"`
	Web     *ApplicationWeb     `json:"web,omitempty"`
	// FutrxApp opts into a FutrX app that Remote packages, runs and opens.
	FutrxApp *ApplicationFutrxApp `json:"futrxApp,omitempty"`
	// Socket declares the service port Remote relays browser WebSockets to.
	Socket *ApplicationSocket `json:"socket,omitempty"`
	// Preinstall runs before managed container commands and custom
	// installation steps. It can retire resources from an earlier release.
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
	// Backend describes the verified bin/host program when present. Source
	// validation derives the same settings from the author tree.
	Backend *ApplicationBackend `json:"backend,omitempty"`
	// Publishers are the event families this application's backend may emit.
	// Their names are local to the application; Remote qualifies them with the
	// application ID so one package cannot claim another package's namespace.
	Publishers []api.PublisherDeclaration `json:"publishers,omitempty"`
	// Subscriptions are the canonical event families delivered to this
	// application's backend while an installed copy is running.
	Subscriptions []api.Subscription `json:"subscriptions,omitempty"`
	// Container describes managed container commands. A package that
	// provisions only through a custom script has no command metadata.
	Container *ApplicationContainer `json:"container,omitempty"`
	// Skills names the agent skills this application ships. Like UI, it is filled in
	// by the registry from the application's own skills/ directory rather than
	// declared in application.json: each subdirectory holding a SKILL.md is one
	// skill, published into the project workspace when the application is installed
	// and taken back when it is uninstalled.
	Skills []string `json:"skills,omitempty"`
	// Permissions are the application-defined actions an administrator can
	// grant through the permission system. Remote registers each one as
	// app.<id>.<action>; an application that declares none is unaffected.
	Permissions []ApplicationPermission `json:"permissions,omitempty"`
}

// ApplicationPermission declares one action an application defines.
type ApplicationPermission struct {
	// Action is the last segment of the permission key.
	Action      string `json:"action"`
	Description string `json:"description"`
	// Scope is "project" or "platform".
	Scope string `json:"scope"`
	// Baseline is the implicit access when nothing is assigned: "none" (also
	// the default), "admin", "authenticated", or "project-member".
	Baseline string `json:"baseline,omitempty"`
}

// Port describes how an application exposes itself.
type Port struct {
	// Internal is the port the software listens on inside the container.
	Internal int `json:"internal"`
	// DefaultExternal is the preferred host port; the allocator falls back to
	// the next free port when it is taken.
	DefaultExternal int                   `json:"defaultExternal"`
	Protocol        applications.Protocol `json:"protocol"`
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

// ApplicationFutrxApp opts a project application into a FutrX app. Remote runs
// one server per installed copy and gives it its own address. Empty values let
// Remote choose, and every copy then keeps the address it was given.
type ApplicationFutrxApp struct {
	Subdomain string `json:"subdomain,omitempty"`
	Port      int    `json:"port,omitempty"`
	// Build identifies the packaged files. A manifest cannot set it.
	Build string `json:"build,omitempty"`
}

// ApplicationSource identifies the catalog layer that supplied the entry. The
// manifest cannot set it.
type ApplicationSource string

// ApplicationContainer describes the managed commands and their installation
// identity. SourceDigest hashes the verified bin/container files in production
// and the build inputs in development.
type ApplicationContainer struct {
	Commands     []string `json:"commands,omitempty"`
	SourceDigest string   `json:"sourceDigest"`
	BuildVersion string   `json:"buildVersion"`
}

// ApplicationBackend holds settings for the host program. The manifest may
// override defaults only when the application supplies a host backend.
type ApplicationBackend struct {
	// Background restores a running installation after host restarts and child crashes.
	Background bool `json:"background,omitempty"`
	// AgentTurns permits this backend to request and observe normal agent turns.
	AgentTurns bool `json:"agentTurns,omitempty"`
	// Secrets enables request-scoped vault operations for a project installation.
	Secrets bool `json:"secrets,omitempty"`
	// Mail is the original, mailbox-only capability. It never grants wider access.
	Mail bool `json:"mail,omitempty"`
	// ProjectDirectory opts into caller-scoped chat and member lookups.
	ProjectDirectory bool `json:"projectDirectory,omitempty"`
	// AgentTools exposes this backend to scoped project-agent calls.
	AgentTools bool `json:"agentTools,omitempty"`
	// Access is who may call the backend. Empty means BackendAccessRegistered.
	Access BackendAccess `json:"access,omitempty"`
	// TimeoutMS requests the bound for a single call. Empty means
	// DefaultBackendTimeoutMS; values above MaxBackendTimeoutMS remain accepted
	// for compatibility but are capped when the timeout is applied.
	TimeoutMS int `json:"timeoutMs,omitempty"`
}

// BackendAccess is the audience the transport lets reach an application's backend.
// It is the one capability control the platform enforces on a backend's behalf;
// everything finer-grained is the backend's own job, using Request.Caller.
type BackendAccess string

// NeedsContainer reports whether this application has a declarative service,
// custom infrastructure, a managed container program or a FutrX app to provision.
func (application Application) NeedsContainer() bool {
	return application.Install != "" || application.Container != nil || application.Service != nil || application.FutrxApp != nil
}

// ServiceName returns the declared systemd unit name, or empty when the
// application has no supervised service.
func (application Application) ServiceName() string {
	if application.Service == nil {
		return ""
	}
	return application.Service.Name
}

// containerBuildVersion returns the identity of the managed container
// programs carried by this catalog entry. Applications with only a custom
// install script have no independently tracked container build.
func (application Application) containerBuildVersion() string {
	if application.Container == nil {
		return ""
	}
	return application.Container.BuildVersion
}

// futrxAppBuild returns the packaged FutrX app build, or empty without one.
func (application Application) futrxAppBuild() string {
	if application.FutrxApp == nil {
		return ""
	}
	return application.FutrxApp.Build
}

// NeedsPort reports whether this application exposes its provisioned component.
func (application Application) NeedsPort() bool {
	return application.NeedsContainer() && application.Port.Internal > 0
}

// MarshalJSON writes the capabilities inferred from the application layout so
// clients do not have to duplicate the inference rules.
func (application Application) MarshalJSON() ([]byte, error) {
	type wire Application // sheds this method, so encoding does not recurse
	// Older clients know only web applications.
	if application.FutrxApp != nil {
		application.Web = &ApplicationWeb{Port: application.FutrxApp.Port, Subdomain: application.FutrxApp.Subdomain}
		if application.Web.Subdomain == "" {
			application.Web.Subdomain = futrxAppLabel(application.ID, applications.MaxWebLabelBytes)
		}
	}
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
func (application Application) SupportsScope(s applications.Scope) bool {
	for _, sc := range application.Scopes {
		if sc == s {
			return true
		}
	}
	return false
}

// Valid reports whether a is a known access level.
func (a BackendAccess) Valid() bool {
	return a == applications.BackendAccessRegistered || a == applications.BackendAccessAdmin
}

// Timeout returns the effective per-call timeout in milliseconds.
func (b ApplicationBackend) Timeout() int {
	if b.TimeoutMS <= 0 {
		return applications.DefaultBackendTimeoutMS
	}
	if b.TimeoutMS > applications.MaxBackendTimeoutMS {
		return applications.MaxBackendTimeoutMS
	}
	return b.TimeoutMS
}

// Audience returns the effective access level.
func (b ApplicationBackend) Audience() BackendAccess {
	if b.Access == "" {
		return applications.BackendAccessRegistered
	}
	return b.Access
}
