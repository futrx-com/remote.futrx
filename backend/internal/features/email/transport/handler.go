package transport

import (
	"errors"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/service"
)

// Handler exposes the admin surface for configuring, testing, and clearing
// the server's single SMTP configuration. It works out who is calling, reads
// the request, and asks the service, which decides what the caller may do.
type Handler struct {
	service *service.Service
}

// saveSettingsRequest is the PUT /api/admin/email request body. Password is
// a pointer so an omitted field (retain the stored secret) is
// distinguishable from an explicitly empty one (invalid whenever
// authentication is enabled).
type saveSettingsRequest struct {
	Host           string  `json:"host"`
	Port           uint16  `json:"port"`
	TLSMode        string  `json:"tlsMode"`
	Authentication string  `json:"authentication"`
	Username       string  `json:"username"`
	Password       *string `json:"password,omitempty"`
	FromAddress    string  `json:"fromAddress"`
}

// testRequest is the POST /api/admin/email/test request body.
type testRequest struct {
	To string `json:"to"`
}

// settingsResponse is the GET/PUT response body. Configuration is omitted
// entirely when the server has none configured.
type settingsResponse struct {
	Configured    bool                 `json:"configured"`
	Configuration *publicConfiguration `json:"configuration,omitempty"`
}

// publicConfiguration is the secret-free configuration returned by GET/PUT.
type publicConfiguration struct {
	Host               string `json:"host"`
	Port               uint16 `json:"port"`
	TLSMode            string `json:"tlsMode"`
	Authentication     string `json:"authentication"`
	Username           string `json:"username"`
	FromAddress        string `json:"fromAddress"`
	PasswordConfigured bool   `json:"passwordConfigured"`
}

// New returns a Handler for svc.
func New(svc *service.Service) *Handler {
	return &Handler{service: svc}
}

// RegisterRoutes mounts the email settings routes on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(email.SettingsRoute, h.handleSettings)
	mux.HandleFunc(email.TestRoute, h.handleTest)
}

// handleSettings answers GET with the configuration, PUT by verifying and
// saving a new one, and DELETE by removing it.
func (h *Handler) handleSettings(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		settings, err := h.service.Settings(r.Context(), caller)
		if err != nil {
			sendEmailError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, toSettingsResponse(settings))

	case http.MethodPut:
		var body saveSettingsRequest
		if err := coretransport.DecodeJSON(r, email.MaxRequestBytes, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
			return
		}
		settings, err := h.service.Configure(r.Context(), caller, service.ConfigureRequest{
			Host:           body.Host,
			Port:           body.Port,
			TLSMode:        service.TLSMode(body.TLSMode),
			Authentication: service.AuthenticationMode(body.Authentication),
			Username:       body.Username,
			Password:       body.Password,
			FromAddress:    body.FromAddress,
		})
		if err != nil {
			sendEmailError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, toSettingsResponse(settings))

	case http.MethodDelete:
		if err := h.service.Disable(r.Context(), caller); err != nil {
			sendEmailError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleTest answers POST by sending a test email to the address in the body.
func (h *Handler) handleTest(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var body testRequest
	if err := coretransport.DecodeJSON(r, email.MaxRequestBytes, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := h.service.SendTest(r.Context(), caller, body.To); err != nil {
		sendEmailError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]bool{"sent": true})
}

// toSettingsResponse maps the service's settings to the response body.
func toSettingsResponse(settings service.SMTPSettings) settingsResponse {
	response := settingsResponse{Configured: settings.Configuration != nil}
	if cfg := settings.Configuration; cfg != nil {
		response.Configuration = &publicConfiguration{
			Host:               cfg.Host,
			Port:               cfg.Port,
			TLSMode:            string(cfg.TLSMode),
			Authentication:     string(cfg.Authentication),
			Username:           cfg.Username,
			FromAddress:        cfg.FromAddress,
			PasswordConfigured: cfg.PasswordConfigured,
		}
	}
	return response
}

// sendEmailError answers a failed service call: 403
// for a caller who is not an administrator, 400 for a bad configuration or
// recipient, 409 when email is not configured, 502 when the SMTP server
// refused, and 500 for anything else.
func sendEmailError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, email.ErrAdminRequired):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, email.ErrInvalidConfiguration),
		errors.Is(err, email.ErrUnrecognizedTLSMode),
		errors.Is(err, email.ErrUnrecognizedAuthentication),
		errors.Is(err, email.ErrInvalidRecipient):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, email.ErrNotConfigured):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, email.ErrVerificationFailed), errors.Is(err, email.ErrSendFailed):
		coretransport.SendErr(w, http.StatusBadGateway, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
