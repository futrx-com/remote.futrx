package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// ProjectID is the provider-facing identity of a Remote project. It is kept
// independent from the project service's storage and transport models so harness
// modules depend only on this narrow execution port.
type ProjectID string

// ProjectStatus is a project's container lifecycle state as reported by the
// project service, such as ProjectStatusRunning.
type ProjectStatus string

// Project contains only the project state a harness needs to prepare and run a
// CLI inside its workspace container.
type Project struct {
	ID            ProjectID
	ContainerName string
	Status        ProjectStatus
}

// ProjectSecret is an environment variable made available to a harness run.
type ProjectSecret struct {
	Key   string
	Value string
	// Protected means that Value is only a placeholder, or an address to use
	// it at. A CLI that signs in with this variable must not find it.
	Protected bool
}

// ProjectResolver is the complete project surface available to shared harness
// execution services. Service-layer project models are translated at the
// composition boundary and never leak into provider packages.
type ProjectResolver interface {
	Get(context.Context, ProjectID) (Project, error)
	Start(context.Context, ProjectID) (Project, error)
	ListSecrets(context.Context, ProjectID) ([]ProjectSecret, error)
}

// ProjectPreparationRequest contains only the provider-neutral run state used
// to reconcile and prepare a project workspace.
type ProjectPreparationRequest struct {
	ProjectID      ProjectID
	ConversationID string
	// Credentials overrides the provider profile's canonical credential
	// locations for this run. Account-aware providers use it to seed a private
	// per-chat home instead of changing one shared container login.
	Credentials *provisioning.CredentialSpec
	// InstructionAsset is a provider-native file containing Remote platform guidance.
	InstructionAsset *provisioning.RuntimeAsset
}

// PreparedProject is the stable container target and environment policy
// returned to a provider after shared workspace preparation succeeds.
type PreparedProject struct {
	ID            ProjectID
	ContainerName string
	Secrets       []ProjectSecret
}

// ProjectPreparer owns the shared project lifecycle and provisioning workflow.
// Providers retain responsibility for their CLI arguments and wire protocol.
type ProjectPreparer interface {
	Prepare(context.Context, ProjectPreparationRequest, func(Event)) (PreparedProject, error)
}
