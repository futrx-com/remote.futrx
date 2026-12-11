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
