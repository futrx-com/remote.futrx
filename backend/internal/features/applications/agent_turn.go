package applications

import api "github.com/futrx-com/remote.futrx.com/pkg/applications"

// AgentTurnRecord is the generic execution receipt. Application workflow state
// stays in its own DataDir; core stores only accepted input and execution results.
type AgentTurnRecord struct {
	Request api.AgentTurnRequest `json:"request"`
	Turn    api.AgentTurn        `json:"turn"`
}
