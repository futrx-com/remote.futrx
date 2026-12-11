// Package applications holds the constants and sentinel errors of the
// installable applications feature. Every layer of the feature imports it.
package applications

import "time"

// Scopes an application can be installed at. Their type is service.Scope.
const (
	// ScopeGlobal runs the app in its own dedicated LXD container, reachable
	// by the whole server.
	ScopeGlobal = "global"
	// ScopeProject installs the app inside a single project's container.
	ScopeProject = "project"
)

// Transports a proxy device forwards. Their type is service.Protocol.
const (
	ProtocolTCP = "tcp"
	ProtocolUDP = "udp"
)

// Where a catalog entry came from. Their type is service.ApplicationSource.
const (
	// SourceBuiltin marks an application compiled into the server binary.
	SourceBuiltin = "builtin"
	// SourceUploaded marks an application that came from a package an
	// administrator uploaded, and that can therefore be removed again.
	SourceUploaded = "uploaded"
)

// Lifecycle states of an installed copy. Their type is
// service.InstanceStatus.
const (
	StatusInstalling = "installing"
	StatusRunning    = "running"
	StatusStopped    = "stopped"
	StatusError      = "error"
)

// Audiences the transport lets reach an application's backend. Their type is
// service.BackendAccess.
const (
	// BackendAccessRegistered lets any signed-in user call the backend, which
	// is what a backend backing a UI extension needs, since its extension
	// renders for every user the application is installed for.
	BackendAccessRegistered = "registered"
	// BackendAccessAdmin restricts calls to server administrators.
	BackendAccessAdmin = "admin"
)

// Backend call bounds.
const (
	// DefaultBackendTimeoutMS bounds one backend call when the application does
	// not say. A backend is a child process the request goroutine waits on, so
	// an unbounded call would be an unbounded held connection.
	DefaultBackendTimeoutMS = 15000
	// MaxBackendTimeoutMS is the largest effective per-call timeout. Manifests
	// may contain a larger legacy value, but runtime operations cap it here so a
	// typo or hostile uploaded package cannot retain request and process
	// resources indefinitely.
	MaxBackendTimeoutMS = 300000
	// MaxEventDeliveryTimeoutMS limits one subscriber's share of the single
	// ordered event-delivery worker. A manifest may allow longer browser calls,
	// but it may not stall all later event recipients for that long.
	MaxEventDeliveryTimeoutMS = 30000
	// BackendStartTimeout allows the ten-minute cold build and its startup
	// handshake.
	BackendStartTimeout = 11 * time.Minute
	// BackendBuildTimeout bounds one compile, including any module download it
	// makes.
	BackendBuildTimeout = 10 * time.Minute
	// BackendHandshakeTimeout bounds a backend's startup. A backend that has
	// not completed go-plugin's handshake by then is not going to.
	BackendHandshakeTimeout = 30 * time.Second
)

// Go modules a generated backend go.mod requires.
const (
	// GoPluginModule is the RPC transport between the host and a backend.
	GoPluginModule = "github.com/hashicorp/go-plugin"
	// GoPluginFallbackVersion is used only when build info is unavailable,
	// which in practice means a test binary. TestGoPluginFallbackMatchesGoMod
	// keeps it in step with the server's own requirement.
	GoPluginFallbackVersion = "v1.8.0"
)

// MaxInstanceErrorRunes bounds the error an instance record keeps. Longer
// messages keep a prefix and a tail around an omission marker.
const MaxInstanceErrorRunes = 4000

// InstallLogLimit bounds the live log kept for one observed install.
const InstallLogLimit = 16 * 1024

// AppContainerPrefix names dedicated global-app containers: futrx-app-<id>.
const AppContainerPrefix = "futrx-app-"

// PasswordAlphabet is what generated passwords are drawn from: letters and
// digits without the ones that are easy to misread.
const PasswordAlphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// EventQueueCapacity bounds the events waiting to be routed to application
// backends.
const EventQueueCapacity = 256

// BackgroundRestoreInterval is how often running background backends are
// restored after a host restart or a child crash.
const BackgroundRestoreInterval = 15 * time.Second

// MarketplaceReleasesURL is where the signed public release index and the
// release archives are downloaded from.
const MarketplaceReleasesURL = "https://github.com/futrx-com/remote-applications/releases/download/"

// Storage locations under DATA_DIR.
const (
	// StoreDir holds the instance records: global.json and projects/<id>.json.
	// Compiled backends and their per-instance data live in it too.
	StoreDir = "applications"
	// StoreProjectsDir is the folder in StoreDir with one file per project.
	StoreProjectsDir = "projects"
	// StoreGlobalFile is the file in StoreDir with the global instances.
	StoreGlobalFile = "global.json"
	// TurnsDir holds the agent turn receipts of application backends.
	TurnsDir = "application-turns"
)

// Routes of the feature's HTTP API.
const (
	// CollectionRoute lists and installs global applications.
	CollectionRoute = "/api/applications"
	// ResourceRoute prefixes every other global route.
	ResourceRoute = "/api/applications/"
	// LaunchRoute redirects to a project application's web origin.
	LaunchRoute = "/apps/"
	// AgentRoute is where agent tools call application backends.
	AgentRoute = "/agent-api/applications/"
	// AgentAPIPath is AgentRoute without its trailing slash, as an agent's
	// environment names it.
	AgentAPIPath = "/agent-api/applications"
)

// Instance actions that leave the applications API for something the
// application serves.
const (
	// BackendAction routes a request to an instance's Go backend instead of
	// to the applications API.
	BackendAction = "backend"
	// SocketAction relays a browser WebSocket to an instance's service, for an
	// application that declares `socket` in its manifest.
	SocketAction = "socket"
)

// Request body limits.
const (
	// MaxRequestBytes bounds an install or port request.
	MaxRequestBytes = 1 << 16
	// MaxBackendRequestBytes bounds what a browser may hand a backend. A
	// backend is a child process on the host, so the size of what reaches it
	// is the server's decision, not the caller's.
	MaxBackendRequestBytes = 1 << 20
	// MaxAgentRequestBytes bounds what an agent tool may hand a backend.
	MaxAgentRequestBytes = 64 << 10
)
