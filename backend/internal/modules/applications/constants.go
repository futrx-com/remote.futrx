// Package applications holds the constants and sentinel errors of the
// installable applications module. Every layer of the module imports it.
package applications

import "time"

// MarketplaceBaseURL serves the signed catalog and its digest-named archives.
const MarketplaceBaseURL = "https://remote.futrx.com/api/marketplace/v1"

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
	// SourceBuiltin marks an entry from the base catalog. Production ships an
	// empty base. Development catalogs can supply fixtures here.
	SourceBuiltin = "builtin"
	// SourceUploaded is the existing API label for a removable package in the
	// server store, including releases added by the marketplace.
	SourceUploaded = "uploaded"
)

// ScheduledTasksID identifies the Marketplace app that delivers turns to its originating project chat.
const ScheduledTasksID = "scheduled-tasks"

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
	// typo or malformed package cannot retain request and process
	// resources indefinitely.
	MaxBackendTimeoutMS = 300000
	// MaxEventDeliveryTimeoutMS limits one subscriber's share of the single
	// ordered event-delivery worker. A manifest may allow longer browser calls,
	// but it may not stall all later event recipients for that long.
	MaxEventDeliveryTimeoutMS = 30000
	// BackendStartTimeout bounds backend startup, including compilation for
	// development hosts that build fixtures from source.
	BackendStartTimeout = 11 * time.Minute
	// BackendBuildTimeout bounds a development build and its dependency
	// downloads.
	BackendBuildTimeout = 10 * time.Minute
	// BackendHandshakeTimeout bounds a backend's startup. A backend that has
	// not completed go-plugin's handshake by then is not going to.
	BackendHandshakeTimeout = 30 * time.Second
	// BackendShutdownTimeout bounds how long a stopping server waits for its
	// backends to exit. One still running after it is stopped at the next
	// startup instead, so a stuck backend never holds the server past its
	// service manager's stop timeout.
	BackendShutdownTimeout = 10 * time.Second
	// LeftoverBackendGrace is how long a backend that a previous server left
	// running has to exit after SIGTERM before it is killed.
	LeftoverBackendGrace = 3 * time.Second
)

// Go modules used by the development backend builder.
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

// Storage locations under DATA_DIR.
const (
	// StoreDir holds instance records, backend data and cached host
	// executables.
	StoreDir = "applications"
	// StoreProjectsDir is the folder in StoreDir with one file per project.
	StoreProjectsDir = "projects"
	// StoreGlobalFile is the file in StoreDir with the global instances.
	StoreGlobalFile = "global.json"
	// TurnsDir holds the agent turn receipts of application backends.
	TurnsDir = "application-turns"
)

// Routes of the module's HTTP API.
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

// Catalog filesystems expose each application under applications/<id>/.
const (
	// CatalogDir is the directory every catalog filesystem holds its
	// applications in.
	CatalogDir = "applications"
	// ReleaseMarkerFile records the versions this release may replace. The
	// store writes it after extraction, which discards the reserved ._ prefix.
	ReleaseMarkerFile = "._remote-marketplace-replaces"
	// BinaryMarkerFile records admitted executables and their hashes for reload.
	BinaryMarkerFile  = "._remote-binaries"
	PrivateMarkerFile = "._remote-private"
	LegacyPackageDir  = "legacy-source"
	// MaxBinaryArchiveBytes is the publisher's compressed size ceiling.
	MaxBinaryArchiveBytes = 64 << 20
	// MaxBinaryExpandedBytes bounds extracted package contents.
	MaxBinaryExpandedBytes = 192 << 20
	// MaxBinaryFiles bounds the number of members in a precompiled archive.
	MaxBinaryFiles = 8192
	// MaxManifestBytes bounds application.json. It describes metadata and small
	// declarative contracts, not application payloads, so a stored package
	// cannot turn a catalog reload into an unexpectedly large allocation.
	MaxManifestBytes = 256 << 10
	// GloballyInstalledInsideContainersDefault is what a manifest that omits
	// globallyInstalledInsideContainers means, for the current and the legacy
	// schema alike: a global install goes into every project container.
	GloballyInstalledInsideContainersDefault = true
)

