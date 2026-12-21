package transport

import (
	"encoding/json"
	"errors"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/options"
)

// optionRoutes serves global settings for all registered providers.
type optionRoutes struct{ options *options.Global }

// optionField omits internal environment and credential metadata.
type optionField struct {
	ID           string             `json:"id"`
	Label        string             `json:"label"`
	Description  string             `json:"description"`
	Type         adapter.OptionType `json:"type"`
	Choices      []optionChoice     `json:"choices,omitempty"`
	Min          *float64           `json:"min,omitempty"`
	Max          *float64           `json:"max,omitempty"`
	Default      json.RawMessage    `json:"default,omitempty"`
	Pattern      string             `json:"pattern,omitempty"`
	SessionBound bool               `json:"sessionBound,omitempty"`
}

// optionChoice pairs a wire value with its display text.
type optionChoice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// handleOptions reads or replaces one harness's global overrides.
func (h *optionRoutes) handleOptions(w http.ResponseWriter, r *http.Request) {
	if h.options == nil {
		coretransport.SendErr(w, 503, "harness settings unavailable")
		return
	}
	id := service.ProviderID(r.PathValue("provider"))
	switch r.Method {
	case http.MethodGet:
		schema, values, err := h.options.View(r.Context(), id)
		if err != nil {
			sendOptionError(w, err)
			return
		}
		fields := make([]optionField, 0, len(schema))
		for _, o := range schema {
			field := optionField{ID: o.ID, Label: o.Label, Description: o.Description, Type: o.Type, Min: o.Min, Max: o.Max, Pattern: o.Pattern, Default: o.Default, SessionBound: o.SessionBound}
			for _, c := range o.Choices {
				field.Choices = append(field.Choices, optionChoice{Value: c.Value, Label: c.Label})
			}
			fields = append(fields, field)
		}
		coretransport.SendJSON(w, 200, map[string]any{"fields": fields, "values": values})
	case http.MethodPut:
		var values adapter.OptionValues
		if err := readJSONBody(r, &values); err != nil {
			coretransport.SendErr(w, 400, "invalid harness settings")
			return
		}
		if err := h.options.Replace(r.Context(), id, values); err != nil {
			sendOptionError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		coretransport.SendErr(w, 405, "method not allowed")
	}
}

// sendOptionError keeps internal store errors out of HTTP responses.
func sendOptionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, options.ErrUnknownHarness):
		coretransport.SendErr(w, 404, err.Error())
	case errors.Is(err, adapter.ErrInvalidOption):
		coretransport.SendErr(w, 400, err.Error())
	default:
		sendAccessError(w, err)
	}
}
