package transport

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// webGateway serves the web origins of project applications: the launch
// route /apps/<project-slug>/<application-id>/ on Remote's origin, which only
// redirects, and the <subdomain>--<project-slug>.<public-host> origins, which
// proxy to the application's service in the project container.
type webGateway struct {
	backend *backendProxy
	service *service.Service
	config  WebConfig
}

// WebConfig enables the application web origins.
type WebConfig struct {
	// PublicHost is the server's public host name the origins are named under.
	// Empty leaves the web routes unavailable.
	PublicHost string
	// BaseURL is the server's own origin: anonymous navigations are sent to it
	// to sign in, and its scheme is the one forwarded to applications.
	BaseURL string
	// Identify records who is calling on the launch route and the application
	// origins, which the auth middleware does not see. It attaches the caller
	// and actor of a valid session and lets every request through; nil leaves
	// every request anonymous.
	Identify func(http.Handler) http.Handler
	// Transport reaches the project containers. Nil uses a new transport
	// without keep-alives or a proxy for each request.
	Transport http.RoundTripper
}

// webRoutePart is a project slug or application id in a launch path.
var webRoutePart = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// handler dispatches by Host before platform path routing.
func (g *webGateway) handler(platform http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if coretransport.IsApplicationHost(r.Host, g.config.PublicHost) {
			g.identify(g.serveHost).ServeHTTP(w, r)
			return
		}
		platform.ServeHTTP(w, r)
	})
}

// serveLaunch answers the launch route once the caller is identified.
func (g *webGateway) serveLaunch(w http.ResponseWriter, r *http.Request) {
	g.identify(g.launch).ServeHTTP(w, r)
}

// identify wraps next in the configured caller identification.
func (g *webGateway) identify(next http.HandlerFunc) http.Handler {
	if g.config.Identify == nil {
		return next
	}
	return g.config.Identify(next)
}

// launch is a launch link only. Application-controlled bytes are never
// served at this path on the main Remote origin.
func (g *webGateway) launch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, applications.LaunchRoute), "/", 3)
	if len(parts) < 2 || !webRoutePart.MatchString(parts[0]) || !webRoutePart.MatchString(parts[1]) {
		http.NotFound(w, r)
		return
	}
	projects, ok := g.projects(w, r)
	if !ok {
		return
	}
	for _, project := range projects {
		if project.Slug != parts[0] {
			continue
		}
		target, available, err := g.service.ProjectWebTarget(r.Context(), project.ID, parts[1])
		if err != nil {
			http.Error(w, "application unavailable", http.StatusInternalServerError)
			return
		}
		host := coretransport.ApplicationHost(project.Slug, target.Subdomain, g.config.PublicHost)
		if !available || host == "" {
			break
		}
		if err := g.service.AuthorizeWeb(r.Context(), target.InstanceID); err != nil {
			sendAccessError(w, err)
			return
		}
		// Preserve escaped slashes in the app path, without allowing the input
		// to replace the destination authority (including paths beginning //).
		escaped := strings.SplitN(strings.TrimPrefix(r.URL.EscapedPath(), applications.LaunchRoute), "/", 3)
		path := "/"
		if len(escaped) == 3 {
			path += escaped[2]
		}
		location := g.scheme() + "://" + host + path
		if r.URL.RawQuery != "" {
			location += "?" + r.URL.RawQuery
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, location, http.StatusFound)
		return
	}
	http.NotFound(w, r)
}

