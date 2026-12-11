package adapter

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// Manifest is the plain-data description of a harness CLI. The platform
// reads it to install the CLI, sign it in, isolate account homes, keep state
// across container restarts, set up skills and MCP servers, manage
// extensions, decide which features to offer, and show the options users can
// set.
type Manifest struct {
	// ID is stored in chats and settings; changing it is a data migration.
	ID     service.ProviderID
	Label  string
	Scopes []Scope
	// Default makes this the harness new chats start with. At most one
	// registered harness may set it.
	Default bool
	// UnlocksOnboarding counts a signed-in login of this harness toward
	// unlocking the app: until one such harness is signed in, everyone sees
	// only the screen to connect a provider. An external sign-in cannot
	// count, because the platform cannot see it.
	UnlocksOnboarding bool
	// Install is the CLI's binary, version pin, and install method.
	Install  provisioning.CLISpec
	Features Features
	Auth     Auth
	Home     Home
	// Input is what a message to the CLI may hold besides text: images,
	// files, skills, mentions, or the CLI's own commands.
	Input InputSupport
	// Skills is how the CLI finds and invokes skills.
	Skills Skills
	// MCP is which kinds of MCP server the CLI can load.
	MCP MCPSupport
	// Extensions is what the adapter can install and manage in the CLI's
	// home, such as plugins.
	Extensions ExtensionSupport
	// Options are the controls users can set over the CLI.
	Options OptionSet
	// Compaction is when the chat's context is compacted for this harness:
	// what the CLI allows, and the rules Remote and the CLI follow.
	Compaction Compaction
	// PersistentState lists folders, such as native sessions, that must
	// survive container replacement.
	PersistentState []provisioning.PersistentDirectory
}

// Scope names where a harness may run a chat: on the host or in a project
// container.
type Scope string

// Home is the folder the CLI keeps its state in. The platform sets EnvVar
// to the run's home, the default one or a saved account's isolated copy, so
// every credential and session path is relative to one folder; only a CLI
// that keeps files beside its default home (Beside) runs that home with
// EnvVar as the server has it.
type Home struct {
	// Dir is the default home relative to the user's home folder, such as
	// ".codex".
	Dir string
	// EnvVar moves the home, such as "CODEX_HOME". Saved accounts with a
	// file-based login need it.
	EnvVar string
	// Shared lists entries of the default home, relative to it, that the
	// platform links into every isolated account home, such as settings and
	// skills.
	Shared []string
	// Beside lists files the CLI keeps next to its default home, in the
	// folder that holds it, while EnvVar is unset, and inside the home once
	// EnvVar moves it, such as Claude's ".claude.json". Since setting
	// EnvVar would move them, the platform leaves it as the server has it
	// for the default home and sets it only for isolated account homes.
	// Credentials.Files may name them.
	Beside []string
}

// Skills is how the CLI finds and invokes skills.
type Skills struct {
	// Invocation is how a skill is invoked; empty means SkillsNone.
	Invocation SkillInvocation
	// WorkspaceDir is the CLI's folder in the project workspace, such as
	// ".claude", whose skills folder the platform links to the project's
	// shared skills.
	WorkspaceDir string
	// HomeDir is a skills folder relative to the CLI home, such as
	// "skills", that gets one link per shared skill.
	HomeDir string
	// LegacyRoots are absolute host folders scanned for skills users added
	// before skills were shared.
	LegacyRoots []string
}

// SkillInvocation names how the CLI invokes a skill, such as
// SkillsSlashCommand.
type SkillInvocation string

// Compaction is the harness's part in keeping a chat's context within its
// window. MaxMessageBytes and Auto are facts about the CLI; Rules are the
// harness's defaults, which users may change within what the CLI allows. The
// platform gives each run its rules (Run.Compaction), applies the handoff
// rules to every chat moving to the harness, and refuses a message larger
// than MaxMessageBytes; the adapter passes the auto rules to its CLI.
type Compaction struct {
	// MaxMessageBytes is the most one message to the CLI may hold; the CLI
	// cuts or refuses a larger one. 0 is no known limit.
	MaxMessageBytes int
	// Auto is what the CLI lets Remote set about its own compaction.
	Auto compaction.AutoSupport
	// Rules are the harness's compaction rules; the zero Rules mean
	// compaction.DefaultRules.
	Rules compaction.Rules
}

