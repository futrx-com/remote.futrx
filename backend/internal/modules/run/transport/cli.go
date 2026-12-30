// Package transport serves project-local CLI turns.
package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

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
	mux.HandleFunc("POST "+run.CLIToolResultRoute, h.toolResult)
	return mux
}

// complete returns assistant text only. Provider diagnostics stay in Remote.
func (h *cli) complete(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		api.AgentSelection
		ChatID       string          `json:"chatId"`
		Prompt       string          `json:"prompt"`
		Stream       bool            `json:"stream"`
		SystemPrompt json.RawMessage `json:"systemPrompt"`
		Tools        json.RawMessage `json:"tools"`
	}
	if !decodeCLI(w, r, 256<<10, &in) {
		coretransport.SendErr(w, 400, "invalid JSON")
		return
	}
	var overrides *api.AgentOverrides
	if in.SystemPrompt != nil || in.Tools != nil {
		overrides = &api.AgentOverrides{}
		if in.SystemPrompt != nil && (json.Unmarshal(in.SystemPrompt, &overrides.SystemPrompt) != nil || overrides.SystemPrompt == "") {
			coretransport.SendErr(w, 400, "expected a nonempty systemPrompt")
			return
		}
		if in.Tools != nil {
			decoder := json.NewDecoder(bytes.NewReader(in.Tools))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&overrides.Tools) != nil || overrides.Tools == nil {
				coretransport.SendErr(w, 400, "expected a tools array")
				return
			}
		}
	}
	var write func(api.AgentStreamEvent) error
	started := false
	if in.Stream {
		write = func(e api.AgentStreamEvent) error {
			if !started {
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("X-Accel-Buffering", "no")
				started = true
			}
			return sendFrame(w, e)
		}
	}
	result, err := h.completions.Complete(r.Context(), h.projectID, in.ChatID, in.Prompt, in.AgentSelection, overrides, write)
	if started {
		if err != nil {
			_ = sendFrame(w, api.AgentStreamEvent{Type: "error", Text: "CLI turn failed"})
		} else {
			_ = sendFrame(w, api.AgentStreamEvent{Type: "done", ChatID: string(result.ChatID), TurnID: result.TurnID})
		}
		return
	}
	switch {
	case err == nil:
		coretransport.SendJSON(w, 200, result)
	case errors.Is(err, run.ErrCLIOverrides), errors.Is(err, run.ErrCLIStreamRequired):
		coretransport.SendErr(w, 400, err.Error())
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

// sendFrame flushes a single SSE message and bounds stalled writes.
func sendFrame(w http.ResponseWriter, e api.AgentStreamEvent) error {
	c := http.NewResponseController(w)
	_ = c.SetWriteDeadline(time.Now().Add(run.CLIHeaderTimeout))
	defer c.SetWriteDeadline(time.Time{})
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, data); err != nil {
		return err
	}
	return c.Flush()
}

// toolResult delivers one backend's reply to a pending function call.
func (h *cli) toolResult(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CallID string `json:"callId"`
		api.AgentToolResult
	}
	if !decodeCLI(w, r, 512<<10, &in) || in.CallID == "" || len(in.Output) > 64<<10 {
		coretransport.SendErr(w, 400, "invalid tool result")
		return
	}
	if err := h.completions.ToolResult(r.Context(), h.projectID, in.CallID, in.AgentToolResult); err != nil {
		coretransport.SendErr(w, 403, "tool call unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