// Directories and files of an application package, relative to its
// CatalogDir/<id> directory.
const (
	// BackendDir holds Go source in author trees. Runtime packages use
	// bin/host and bin/container/ for executable files.
	BackendDir = "backend"
	// BackendAPIDir is the legacy host entry point for source trees without a
	// root program. Current projects may use it for an importable package.
	BackendAPIDir = "api"
	// BackendContainerDir holds container program sources in development
	// trees.
	BackendContainerDir = "container"
	// DefaultInstallScript is the install script an application ships when
	// application.json names none.
	DefaultInstallScript = "infra/install.sh"
	// DefaultUIEntry is the UI entry module discovered when application.json
	// declares none.
	DefaultUIEntry = "scripts/main.js"
	// SkillsDir is where an application ships agent skills. Its presence opts
	// the application in; nothing in application.json declares it, the same
	// way ui/ works.
	SkillsDir = "skills"
	// SkillFile is what makes a directory a skill rather than a folder of
	// loose files.
	SkillFile = "SKILL.md"
	// SkillHashFile marks published content so an unchanged skill is not
	// re-pushed on every install.
	SkillHashFile = ".skill.sha256"
	// InfraPayloadRoot is the single directory an infra payload may carry.
	// Confining it to one known name is what keeps an archive from writing
	// anywhere the install script did not expect.
	InfraPayloadRoot = "infra"
)

// Limits on an application's infra payload. They bound what the archive can
// make the server read before any of it reaches a container, and the error
// text is derived from them so a raised limit cannot leave a stale number
// behind.
const (
	// MaxInfraPayloadBytes caps the compressed archive as it sits in the
	// catalog.
	MaxInfraPayloadBytes = 8 << 20
	// MaxInfraPayloadExpandedBytes caps everything it unpacks to, which is
	// what a compression bomb would otherwise blow past.
	MaxInfraPayloadExpandedBytes = 32 << 20
)

// Event declarations are control-plane metadata loaded into every catalog
// reader and compared while routing. These deliberately generous limits bound
// that work without constraining a normal application contract.
const (
	MaxApplicationPublishers       = 64
	MaxPublisherEvents             = 128
	MaxApplicationSubscriptions    = 128
	MaxSubscriptionEvents          = 128
	MaxLocalPublisherNameBytes     = 128
	MaxCanonicalPublisherNameBytes = 256
	MaxEventNameBytes              = 128
	MaxEventDescriptionBytes       = 2 << 10
)

// Go toolchain for development container builds. Update the ZIP digests with
// ContainerGoVersion after verifying the toolchain modules against
// sum.golang.org.
const (
	// ContainerGoRoot is where the toolchain is installed inside a container.
	ContainerGoRoot = "/usr/local/go"
	// ContainerGoModuleSHA256AMD64 is the toolchain module ZIP digest for amd64.
	ContainerGoModuleSHA256AMD64 = "4c2a63c008dbb90112f22ff9e47eb6fb487b17da1c70ecc7b9fad77577b8031e"
	// ContainerGoModuleSHA256ARM64 is the toolchain module ZIP digest for arm64.
	ContainerGoModuleSHA256ARM64 = "67d836d2f0e17ce538757ba43439fa8f77eb00fe9798e0b0920d94925184e7a6"
)

// Package storage under DATA_DIR is separate from installed instances. Only
// the applications directory contributes entries to the runtime catalog.
const (
	// PackageStoreDir is the package store's folder under DATA_DIR.
	PackageStoreDir = "app-packages"
	// PackageApplicationsDir holds the committed packages, one per id.
	PackageApplicationsDir = CatalogDir
	// PackageMetaDir holds a JSON record for each stored package.
	PackageMetaDir = "meta"
	// PackageStagingDir holds temporary downloads and extracted files during
	// validation.
	PackageStagingDir = "staging"
)

// Where the container installer puts what Remote owns inside a container, and
// how long it waits for it.
const (
	// DefaultContainerBase is the image a dedicated (global) app container is
	// launched from when the application does not specify its own base.
	DefaultContainerBase = "ubuntu:24.04"
	// ContainerSkillsRoot is the project source of truth for agent skills;
	// provider-specific directories are symlinks onto it.
	ContainerSkillsRoot = "/workspace/.agents/skills"
	// ServiceConfigRoot holds each service's environment file and markers.
	ServiceConfigRoot = "/etc/remote/applications"
	// ServiceUnitRoot holds the systemd units Remote writes.
	ServiceUnitRoot = "/etc/systemd/system"
	// WorkspaceIdleRoot holds the idle declarations of application services.
	WorkspaceIdleRoot = "/etc/remote/workspace-idle.d"
	// InstallExecTimeout bounds one install or uninstall script run.
	InstallExecTimeout = 8 * time.Minute
	// ContainerControlTimeout bounds one control command.
	ContainerControlTimeout = 30 * time.Second
	// ContainerLaunchTimeout bounds launching, starting, or deleting a
	// container.
	ContainerLaunchTimeout = 90 * time.Second
	// HealthcheckTimeout bounds one run of an application's readiness probe.
	HealthcheckTimeout = 15 * time.Second
	// HealthcheckWait bounds how long the probe is retried before the install
	// is called failed.
	HealthcheckWait = 60 * time.Second
	// InternalPortPlaceholder is what an application writes in its
	// healthcheck command or service command to mean "the port this instance
	// listens on inside its container".
	InternalPortPlaceholder = "{{internalPort}}"
)

