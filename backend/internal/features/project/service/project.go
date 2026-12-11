package service

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

// ID is the stable key for project metadata and related records.
type ID string

// Status is the control plane's recorded project state.
type Status string

// ContainerState is the runtime's observed container state.
type ContainerState string

// Meta is the persisted project record returned by the management API.
type Meta struct {
	// CreatedRelease is the migration baseline. Older and development projects have none.
	CreatedRelease string           `json:"createdRelease,omitempty"`
	ID             ID               `json:"id"`
	Name           string           `json:"name"`
	Slug           string           `json:"slug"`
	Cwd            string           `json:"cwd"`
	ContainerName  string           `json:"containerName"`
	Status         Status           `json:"status"`
	ResourceLimits *ContainerLimits `json:"resourceLimits,omitempty"`
	Order          int64            `json:"order,omitempty"`
	ErrorMsg       string           `json:"errorMsg,omitempty"`
	SetupFailed    bool             `json:"setupFailed,omitempty"`
	SetupRepair    *SetupRepair     `json:"setupRepair,omitempty"`
	CreatedAt      int64            `json:"createdAt"`
	UpdatedAt      int64            `json:"updatedAt"`
}

// SetupRepair is durable so a restart cannot launch the same automatic repair
// again. The chat retains the complete repair transcript.
type SetupRepair struct {
	ChatID  string `json:"chatId,omitempty"`
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
}

// CreateInput names a new project.
type CreateInput struct {
	Name string `json:"name"`
}

// UpdateInput carries optional changes to project metadata.
type UpdateInput struct {
	Name *string `json:"name,omitempty"`
}

// NeedsSetupRepair recognizes both current and legacy setup failures.
func (m Meta) NeedsSetupRepair() bool {
	// Releases before this field persisted the typed error as text only.
	return m.Status == project.StatusError && (m.SetupFailed || strings.HasPrefix(m.ErrorMsg, project.ErrSetupFailed.Error()+":"))
}

// ValidID checks the length and hexadecimal alphabet of a project identifier.
func ValidID(id ID) bool {
	if len(id) < 4 || len(id) > 32 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
