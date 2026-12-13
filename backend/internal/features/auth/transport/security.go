package transport

import (
	"errors"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// securityHandler exposes the authenticated account's own 2FA
// enrollment/disable, recovery-code regeneration, the three independent
// SecurityPreferences toggles, and alert acknowledgement under
// /api/me/security/*, mirroring how the usersettings feature owns /api/me/settings.
type securityHandler struct {
	passwordChanges *localLoginLimiter
	service         *service.Service
}

// RegisterRoutes mounts the Security tab routes under /api/me/security on mux.
func (h *securityHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/me/security/password", h.handlePasswordChange)
	mux.HandleFunc("/api/me/security", h.handleSummary)
	mux.HandleFunc("/api/me/security/2fa/enroll", h.handleEnroll)
	mux.HandleFunc("/api/me/security/2fa/confirm", h.handleConfirm)
	mux.HandleFunc("/api/me/security/2fa/disable", h.handleDisable)
	mux.HandleFunc("/api/me/security/2fa/recovery-codes/regenerate", h.handleRegenerate)
	mux.HandleFunc("/api/me/security/preferences", h.handlePreferences)
	mux.HandleFunc("/api/me/security/alerts/ack", h.handleAckAlert)
}

// session returns the session the request carries.
func (h *securityHandler) session(r *http.Request) (*service.Session, error) {
	if h.service == nil {
		return nil, errors.New("auth service unavailable")
	}
	return NewSessions(h.service).current(r)
}

// requireSession returns the caller's session, or answers 401 and false when
// there is none.
func (h *securityHandler) requireSession(w http.ResponseWriter, r *http.Request) (*service.Session, bool) {
	session, err := h.session(r)
	if err != nil || session == nil {
		coretransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return nil, false
	}
	return session, true
}

// handleSummary answers GET with the caller's two-factor status, preferences,
// sign-in history, and alert.
func (h *securityHandler) handleSummary(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	summary, err := h.service.SecuritySummary(r.Context(), session.Email)
	if err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	coretransport.SendJSON(w, http.StatusOK, summary)
}

// handleEnroll starts two-factor enrollment and answers with the secret, its
// otpauth URL, and the enrollment token.
func (h *securityHandler) handleEnroll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	token, secret, otpauthURL, err := h.service.BeginTwoFactorEnrollment(r.Context(), session.Email)
	if err != nil {
		if errors.Is(err, auth.ErrTwoFactorAlreadyEnabled) {
			coretransport.SendErr(w, http.StatusConflict, err.Error())
			return
		}
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]string{
		"enrollmentToken": token,
		"secret":          secret,
		"otpauthUrl":      otpauthURL,
	})
}

