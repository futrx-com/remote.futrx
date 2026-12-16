package adapter

const (
	ScopeHost    Scope = "host"
	ScopeProject Scope = "project"
)

const (
	// AuthDeviceCode runs a login command that prints a URL and a code the
	// user enters on another device.
	AuthDeviceCode AuthKind = "device-code"
	// AuthPastedCode runs a login command that prints a URL; the user signs
	// in there and pastes the code it shows back into the command.
	AuthPastedCode AuthKind = "pasted-code"
	// AuthAPIKey asks for one or more values, such as a key and a region,
	// and passes each to every run in its own environment variable.
	AuthAPIKey AuthKind = "api-key"
	// AuthImported accepts one native login through the write-only account form.
	AuthImported AuthKind = "imported"
	// AuthExternal means the user signs in inside the CLI itself; the
	// platform cannot drive or observe the login.
	AuthExternal AuthKind = "external"
)

const (
	// SkillsNone means the CLI has no skills.
	SkillsNone SkillInvocation = "none"
	// SkillsSlashCommand invokes a skill as /name.
	SkillsSlashCommand SkillInvocation = "slash-command"
	// SkillsDollarMention invokes a skill as $name.
	SkillsDollarMention SkillInvocation = "dollar-mention"
	// SkillsInstructions lists the skills in the instructions for the agent
	// to read when it needs one.
	SkillsInstructions SkillInvocation = "instructions"
)

const (
	// SkillRootWorkspace is the project's workspace, the folder a project
	// chat's CLI runs in.
	SkillRootWorkspace SkillRoot = "workspace"
	// SkillRootCLIHome is the CLI's home, which Home.EnvVar moves.
	SkillRootCLIHome SkillRoot = "cli-home"
	// SkillRootUserHome is the user's home folder.
	SkillRootUserHome SkillRoot = "user-home"
)

// ProjectSkillsFolder is where a project's skills live, relative to its
// workspace: Remote's own skills and the project's, shared by every CLI.
const ProjectSkillsFolder = ".agents/skills"

// skillsFolderName is the name a CLI's workspace skills folder must have to
// be linked to ProjectSkillsFolder.
const skillsFolderName = "skills"

const (
	// StreamTokens reveals a reply token by token.
	StreamTokens StreamingStyle = "tokens"
	// StreamBlocks reveals a reply block by block.
	StreamBlocks StreamingStyle = "blocks"
)

const (
	// OptionBool is on or off.
	OptionBool OptionType = "bool"
	// OptionNumber is a number, within Min and Max when set.
	OptionNumber OptionType = "number"
	// OptionString is one line of text.
	OptionString OptionType = "string"
	// OptionText is free text over several lines, such as a prompt.
	OptionText OptionType = "text"
	// OptionChoice is one of the option's Choices.
	OptionChoice OptionType = "choice"
	// OptionList is a list of strings, such as tool names.
	OptionList OptionType = "list"
	// OptionSecret is a credential, such as a token. Its value stays in the
	// platform's secret store and reaches the CLI only in the option's
	// EnvVar.
	OptionSecret OptionType = "secret"
)

const (
	// PartText is plain text.
	PartText PartKind = "text"
	// PartImage is a picture, such as a screenshot.
	PartImage PartKind = "image"
	// PartAudio is a sound recording.
	PartAudio PartKind = "audio"
	// PartVideo is a video recording.
	PartVideo PartKind = "video"
	// PartFile is any other attached file, such as a PDF.
	PartFile PartKind = "file"
	// PartSkill asks the agent to use a named skill.
	PartSkill PartKind = "skill"
	// PartMention points the agent at a file, folder, or app by path.
	PartMention PartKind = "mention"
	// PartCommand runs one of the CLI's own commands, such as compacting
	// the conversation, in place of a prompt.
	PartCommand PartKind = "command"
)

const (
	// MCPStdio is an MCP server the CLI starts as a process and talks to
	// over stdin and stdout.
	MCPStdio MCPTransport = "stdio"
	// MCPHTTP is an MCP server the CLI reaches at a URL.
	MCPHTTP MCPTransport = "http"
)

