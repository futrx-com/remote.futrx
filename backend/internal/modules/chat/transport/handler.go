// Package transport serves the chat module over HTTP and WebSocket: the
// chat routes under /api/chats, and the chat socket at /ws/chat/{id}.
package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
)

// Handler serves the chat routes: the chat list, creating chats, one chat
// and its history, forking, rewinding, and the searches. Every route first
// reads the caller; a chat's routes then check the caller may see it.
type Handler struct {
	config Config
	chats  *service.Service
	access *service.AccessService
}

// Config says how the server authenticates and how project errors are
// answered.
type Config struct {
	// AuthenticationDisabled is set when the server runs without the auth
	// service: every caller is treated as an administrator.
	AuthenticationDisabled bool
	// SendProjectError answers an error from listing the caller's projects
	// for a search, as the project routes answer it.
	SendProjectError func(http.ResponseWriter, error)
}

// workspaceMessageSearchQuery is the body of a POST message search: the
// query, the cursor, and the chats to search.
type workspaceMessageSearchQuery struct {
	service.WorkspaceSearchSelection
	Query  string `json:"query"`
	Before string `json:"before"`
	Limit  int    `json:"limit"`
}

// New returns a Handler over chats and the callers' view of them.
func New(chats *service.Service, access *service.AccessService, config Config) *Handler {
	return &Handler{
		config: config,
		chats:  chats,
		access: access,
	}
}

// RegisterRoutes mounts the chat routes on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(chat.CollectionRoute, h.HandleCollection)
	mux.HandleFunc(chat.SearchRoute, h.HandleSearchAll)
	mux.HandleFunc(chat.SearchMetadataRoute, h.handleSearchMetadata)
	mux.HandleFunc(chat.ResourceRoute, h.HandleResource)
}

