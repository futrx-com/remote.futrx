package service

// ContainerState is the runtime's observed container state.
type ContainerState string

// CreateInput names a new project.
type CreateInput struct {
	Name string `json:"name"`
}

// UpdateInput carries optional changes to project metadata.
type UpdateInput struct {
	Name *string `json:"name,omitempty"`
}
