package transport

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
)

// Handler manages preview links after the project router authorizes a request.
type Handler struct {
	shares         *service.Service
	publicHostname string
}

// createShareRequest is the JSON input for a new preview link.
type createShareRequest struct {
	Port     int    `json:"port"`
	TTLHours int    `json:"ttlHours,omitempty"`
	Label    string `json:"label,omitempty"`
}

// shareResponse is the metadata view of a share link. The token and its digest
// stay out of every response except the one that creates the link.
type shareResponse struct {
	ID        string `json:"id"`
	Port      int    `json:"port"`
	Label     string `json:"label,omitempty"`
	CreatedBy string `json:"createdBy,omitempty"`
	CreatedAt int64  `json:"createdAt"`
	ExpiresAt int64  `json:"expiresAt"`
	// URL is populated only by the create response — this is the single time
	// the plaintext token is ever shown.
	URL string `json:"url,omitempty"`
}

// New binds link management to the public preview domain.
func New(shares *service.Service, publicHostname string) *Handler {
	publicHostname = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(publicHostname)), ".")
	return &Handler{shares: shares, publicHostname: publicHostname}
}

// HandleProject serves an authorized project share request. It returns project errors
// to the parent route for the same error mapping as other project operations.
func (h *Handler) HandleProject(w http.ResponseWriter, r *http.Request, id projectshare.ProjectID, email string, resource []string) error {
	if h.shares == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, projectshare.ErrUnavailable.Error())
		return nil
	}

	if len(resource) == 0 {
		switch r.Method {
		case http.MethodGet:
			return h.listShares(w, r, id)
		case http.MethodPost:
			return h.createShare(w, r, id, email)
		default:
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return nil
	}

	if r.Method != http.MethodDelete {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return nil
	}
	shareID, err := url.PathUnescape(strings.Trim(resource[0], "/"))
	if err != nil || shareID == "" {
		coretransport.SendErr(w, http.StatusBadRequest, "missing share id")
		return nil
	}
	if err := h.shares.Revoke(r.Context(), id, projectshare.ID(shareID)); err != nil {
		return sendShareError(w, err)
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
	return nil
}

// listShares writes the metadata for the project’s active links.
func (h *Handler) listShares(w http.ResponseWriter, r *http.Request, id projectshare.ProjectID) error {
	shares, err := h.shares.List(r.Context(), id)
	if err != nil {
		return sendShareError(w, err)
	}
	out := make([]shareResponse, 0, len(shares))
	for _, record := range shares {
		out = append(out, shareMetadata(record))
	}
	coretransport.SendJSON(w, http.StatusOK, out)
	return nil
}

// createShare decodes the request and returns the newly issued preview URL.
func (h *Handler) createShare(w http.ResponseWriter, r *http.Request, id projectshare.ProjectID, email string) error {
	var body createShareRequest
	if err := coretransport.DecodeJSON(r, 1<<16, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
		return nil
	}
	created, err := h.shares.Create(r.Context(), id, service.CreateInput{
		Port:     body.Port,
		TTLHours: body.TTLHours,
		Label:    body.Label,
	}, email)
	if err != nil {
		return sendShareError(w, err)
	}
	response := shareMetadata(created.Metadata)
	response.URL = created.PreviewURL(h.publicHostname)
	coretransport.SendJSON(w, http.StatusCreated, response)
	return nil
}

// shareMetadata maps management metadata to the API response.
func shareMetadata(metadata projectshare.Metadata) shareResponse {
	return shareResponse{
		ID:        string(metadata.ID),
		Port:      metadata.Port,
		Label:     metadata.Label,
		CreatedBy: metadata.CreatedBy,
		CreatedAt: metadata.CreatedAt,
		ExpiresAt: metadata.ExpiresAt,
	}
}

// sendShareError writes feature errors and returns other errors to the project router.
func sendShareError(w http.ResponseWriter, err error) error {
	switch {
	case errors.Is(err, projectshare.ErrInvalidPort),
		errors.Is(err, projectshare.ErrPortNotShareable),
		errors.Is(err, projectshare.ErrInvalidTTL):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, projectshare.ErrTooManyShares):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, projectshare.ErrNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, projectshare.ErrUnavailable):
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	default:
		return err
	}
	return nil
}
