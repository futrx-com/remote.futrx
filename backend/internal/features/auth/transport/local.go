package transport

import (
	"errors"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"net/http"
)

// localAuthHandler serves the local administrator's claim and password
// sign-in, both behind the failed-attempt limiter.
type localAuthHandler struct {
	service *service.Service
	logins  *localLoginLimiter
}

// RegisterRoutes mounts /auth/local/claim and /auth/local/login on mux.
func (h *localAuthHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/auth/local/claim", h.claim)
	mux.HandleFunc("/auth/local/login", h.login)
	mux.HandleFunc("/auth/local/password/initial", h.initialPassword)
	mux.HandleFunc("/auth/local/password/cancel", h.cancelPasswordChange)
}

// claim makes the caller the local administrator, authorized by the setup
// token or by an existing administrator's session, and signs them in.
func (h *localAuthHandler) claim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		SetupToken string `json:"setupToken"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	key := localClientIP(r) + "|claim"
	if !h.logins.Allow(key) {
		w.Header().Set("Retry-After", "300")
		coretransport.SendErr(w, http.StatusTooManyRequests, "too many attempts; try again in a few minutes")
		return
	}
	authorizedEmail, _ := callerEmail(r, h.service)
	user, err := h.service.ClaimLocalAdmin(r.Context(), service.ClaimRequest{
		Email:           body.Email,
		Password:        body.Password,
		SetupToken:      body.SetupToken,
		AuthorizedEmail: authorizedEmail,
	})
	if err != nil {
		h.logins.Failure(key)
		switch {
		case errors.Is(err, auth.ErrLocalAdminAlreadyClaimed):
			coretransport.SendErr(w, http.StatusConflict, err.Error())
		case errors.Is(err, auth.ErrAdminClaimUnauthorized),
			errors.Is(err, auth.ErrSetupTokenRequired):
			coretransport.SendErr(w, http.StatusForbidden, err.Error())
		case errors.Is(err, auth.ErrSetupTokenUnavailable):
			coretransport.SendErr(w, http.StatusServiceUnavailable, auth.ErrSetupTokenUnavailable.Error())
		case errors.Is(err, auth.ErrPasswordTooShort),
			errors.Is(err, auth.ErrPasswordTooLong):
			coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		default:
			coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	h.logins.Success(key)
	// A brand-new account cannot have a 2FA record yet, so claim always
	// issues a session directly rather than going through CompletePasswordLogin.
	cookieValue, err := h.service.IssueSession(r.Context(), user, auth.SignInMethodPassword, localClientIP(r), r.UserAgent())
	if err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, "failed to start session")
		return
	}
	setSessionCookie(w, h.service, cookieValue)
	coretransport.SendJSON(w, http.StatusCreated, h.service.Status(r.Context(), cookieValue))
}

// login signs the local administrator in with the password, or starts the
// second-factor challenge when two-factor is on.
func (h *localAuthHandler) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	key := localLoginRateLimitKey(r)
	if !h.logins.Allow(key) {
		w.Header().Set("Retry-After", "300")
		coretransport.SendErr(w, http.StatusTooManyRequests, "too many attempts; try again in a few minutes")
		return
	}
	result, err := h.service.CompletePasswordLogin(r.Context(), body.Email, body.Password, localClientIP(r), r.UserAgent())
	if err != nil {
		h.logins.Failure(key)
		coretransport.SendErr(w, http.StatusUnauthorized, auth.ErrInvalidCredentials.Error())
		return
	}
	h.logins.Success(key)
	if result.PasswordChangeRequired {
		setPasswordChangeCookie(w, h.service, result.PasswordChangeToken)
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"passwordChangeRequired": true})
		return
	}
	if !result.Completed {
		setPendingCookie(w, h.service, result.PendingToken)
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"twoFactorRequired": true})
		return
	}
	setSessionCookie(w, h.service, result.CookieValue)
	coretransport.SendJSON(w, http.StatusOK, h.service.Status(r.Context(), result.CookieValue))
}

// initialPassword accepts the new password of an account that signed in with
// a temporary one. It needs the password-change cookie, which exists only
// between that sign-in and this call. A bad or stale token is a 400, not a
// 401: the SPA treats every 401 as "signed out" and would drop the user from
// the form with no explanation.
func (h *localAuthHandler) initialPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	key := localClientIP(r) + "|password-initial"
	if !h.logins.Allow(key) {
		w.Header().Set("Retry-After", "300")
		coretransport.SendErr(w, http.StatusTooManyRequests, "too many attempts; try again in a few minutes")
		return
	}
	var body struct {
		NewPassword string `json:"newPassword"`
	}
	if err := readJSONBody(r, &body); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	result, err := h.service.CompleteInitialPasswordChange(r.Context(), passwordChangeCookieValue(r), body.NewPassword, localClientIP(r), r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrInvalidPasswordChange):
			h.logins.Failure(key)
			clearPasswordChangeCookie(w)
			coretransport.SendErr(w, http.StatusBadRequest, "this sign-in step expired, sign in again")
		case errors.Is(err, auth.ErrPasswordReuse),
			errors.Is(err, auth.ErrPasswordTooShort),
			errors.Is(err, auth.ErrPasswordTooLong):
			coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, auth.ErrPasswordNotChangedSessionsRevoked),
			errors.Is(err, auth.ErrPasswordChangedSessionFailed):
			coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
		default:
			coretransport.SendErr(w, http.StatusInternalServerError, auth.ErrPasswordNotChanged.Error())
		}
		return
	}
	h.logins.Success(key)
	clearPasswordChangeCookie(w)
	if !result.Completed {
		setPendingCookie(w, h.service, result.PendingToken)
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"twoFactorRequired": true})
		return
	}
	setSessionCookie(w, h.service, result.CookieValue)
	coretransport.SendJSON(w, http.StatusOK, h.service.Status(r.Context(), result.CookieValue))
}

// cancelPasswordChange abandons the set-password step ("back to sign-in").
func (h *localAuthHandler) cancelPasswordChange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	clearPasswordChangeCookie(w)
	w.WriteHeader(http.StatusNoContent)
}
