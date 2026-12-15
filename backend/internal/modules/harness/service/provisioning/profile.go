package provisioning

import (
	"errors"
	"path"
	"strings"
	"time"
)

// InstallMode selects how a CLI is installed: InstallWithNPM installs its npm
// package, InstallWithImageRepair reruns the base-image recipe in containers
// (npm on the host), and InstallWithScript runs the spec's InstallScript.
type InstallMode string

// CLISpec is the provider-owned description of a CLI installed on the host
// and/or in project containers. Each execution-environment integration owns
// how the shared policy is applied.
type CLISpec struct {
	Name       string
	ImageLabel string
	Binary     string
	// VersionArgs are passed to Binary when reporting or checking its
	// installed version. Output must contain a parseable semver; each execution
	// environment owns whether readiness requires the exact pin or a compatible
	// version at least as new as that pin.
	VersionArgs        []string
	PackageName        string
	Version            string
	ReportVersion      bool
	CheckVersion       bool
	VerifyAfterInstall bool
	InstallMode        InstallMode
	// InstallScript is the bash program used by InstallWithScript. It must be
	// self-contained, idempotent, and pinned to Version.
	InstallScript  string
	InstallTimeout time.Duration
	WaitTimeout    time.Duration
}

// CredentialFile maps one credential file between the host and the project
// container. Mode is the container file mode (600 when empty). PushRequired
// fails the push when the host file is missing, and PullRequired fails the
// sync back when the container file is missing; otherwise it is skipped.
type CredentialFile struct {
	HostPath      string
	ContainerPath string
	Mode          string
	PushRequired  bool
	PullRequired  bool
	// HostAuthoritative forces the selected host credential into a container
	// before each run even when the container copy has a newer timestamp.
	HostAuthoritative bool
}

// CredentialDirectory describes a dynamic directory of credential files.
// It supports providers that rotate an unknown set of files rather than one
// fixed credential document.
type CredentialDirectory struct {
	// ReplaceFiles mirrors a runner-owned private login folder on each turn.
	// Never use this for a user-managed or default CLI home.
	ReplaceFiles             bool
	HostPath                 string
	ContainerPath            string
	ContainerDirs            []string
	AllowContainerOnly       bool
	MissingErrorFormat       string
	SyncOnlyWhenHostHasFiles bool
	SyncUnavailableIsNoop    bool
}

// CredentialSpec is provider policy for credential placement. The container
// integration performs the file transfer without knowing which provider owns
// the paths.
type CredentialSpec struct {
	Name         string
	HostDir      string
	ContainerDir string
	Files        []CredentialFile
	Directory    *CredentialDirectory
	SeedOnLaunch bool
}

// WorkspaceSkills tells workspace provisioning where a provider looks for
// skills. WorkspaceHome is the provider's config directory in the workspace,
// whose skills folder is linked to the shared /workspace/.agents/skills.
// HomeSkillsDir, when set, is a skills directory in the container home that
// gets one link per shared skill.
type WorkspaceSkills struct {
	WorkspaceHome string
	HomeSkillsDir string
}

// RuntimeAsset is a non-secret file published for the selected provider before
// each project run. It is distinct from a browser MCP template because runtime
// assets default to a provider-private directory.
type RuntimeAsset struct {
	Content       []byte
	Path          string
	HashPath      string
	Mode          string
	Directory     string
	DirectoryMode string
}

// PersistentDirectory declares provider state that must survive project
// container replacement. HostDirectory is a single directory name below the
// project's private harness-home root; ContainerPath is the absolute location
// used by the provider CLI. Device must be a stable LXD disk-device name.
type PersistentDirectory struct {
	Device        string
	HostDirectory string
	ContainerPath string
}

// Profile is the provisioning policy supplied by one harness. CLI policy may be
// consumed for host and project execution; credential, mount, instruction,
// and skill policy applies to project containers. No LXC, process,
// or filesystem operation lives here.
type Profile struct {
	ID              string
	CLI             CLISpec
	Credentials     CredentialSpec
	PersistentState []PersistentDirectory
	WorkspaceSkills *WorkspaceSkills
	RuntimeAssets   []RuntimeAsset
}

// NPMPackage returns the npm install spec for the CLI: "name@version", or the
// bare PackageName when no Version is pinned.
func (s CLISpec) NPMPackage() string {
	if s.Version == "" {
		return s.PackageName
	}
	return s.PackageName + "@" + s.Version
}

// Clone returns a deep copy of the spec whose slices and Directory can be
// changed without affecting s.
func (s CredentialSpec) Clone() CredentialSpec {
	s.Files = append([]CredentialFile(nil), s.Files...)
	if s.Directory != nil {
		directory := *s.Directory
		directory.ContainerDirs = append([]string(nil), directory.ContainerDirs...)
		s.Directory = &directory
	}
	return s
}