// HandleCollection serves GET, the chats the caller may see, and POST, which
// creates a chat.
func (h *Handler) HandleCollection(w http.ResponseWriter, r *http.Request) {
	email, isAdmin, ok := h.caller(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		metas, err := h.access.List(r.Context(), email, isAdmin)
		if err != nil {
			sendChatError(w, err)
			return
		}
		if metas == nil {
			metas = []chat.Meta{}
		}
		coretransport.SendJSON(w, http.StatusOK, metas)

	case http.MethodPost:
		var in service.CreateInput
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil && err != io.EOF {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		meta, err := h.access.Create(r.Context(), in, email, isAdmin)
		if err != nil {
			sendChatError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusCreated, meta)

	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// HandleResource serves one chat, after checking the caller may see it: GET,
// PATCH, and DELETE on the chat, and its events, transcript, search, content,
// rewind, fork, read, and unread routes.
func (h *Handler) HandleResource(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, chat.ResourceRoute)
	parts := strings.SplitN(rest, "/", 2)
	id := chat.ID(parts[0])

	email, isAdmin, ok := h.caller(w, r)
	if !ok {
		return
	}

	meta, err := h.access.Get(r.Context(), id, email, isAdmin)
	if err != nil {
		sendChatError(w, err)
		return
	}
	if len(parts) == 2 {
		switch parts[1] {
		case "profile":
			if r.Method != http.MethodGet {
				coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			profile, err := h.chats.TurnProfile(r.Context(), id, r.URL.Query().Get("turnId"))
			if err != nil {
				sendChatError(w, err)
				return
			}
			coretransport.SendJSON(w, http.StatusOK, profile)
		case "events":
			h.handleEvents(w, r, id)
		case "transcript":
			h.handleTranscript(w, r, id)
		case "search":
			h.handleSearch(w, r, id)
		case "transcript/content":
			h.handleTranscriptContent(w, r, id)
		case "rewind":
			h.handleRewind(w, r, id)
		case "fork":
			h.handleFork(w, r, id)
		case "read":
			h.handleMarkRead(w, r, id)
		case "unread":
			h.handleMarkUnread(w, r, id)
		default:
			coretransport.SendErr(w, http.StatusNotFound, "not found")
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		coretransport.SendJSON(w, http.StatusOK, meta)

	case http.MethodPatch:
		var in service.UpdateInput
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		updated, err := h.chats.Update(r.Context(), id, in)
		if err != nil {
			sendChatError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, updated)

	case http.MethodDelete:
		if err := h.chats.Delete(r.Context(), id); err != nil {
			sendChatError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})

	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// intQuery returns the query parameter key as an int, or fallback.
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

// int64Query returns the query parameter key as an int64, or fallback.
func int64Query(r *http.Request, key string, fallback int64) int64 {
	value := strings.TrimSpace(r.URL.Query().Get(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

// sendChatError answers a chat service error with its status.
func sendChatError(w http.ResponseWriter, err error) {
	var unavailable *chat.AccountUnavailableError
	switch {
	case errors.As(err, &unavailable):
		coretransport.SendErr(w, http.StatusForbidden, unavailable.Error())
	case service.IsPermissionDenied(err):
		coretransport.SendErr(w, http.StatusForbidden, "permission denied")
	case errors.Is(err, chat.ErrInvalidID),
		errors.Is(err, chat.ErrInvalidSearch),
		errors.Is(err, chat.ErrInvalidProvider),
		errors.Is(err, chat.ErrInvalidRewindTimestamp):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, chat.ErrNotFound):
		coretransport.SendErr(w, http.StatusNotFound, "chat not found")
	case errors.Is(err, chat.ErrTranscriptContentNotFound), errors.Is(err, chat.ErrTurnNotFound):
		coretransport.SendErr(w, http.StatusNotFound, "transcript content not found")
	case errors.Is(err, chat.ErrChatRunning):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, chat.ErrProjectMembershipRequired),
		errors.Is(err, chat.ErrProjectAccessDenied):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}

// HandleSearchAll searches the transcripts of visible chats. POST callers can
// additionally limit the chat set by date and facets.
func (h *Handler) HandleSearchAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	email, isAdmin, ok := h.caller(w, r)
	if !ok {
		return
	}
	var query workspaceMessageSearchQuery
	if r.Method == http.MethodPost {
		if !decodeChatSearch(w, r, &query) {
			return
		}
		if err := query.Validate(); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, err.Error())
			return
		}
	} else {
		query.Query = r.URL.Query().Get("q")
		query.Before = r.URL.Query().Get("before")
		query.Limit = intQuery(r, "limit", 50)
	}
	cursor, err := service.ParseChatSearchCursor(query.Before)
	if err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	metas, err := h.access.List(r.Context(), email, isAdmin)
	if err != nil {
		sendChatError(w, err)
		return
	}
	var projects []service.Project
	if len(query.Facets["project"]) > 0 {
		projects, err = h.listSearchProjects(r.Context(), email, isAdmin)
		if err != nil {
			h.config.SendProjectError(w, err)
			return
		}
	}
	ids := service.WorkspaceMessageChatIDs(metas, projects, query.WorkspaceSearchSelection)
	hits, err := h.chats.SearchChats(r.Context(), ids, query.Query, query.Limit, cursor)
	if err != nil {
		sendChatError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, hits)
}

// handleSearch serves GET search?q=: the chat's messages that match.
func (h *Handler) handleSearch(w http.ResponseWriter, r *http.Request, id chat.ID) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	hits, err := h.chats.SearchTranscript(r.Context(), id, r.URL.Query().Get("q"), intQuery(r, "limit", 50), int64Query(r, "before", 0))
	if err != nil {
		sendChatError(w, err)
		return
	}
	if hits == nil {
		hits = []chat.SearchHit{}
	}
	coretransport.SendJSON(w, http.StatusOK, hits)
}

// handleEvents serves GET events: a page of the chat's events.
func (h *Handler) handleEvents(w http.ResponseWriter, r *http.Request, id chat.ID) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	page, err := h.chats.EventPage(r.Context(), id, chat.EventPageQuery{
		Limit:     intQuery(r, "limit", 200),
		BeforeSeq: int64Query(r, "before", 0),
	})
	if err != nil {
		sendChatError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, page)
}

// handleTranscript serves GET transcript: a page of the chat's turns.
func (h *Handler) handleTranscript(w http.ResponseWriter, r *http.Request, id chat.ID) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	page, err := h.chats.TranscriptPage(r.Context(), id, chat.TranscriptPageQuery{
		Limit:      intQuery(r, "limit", 0),
		BeforeSeq:  int64Query(r, "before", 0),
		ByteLimit:  intQuery(r, "bytes", 0),
		AnchorSeq:  int64Query(r, "anchor", 0),
		NewerTurns: intQuery(r, "newer", 0),
	})
	if err != nil {
		sendChatError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, page)
}

// handleTranscriptContent serves GET transcript/content: a chunk of an
// oversized event field.
func (h *Handler) handleTranscriptContent(w http.ResponseWriter, r *http.Request, id chat.ID) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	page, err := h.chats.TranscriptContent(
		r.Context(),
		id,
		strings.TrimSpace(r.URL.Query().Get("id")),
		int64Query(r, "after", 0),
		intQuery(r, "bytes", 0),
	)
	if err != nil {
		sendChatError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, page)
}

