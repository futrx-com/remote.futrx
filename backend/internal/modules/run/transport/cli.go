// Package transport serves project-local CLI turns.
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// cli serves one project on its private listener.
type cli struct {
	completions *service.Completions
	projectID   string
}

// handler exposes only Futrx app endpoints, without session middleware.
func (h *cli) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+run.CLIHistoryRoute, h.history)
	mux.HandleFunc("GET "+run.CLICatalogRoute, h.catalog)
	mux.HandleFunc("POST "+run.CLICompletionRoute, h.complete)
	return mux
}

// complete returns assistant text only. Provider diagnostics stay in Remote.
func (h *cli) complete(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		api.AgentSelection
		ChatID string `json:"chatId"`
		Prompt string `json:"prompt"`
	}
	if !decodeCLI(w, r, 256<<10, &in) {
		coretransport.SendErr(w, 400, "invalid JSON")
		return
	}
	result, err := h.completions.Complete(r.Context(), h.projectID, in.ChatID, in.Prompt, in.AgentSelection)
	switch {
	case err == nil:
		coretransport.SendJSON(w, 200, result)
	case errors.Is(err, run.ErrCLISelection):
		coretransport.SendErr(w, 400, run.ErrCLISelection.Error())
	case errors.Is(err, run.ErrCLIInput):
		coretransport.SendErr(w, 400, run.ErrCLIInput.Error())
	case errors.Is(err, run.ErrCLIGrant):
		coretransport.SendErr(w, 403, "CLI access denied")
	case errors.Is(err, run.ErrPromptAlreadyRunning), errors.Is(err, run.ErrSetupRepairRunning):
		coretransport.SendErr(w, 409, "chat or project busy")
	case errors.Is(err, run.ErrMaintenance):
		coretransport.SendErr(w, 503, "maintenance")
	case errors.Is(err, context.DeadlineExceeded):
		coretransport.SendErr(w, 504, "CLI timeout")
	default:
		coretransport.SendErr(w, 502, "CLI turn failed")
	}
}

// decodeCLI rejects extra values and unknown fields so callers cannot silently
// target a different model or chat than they intended.
func decodeCLI(w http.ResponseWriter, r *http.Request, limit int64, dst any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	return d.Decode(dst) == nil && d.Decode(new(any)) == io.EOF
}

// catalog lists the available execution choices without raw provider data.
func (h *cli) catalog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	items, err := h.completions.Catalog(r.Context(), h.projectID)
	if errors.Is(err, run.ErrCLIGrant) {
		coretransport.SendErr(w, 403, "CLI access denied")
		return
	}
	if err != nil {
		coretransport.SendErr(w, 503, "catalog unavailable")
		return
	}
	coretransport.SendJSON(w, 200, map[string]any{"harnesses": items})
}

// history supplies a known conversation to the calling app without exposing
// search, project lists, tool details or raw provider output.
func (h *cli) history(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var before int64
	if raw := r.URL.Query().Get("beforeSeq"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value < 1 {
			coretransport.SendErr(w, 400, "invalid beforeSeq")
			return
		}
		before = value
	}
	page, err := h.completions.History(r.Context(), h.projectID, r.PathValue("id"), before)
	if err != nil {
		coretransport.SendErr(w, 403, "CLI access denied")
		return
	}
	coretransport.SendJSON(w, 200, page)
}
