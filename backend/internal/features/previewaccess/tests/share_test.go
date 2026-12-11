package tests

import (
	"net/http"
	"strings"
	"testing"
	"time"

	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/previewaccess"
	"github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/service"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
)

// TestVerifyAcceptsShareTokenAndIssuesScopedCookie pins the first-visit
// exchange: a valid token becomes a redirect that both sets the share cookie
// and drops the token from the URL.
func TestVerifyAcceptsShareTokenAndIssuesScopedCookie(t *testing.T) {
	mux, auth, shares := newShareMux(t)
	shares.grant = projectshareservice.AuthorizationGrant{
		ID:        "1f2e3d4c",
		ExpiresAt: time.Now().Add(24 * time.Hour).UnixMilli(),
	}
	shares.validToken = "good-token"

	rec := verifyRequest(t, mux, verifyPreviewHost, "/dashboard?share=good-token&keep=1", nil)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d (forward_auth only relays non-2xx responses)", rec.Code, http.StatusFound)
	}
	location := rec.Header().Get("Location")
	if strings.Contains(location, "share=") {
		t.Fatalf("Location = %q, want the token stripped", location)
	}
	if want := "https://" + verifyPreviewHost + "/dashboard?keep=1"; location != want {
		t.Fatalf("Location = %q, want %q", location, want)
	}

	cookie := responseCookie(rec, previewaccess.ShareCookieName)
	if cookie == nil {
		t.Fatal("no share cookie was set")
	}
	if cookie.Domain != "" {
		t.Fatalf("cookie Domain = %q, want host-only so it cannot reach other hosts", cookie.Domain)
	}
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie flags = %#v, want HttpOnly, Secure, SameSite=Lax", cookie)
	}
	pass, err := auth.VerifySharePass(cookie.Value)
	if err != nil {
		t.Fatalf("VerifySharePass: %v", err)
	}
	if pass.Slug != verifyProjectSlug || pass.Port != 3000 || pass.ShareID != "1f2e3d4c" {
		t.Fatalf("pass = %#v, want it bound to this slug, port, and share", pass)
	}
}

// TestVerifyAcceptsShareCookieOnLaterRequests covers the steady state, where
// the visitor no longer carries a token.
func TestVerifyAcceptsShareCookieOnLaterRequests(t *testing.T) {
	mux, auth, shares := newShareMux(t)
	shares.allows = true
	pass := auth.SignSharePass(authservice.SharePass{
		Slug:    verifyProjectSlug,
		Port:    3000,
		ShareID: "1f2e3d4c",
		Exp:     time.Now().Add(time.Hour).Unix(),
	})

	rec := verifyRequest(t, mux, verifyPreviewHost, "/assets/app.js", &http.Cookie{
		Name: previewaccess.ShareCookieName, Value: pass,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if responseCookie(rec, previewaccess.ShareCookieName) != nil {
		t.Fatal("the steady-state path re-issued the share cookie")
	}
}

// TestVerifyRejectsShareAttempts covers share links and passes that must not
// admit a visitor: wrong tokens, hosts and ports that take no share links,
// passes minted for another project or port, revoked links, and forgeries.
func TestVerifyRejectsShareAttempts(t *testing.T) {
	validPass := func(slug string, port int) *http.Cookie {
		auth := newAuth(t, userDirectory{})
		return &http.Cookie{
			Name: previewaccess.ShareCookieName,
			Value: auth.SignSharePass(authservice.SharePass{
				Slug: slug, Port: port, ShareID: "1f2e3d4c",
				Exp: time.Now().Add(time.Hour).Unix(),
			}),
		}
	}

	tests := []struct {
		name       string
		host       string
		uri        string
		cookie     *http.Cookie
		validToken string
		allows     bool
	}{
		{
			name: "unknown token",
			host: verifyPreviewHost, uri: "/?share=wrong", validToken: "good-token",
		},
		{
			name: "no token and no cookie",
			host: verifyPreviewHost, uri: "/",
		},
		{
			name: "browser DevTools port is never shareable",
			host: verifyProjectSlug + "--9222.dev." + verifyBaseHost,
			uri:  "/vnc.html?share=good-token", validToken: "good-token",
		},
		{
			name: "unrelated host ignores share tokens",
			host: "other." + verifyBaseHost,
			uri:  "/?share=good-token", validToken: "good-token",
		},
		{
			name: "main application ignores share tokens",
			host: verifyBaseHost, uri: "/?share=good-token", validToken: "good-token",
		},
		{
			name: "preview host on another base domain",
			host: verifyProjectSlug + "--3000.dev.attacker.test",
			uri:  "/?share=good-token", validToken: "good-token",
		},
		{
			name: "cookie minted for another project",
			host: verifyPreviewHost, uri: "/",
			cookie: validPass("beta", 3000), allows: true,
		},
		{
			name: "cookie minted for another port",
			host: verifyPreviewHost, uri: "/",
			cookie: validPass(verifyProjectSlug, 5173), allows: true,
		},
		{
			name: "cookie for a revoked link",
			host: verifyPreviewHost, uri: "/",
			cookie: validPass(verifyProjectSlug, 3000), allows: false,
		},
		{
			name: "forged cookie",
			host: verifyPreviewHost, uri: "/",
			cookie: &http.Cookie{Name: previewaccess.ShareCookieName, Value: "bogus.signature"},
			allows: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mux, _, shares := newShareMux(t)
			shares.validToken = test.validToken
			shares.allows = test.allows
			shares.grant = projectshareservice.AuthorizationGrant{
				ID:        "1f2e3d4c",
				ExpiresAt: time.Now().Add(time.Hour).UnixMilli(),
			}

			rec := verifyRequest(t, mux, test.host, test.uri, test.cookie)

			if rec.Code == http.StatusOK {
				t.Fatal("status = 200, want the request refused")
			}
			if responseCookie(rec, previewaccess.ShareCookieName) != nil {
				t.Fatal("a share cookie was issued for a refused request")
			}
			if rec.Code == http.StatusFound {
				location := rec.Header().Get("Location")
				if !strings.HasPrefix(location, "https://"+verifyBaseHost+"/") {
					t.Fatalf("Location = %q, want the platform login page", location)
				}
			}
		})
	}
}

// newShareMux serves /auth/verify for a caller no project or directory
// admits, so only a share link can let a request through. It returns the auth
// service that signs share passes and the share stub each test configures.
func newShareMux(t *testing.T) (*http.ServeMux, *authservice.Service, *shareAuthorizerStub) {
	t.Helper()
	auth := newAuth(t, userDirectory{})
	shares := &shareAuthorizerStub{}
	return verifyMux(service.New(auth, projectDirectory{}, service.WithShares(shares))), auth, shares
}
