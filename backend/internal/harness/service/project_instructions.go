package service

// ProjectInstructions keeps Remote's installation-specific guidance separate
// from the rules owned by the project at /workspace/AGENTS.md.
type ProjectInstructions struct {
	Platform  string
	Workspace string
}

// Text renders both layers as one document: the platform guidance followed by
// the workspace rules under a "# /workspace/AGENTS.md" heading. When only one
// layer is set, it returns that layer alone.
func (i ProjectInstructions) Text() string {
	if i.Workspace == "" {
		return i.Platform
	}
	if i.Platform == "" {
		return i.Workspace
	}
	return i.Platform + "\n\n# /workspace/AGENTS.md\n\n" + i.Workspace
}
