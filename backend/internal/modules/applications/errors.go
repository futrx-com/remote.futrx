package applications

import "errors"

// Errors returned by the service. The transport maps these to HTTP status
// codes.
var (
	ErrUnavailable        = errors.New("applications: container runtime unavailable")
	ErrUnknownApplication = errors.New("applications: unknown application")
	ErrScope              = errors.New("applications: application does not support this scope")
	ErrProjectneeded      = errors.New("applications: project id required")
	ErrRequiredEnv        = errors.New("applications: missing required value")
	ErrInvalidEnv         = errors.New("applications: invalid setting value")
	ErrNotFound           = errors.New("applications: instance not found")
	ErrPortRange          = errors.New("applications: external port out of range")
	ErrAlreadyInstalled   = errors.New("applications: this application is already installed in this scope")
	ErrNotSupported       = errors.New("applications: capability not supported")
	ErrInvalidState       = errors.New("applications: invalid lifecycle state")
	// ErrInstallInProgress means an observed install of the same application
	// in the same scope is still running.
	ErrInstallInProgress = errors.New("applications: an installation is already running")
	// ErrFutrxAppAddress means a FutrX app's subdomain or port is taken in
	// the project.
	ErrFutrxAppAddress = errors.New("applications: FutrX app address unavailable")
	// ErrFutrxAppRestored means a new FutrX app version failed its checks and
	// the previous one is running again.
	ErrFutrxAppRestored = errors.New("applications: the new version did not start, so the previous one is running again")
)

// Package store errors.
var (
	ErrPackagesUnavailable = errors.New("applications: uploaded packages are not available on this server")
	ErrPackageInvalid      = errors.New("applications: invalid application package")
	ErrPackageReserved     = errors.New("applications: an application with this id is built into this server")
	// ErrPackageSuperseded marks a stored package that cannot replace the
	// matching base catalog entry. It stays visible for removal.
	ErrPackageSuperseded = errors.New(
		"applications: this application is now built into the server, so the uploaded copy is unused and can be removed")
	ErrPackageNotFound = errors.New("applications: package not found")
	ErrPackageInUse    = errors.New("applications: uninstall this application everywhere before removing its package")
)

// Errors specific to the backend half of an application.
var (
	// ErrNoBackend is returned for an instance whose application ships no backend.
	ErrNoBackend = errors.New("applications: application has no backend backend")
	// ErrBackendAccess is returned when the application restricts its backend to
	// administrators and the caller is not one.
	ErrBackendAccess = errors.New("applications: backend restricted to administrators")
	// ErrNotRunning is returned when a backend is asked for while its instance
	// is stopped: a stopped app's backend is off, exactly as its UI is.
	ErrNotRunning = errors.New("applications: application is not running")
	// ErrBackendInvalidated means a backend launch was overtaken by a package
	// replacement; the host retries against the current catalog.
	ErrBackendInvalidated = errors.New("application backend invalidated during launch")
	// ErrBackendHostClosed means the server is shutting down: its backend
	// host has stopped every backend and launches no new ones.
	ErrBackendHostClosed = errors.New("applications: server is shutting down")
	// ErrInvalidAgentGrant is returned for an agent tool call whose
	// capability is unknown or expired.
	ErrInvalidAgentGrant = errors.New("invalid or expired application capability")
)

// Errors about who is calling.
var (
	// ErrAdminRequired means a caller who is not an administrator asked to
	// manage global applications, packages, or the marketplace.
	ErrAdminRequired = errors.New("admin only")
	// ErrNotRegistered means a signed-in caller opened an application web
	// route without being a registered user.
	ErrNotRegistered = errors.New("account not authorized")
	// ErrProjectAccessUnavailable means the projects a caller can see could
	// not be read.
	ErrProjectAccessUnavailable = errors.New("project access unavailable")
	// ErrMarketplaceUnavailable means the service was built without a
	// marketplace client.
	ErrMarketplaceUnavailable = errors.New("applications: marketplace unavailable")
)

// Workspace access outcomes of opening an application's web, launch, or
// socket route. Each marks the permission error it classifies, whose own
// message is kept.
var (
	// ErrAccessUnauthenticated means the check had no actor to decide for.
	ErrAccessUnauthenticated = errors.New("applications: authentication required")
	// ErrAccessDenied means the caller may not use the workspace tool.
	ErrAccessDenied = errors.New("applications: access denied")
	// ErrAccessNotFound means the check referenced a role that does not exist.
	ErrAccessNotFound = errors.New("applications: access role not found")
	// ErrAccessConflict means the check hit a role still bound to users.
	ErrAccessConflict = errors.New("applications: access role in use")
	// ErrAccessInvalid means the check itself was malformed.
	ErrAccessInvalid = errors.New("applications: invalid access check")
)
