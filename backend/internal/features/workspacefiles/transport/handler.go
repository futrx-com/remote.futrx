// Package transport serves the workspace files feature over HTTP: a chat's
// media-open and files routes, and the tus upload routes.
package transport

import (
	"errors"
	"mime"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
)

// Handler serves the chat file routes and the uploads. Every chat file route
// passes the files gate first, then reads the caller and the chat, and only
// then looks at the method and the request.
type Handler struct {
	files   *service.Service
	config  Config
	uploads *uploads
}

// Config says how the server authenticates.
type Config struct {
	// AuthenticationDisabled is set when the server runs without the auth
	// service: every caller is treated as an administrator, and uploads skip
	// the upload gate.
	AuthenticationDisabled bool
}

// New returns a Handler over files. It starts the tus upload handler, whose
// finished and terminated uploads it handles in the background for the life
// of the process.
func New(files *service.Service, config Config) (*Handler, error) {
	uploads, err := newUploads(files, config)
	if err != nil {
		return nil, err
	}
	return &Handler{files: files, config: config, uploads: uploads}, nil
}

// RegisterRoutes mounts the chat file routes and the uploads on mux. The chat
// routes are more specific than the chat router's /api/chats/ and win over
// it.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(workspacefiles.MediaOpenRoute, h.HandleMediaOpen)
	mux.HandleFunc(workspacefiles.FilesDownloadRoute, h.HandleDownload)
	mux.HandleFunc(workspacefiles.FilesRoute, h.HandleFilesNotFound)
	mux.HandleFunc(workspacefiles.FilesTreeRoute, h.HandleFilesNotFound)
	h.uploads.registerRoutes(mux)
}

// HandleMediaOpen serves GET media-open?path=...: the image, video, audio, or
// PDF file the path names, inline, under a Content-Security-Policy that lets
// it load nothing but itself. Range requests are honoured.
func (h *Handler) HandleMediaOpen(w http.ResponseWriter, r *http.Request) {
	chat, ok := h.chat(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	media, err := h.files.OpenMedia(chat.Cwd, r.URL.Query().Get(workspacefiles.PathQuery))
	if err != nil {
		sendFileError(w, err)
		return
	}
	defer media.File.Close()

	if media.ContentType != "" {
		w.Header().Set("Content-Type", media.ContentType)
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": media.File.Name}))
	w.Header().Set("Content-Security-Policy", workspacefiles.MediaContentSecurityPolicy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, media.File.Name, media.File.ModTime, media.File.Content())
}

// HandleDownload serves GET files/download?path=...: the workspace file at
// the relative path, as an attachment. Range requests are honoured.
func (h *Handler) HandleDownload(w http.ResponseWriter, r *http.Request) {
	chat, ok := h.chat(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	file, err := h.files.OpenFile(chat.Cwd, r.URL.Query().Get(workspacefiles.PathQuery))
	if err != nil {
		sendFileError(w, err)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, file.Name, file.ModTime, file.Content())
}

// HandleFilesNotFound answers every other path in the files namespace "not
// found", after the gate and the chat lookup, whatever the method.
func (h *Handler) HandleFilesNotFound(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.chat(w, r); ok {
		coretransport.SendErr(w, http.StatusNotFound, "not found")
	}
}

// chat passes the files gate for the chat in the path, then returns the chat
// if the caller may see it. Otherwise it has answered and reports false.
func (h *Handler) chat(w http.ResponseWriter, r *http.Request) (service.Chat, bool) {
	id := r.PathValue(workspacefiles.ChatIDWildcard)
	if err := h.files.AuthorizeFiles(r.Context(), id); err != nil {
		sendGateError(w, r, err)
		return service.Chat{}, false
	}
	caller, ok := h.caller(w, r)
	if !ok {
		return service.Chat{}, false
	}
	chat, err := h.files.Chat(r.Context(), caller, id)
	if err != nil {
		sendChatError(w, err)
		return service.Chat{}, false
	}
	return chat, true
}

// caller returns who is calling, or an administrator when authentication is
// off. Without a signed-in caller it answers 401 and reports false.
func (h *Handler) caller(w http.ResponseWriter, r *http.Request) (service.Caller, bool) {
	if h.config.AuthenticationDisabled {
		return service.Caller{IsAdmin: true}, true
	}
	return coretransport.RequireCaller(w, r)
}

// sendGateError answers a files gate refusal in plain text: 503 without the
// chat service, 404 for a chat that cannot be looked up, and 403 otherwise.
func sendGateError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, workspacefiles.ErrFilesUnavailable):
		http.Error(w, "workspace unavailable", http.StatusServiceUnavailable)
	case errors.Is(err, workspacefiles.ErrChatNotFound):
		http.NotFound(w, r)
	default:
		http.Error(w, "workspace access denied", http.StatusForbidden)
	}
}

// sendChatError answers a failed chat lookup as the chat API does.
func sendChatError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, workspacefiles.ErrPermissionDenied):
		coretransport.SendErr(w, http.StatusForbidden, "permission denied")
	case errors.Is(err, workspacefiles.ErrInvalidChat):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, workspacefiles.ErrChatNotFound):
		coretransport.SendErr(w, http.StatusNotFound, "chat not found")
	case errors.Is(err, workspacefiles.ErrChatForbidden):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}

// sendFileError answers a file that could not be opened: 415 for a type a
// browser cannot show, 404 for a missing file, and 400 for a bad path.
func sendFileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, workspacefiles.ErrUnsupportedMedia):
		coretransport.SendErr(w, http.StatusUnsupportedMediaType, err.Error())
	case errors.Is(err, workspacefiles.ErrFileNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	default:
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	}
}
