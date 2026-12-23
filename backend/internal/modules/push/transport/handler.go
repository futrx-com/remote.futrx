// Package transport is the push module's HTTP API: the browser side of Web
// Push and the presence heartbeat.
package transport

import (
	"errors"
	"io"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/push"
	"github.com/futrx-com/remote.futrx.com/internal/modules/push/service"
)

// Handler exposes the browser side of Web Push: the application server key
// to subscribe with, the caller's device registrations, and the heartbeat that
// says which chat they are watching. It works out who is calling, reads the
// request, and asks the service.
type Handler struct {
	service  *service.Service
	presence *service.Presence
}

// configResponse is the GET /api/push/config response body.
type configResponse struct {
	Enabled    bool   `json:"enabled"`
	PublicKey  string `json:"publicKey,omitempty"`
	Subscribed bool   `json:"subscribed"`
}

// subscriptionRequest mirrors the shape of PushSubscription.toJSON() so the
// browser can post its subscription unmodified.
type subscriptionRequest struct {
	Transport string `json:"transport,omitempty"`
	Endpoint  string `json:"endpoint"`
	Keys      struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// subscriptionEndpointRequest names one device by its endpoint.
type subscriptionEndpointRequest struct {
	Endpoint string `json:"endpoint"`
}

// subscriptionOwnershipResponse is the POST /api/push/subscriptions/status
// response body.
type subscriptionOwnershipResponse struct {
	Owned bool `json:"owned"`
}

// presenceRequest is one client saying what it currently has on screen. The
// client id distinguishes tabs, so a background tab signing off cannot cancel
// the claim of the focused one beside it.
type presenceRequest struct {
	ChatID   string `json:"chatId"`
	ClientID string `json:"clientId"`
	Revision uint64 `json:"revision"`
}

// New returns a Handler for svc that records presence in presence.
func New(svc *service.Service, presence *service.Presence) *Handler {
	return &Handler{service: svc, presence: presence}
}

// RegisterRoutes mounts the push routes on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(push.ConfigRoute, h.handleConfig)
	mux.HandleFunc(push.SubscriptionsRoute, h.handleSubscriptions)
	mux.HandleFunc(push.SubscriptionStatusRoute, h.handleSubscriptionOwnership)
	mux.HandleFunc(push.TestRoute, h.handleTest)
	mux.HandleFunc(push.PresenceRoute, h.handlePresence)
}

// handleConfig answers GET with whether push is configured, the key to
// subscribe with, and whether the caller has a device registered.
func (h *Handler) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	status, err := h.service.Status(r.Context(), caller)
	if err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	coretransport.SendJSON(w, http.StatusOK, configResponse{
		Enabled:    status.Enabled,
		PublicKey:  status.PublicKey,
		Subscribed: status.Subscribed,
	})
}

// handleSubscriptions answers POST by registering the caller's device and
// DELETE by removing it.
func (h *Handler) handleSubscriptions(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodPost:
		var body subscriptionRequest
		if err := decodeBody(r, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		err := h.service.Subscribe(r.Context(), caller, push.Subscription{
			Transport: body.Transport,
			Endpoint:  body.Endpoint,
			P256dh:    body.Keys.P256dh,
			Auth:      body.Keys.Auth,
			UserAgent: r.UserAgent(),
		})
		if err != nil {
			sendPushError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)

	case http.MethodDelete:
		var body subscriptionEndpointRequest
		if err := decodeBody(r, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		if err := h.service.Unsubscribe(r.Context(), caller, body.Endpoint); err != nil {
			sendPushError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleSubscriptionOwnership checks whether an origin-wide browser
// subscription belongs to the authenticated account. A local PushSubscription
// may have been created by a different user who previously signed in from the
// same browser profile.
func (h *Handler) handleSubscriptionOwnership(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	var body subscriptionEndpointRequest
	if err := decodeBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	owned, err := h.service.OwnsSubscription(r.Context(), caller, body.Endpoint)
	if err != nil {
		sendPushError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, subscriptionOwnershipResponse{Owned: owned})
}

// handleTest delivers one notification to the caller's own devices, which is
// the only way to tell a broken subscription from a quiet agent.
func (h *Handler) handleTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	var body subscriptionEndpointRequest
	if err := decodeBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	var err error
	if body.Endpoint != "" {
		err = h.service.SendDeviceTest(r.Context(), caller, body.Endpoint)
	} else {
		err = h.service.SendTest(r.Context(), caller)
	}
	if err != nil {
		sendPushError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePresence records that the caller is watching a chat right now, which
// keeps notifications about it away from every device they own. An empty chat
// id withdraws the claim; claims also expire on their own, so a browser that
// vanishes without one starts notifying again shortly.
func (h *Handler) handlePresence(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	var body presenceRequest
	if err := decodeBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	err := h.presence.Record(caller, service.PresenceReport{
		ClientID: body.ClientID,
		ChatID:   body.ChatID,
		Revision: body.Revision,
	})
	if err != nil {
		sendPushError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// decodeBody reads the JSON request body into target. An empty body is not an
// error: it leaves target empty for the service to judge.
func decodeBody(r *http.Request, target any) error {
	err := coretransport.DecodeJSON(r, push.MaxRequestBytes, target)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// sendPushError answers a failed service call: 503 when push is not
// configured, 401 without an identity, 400 for a malformed subscription or
// presence report, 409 when the caller has too many devices, and 500 for
// anything else.
func sendPushError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, push.ErrDisabled):
		coretransport.SendErr(w, http.StatusServiceUnavailable, "push notifications are not configured")
	case errors.Is(err, push.ErrInvalidIdentity):
		coretransport.SendErr(w, http.StatusUnauthorized, "authentication required")
	case errors.Is(err, push.ErrInvalidEndpoint),
		errors.Is(err, push.ErrInvalidKeys),
		errors.Is(err, push.ErrPresenceRevisionRequired):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, push.ErrTooManySubscription):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
