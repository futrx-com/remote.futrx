package provisioning

const defaultSkillsAssetRoot = "assets/skills"

const publicHostnamePlaceholder = "{{PUBLIC_HOSTNAME}}"

const (
	InstallWithNPM         InstallMode = "npm"
	InstallWithImageRepair InstallMode = "image-repair"
	// InstallWithScript runs the spec's InstallScript in the target execution
	// environment. It supports CLIs that ship as standalone binaries rather
	// than npm packages.
	InstallWithScript InstallMode = "script"
)

const (
	// DefaultRuntimeAssetFileMode and DefaultRuntimeAssetDirectoryMode are the
	// modes a runtime asset gets when its spec names none.
	DefaultRuntimeAssetFileMode      = "644"
	DefaultRuntimeAssetDirectoryMode = "700"
)