// handleConfirm finishes enrollment with a code from the authenticator app and
// answers with the recovery codes, reissuing the session when needed.
func (h *securityHandler) handleConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	var body struct {
		EnrollmentToken string `json:"enrollmentToken"`
		Code            string `json:"code"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return
	}

	result, err := h.service.CompleteTwoFactorEnrollment(
		r.Context(),
		service.User{Email: session.Email, Sub: session.Sub},
		body.EnrollmentToken,
		body.Code,
		localClientIP(r),
		r.UserAgent(),
	)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrEnrollmentTokenMismatch):
			coretransport.SendErr(w, http.StatusForbidden, err.Error())
		case errors.Is(err, auth.ErrInvalidEnrollmentToken):
			coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, auth.ErrInvalidTwoFactorCode):
			coretransport.SendErr(w, http.StatusUnauthorized, err.Error())
		default:
			coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	if result.SessionCookieValue != "" {
		setSessionCookie(w, h.service, result.SessionCookieValue)
	}

	coretransport.SendJSON(w, http.StatusOK, map[string]any{"recoveryCodes": result.RecoveryCodes})
}

// handleDisable turns two-factor off after a valid code.
func (h *securityHandler) handleDisable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return
	}

	if err := h.service.CompleteTwoFactorDisable(r.Context(), session.Email, body.Code); err != nil {
		sendTwoFactorProofError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// handleRegenerate replaces the recovery codes after a valid code.
func (h *securityHandler) handleRegenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return
	}

	codes, err := h.service.RegenerateRecoveryCodes(r.Context(), session.Email, body.Code)
	if err != nil {
		sendTwoFactorProofError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

// sendTwoFactorProofError answers a failed two-factor proof with the status
// that matches its error.
func sendTwoFactorProofError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrTwoFactorNotEnabled):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, auth.ErrInvalidTwoFactorCode):
		coretransport.SendErr(w, http.StatusUnauthorized, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}

// handlePreferences changes the caller's security preferences, reissuing the
// session when the change needs it.
func (h *securityHandler) handlePreferences(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	var update service.SecurityPreferencesUpdate
	if err := readJSONBody(r, &update); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return
	}

	result, err := h.service.UpdateSecurityPreferences(
		r.Context(),
		service.User{Email: session.Email, Sub: session.Sub},
		update,
		localClientIP(r),
		r.UserAgent(),
	)
	if result.SessionCookieValue != "" {
		setSessionCookie(w, h.service, result.SessionCookieValue)
	}
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, auth.ErrRecoveryCodeAlertRequiresTwoFactor) {
			status = http.StatusBadRequest
		}
		coretransport.SendErr(w, status, err.Error())
		return
	}
	coretransport.SendJSON(w, http.StatusOK, result.Summary)
}

// handleAckAlert acknowledges the caller's recovery-code alert.
func (h *securityHandler) handleAckAlert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	if err := h.service.AckSecurityAlert(r.Context(), session.Email); err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePasswordChange checks the session and limits failed attempts per account and IP.
func (h *securityHandler) handlePasswordChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	session, ok := h.requireSession(w, r)
	if !ok {
		return
	}
	key := localClientIP(r) + "|" + session.Email + "|password-change"
	if !h.passwordChanges.Allow(key) {
		w.Header().Set("Retry-After", "300")
		coretransport.SendErr(w, http.StatusTooManyRequests, "too many attempts; try again in a few minutes")
		return
	}
	var body *struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
		Code            string `json:"code"`
	}
	if err := readJSONBody(r, &body); err != nil || body == nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	cookieValue, err := h.service.ChangePassword(r.Context(), service.User{Email: session.Email, Sub: session.Sub},
		service.PasswordChange{Current: body.CurrentPassword, New: body.NewPassword, Code: body.Code},
		localClientIP(r), r.UserAgent())
	if err != nil {
		status, message := http.StatusInternalServerError, auth.ErrPasswordNotChanged.Error()
		switch {
		case errors.Is(err, auth.ErrPasswordSignInUnavailable):
			status, message = http.StatusConflict, auth.ErrPasswordSignInUnavailable.Error()
		case errors.Is(err, auth.ErrLocalAdminCredentialChanged), errors.Is(err, auth.ErrAccountCredentialChanged):
			status, message = http.StatusConflict, "password was changed elsewhere; reload and try again"
		case errors.Is(err, auth.ErrCurrentPasswordIncorrect):
			h.passwordChanges.Failure(key)
			status, message = http.StatusForbidden, auth.ErrCurrentPasswordIncorrect.Error()
		case errors.Is(err, auth.ErrInvalidTwoFactorCode), errors.Is(err, auth.ErrTwoFactorCodeReused):
			h.passwordChanges.Failure(key)
			status, message = http.StatusForbidden, auth.ErrInvalidTwoFactorCode.Error()
		case errors.Is(err, auth.ErrTwoFactorCodeRequired), errors.Is(err, auth.ErrPasswordReuse),
			errors.Is(err, auth.ErrPasswordTooShort), errors.Is(err, auth.ErrPasswordTooLong):
			status, message = http.StatusBadRequest, err.Error()
		case errors.Is(err, auth.ErrPasswordNotChangedSessionsRevoked):
			message = auth.ErrPasswordNotChangedSessionsRevoked.Error()
		case errors.Is(err, auth.ErrPasswordChangedSessionFailed):
			message = auth.ErrPasswordChangedSessionFailed.Error()
		}
		coretransport.SendErr(w, status, message)
		return
	}
	h.passwordChanges.Success(key)
	setSessionCookie(w, h.service, cookieValue)
	coretransport.SendJSON(w, http.StatusOK, h.service.Status(r.Context(), cookieValue))
}