// Empty reports whether the spec declares nothing to place: no files and no
// credential directory.
func (s CredentialSpec) Empty() bool {
	return len(s.Files) == 0 && s.Directory == nil
}

// Resolved returns the complete publication model used by the container
// adapter. Defaults live with the model so every runtime-asset consumer gives
// an omitted field the same meaning.
func (a RuntimeAsset) Resolved() RuntimeAsset {
	if a.Directory == "" {
		a.Directory = path.Dir(a.Path)
	}
	if a.Mode == "" {
		a.Mode = DefaultRuntimeAssetFileMode
	}
	if a.DirectoryMode == "" {
		a.DirectoryMode = DefaultRuntimeAssetDirectoryMode
	}
	return a
}

// Validate rejects runtime asset targets that could escape provider-owned
// durable homes or the project workspace. Hash markers share the declared
// directory so publication never depends on an unprepared parent path.
func (a RuntimeAsset) Validate() error {
	a = a.Resolved()
	if !validRuntimeAssetPath(a.Path) {
		return errors.New("template path must be a clean path below /root or /workspace")
	}
	if !validRuntimeAssetPath(a.HashPath) || a.HashPath == a.Path {
		return errors.New("template hash path must be a distinct clean path below /root or /workspace")
	}
	if !validRuntimeAssetPath(a.Directory) {
		return errors.New("template directory must be a clean path below /root or /workspace")
	}
	if !pathWithin(a.Directory, a.Path) || !pathWithin(a.Directory, a.HashPath) {
		return errors.New("template and hash paths must be inside the template directory")
	}
	if !validRuntimeAssetMode(a.Mode) {
		return errors.New("invalid template file mode")
	}
	if !validRuntimeAssetMode(a.DirectoryMode) {
		return errors.New("invalid template directory mode")
	}
	return nil
}

// validRuntimeAssetPath reports whether value is a clean absolute path without
// NUL bytes that lies strictly below /root or /workspace.
func validRuntimeAssetPath(value string) bool {
	if !path.IsAbs(value) || path.Clean(value) != value || strings.ContainsRune(value, '\x00') {
		return false
	}
	return pathWithin("/root", value) || pathWithin("/workspace", value)
}

// pathWithin reports whether target is strictly below root, not root itself.
// Both paths are expected to be clean.
func pathWithin(root, target string) bool {
	return target != root && strings.HasPrefix(target, root+"/")
}

// validRuntimeAssetMode reports whether mode is a 3- or 4-digit octal
// permission string such as "644" or "0755".
func validRuntimeAssetMode(mode string) bool {
	if len(mode) != 3 && len(mode) != 4 {
		return false
	}
	for _, character := range mode {
		if character < '0' || character > '7' {
			return false
		}
	}
	return true
}

// Validate rejects a declaration whose Device or HostDirectory is not a valid
// lowercase name, whose Device is the reserved "workspace", or whose
// ContainerPath is not a clean absolute path strictly below /root.
func (d PersistentDirectory) Validate() error {
	if !validPersistentName(d.Device) || d.Device == "workspace" {
		return errors.New("invalid or reserved device name")
	}
	if !validPersistentName(d.HostDirectory) {
		return errors.New("invalid host directory name")
	}
	if !path.IsAbs(d.ContainerPath) || path.Clean(d.ContainerPath) != d.ContainerPath ||
		d.ContainerPath == "/root" || !strings.HasPrefix(d.ContainerPath, "/root/") {
		return errors.New("container path must be a clean path below /root")
	}
	return nil
}

// validPersistentName reports whether value is a usable device or directory
// name: it starts with a-z and contains only a-z, 0-9, and '-'.
func validPersistentName(value string) bool {
	if value == "" || value != strings.TrimSpace(value) || value[0] < 'a' || value[0] > 'z' {
		return false
	}
	for index := 1; index < len(value); index++ {
		char := value[index]
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-' {
			continue
		}
		return false
	}
	return true
}

// Clone returns a deep copy of the profile, including CLI version arguments,
// credentials, persistent state, workspace skills, and runtime asset
// contents, so the copy can be changed without affecting p.
func (p Profile) Clone() Profile {
	p.CLI.VersionArgs = append([]string(nil), p.CLI.VersionArgs...)
	p.Credentials = p.Credentials.Clone()
	p.PersistentState = append([]PersistentDirectory(nil), p.PersistentState...)
	if p.WorkspaceSkills != nil {
		skills := *p.WorkspaceSkills
		p.WorkspaceSkills = &skills
	}
	p.RuntimeAssets = cloneRuntimeAssets(p.RuntimeAssets)
	return p
}

// cloneRuntimeAssets returns a copy of assets with each asset's Content bytes
// copied too.
func cloneRuntimeAssets(assets []RuntimeAsset) []RuntimeAsset {
	cloned := append([]RuntimeAsset(nil), assets...)
	for i := range cloned {
		cloned[i].Content = append([]byte(nil), cloned[i].Content...)
	}
	return cloned
}
