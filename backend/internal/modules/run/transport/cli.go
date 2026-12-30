// Package transport serves delegated CLI turns.
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// CLI serves token management and synchronous completion requests.
type CLI struct{ Completions *service.Completions }

// RegisterRoutes mounts the CLI endpoints behind Remote authentication.
func (h *CLI) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+run.CLIGrantRoute, h.delegate)
	mux.HandleFunc("DELETE "+run.CLIGrantRoute, h.delegate)
	mux.HandleFunc("GET "+run.CLICatalogRoute, h.catalog)
	mux.HandleFunc("POST "+run.CLICompletionRoute, h.complete)
}

// bearer returns only an explicit bearer credential.
func bearer(r *http.Request) string {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return token
}

// Owner authenticates a delegated request for the session middleware.
func (h *CLI) Owner(r *http.Request) (string, error) {
	return h.Completions.Owner(bearer(r))
}

// delegate issues or revokes the signed-in user's token.
func (h *CLI) delegate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	var in struct {
		ChatID string `json:"chatId"`
	}
	if !decodeCLI(w, r, 1024, &in) || in.ChatID == "" {
		coretransport.SendErr(w, 400, "invalid chatId")
		return
	}
	revoke := r.Method == http.MethodDelete
	key, err := h.Completions.Delegate(r.Context(), service.Actor{Email: caller.Email, IsAdmin: caller.IsAdmin}, in.ChatID, revoke)
	if err != nil {
		coretransport.SendErr(w, 403, "project chat and secret management access required")
		return
	}
	if revoke {
		w.WriteHeader(204)
		return
	}
	coretransport.SendJSON(w, 201, map[string]string{"environmentKey": key, "providerNotice": run.CLIProviderNotice})
}

// complete returns assistant text only. Provider diagnostics stay in Remote.
func (h *CLI) complete(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	var in struct {
		api.AgentSelection
		Prompt string `json:"prompt"`
	}
	if !decodeCLI(w, r, 256<<10, &in) {
		coretransport.SendErr(w, 400, "invalid JSON")
		return
	}
	turn, output, err := h.Completions.Complete(r.Context(), service.Actor{Email: caller.Email, IsAdmin: caller.IsAdmin}, bearer(r), in.Prompt, in.AgentSelection)
	switch {
	case err == nil:
		coretransport.SendJSON(w, 200, map[string]string{"turnId": turn, "output": output})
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
func (h *CLI) catalog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	items, err := h.Completions.Catalog(r.Context(), service.Actor{Email: caller.Email, IsAdmin: caller.IsAdmin}, bearer(r))
	if errors.Is(err, run.ErrCLIGrant) {
		coretransport.SendErr(w, 403, "CLI access denied")
		return
	}
	if err != nil {
		coretransport.SendErr(w, 503, "catalog unavailable")
		return
	}
	coretransport.SendJSON(w, 200, map[string]any{"harnesses": items, "providerNotice": run.CLIProviderNotice})
}
