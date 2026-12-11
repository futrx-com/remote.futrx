package audit

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
)

// Handler exposes the audit log to administrators at /api/admin/audit and
// its export. Both routes check the caller is an administrator: the API gate
// only proves the caller is registered, and the trail names every user on
// the box.
type Handler struct {
	audit  *Service
	config HandlerConfig
}

// HandlerConfig says how the server authenticates its callers.
type HandlerConfig struct {
	// AuthenticationDisabled serves the log to every caller, for a server
	// that runs without sign-in.
	AuthenticationDisabled bool
}

// NewHandler returns a Handler over auditLog. A nil auditLog answers 503.
func NewHandler(auditLog *Service, config HandlerConfig) *Handler {
	return &Handler{audit: auditLog, config: config}
}

// RegisterRoutes mounts the query and export routes on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/admin/audit", h.handleQuery)
	mux.HandleFunc("/api/admin/audit/export", h.handleExport)
}

// handleQuery answers one newest-first page of the log.
func (h *Handler) handleQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.requireAdmin(w, r) {
		return
	}

	query := Query{
		Project: strings.TrimSpace(r.URL.Query().Get("project")),
		Actor:   strings.TrimSpace(r.URL.Query().Get("actor")),
		Action:  strings.TrimSpace(r.URL.Query().Get("action")),
		Target:  strings.TrimSpace(r.URL.Query().Get("target")),
		Limit:   intQuery(r, "limit", 0),
		Cursor:  strings.TrimSpace(r.URL.Query().Get("cursor")),
	}
	from, err := parseAuditTime(r.URL.Query().Get("from"))
	if err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid from timestamp")
		return
	}
	to, err := parseAuditTime(r.URL.Query().Get("to"))
	if err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid to timestamp")
		return
	}
	query.From, query.To = from, to

	page, err := h.audit.Query(r.Context(), query)
	if err != nil {
		sendAuditError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, page)
}

// handleExport streams matching entries as JSONL, so an operator can archive
// or grep the trail without paging the UI.
func (h *Handler) handleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.requireAdmin(w, r) {
		return
	}

	from, err := parseAuditTime(r.URL.Query().Get("from"))
	if err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid from timestamp")
		return
	}
	to, err := parseAuditTime(r.URL.Query().Get("to"))
	if err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid to timestamp")
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", `attachment; filename="audit-log.jsonl"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	query := Query{
		From:    from,
		To:      to,
		Actor:   r.URL.Query().Get("actor"),
		Action:  r.URL.Query().Get("action"),
		Project: r.URL.Query().Get("project"),
		Target:  r.URL.Query().Get("target"),
	}
	encoder := json.NewEncoder(w)
	err = h.audit.VisitQuery(r.Context(), query, func(entry Entry) error {
		return encoder.Encode(entry)
	})
	if err != nil && r.Context().Err() == nil {
		// A streamed response cannot change its status once bytes are on the
		// wire, so a mid-export failure shows up as a truncated download plus
		// this log line.
		log.Printf("audit: export failed: %v", err)
	}
}

// requireAdmin answers 503 without a log, then, unless authentication is
// disabled, 401 without a signed-in caller and 403 for one who is not an
// administrator. It reports whether the request may go on.
func (h *Handler) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if h.audit == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "audit log unavailable")
		return false
	}
	if h.config.AuthenticationDisabled {
		return true
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return false
	}
	if !caller.IsAdmin {
		coretransport.SendErr(w, http.StatusForbidden, "admin only")
		return false
	}
	return true
}

// parseAuditTime accepts RFC3339 (what the browser sends) or unix
// milliseconds (what a script is likely to have). An empty value means
// "unbounded".
func parseAuditTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed.UTC(), nil
	}
	millis, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.UnixMilli(millis).UTC(), nil
}

// intQuery returns the integer in query parameter key, or fallback when it
// is missing or not a number.
func intQuery(r *http.Request, key string, fallback int) int {
	value := strings.TrimSpace(r.URL.Query().Get(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

// sendAuditError answers 503 when the log has no store and 400 otherwise.
func sendAuditError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrStoreUnavailable):
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	default:
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	}
}
