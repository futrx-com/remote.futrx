package httphandlers

import (
	"context"
	"net/http"

	serviceauth "github.com/futrx-com/remote.futrx.com/internal/service/auth"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
)

func setSessionCookie(w http.ResponseWriter, auth *serviceauth.Service, cookieValue string) {
	http.SetCookie(w, &http.Cookie{
		Name: serviceauth.SessionCookieName, Value: cookieValue,
		Path: "/", Domain: auth.CookieDomain(),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
		MaxAge: int(serviceauth.SessionDuration().Seconds()),
	})
}

func setPendingCookie(w http.ResponseWriter, auth *serviceauth.Service, pendingToken string) {
	http.SetCookie(w, &http.Cookie{
		Name: serviceauth.PendingTwoFactorCookieName, Value: pendingToken,
		Path: "/", Domain: auth.CookieDomain(),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
		MaxAge: int(auth.PendingTwoFactorDuration().Seconds()),
	})
}

func clearPendingCookie(w http.ResponseWriter, auth *serviceauth.Service) {
	http.SetCookie(w, &http.Cookie{
		Name: serviceauth.PendingTwoFactorCookieName, Path: "/", Domain: auth.CookieDomain(), MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func pendingCookieValue(r *http.Request) string {
	cookie, err := r.Cookie(serviceauth.PendingTwoFactorCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// callerEmailFromRequest reads the session cookie and returns the email it
// authenticates. Useful from any handler that needs to know "who is asking
// right now" without baking auth into its parameter list.
func callerEmailFromRequest(r *http.Request, auth *serviceauth.Service) (string, error) {
	return httptransport.NewPrincipalResolver(auth).Email(r)
}

// callerStateFromRequest returns the caller email and their isAdmin flag.
// Used by per-project handlers that need both bits and don't want to call
// the auth service twice.
func callerStateFromRequest(ctx context.Context, r *http.Request, auth *serviceauth.Service) (string, bool, error) {
	return httptransport.NewPrincipalResolver(auth).EmailAndAdmin(ctx, r)
}