// handleRewind serves POST rewind: drops the events from beforeT on and
// answers the rest of the transcript as events.
func (h *Handler) handleRewind(w http.ResponseWriter, r *http.Request, id chat.ID) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		BeforeT int64 `json:"beforeT"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if _, err := h.chats.Rewind(r.Context(), id, body.BeforeT); err != nil {
		sendChatError(w, err)
		return
	}
	page, err := h.chats.TranscriptPage(r.Context(), id, chat.TranscriptPageQuery{})
	if err != nil {
		sendChatError(w, err)
		return
	}
	events := make([]chat.Event, 0)
	for _, turn := range page.Turns {
		events = append(events, turn.Events...)
	}
	coretransport.SendJSON(w, http.StatusOK, chat.EventPage{
		Events:     events,
		NextBefore: page.NextBefore,
		LastSeq:    page.LastSeq,
		HasMore:    page.HasMore,
	})
}

// handleFork serves POST fork: a copy of the chat.
func (h *Handler) handleFork(w http.ResponseWriter, r *http.Request, id chat.ID) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	forked, err := h.chats.Fork(r.Context(), id)
	if err != nil {
		sendChatError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusCreated, forked)
}

// handleMarkRead serves POST read.
func (h *Handler) handleMarkRead(w http.ResponseWriter, r *http.Request, id chat.ID) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	meta, err := h.chats.MarkRead(r.Context(), id)
	if err != nil {
		sendChatError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, meta)
}

// handleMarkUnread serves POST unread.
func (h *Handler) handleMarkUnread(w http.ResponseWriter, r *http.Request, id chat.ID) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	meta, err := h.chats.MarkUnread(r.Context(), id)
	if err != nil {
		sendChatError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, meta)
}

// caller returns who is calling and whether they are an administrator, or
// an administrator when authentication is off. Without a signed-in caller it
// answers 401 and reports false.
func (h *Handler) caller(w http.ResponseWriter, r *http.Request) (string, bool, bool) {
	if h.config.AuthenticationDisabled {
		return "", true, true
	}
	caller, ok := coretransport.RequireCaller(w, r)
	return caller.Email, caller.IsAdmin, ok
}

// handleSearchMetadata serves POST search-metadata: the visible chats whose
// titles, projects, paths, skills, or models match, with facet counts.
func (h *Handler) handleSearchMetadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	email, isAdmin, ok := h.caller(w, r)
	if !ok {
		return
	}
	var query service.WorkspaceSearchQuery
	if !decodeChatSearch(w, r, &query) {
		return
	}
	if err := query.Validate(); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	metas, err := h.access.List(r.Context(), email, isAdmin)
	if err != nil {
		sendChatError(w, err)
		return
	}
	projects, err := h.listSearchProjects(r.Context(), email, isAdmin)
	if err != nil {
		h.config.SendProjectError(w, err)
		return
	}
	result := service.SearchWorkspace(metas, projects, query, time.Now())
	coretransport.SendJSON(w, http.StatusOK, result)
}

// decodeChatSearch reads a search body of at most 64 KiB into destination,
// or answers 400 and reports false.
func decodeChatSearch(w http.ResponseWriter, r *http.Request, destination any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(destination); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid search request")
		return false
	}
	return true
}

// listSearchProjects returns the projects the caller may see.
func (h *Handler) listSearchProjects(ctx context.Context, email string, isAdmin bool) ([]service.Project, error) {
	return h.access.VisibleProjects(ctx, email, isAdmin)
}
