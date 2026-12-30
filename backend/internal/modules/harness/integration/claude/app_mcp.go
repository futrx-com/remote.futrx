package claude

import (
	"encoding/json"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// appMCP serves a single SDK MCP server over Claude's own control channel.
// No user-supplied server address, command or executable is involved.
type appMCP struct {
	tools   []api.AgentTool
	pending map[string]json.RawMessage
	prompt  string
}

// initialize registers the in-process server before sending the prompt.
func (m *appMCP) initialize() adapter.Output {
	return controlLine(map[string]any{"type": "control_request", "request_id": "init", "request": map[string]any{"subtype": "initialize", "sdkMcpServers": []string{"app"}}})
}

// control handles the SDK handshake, discovery and function requests.
func (m *appMCP) control(line []byte) adapter.Output {
	var msg struct {
		Type     string
		ID       string `json:"request_id"`
		Response struct {
			Subtype string
			ID      string `json:"request_id"`
		}
		Request struct {
			Subtype string
			Server  string `json:"server_name"`
			Message struct {
				ID     json.RawMessage
				Method string
				Params json.RawMessage
			}
		}
	}
	if json.Unmarshal(line, &msg) != nil {
		return badControl()
	}
	if msg.Type == "control_response" {
		if msg.Response.ID != "init" || msg.Response.Subtype != "success" || m.prompt == "" {
			return badControl()
		}
		prompt := m.prompt
		m.prompt = ""
		return controlLine(map[string]any{"type": "user", "message": map[string]string{"role": "user", "content": prompt}})
	}
	req := msg.Request
	if msg.ID == "" || req.Subtype != "mcp_message" || req.Server != "app" {
		return badControl()
	}
	rpc := req.Message
	switch rpc.Method {
	case "initialize":
		return controlResult(msg.ID, rpc.ID, map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": struct{}{}}, "serverInfo": map[string]string{"name": "app", "version": "1"}})
	case "notifications/initialized", "ping":
		return controlResult(msg.ID, rpc.ID, struct{}{})
	case "tools/list":
		tools := make([]map[string]any, 0, len(m.tools))
		for _, t := range m.tools {
			tools = append(tools, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.Parameters})
		}
		return controlResult(msg.ID, rpc.ID, map[string]any{"tools": tools})
	case "tools/call":
		if len(rpc.ID) == 0 || m.pending[msg.ID] != nil {
			return badControl()
		}
		m.pending[msg.ID] = rpc.ID
		return adapter.Output{Events: []adapter.Event{{Kind: adapter.EventInteractionRequested, Interaction: &adapter.Interaction{ID: msg.ID, Method: "app/tool", Payload: rpc.Params}}}}
	default:
		return badControl()
	}
}

// answer binds the result to both the SDK and the MCP request IDs.
func (m *appMCP) answer(in service.InteractionResponse) (adapter.Output, error) {
	id := m.pending[in.ID]
	var result api.AgentToolResult
	if id == nil || json.Unmarshal(in.Result, &result) != nil {
		return adapter.Output{}, adapter.ErrInvalidInput
	}
	delete(m.pending, in.ID)
	out := controlResult(in.ID, id, map[string]any{"content": []any{map[string]string{"type": "text", "text": result.Output}}, "isError": result.IsError})
	out.Events = []adapter.Event{{Kind: adapter.EventInteractionResolved, Interaction: &adapter.Interaction{ID: in.ID, Method: "app/tool"}}}
	return out, nil
}

// controlResult acknowledges an SDK notification or wraps a JSON-RPC response.
func controlResult(key string, id json.RawMessage, result any) adapter.Output {
	response := map[string]any{}
	if len(id) > 0 {
		response["mcp_response"] = map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
	}
	return controlLine(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": key, "response": response}})
}

// controlLine encodes one stream-json message.
func controlLine(v any) adapter.Output {
	data, err := json.Marshal(v)
	if err != nil {
		return badControl()
	}
	return adapter.Output{Writes: [][]byte{append(data, '\n')}}
}

// badControl stops an unsupported control exchange without granting permission.
func badControl() adapter.Output {
	return adapter.Output{CloseInput: true, Events: []adapter.Event{{Kind: adapter.EventFailed, Message: "invalid app tool exchange"}}}
}
