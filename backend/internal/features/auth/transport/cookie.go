package transport

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"net/http"
)

// setSessionCookie sets the platform session cookie on the base domain for the
// life of a session.
func setSessionCookie(w http.ResponseWriter, svc *service.Service, cookieValue string) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.SessionCookieName, Value: cookieValue,
		Path: "/", Domain: svc.CookieDomain(),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
		MaxAge: int(service.SessionDuration().Seconds()),
	})
}

// setPendingCookie sets the short-lived cookie that carries a pending login
// to the second-factor challenge.
func setPendingCookie(w http.ResponseWriter, svc *service.Service, pendingToken string) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.PendingTwoFactorCookieName, Value: pendingToken,
		Path: "/", Domain: svc.CookieDomain(),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
		MaxAge: int(svc.PendingTwoFactorDuration().Seconds()),
	})
}

// clearPendingCookie removes the pending-login cookie.
func clearPendingCookie(w http.ResponseWriter, svc *service.Service) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.PendingTwoFactorCookieName, Path: "/", Domain: svc.CookieDomain(), MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

// pendingCookieValue returns the pending-login token the request carries, or
// "" when it carries none.
func pendingCookieValue(r *http.Request) string {
	cookie, err := r.Cookie(auth.PendingTwoFactorCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// setPasswordChangeCookie is deliberately host-only (no Domain): the browser
// never sends it to project or application hosts, so the reverse proxy needs
// no rule to strip it, and the Path keeps it off every other endpoint of the
// platform itself.
func setPasswordChangeCookie(w http.ResponseWriter, svc *service.Service, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.PasswordChangeCookieName, Value: token,
		Path:     auth.PasswordChangeCookiePath,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
		MaxAge: int(svc.PasswordChangeDuration().Seconds()),
	})
}

// clearPasswordChangeCookie expires the pending first-login cookie.
func clearPasswordChangeCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: auth.PasswordChangeCookieName, Path: auth.PasswordChangeCookiePath, MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

// passwordChangeCookieValue reads the pending first-login token.
func passwordChangeCookieValue(r *http.Request) string {
	cookie, err := r.Cookie(auth.PasswordChangeCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}
