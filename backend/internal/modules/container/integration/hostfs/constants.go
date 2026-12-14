package hostfs

const (
	// workspaceInstructionsFile is the project rules file seeded into every
	// new workspace.
	workspaceInstructionsFile = "AGENTS.md"
	// privateDirMode limits an agent's state directory to its owner.
	privateDirMode = 0o700
	// migrationStagePattern names the staging directory a migration pulls
	// container state into.
	migrationStagePattern = ".migration-"
)