const (
	// ExtensionPlugin is a plugin installed into the CLI, such as from a
	// marketplace.
	ExtensionPlugin ExtensionKind = "plugin"
	// ExtensionMCPServer is an MCP server the CLI keeps in its own
	// configuration, apart from the servers Remote gives each run.
	ExtensionMCPServer ExtensionKind = "mcp-server"
)

// Standard option IDs name controls that mean the same thing on every CLI,
// so one control in Remote works for each harness that declares it. A
// harness declares only the ones its CLI supports; anything else is a custom
// option named "<harness ID>.<name>". Compaction is not an option: its rules
// are the manifest's Compaction section.
const (
	// StandardSystemPrompt replaces the CLI's own system prompt (text).
	StandardSystemPrompt = "instructions.system_prompt"
	// StandardAppendSystemPrompt is added after the CLI's system prompt and
	// the project instructions (text).
	StandardAppendSystemPrompt = "instructions.append"
	// StandardMaxTurns caps the agent's turns in one run (number).
	StandardMaxTurns = "limits.max_turns"
	// StandardMaxBudgetUSD caps one run's spend, in US dollars (number).
	StandardMaxBudgetUSD = "limits.max_budget_usd"
	// StandardWebSearch lets the agent search the web (bool).
	StandardWebSearch = "tools.web_search"
	// StandardAllowedTools lists the only tools the agent may use (list).
	StandardAllowedTools = "tools.allowed"
	// StandardDeniedTools lists tools the agent may not use (list).
	StandardDeniedTools = "tools.denied"
)

const (
	EventContent              EventKind = "content"
	EventSessionIdentified    EventKind = "session.identified"
	EventTurnStarted          EventKind = "turn.started"
	EventTurnCompleted        EventKind = "turn.completed"
	EventInteractionRequested EventKind = "interaction.requested"
	EventInteractionResolved  EventKind = "interaction.resolved"
	EventJobStarted           EventKind = "job.started"
	EventJobFinished          EventKind = "job.finished"
	EventFailed               EventKind = "failed"
)

const (
	// OriginUser is a turn answering input the platform sent.
	OriginUser TurnOrigin = "user"
	// OriginAgent is a turn the CLI started by itself, usually because a
	// background job finished.
	OriginAgent TurnOrigin = "agent"
)

// The kinds of Interaction the chat presents.
const (
	// InteractionApproval asks to approve a command or a file change.
	InteractionApproval InteractionKind = "approval"
	// InteractionPermission asks for broader permissions.
	InteractionPermission InteractionKind = "permission"
	// InteractionUserInput asks the user questions.
	InteractionUserInput InteractionKind = "user_input"
	// InteractionElicitation is a tool server asking the user for input.
	InteractionElicitation InteractionKind = "elicitation"
	// InteractionProviderRequest is any other request.
	InteractionProviderRequest InteractionKind = "provider_request"
)

const (
	InputTurn      InputKind = "turn"
	InputSteer     InputKind = "steer"
	InputAnswer    InputKind = "answer"
	InputInterrupt InputKind = "interrupt"
)

const (
	// StateStarting is a process that has not started its first turn.
	StateStarting State = "starting"
	// StateTurn is a process with a turn in progress.
	StateTurn State = "turn"
	// StateBackground is a process with no turn in progress whose background
	// jobs are still running. One of them may start an agent turn.
	StateBackground State = "background"
	// StateIdle is a process with no turn and no background jobs.
	StateIdle State = "idle"
	// StateExited is a process that has exited.
	StateExited State = "exited"
)

const (
	ResultCompleted   Result = "completed"
	ResultInterrupted Result = "interrupted"
	ResultFailed      Result = "failed"
)

// maxArgumentBytes is the largest single exec argument Linux accepts
// (MAX_ARG_STRLEN, 128 KiB, less its terminating NUL).
const maxArgumentBytes = 128<<10 - 1

// homeEnvironment is the variable the platform always sets to the user's home
// folder; an adapter may not override it.
const homeEnvironment = "HOME"
