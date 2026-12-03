package harness

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

// ProjectWorkspacePath is the stable mount point for a project's workspace
// inside its execution container. Host-side project paths must never be sent
// to an in-container harness process.
const ProjectWorkspacePath = "/workspace"

// ProjectID is the provider-facing identity of a Remote project. It is kept
// independent from the project service's storage and transport models so harness
// modules depend only on this narrow execution port.
type ProjectID string

type ProjectStatus string

const ProjectStatusRunning ProjectStatus = "running"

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
	EnableBrowser  bool
	// Credentials overrides the provider profile's canonical credential
	// locations for this run. Account-aware providers use it to seed a private
	// per-chat home instead of changing one shared container login.
	Credentials *provisioning.CredentialSpec
}

// PreparedProject is the stable container target and environment policy
// returned to a provider after shared workspace preparation succeeds.
type PreparedProject struct {
	ID            ProjectID
	ContainerName string
	Secrets       []ProjectSecret
}

// InstructionSource is implemented by preparers that hold the shared Remote
// guidance for agents in project containers.
type InstructionSource interface {
	Instructions() string
}

// ProjectInstructions returns the shared guidance a provider passes as system
// instructions for a project run, or "" for host runs and preparers without it.
func ProjectInstructions(preparer ProjectPreparer, projectID, slug string) string {
	if projectID == "" || preparer == nil {
		return ""
	}
	source, ok := preparer.(InstructionSource)
	if !ok {
		return ""
	}
	instructions := source.Instructions()
	if instructions == "" || slug == "" {
		return instructions
	}
	return instructions + "\nProject slug: " + slug
}

// ProjectPreparer owns the shared project lifecycle and provisioning workflow.
// Providers retain responsibility for their CLI arguments and wire protocol.
type ProjectPreparer interface {
	Prepare(context.Context, ProjectPreparationRequest, func(Event)) (PreparedProject, error)
}
