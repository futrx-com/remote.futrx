// Package api implements the Browser application's host API. The drawer runs
// inside Remote's page, and Remote's backend routes carry no WebSocket, so the
// drawer's calls arrive here as plain requests (including a long-poll for the
// live view) and are relayed to the service in the project container. The
// executable composition root lives at backend/main.go.
package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
)

const (
	// servicePort is where the browser service listens inside the container.
	servicePort = 8856
	// tokenKey is the install-time input the service and this backend share.
	tokenKey = "BROWSER_ACCESS_TOKEN"
	// relayTimeout is longer than the service's longest poll (25 s) and shorter
	// than the manifest's call timeout.
	relayTimeout = 28 * time.Second
	// maxResponse bounds one relayed response; a screencast frame is a few
	// hundred kilobytes.
	maxResponse = 16 << 20
)

var (
	containerName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	// sessionTail is what may follow session/: an id, then send or recv.
	sessionTail = regexp.MustCompile(`^[0-9a-f-]{36}(?:/(?:send|recv))?$`)
)

type api struct {
	router *applications.Router
	client *http.Client

	mu    sync.RWMutex
	base  string
	token string
}

var _ applications.Backend = (*api)(nil)

// New returns the backend. The client may be replaced in tests.
func New() applications.Backend {
	return newAPI(&http.Client{Timeout: relayTimeout})
}

func newAPI(client *http.Client) *api {
	a := &api{router: applications.NewRouter(), client: client}
	a.router.GET("tabs", "List the browser's tabs", a.get("api/tabs"))
	a.router.GET("ports", "List web servers listening in the project", a.get("api/ports"))
	a.router.POST("action", "Start the browser or act on a tab", a.post("api/action"))
	a.router.POST("session", "Open a live view of one tab", a.post("api/session"))
	a.router.POST("session/*", "Send DevTools commands to a live view", a.session(http.MethodPost))
	a.router.GET("session/*", "Long-poll a live view for events and the newest frame", a.session(http.MethodGet))
	a.router.Handle(http.MethodDelete, "session/*", "End a live view", a.session(http.MethodDelete))
	return a
}

func (a *api) Describe() (applications.Descriptor, error) {
	return applications.Descriptor{APIVersion: applications.APIVersion, Routes: a.router.Routes()}, nil
}

// Init learns which project container this install belongs to.
func (a *api) Init(instance applications.Instance) error {
	if !containerName.MatchString(instance.ContainerName) {
		return fmt.Errorf("browser: invalid container name %q", instance.ContainerName)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	// The host resolves .lxd names through the LXD bridge, as the application
	// web gateway does.
	a.base = fmt.Sprintf("http://%s.lxd:%d/", instance.ContainerName, servicePort)
	a.token = instance.Env[tokenKey]
	return nil
}

func (a *api) Handle(request applications.Request) (applications.Response, error) {
	return a.router.Serve(request), nil
}

func (a *api) get(path string) applications.Handler {
	return func(request applications.Request) applications.Response {
		return a.relay(http.MethodGet, path, request.Query, nil)
	}
}

func (a *api) post(path string) applications.Handler {
	return func(request applications.Request) applications.Response {
		return a.relay(http.MethodPost, path, nil, request.Body)
	}
}

func (a *api) session(method string) applications.Handler {
	return func(request applications.Request) applications.Response {
		tail := request.Tail("session/")
		if !sessionTail.MatchString(tail) {
			return applications.Errorf(http.StatusNotFound, "unknown live view route")
		}
		return a.relay(method, "api/session/"+tail, request.Query, request.Body)
	}
}

// relay forwards one call to the container service and returns its answer
// unchanged. Only the poll parameters are passed on as a query.
func (a *api) relay(method, path string, query map[string][]string, body []byte) applications.Response {
	a.mu.RLock()
	base, token := a.base, a.token
	a.mu.RUnlock()
	if base == "" {
		return applications.Errorf(http.StatusServiceUnavailable, "the browser is not ready")
	}
	target := base + path
	values := url.Values{}
	for _, key := range []string{"after", "wait"} {
		if v := query[key]; len(v) > 0 {
			values.Set(key, v[0])
		}
	}
	if len(values) > 0 {
		target += "?" + values.Encode()
	}
	req, err := http.NewRequest(method, target, bytes.NewReader(body))
	if err != nil {
		return applications.Errorf(http.StatusInternalServerError, "build request: %v", err)
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("X-Browser-Token", token)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return applications.Errorf(http.StatusBadGateway, "the browser service is not reachable; open the drawer again to start it")
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return applications.Errorf(http.StatusBadGateway, "read the browser service response: %v", err)
	}
	// A service from before live views existed answers 404 to this route and
	// nothing newer ever does: the container side was not updated with the
	// application (Remote re-runs the container install on install or start).
	if method == http.MethodPost && path == "api/session" && resp.StatusCode == http.StatusNotFound {
		return applications.Errorf(http.StatusConflict, "the browser service in this project is out of date; stop and start the Browser application, or reinstall it, to update it")
	}
	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return applications.Response{
		Status:  resp.StatusCode,
		Headers: map[string][]string{"Content-Type": {contentType}, "Cache-Control": {"no-store"}},
		Body:    payload,
	}
}
