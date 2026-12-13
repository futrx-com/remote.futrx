package mcp

const (
	// OwnerUser is a server a user added for all of their chats.
	OwnerUser OwnerKind = "user"
	// OwnerProject is a server added for every chat in a project.
	OwnerProject OwnerKind = "project"
)

// secretVariablePrefix starts the name of every variable an MCP secret
// arrives in.
const secretVariablePrefix = "REMOTE_MCP_"
