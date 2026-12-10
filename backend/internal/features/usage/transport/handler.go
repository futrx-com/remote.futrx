package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/usage"
	"github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
)

// Handler is the HTTP API for the usage ledger. It works out who is calling,
// reads the request, and asks the service, which decides what the caller may
// see and do.
type Handler struct {
	service    *service.Service
	principals Principals
}

// Principals finds the signed-in caller of a request and whether they are an
// administrator. httptransport.PrincipalResolver implements it.
type Principals interface {
	EmailAndAdmin(ctx context.Context, request *http.Request) (string, bool, error)
}

// New returns a Handler for svc. A nil principals means no authentication is
// configured, and every caller is treated as an administrator.
func New(svc *service.Service, principals Principals) *Handler {
	return &Handler{service: svc, principals: principals}
}

// RegisterRoutes mounts the usage routes on mux. The per-project summary is
// mounted by the project routes, which call HandleProjectSummary.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(usage.SummaryRoute, h.HandleSummary)
	mux.HandleFunc(usage.RecordsRoute, h.HandleRecords)
	mux.HandleFunc(usage.PricesRoute, h.HandlePrices)
	mux.HandleFunc(usage.RebuildRoute, h.HandleRebuild)
}

// HandleSummary answers GET with the caller's usage summary for the window,
// grouping, and filters in the query.
func (h *Handler) HandleSummary(w http.ResponseWriter, r *http.Request) {
	if !h.available(w) {
		return
	}
	if r.Method != http.MethodGet {
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := h.caller(w, r)
	if !ok {
		return
	}

	query := r.URL.Query()
	from, to, err := usageWindow(query)
	if err != nil {
		httptransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	summary, err := h.service.Summary(r.Context(), caller, service.Query{
		From:      from,
		To:        to,
		GroupBy:   service.GroupBy(query.Get("groupBy")),
		ProjectID: strings.TrimSpace(query.Get("projectId")),
		ChatID:    strings.TrimSpace(query.Get("chatId")),
	})
	if err != nil {
		sendUsageError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusOK, summary)
}

// HandleProjectSummary is called by ProjectHandler after it has authorized
// the caller for the project, keeping /api/projects/{id}/usage under the
// existing project route instead of registering an overlapping pattern.
func (h *Handler) HandleProjectSummary(
	w http.ResponseWriter,
	r *http.Request,
	projectID string,
	callerEmail string,
	isAdmin bool,
) {
	if !h.available(w) {
		return
	}
	if r.Method != http.MethodGet {
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	from, to, err := usageWindow(r.URL.Query())
	if err != nil {
		httptransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	caller := service.Caller{Email: callerEmail, IsAdmin: isAdmin}
	summary, err := h.service.ProjectSummary(r.Context(), caller, projectID, from, to)
	if err != nil {
		sendUsageError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusOK, summary)
}

// HandleRecords answers GET with one page of the caller's raw records,
// newest first.
func (h *Handler) HandleRecords(w http.ResponseWriter, r *http.Request) {
	if !h.available(w) {
		return
	}
	if r.Method != http.MethodGet {
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := h.caller(w, r)
	if !ok {
		return
	}

	query := r.URL.Query()
	from, to, err := usageWindow(query)
	if err != nil {
		httptransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	limit := 0
	if raw := strings.TrimSpace(query.Get("limit")); raw != "" {
		parsed, convErr := strconv.Atoi(raw)
		if convErr != nil || parsed < 0 {
			httptransport.SendErr(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = parsed
	}
	page, err := h.service.Records(r.Context(), caller, service.RecordQuery{
		From:      from,
		To:        to,
		ProjectID: strings.TrimSpace(query.Get("projectId")),
		ChatID:    strings.TrimSpace(query.Get("chatId")),
		Limit:     limit,
		Cursor:    strings.TrimSpace(query.Get("cursor")),
	})
	if err != nil {
		sendUsageError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusOK, page)
}

// HandlePrices answers GET with the price table and PUT by replacing it.
func (h *Handler) HandlePrices(w http.ResponseWriter, r *http.Request) {
	if !h.available(w) {
		return
	}
	caller, ok := h.caller(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		table, err := h.service.Prices(r.Context(), caller)
		if err != nil {
			sendUsageError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusOK, table)

	case http.MethodPut:
		var table service.PriceTable
		if err := json.NewDecoder(io.LimitReader(r.Body, usage.MaxRequestBytes)).Decode(&table); err != nil {
			httptransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		saved, err := h.service.SetPrices(r.Context(), caller, table)
		if err != nil {
			sendUsageError(w, err)
			return
		}
		httptransport.SendJSON(w, http.StatusOK, saved)

	default:
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// HandleRebuild answers POST by rebuilding the ledger from the chat history.
func (h *Handler) HandleRebuild(w http.ResponseWriter, r *http.Request) {
	if !h.available(w) {
		return
	}
	if r.Method != http.MethodPost {
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := h.caller(w, r)
	if !ok {
		return
	}
	result, err := h.service.Rebuild(r.Context(), caller)
	if err != nil {
		sendUsageError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusOK, result)
}

// available answers 503 when there is no handler. A nil service answers
// ErrUnavailable from each call, which sendUsageError turns into 503.
func (h *Handler) available(w http.ResponseWriter) bool {
	if h == nil {
		httptransport.SendErr(w, http.StatusServiceUnavailable, "usage ledger unavailable")
		return false
	}
	return true
}

// caller works out who sent the request, or answers 401 and reports false
// when the session cannot be resolved.
func (h *Handler) caller(w http.ResponseWriter, r *http.Request) (service.Caller, bool) {
	if h.principals == nil {
		return service.Caller{IsAdmin: true}, true
	}
	email, isAdmin, err := h.principals.EmailAndAdmin(r.Context(), r)
	if err != nil {
		httptransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return service.Caller{}, false
	}
	return service.Caller{Email: email, IsAdmin: isAdmin}, true
}

// usageWindow reads the from/to query parameters as Unix milliseconds. Both
// are optional; the service defaults an open window to the last 30 days.
func usageWindow(query url.Values) (int64, int64, error) {
	from, err := usageTimestamp(query, "from")
	if err != nil {
		return 0, 0, err
	}
	to, err := usageTimestamp(query, "to")
	if err != nil {
		return 0, 0, err
	}
	return from, to, nil
}

// usageTimestamp reads one optional Unix-millisecond query parameter.
func usageTimestamp(query url.Values, key string) (int64, error) {
	raw := strings.TrimSpace(query.Get(key))
	if raw == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed < 0 {
		return 0, errors.New("invalid " + key + " timestamp (expected unix milliseconds)")
	}
	return parsed, nil
}

// sendUsageError answers a failed service call: 403 for a project the caller
// cannot read or an administrator-only change, 400 for a bad window or price
// table, 503 when the ledger is unavailable, and 500 for anything else.
func sendUsageError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, usage.ErrForbidden), errors.Is(err, usage.ErrAdminRequired):
		httptransport.SendErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, usage.ErrInvalidTime), errors.Is(err, usage.ErrInvalidPrice):
		httptransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, usage.ErrUnavailable):
		httptransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	default:
		httptransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
