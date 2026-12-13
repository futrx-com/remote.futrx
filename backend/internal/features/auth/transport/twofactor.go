package transport

import (
	"errors"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"net/http"
)

// authTwoFactorHandler completes the pending-login-to-real-session step for
// accounts with 2FA enabled. Its routes live under /auth/2fa/* (pre-session,
// like /auth/local/login), reachable before a real session cookie exists.
type authTwoFactorHandler struct {
	service *service.Service
	limiter *localLoginLimiter
}

// RegisterRoutes mounts /auth/2fa/verify and /auth/2fa/cancel on mux.
func (h *authTwoFactorHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/auth/2fa/verify", h.verify)
	mux.HandleFunc("/auth/2fa/cancel", h.cancel)
}

// verify answers the second-factor challenge with a TOTP or recovery code and,
// on success, replaces the pending cookie with a session.
func (h *authTwoFactorHandler) verify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return
	}

	key := localLoginRateLimitKey(r)
	if !h.limiter.Allow(key) {
		w.Header().Set("Retry-After", "300")
		coretransport.SendErr(w, http.StatusTooManyRequests, "too many attempts; try again in a few minutes")
		return
	}

	pendingToken := pendingCookieValue(r)
	if pendingToken == "" {
		coretransport.SendErr(w, http.StatusUnauthorized, "no pending two-factor challenge")
		return
	}

	result, err := h.service.CompleteTwoFactorChallenge(r.Context(), pendingToken, body.Code, localClientIP(r), r.UserAgent())
	if err != nil {
		h.limiter.Failure(key)
		status := http.StatusUnauthorized
		if errors.Is(err, auth.ErrInvalidPendingLogin) {
			status = http.StatusBadRequest
		}
		coretransport.SendErr(w, status, "invalid or expired code")
		return
	}
	h.limiter.Success(key)

	clearPendingCookie(w, h.service)
	setSessionCookie(w, h.service, result.CookieValue)
	coretransport.SendJSON(w, http.StatusOK, h.service.Status(r.Context(), result.CookieValue))
}

// cancel abandons the second-factor challenge by clearing the pending cookie.
func (h *authTwoFactorHandler) cancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	clearPendingCookie(w, h.service)
	w.WriteHeader(http.StatusNoContent)
}