// serveHost proxies a request on an application origin to the application's
// service in its project container.
func (g *webGateway) serveHost(w http.ResponseWriter, r *http.Request) {
	label, slug, named := coretransport.ApplicationProject(r.Host, g.config.PublicHost)
	if !named {
		http.NotFound(w, r)
		return
	}
	projects, ok := g.projects(w, r)
	if !ok {
		return
	}
	for _, project := range projects {
		if project.Slug != slug {
			continue
		}
		target, available, err := g.service.ProjectWebTargetBySubdomain(r.Context(), project.ID, label)
		if err != nil {
			http.Error(w, "application unavailable", http.StatusInternalServerError)
			return
		}
		if !available || target.ProjectID != project.ID || !coretransport.MatchesApplicationHost(r.Host, project.Slug, target.Subdomain, g.config.PublicHost) {
			continue
		}
		if err := g.service.AuthorizeWeb(r.Context(), target.InstanceID); err != nil {
			sendAccessError(w, err)
			return
		}
		// The host and the signed-in session select the installation. Never
		// accept an instance, project or application id from the client.
		if target.Packaged && appBackendPath(r.URL.Path) {
			g.serveBackend(w, r, target.InstanceID)
			return
		}
		upstream := &url.URL{Scheme: "http", Host: net.JoinHostPort(project.Slug+".lxd", fmt.Sprint(target.Port))}
		g.proxy(upstream).ServeHTTP(w, r)
		return
	}

	http.NotFound(w, r)
}

// appBackendPath reserves only the SDK namespace. In particular /api and
// /auth on an app origin still go to the project's own server.
func appBackendPath(path string) bool {
	return path == applications.AppBackendRoute || strings.HasPrefix(path, applications.AppBackendRoute+"/")
}

// serveBackend reuses the extension handler. The explicit header excludes
// navigations, iframes and form submits. The browser middleware also checks
// Origin and Fetch Metadata before this gateway runs.
func (g *webGateway) serveBackend(w http.ResponseWriter, r *http.Request, instance string) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Header.Get("X-Remote-Backend") != "1" || r.Header.Get("Upgrade") != "" {
		http.Error(w, "application backend request required", http.StatusForbidden)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, applications.AppBackendRoute+"/")
	if r.URL.Path == applications.AppBackendRoute {
		path = ""
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." || strings.ContainsAny(segment, "\\\x00") {
			http.Error(w, "invalid backend path", http.StatusBadRequest)
			return
		}
	}
	g.backend.serve(w, r, instance, path)
}

// projects returns the projects whose applications the caller may open. An
// anonymous navigation is sent to sign in and come back; any other anonymous
// request gets 401, and a caller who is not a registered user gets 403.
func (g *webGateway) projects(w http.ResponseWriter, r *http.Request) ([]service.WebProject, bool) {
	if g.service == nil || !g.service.ProjectVisibilityAvailable() || g.config.PublicHost == "" {
		http.Error(w, "application web routes unavailable", http.StatusServiceUnavailable)
		return nil, false
	}
	caller, signedIn := coretransport.CallerFrom(r.Context())
	if !signedIn || caller.Email == "" {
		if r.Method == http.MethodGet && r.Header.Get("Upgrade") == "" {
			returnTo := g.scheme() + "://" + r.Host + r.URL.RequestURI()
			if coretransport.IsSafeReturnTo(returnTo, g.config.BaseURL) {
				w.Header().Set("Cache-Control", "no-store")
				http.Redirect(w, r, g.config.BaseURL+"/?return_to="+url.QueryEscape(returnTo), http.StatusFound)
				return nil, false
			}
		}
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return nil, false
	}
	projects, err := g.service.WebProjects(r.Context(), caller)
	switch {
	case errors.Is(err, applications.ErrNotRegistered):
		http.Error(w, "account not authorized", http.StatusForbidden)
		return nil, false
	case err != nil:
		http.Error(w, "project access unavailable", http.StatusInternalServerError)
		return nil, false
	}
	return projects, true
}

// scheme is the scheme of the server's own origin, which application origins
// share: http only when the base URL says so.
func (g *webGateway) scheme() string {
	if base, err := url.Parse(g.config.BaseURL); err == nil && base.Scheme == "http" {
		return "http"
	}
	return "https"
}

// proxy returns the reverse proxy to upstream over the configured transport.
func (g *webGateway) proxy(upstream *url.URL) *httputil.ReverseProxy {
	proxy := newWebProxy(upstream, g.scheme())
	if g.config.Transport != nil {
		proxy.Transport = g.config.Transport
	}
	return proxy
}
