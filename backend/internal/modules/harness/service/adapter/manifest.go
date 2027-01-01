package adapter

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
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
	// Pairing is set when the harness runs another harness's CLI against a
	// third-party vendor's models, such as Claude Code with MiniMax's.
	Pairing *Pairing
	// LimitResetGuide is set when the vendor gives plans usage-limit resets
	// that users decide when to use.
	LimitResetGuide *LimitResetGuide
}

// Pairing names the CLI family and the model vendor of a harness that runs
// one CLI against a third-party vendor's models. Clients group such
// harnesses by family and list each one once it has a key.
type Pairing struct {
	// Family identifies the CLI family, such as "withclaude".
	Family string
	// FamilyLabel names the CLI, such as "Claude Code".
	FamilyLabel string
	// Vendor names the model vendor, such as "MiniMax".
	Vendor string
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
	// ProjectScoped permits concurrent sessions in one saved account home per
	// project and assignment. Session IDs select the individual transcripts.
	ProjectScoped bool
	// Dir is the default home relative to the user's home folder, such as
	// ".codex".
	Dir string
	// EnvVar moves the home, such as "CODEX_HOME". Saved accounts with a
	// file-based login need it, or ViaHOME.
	EnvVar string
	// ViaHOME says the CLI has no variable of its own that moves its home
	// and finds it only as Dir inside HOME, as agy does. An isolated account
	// home is then Dir inside a user home of its own: the platform runs the
	// CLI with HOME set to that folder and links every other entry of the
	// real user home into it, so the CLI and the tools it runs still find
	// the user's settings, such as .gitconfig. It excludes EnvVar and
	// Beside.
	ViaHOME bool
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

// Skills is how the CLI finds and invokes skills, as its documentation
// describes. A project's skills are Remote's, in the workspace's
// ProjectSkillsFolder: when the CLI does not read that folder, the platform
// links the CLI's first workspace folder to it. A skill the user selects
// reaches the adapter as a PartSkill (Message.Skills), which the adapter
// writes into the message the way its CLI invokes skills.
type Skills struct {
	// Invocation is how the CLI invokes a skill; empty means SkillsNone.
	Invocation SkillInvocation
	// Folders are where the CLI reads skills, in its own order.
	Folders []SkillFolder
}

// SkillFolder is one folder the CLI reads skills from.
type SkillFolder struct {
	// Root is what Path is relative to.
	Root SkillRoot
	// Path is the folder, such as ".claude/skills".
	Path string
	// Portable marks a folder outside the workspace whose skills the CLI
	// brings wherever it runs with the same login, such as Claude's account
	// skills, so project chats offer them too.
	Portable bool
}

// SkillRoot names what a SkillFolder is relative to, such as
// SkillRootWorkspace.
type SkillRoot string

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
	// Tokenizer names the official tokenizer of the CLI's models, which
	// Remote ships and a handoff counts tokens with. Empty when the model
	// maker publishes none, and handoffs to the harness are estimated at
	// Rules.Handoff.BytesPerToken.
	Tokenizer compaction.Tokenizer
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
	problems = append(problems, m.Skills.problems(m.Input)...)
	problems = append(problems, m.MCP.problems()...)
	problems = append(problems, m.Extensions.problems()...)
	problems = append(problems, m.Options.problems(string(m.ID), m.platformEnvironment())...)
	problems = append(problems, m.Compaction.problems()...)
	problems = append(problems, m.Pairing.problems(m.Auth)...)
	problems = append(problems, m.LimitResetGuide.problems(m.Features)...)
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

// problems returns what a pairing breaks: it needs its family, the
// family's label, and the vendor, and a key to sign in with, since clients
// list a paired harness once it has one. A nil pairing has none.
func (p *Pairing) problems(auth Auth) []string {
	if p == nil {
		return nil
	}
	var problems []string
	if strings.TrimSpace(p.Family) == "" || strings.TrimSpace(p.FamilyLabel) == "" || strings.TrimSpace(p.Vendor) == "" {
		problems = append(problems, "Pairing needs its Family, FamilyLabel, and Vendor")
	}
	if len(auth.Methods) == 0 || auth.Methods[0].Kind != AuthAPIKey {
		problems = append(problems, "a paired harness signs in with a key first")
	}
	return problems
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
	if c.Tokenizer != "" && !c.Tokenizer.Known() {
		problems = append(problems, fmt.Sprintf("Compaction.Tokenizer %q is not one Remote ships", c.Tokenizer))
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

// Isolates reports whether the platform can run the CLI in a home other
// than its default one: EnvVar moves the home, or ViaHOME moves the user
// home holding it.
func (h Home) Isolates() bool {
	return h.EnvVar != "" || h.ViaHOME
}

// problems returns what h breaks: Dir must be a relative path, EnvVar a
// variable name that ViaHOME excludes, Shared entries relative paths,
// Beside entries plain file names, isolated homes need EnvVar or ViaHOME to
// move them, and files beside the home need EnvVar.
func (h Home) problems(auth Auth) []string {
	var problems []string
	if !relativePath(h.Dir) {
		problems = append(problems, fmt.Sprintf("Home.Dir %q must be a path relative to the user's home", h.Dir))
	}
	if h.EnvVar != "" && !environmentNamePattern.MatchString(h.EnvVar) {
		problems = append(problems, fmt.Sprintf("Home.EnvVar %q is not a variable name", h.EnvVar))
	}
	if h.ViaHOME && (h.EnvVar != "" || len(h.Beside) > 0) {
		problems = append(problems, "Home.ViaHOME excludes Home.EnvVar and Home.Beside")
	}
	for _, entry := range h.Shared {
		if !relativePath(entry) {
			problems = append(problems, fmt.Sprintf("Home.Shared entry %q must be relative to the home", entry))
		}
	}
	if !h.Isolates() && len(h.Shared) > 0 {
		problems = append(problems, "Home.Shared needs Home.EnvVar or Home.ViaHOME to isolate account homes")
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
		if !h.Isolates() && method.SavedAccounts && method.fileBased() {
			problems = append(problems, fmt.Sprintf("sign-in method %q: saved accounts with a file-based login need Home.EnvVar or Home.ViaHOME", method.ID))
		}
	}
	return problems
}

// problems returns what s breaks under input: an unknown invocation;
// folders, or PartSkill input, for a CLI without skills (empty or
// SkillsNone); and for a CLI with skills, no PartSkill input, no workspace
// folder, a folder with an unknown root or a path that is not relative, a
// portable workspace folder, or, when no workspace folder is
// ProjectSkillsFolder, a first workspace folder that cannot be linked to it
// because it is not named "skills".
func (s Skills) problems(input InputSupport) []string {
	var problems []string
	takesSkills := slices.Contains(input.Parts, PartSkill)
	switch s.Invocation {
	case "", SkillsNone:
		if len(s.Folders) > 0 || takesSkills {
			problems = append(problems, "Skills folders and PartSkill input need a skill invocation other than none")
		}
		return problems
	case SkillsSlashCommand, SkillsDollarMention, SkillsInstructions:
	default:
		problems = append(problems, fmt.Sprintf("unknown Skills.Invocation %q", s.Invocation))
	}
	if !takesSkills {
		problems = append(problems, "a CLI with skills takes PartSkill input")
	}
	var workspace []string
	for _, folder := range s.Folders {
		switch folder.Root {
		case SkillRootWorkspace:
			workspace = append(workspace, folder.Path)
			if folder.Portable {
				problems = append(problems, fmt.Sprintf("Skills folder %q: a workspace folder is not portable", folder.Path))
			}
		case SkillRootCLIHome, SkillRootUserHome:
		default:
			problems = append(problems, fmt.Sprintf("Skills folder %q has unknown root %q", folder.Path, folder.Root))
		}
		if !relativePath(folder.Path) {
			problems = append(problems, fmt.Sprintf("Skills folder %q must be relative to its root", folder.Path))
		}
	}
	switch {
	case len(workspace) == 0:
		problems = append(problems, "Skills.Folders needs a workspace folder, for the project's skills")
	case !slices.Contains(workspace, ProjectSkillsFolder) && path.Base(workspace[0]) != skillsFolderName:
		problems = append(problems, fmt.Sprintf("Skills folder %q must be named %q to be linked to %s", workspace[0], skillsFolderName, ProjectSkillsFolder))
	}
	return problems
}

// LinkedWorkspaceDir returns the folder, relative to the workspace, whose
// skills folder the platform links to ProjectSkillsFolder, such as
// ".claude", or "" when the CLI reads ProjectSkillsFolder itself or has no
// skills.
func (s Skills) LinkedWorkspaceDir() string {
	var first string
	for _, folder := range s.Folders {
		if folder.Root != SkillRootWorkspace {
			continue
		}
		if folder.Path == ProjectSkillsFolder {
			return ""
		}
		if first == "" {
			first = folder.Path
		}
	}
	if first == "" {
		return ""
	}
	return path.Dir(first)
}

// relativePath reports whether value is a clean path inside its root: not
// empty, not absolute, and not climbing out with "..".
func relativePath(value string) bool {
	return value != "" && value != "." && !path.IsAbs(value) && path.Clean(value) == value &&
		value != ".." && !strings.HasPrefix(value, "../")
}
