package transport

import (
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// googleConfigHandler lets administrators read and save the Google OAuth
// client.
type googleConfigHandler struct {
	service *service.Service
}

// RegisterRoutes mounts /api/admin/auth/google on mux.
func (h *googleConfigHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/admin/auth/google", h.serve)
}

// serve answers GET with the saved client ID and redirect URL and PUT by
// saving a new client, for administrators only.
func (h *googleConfigHandler) serve(w http.ResponseWriter, r *http.Request) {
	email, err := callerEmail(r, h.service)
	if err != nil || email == "" {
		coretransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if admin, _ := h.service.IsAdmin(r.Context(), email); !admin {
		coretransport.SendErr(w, http.StatusForbidden, "admin only")
		return
	}

	response := func() map[string]any {
		return map[string]any{
			"configured":  h.service.GoogleOAuthEnabled(),
			"clientId":    h.service.GoogleClientID(),
			"redirectUrl": h.service.BaseURL() + "/auth/google/callback",
		}
	}
	switch r.Method {
	case http.MethodGet:
		coretransport.SendJSON(w, http.StatusOK, response())
	case http.MethodPut:
		var body struct {
			ClientID     string `json:"clientId"`
			ClientSecret string `json:"clientSecret"`
		}
		if err := readJSONBody(r, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
			return
		}
		err := h.service.ConfigureGoogleOAuth(r.Context(), auth.OAuthConfig{
			GoogleClientID: body.ClientID, GoogleClientSecret: body.ClientSecret,
		})
		if err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, err.Error())
			return
		}
		coretransport.SendJSON(w, http.StatusOK, response())
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
