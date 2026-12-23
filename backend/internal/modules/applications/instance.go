package applications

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
	// ContainerBuildVersion identifies the container commands installed with
	// this copy. A changed command digest can require reprovisioning even if
	// the manifest version stays the same.
	ContainerBuildVersion string `json:"containerBuildVersion,omitempty"`
	// RecoveryPending marks a failed repair of an installed copy. First
	// installations that never succeeded require an explicit retry.
	RecoveryPending bool `json:"recoveryPending,omitempty"`
	// ManagedSkills keeps the project eligible for cleanup even when the
	// next release drops its last skill.
	ManagedSkills bool   `json:"managedSkills,omitempty"`
	Name          string `json:"name"`
	Scope         Scope  `json:"scope"`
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

// InstanceStatus is the coarse lifecycle state of an installed app.
type InstanceStatus string