// providerIDPattern is the shape of a stable harness ID.
var providerIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// environmentNamePattern is the shape of an environment variable name.
var environmentNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Validate returns ErrInvalidManifest listing every rule m breaks, or nil.
func (m Manifest) Validate() error {
	var problems []string
	if !providerIDPattern.MatchString(string(m.ID)) {
		problems = append(problems, fmt.Sprintf("ID %q must match %s", m.ID, providerIDPattern))
	}
	if strings.TrimSpace(m.Label) == "" {
		problems = append(problems, "Label is required")
	}
	if len(m.Scopes) == 0 {
		problems = append(problems, "at least one scope is required")
	}
	for _, scope := range m.Scopes {
		if !scope.valid() {
			problems = append(problems, fmt.Sprintf("unknown scope %q", scope))
		}
	}
	if m.UnlocksOnboarding && !m.Auth.has(AuthDeviceCode, AuthPastedCode, AuthAPIKey) {
		problems = append(problems, "UnlocksOnboarding needs a sign-in method the platform manages, not only external ones")
	}
	problems = append(problems, installProblems(m.Install)...)
	problems = append(problems, m.Features.problems()...)
	problems = append(problems, m.Auth.problems()...)
	problems = append(problems, m.Home.problems(m.Auth)...)
	problems = append(problems, m.Input.problems()...)
	problems = append(problems, m.Skills.problems()...)
	problems = append(problems, m.MCP.problems()...)
	problems = append(problems, m.Extensions.problems()...)
	problems = append(problems, m.Options.problems(string(m.ID), m.platformEnvironment())...)
	problems = append(problems, m.Compaction.problems()...)
	for _, directory := range m.PersistentState {
		if err := directory.Validate(); err != nil {
			problems = append(problems, fmt.Sprintf("persistent state: %v", err))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrInvalidManifest, strings.Join(problems, "; "))
}

// reservedEnvironment returns the variables only the platform may set for
// every run: those of platformEnvironment, and the variables secret options
// arrive in.
func (m Manifest) reservedEnvironment() map[string]bool {
	reserved := m.platformEnvironment()
	for _, name := range m.Options.secretEnvironment() {
		reserved[name] = true
	}
	return reserved
}

// platformEnvironment returns the variables the platform sets or removes for
// the login: HOME, the home variable, and every sign-in method's key,
// fixed, stripped, and login variables.
func (m Manifest) platformEnvironment() map[string]bool {
	reserved := map[string]bool{homeEnvironment: true}
	for _, name := range append([]string{m.Home.EnvVar}, m.Auth.environment()...) {
		if name != "" {
			reserved[name] = true
		}
	}
	return reserved
}

// installProblems returns what spec breaks of the rules the platform applies
// when it registers a CLI: a plain binary name, a pinned semantic version,
// positive install and wait timeouts, version arguments when the version is
// checked or reported, and an install method with its package or script.
func installProblems(spec provisioning.CLISpec) []string {
	var problems []string
	if spec.Binary == "" || strings.ContainsAny(spec.Binary, " \t/") {
		problems = append(problems, fmt.Sprintf("Install.Binary %q must be a plain command name", spec.Binary))
	}
	if !provisioning.ValidCLIVersion(spec.Version) {
		problems = append(problems, fmt.Sprintf("Install.Version %q must pin the CLI version as a semantic version", spec.Version))
	}
	if spec.InstallTimeout <= 0 || spec.WaitTimeout <= 0 {
		problems = append(problems, "Install.InstallTimeout and Install.WaitTimeout must be positive")
	}
	if (spec.CheckVersion || spec.ReportVersion) && len(spec.VersionArgs) == 0 {
		problems = append(problems, "Install.VersionArgs are needed to check or report the version")
	}
	switch spec.InstallMode {
	case provisioning.InstallWithNPM, provisioning.InstallWithImageRepair:
		if strings.TrimSpace(spec.PackageName) == "" {
			problems = append(problems, "Install.PackageName is needed to install with npm")
		}
	case provisioning.InstallWithScript:
		if strings.TrimSpace(spec.InstallScript) == "" {
			problems = append(problems, "Install.InstallScript is needed to install with a script")
		}
	default:
		problems = append(problems, fmt.Sprintf("unknown Install.InstallMode %q", spec.InstallMode))
	}
	return problems
}

// problems returns what c breaks: a negative message limit, an invalid
// threshold range, and rules the CLI cannot follow.
func (c Compaction) problems() []string {
	var problems []string
	if c.MaxMessageBytes < 0 {
		problems = append(problems, fmt.Sprintf("Compaction.MaxMessageBytes %d must not be negative", c.MaxMessageBytes))
	}
	for _, problem := range append(c.Auto.Problems(), c.Rules.OrDefault().Problems(c.Auto)...) {
		problems = append(problems, "Compaction."+problem)
	}
	return problems
}

// valid reports whether s is ScopeHost or ScopeProject.
func (s Scope) valid() bool {
	return s == ScopeHost || s == ScopeProject
}

// problems returns what h breaks: Dir must be a relative path, EnvVar a
// variable name, Shared entries relative paths, Beside entries plain file
// names, and an isolated home or files beside the home need EnvVar to move
// them.
func (h Home) problems(auth Auth) []string {
	var problems []string
	if !relativePath(h.Dir) {
		problems = append(problems, fmt.Sprintf("Home.Dir %q must be a path relative to the user's home", h.Dir))
	}
	if h.EnvVar != "" && !environmentNamePattern.MatchString(h.EnvVar) {
		problems = append(problems, fmt.Sprintf("Home.EnvVar %q is not a variable name", h.EnvVar))
	}
	for _, entry := range h.Shared {
		if !relativePath(entry) {
			problems = append(problems, fmt.Sprintf("Home.Shared entry %q must be relative to the home", entry))
		}
	}
	if h.EnvVar == "" && len(h.Shared) > 0 {
		problems = append(problems, "Home.Shared needs Home.EnvVar to isolate account homes")
	}
	for _, file := range h.Beside {
		if !relativePath(file) || strings.Contains(file, "/") {
			problems = append(problems, fmt.Sprintf("Home.Beside entry %q must be a plain file name", file))
		}
	}
	if h.EnvVar == "" && len(h.Beside) > 0 {
		problems = append(problems, "Home.Beside needs Home.EnvVar, which moves those files into the home")
	}
	for _, method := range auth.Methods {
		if h.EnvVar == "" && method.SavedAccounts && method.fileBased() {
			problems = append(problems, fmt.Sprintf("sign-in method %q: saved accounts with a file-based login need Home.EnvVar", method.ID))
		}
	}
	return problems
}

// problems returns what s breaks: an unknown invocation, skill folders for
// a CLI without skills (empty or SkillsNone), folders that are not relative paths, and legacy
// roots that are not absolute.
func (s Skills) problems() []string {
	var problems []string
	switch s.Invocation {
	case "", SkillsNone:
		if s.WorkspaceDir != "" || s.HomeDir != "" || len(s.LegacyRoots) > 0 {
			problems = append(problems, "Skills folders need a skill invocation other than none")
		}
	case SkillsSlashCommand, SkillsDollarMention, SkillsInstructions:
	default:
		problems = append(problems, fmt.Sprintf("unknown Skills.Invocation %q", s.Invocation))
	}
	if s.WorkspaceDir != "" && !relativePath(s.WorkspaceDir) {
		problems = append(problems, fmt.Sprintf("Skills.WorkspaceDir %q must be relative to the workspace", s.WorkspaceDir))
	}
	if s.HomeDir != "" && !relativePath(s.HomeDir) {
		problems = append(problems, fmt.Sprintf("Skills.HomeDir %q must be relative to the CLI home", s.HomeDir))
	}
	for _, root := range s.LegacyRoots {
		if !path.IsAbs(root) || path.Clean(root) != root {
			problems = append(problems, fmt.Sprintf("Skills.LegacyRoots entry %q must be a clean absolute path", root))
		}
	}
	return problems
}

// relativePath reports whether value is a clean path inside its root: not
// empty, not absolute, and not climbing out with "..".
func relativePath(value string) bool {
	return value != "" && value != "." && !path.IsAbs(value) && path.Clean(value) == value &&
		value != ".." && !strings.HasPrefix(value, "../")
}
