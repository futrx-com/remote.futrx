package module

const (
	ScopeHost    ExecutionScope = "host"
	ScopeProject ExecutionScope = "project"
)

const (
	AuthManagedCode   AuthMode = "managed-code"
	AuthManagedDevice AuthMode = "managed-device"
	AuthManagedAPIKey AuthMode = "managed-api-key"
	AuthExternal      AuthMode = "external"
	AuthNone          AuthMode = "none"
)

const (
	SkillsNone          SkillStrategy = "none"
	SkillsSlashCommand  SkillStrategy = "slash-command"
	SkillsDollarMention SkillStrategy = "dollar-mention"
	SkillsInstructions  SkillStrategy = "instructions"
)

const (
	StreamingTokens StreamingPresentation = "tokens"
	StreamingBlocks StreamingPresentation = "blocks"
)
