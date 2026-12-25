package project

import "errors"

var (
	ErrReservedNameSeparator = errors.New("project name must not contain consecutive hyphens (--)")
	ErrNameRequired          = errors.New("name is required")
	ErrNameAlreadyExists     = errors.New("project name already exists")
	ErrInvalidID             = errors.New("invalid project id")
	ErrNotFound              = errors.New("project not found")
	ErrInvalidSecretKey      = errors.New("invalid secret key (must match [A-Za-z_][A-Za-z0-9_]*)")
	ErrInvalidLimits         = errors.New("invalid container resource limits")
	ErrSecretsUnavailable    = errors.New("secrets store is not configured")
	// ErrSecretProtected keeps a plain secret from putting a value agents can
	// read next to the protected secret of the same name.
	ErrSecretProtected = errors.New("a protected secret already uses this name; change it under Protected secrets")
	// ErrSharesUnavailable answers the shares route when the server runs
	// without public preview links.
	ErrSharesUnavailable = errors.New("share link store is not configured")
	// ErrSetupFailed identifies a project script failure after container preparation.
	// Runtime, persistence, and environment-loading failures must not use it.
	ErrSetupFailed = errors.New("project setup failed")
	// ErrInsufficientStorage means the host cannot hold another project
	// container. Callers wrap it with the numbers that explain why.
	ErrInsufficientStorage = errors.New("not enough disk space")
)

var ErrProjectBusy = errors.New("project has an active agent process")

var (
	ErrNotMember          = errors.New("not a member of this project")
	ErrAdminOnly          = errors.New("admin only")
	ErrUnregisteredMember = errors.New("user not registered - add them in the users panel first")
	ErrLastMember         = errors.New("cannot remove the last member - ask an admin")
)
