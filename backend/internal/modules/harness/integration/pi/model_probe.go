package pi

import (
	"encoding/json"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// modelProbe reads one get_available_models result.
type modelProbe struct {
	models []service.ModelCapability
}

// model contains only the public fields the picker needs.
type model struct {
	Provider, ID, Name string
	ContextWindow      int
	Input              []string
}

// key qualifies the model ID, which can itself contain slashes.
func (m model) key() string {
	if m.Provider == "" || m.ID == "" || m.Provider == "unknown" {
		return ""
	}
	return m.Provider + "/" + m.ID
}

// Start requests the authenticated catalog.
func (*modelProbe) Start() (adapter.Output, error) {
	return command(map[string]any{"type": "get_available_models"}), nil
}

// Decode projects provider-qualified models without retaining raw RPC data.
func (p *modelProbe) Decode(line []byte) (adapter.Output, error) {
	var response struct {
		Type, Command string
		Success       bool
		Data          struct{ Models []model }
	}
	if err := json.Unmarshal(line, &response); err != nil {
		return adapter.Output{}, err
	}
	if response.Type != "response" || response.Command != "get_available_models" {
		return adapter.Output{}, nil
	}
	if response.Success {
		for _, m := range response.Data.Models {
			if m.key() == "" {
				continue
			}
			label := m.Name
			if label == "" {
				label = m.ID
			}
			p.models = append(p.models, service.ModelCapability{
				ID: m.key(), Label: m.Provider + " / " + label, InputModalities: m.Input, ContextWindowTokens: m.ContextWindow,
			})
		}
	}
	return adapter.Output{CloseInput: true}, nil
}

// Send refuses chat input during discovery.
func (*modelProbe) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}