// Packaged FutrX apps: where a package holds one and how Remote runs it in the
// project container.
const (
	// FutrxAppDir holds app.json and the built screens in a package, and the
	// editable source in an author tree.
	FutrxAppDir = "futrx-app"
	// FutrxAppBinary is the packaged server.
	FutrxAppBinary = "bin/futrx-app"
	// FutrxAppConfigFile is the app's own settings file.
	FutrxAppConfigFile = "app.json"
	// FutrxAppDistDir holds the built screens, relative to FutrxAppDir.
	FutrxAppDistDir = "frontend/dist"
	// MaxFutrxAppConfigBytes bounds app.json.
	MaxFutrxAppConfigBytes = 64 << 10
	// FutrxAppServicePrefix starts the systemd unit name of every packaged
	// FutrX app. The application ID follows.
	FutrxAppServicePrefix = "futrx-app-"
	// FutrxAppReleaseRoot holds the installed releases. It does not survive
	// container replacement, after which the release is installed again.
	FutrxAppReleaseRoot = "/opt/remote/futrx-apps"
	// FutrxAppDataRoot holds what the apps save. It survives container
	// replacement and uninstalling.
	FutrxAppDataRoot = "/workspace/.futrx-apps"
	// FutrxAppSecretsFile holds the project secrets an app can name.
	FutrxAppSecretsFile = "/workspace/.env"
	// FutrxAppFirstPort and FutrxAppLastPort bound automatic ports.
	FutrxAppFirstPort = 18100
	FutrxAppLastPort  = 19099
	// FutrxAppDeployTimeout covers a failed start and restoring the previous
	// release, each bounded by the unit's own start timeout.
	FutrxAppDeployTimeout = 5 * time.Minute
	// FutrxAppRestoredExit is the exit status of a deployment that failed and
	// restored the previous release.
	FutrxAppRestoredExit = 75
	// MaxWebLabelBytes bounds <subdomain>--<project> in one DNS label.
	MaxWebLabelBytes = 63
	// FutrxAppLogLines bounds the journal lines shown in Remote.
	FutrxAppLogLines = 200
)

// HostPortScanRange bounds how far past the preferred port the host port
// allocator probes before giving up.
const HostPortScanRange = 512

// Host tools an application declares are installed under DATA_DIR.
const (
	// HostToolsDir is the host tools' folder under DATA_DIR.
	HostToolsDir = "host-tools"
	// HostToolMaxDownloadBytes bounds an artifact before it is hashed, so a
	// wrong or hostile URL cannot fill the host's disk while the download is
	// still untrusted.
	HostToolMaxDownloadBytes = 256 << 20
	// HostToolDownloadIdleTimeout ends a download whose connection made no
	// progress for this long.
	HostToolDownloadIdleTimeout = 30 * time.Second
)

// ContainerGoVersion pins the toolchain and generated module for development
// builds of container commands.
const ContainerGoVersion = "1.24.7"

// ContainerBuildMarkerDir holds the version and content markers used to skip
// installation of unchanged container commands.
const ContainerBuildMarkerDir = "/usr/local/lib/remote"

// Application-declared permissions.
const (
	// PermissionScopeProject and PermissionScopePlatform are the scopes an
	// application permission can declare.
	PermissionScopeProject  = "project"
	PermissionScopePlatform = "platform"

	// ReservedActionProjectUse gates a project installation as a whole;
	// ReservedActionPlatformUse gates a global installation.
	ReservedActionProjectUse  = "project-use"
	ReservedActionPlatformUse = "platform-use"

	// MaxApplicationPermissions bounds the permissions one application declares.
	MaxApplicationPermissions = 16
	// MaxPermissionDescriptionRunes bounds one permission's description.
	MaxPermissionDescriptionRunes = 200

	// PermissionKeyPrefix is the registry namespace owned by applications.
	PermissionKeyPrefix = "app"
	// MaxPermissionKeyLength mirrors the core access key length limit.
	MaxPermissionKeyLength = 100
)

const (
	// EvaluationLogInterval is how long an identical permission evaluation
	// failure is logged only once.
	EvaluationLogInterval = time.Minute
	// MaxLoggedFailures bounds the memory of logged evaluation failures.
	MaxLoggedFailures = 256
	// MaxLoggedErrorBytes bounds the error text of a logged evaluation failure.
	MaxLoggedErrorBytes = 512
)
