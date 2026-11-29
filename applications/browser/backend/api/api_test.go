package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// service stands in for the container service; it records what it was sent.
type service struct {
	*httptest.Server
	method, path, query, token, body string
}

func newService(t *testing.T, status int, contentType, reply string) *service {
	t.Helper()
	s := &service{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.method, s.path, s.query, s.token, s.body = r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("X-Browser-Token"), string(body)
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(s.Close)
	return s
}

// backendFor returns a backend whose relay target is the test service.
func backendFor(t *testing.T, s *service) *api {
	t.Helper()
	a := newAPI(s.Client())
	if err := a.Init(applications.Instance{ContainerName: "project", Env: map[string]string{tokenKey: "secret-token"}}); err != nil {
		t.Fatal(err)
	}
	a.base = s.URL + "/"
	return a
}

func call(t *testing.T, a *api, method, path, query, body string) applications.Response {
	t.Helper()
	request := applications.Request{Method: method, Path: path, Body: []byte(body)}
	if query != "" {
		request.Query = map[string][]string{}
		for _, pair := range strings.Split(query, "&") {
			k, v, _ := strings.Cut(pair, "=")
			request.Query[k] = []string{v}
		}
	}
	response, err := a.Handle(request)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func TestRoutesRelayToTheServiceWithItsToken(t *testing.T) {
	for _, tc := range []struct {
		name, method, path, query, body, wantMethod, wantPath, wantQuery string
	}{
		{"tabs", "GET", "tabs", "", "", "GET", "/api/tabs", ""},
		{"ports", "GET", "ports", "", "", "GET", "/api/ports", ""},
		{"action", "POST", "action", "", `{"action":"new"}`, "POST", "/api/action", ""},
		{"open a live view", "POST", "session", "", `{"tab":"abc"}`, "POST", "/api/session", ""},
		{"send", "POST", "session/0123456789abcdef0123456789abcdef0123/send", "", `{"messages":[]}`, "POST", "/api/session/0123456789abcdef0123456789abcdef0123/send", ""},
		{"poll", "GET", "session/0123456789abcdef0123456789abcdef0123/recv", "after=4&wait=20000&evil=1", "", "GET", "/api/session/0123456789abcdef0123456789abcdef0123/recv", "after=4&wait=20000"},
		{"end", "DELETE", "session/0123456789abcdef0123456789abcdef0123", "", "", "DELETE", "/api/session/0123456789abcdef0123456789abcdef0123", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newService(t, 200, "application/json", `{}`)
			response := call(t, backendFor(t, s), tc.method, tc.path, tc.query, tc.body)
			if response.Status != 200 {
				t.Fatalf("status = %d, body %s", response.Status, response.Body)
			}
			if s.method != tc.wantMethod || s.path != tc.wantPath || s.query != tc.wantQuery {
				t.Fatalf("service saw %s %s?%s, want %s %s?%s", s.method, s.path, s.query, tc.wantMethod, tc.wantPath, tc.wantQuery)
			}
			if s.token != "secret-token" || s.body != tc.body {
				t.Fatalf("service saw token %q body %q", s.token, s.body)
			}
		})
	}
}

func TestBinaryFramesPassThroughUnchanged(t *testing.T) {
	frame := string([]byte{0, 0, 0, 2, '{', '}', 0xff, 0xd8, 0xff, 0xd9})
	s := newService(t, 200, "application/octet-stream", frame)
	response := call(t, backendFor(t, s), "GET", "session/0123456789abcdef0123456789abcdef0123/recv", "after=0", "")
	if string(response.Body) != frame || response.Headers["Content-Type"][0] != "application/octet-stream" {
		t.Fatalf("response = %d %v %x", response.Status, response.Headers, response.Body)
	}
}

func TestServiceErrorsKeepTheirStatus(t *testing.T) {
	s := newService(t, 404, "application/json", `{"error":"This view has ended."}`)
	response := call(t, backendFor(t, s), "GET", "session/0123456789abcdef0123456789abcdef0123/recv", "", "")
	if response.Status != 404 || !strings.Contains(string(response.Body), "ended") {
		t.Fatalf("response = %d %s", response.Status, response.Body)
	}
}

func TestSessionPathsCannotEscapeTheSessionRoute(t *testing.T) {
	s := newService(t, 200, "application/json", `{}`)
	a := backendFor(t, s)
	for _, tail := range []string{"../tabs", "0123456789abcdef0123456789abcdef0123/../../tabs", "x", "0123456789abcdef0123456789abcdef0123/other", ""} {
		response := call(t, a, "POST", "session/"+tail, "", "{}")
		if response.Status != 404 {
			t.Errorf("session/%s -> %d, want 404", tail, response.Status)
		}
	}
	if s.path != "" {
		t.Fatalf("a rejected path reached the service: %s", s.path)
	}
}

func TestUnreachableServiceIsABadGateway(t *testing.T) {
	s := newService(t, 200, "application/json", `{}`)
	a := backendFor(t, s)
	s.Close()
	if response := call(t, a, "GET", "tabs", "", ""); response.Status != http.StatusBadGateway {
		t.Fatalf("status = %d", response.Status)
	}
}

func TestInitRejectsUnsafeContainerNames(t *testing.T) {
	for _, name := range []string{"", "Project", "a/b", "a.b", "-x", "a b"} {
		if err := newAPI(http.DefaultClient).Init(applications.Instance{ContainerName: name}); err == nil {
			t.Errorf("accepted container name %q", name)
		}
	}
	if response := call(t, newAPI(http.DefaultClient), "GET", "tabs", "", ""); response.Status != http.StatusServiceUnavailable {
		t.Fatalf("an uninitialised backend answered %d", response.Status)
	}
}

func TestDescribeListsTheRoutes(t *testing.T) {
	descriptor, err := newAPI(http.DefaultClient).Describe()
	if err != nil || len(descriptor.Routes) < 7 || descriptor.APIVersion != applications.APIVersion {
		t.Fatalf("descriptor = %+v, %v", descriptor, err)
	}
}

func TestAServiceWithoutLiveViewsIsReportedAsOutOfDate(t *testing.T) {
	s := newService(t, 404, "application/json", `{"error":"Route not found."}`)
	response := call(t, backendFor(t, s), "POST", "session", "", `{"tab":"abc"}`)
	if response.Status != http.StatusConflict || !strings.Contains(string(response.Body), "out of date") {
		t.Fatalf("response = %d %s", response.Status, response.Body)
	}
	// A view that has ended is still an ordinary 404.
	ended := newService(t, 404, "application/json", `{"error":"This view has ended."}`)
	response = call(t, backendFor(t, ended), "GET", "session/0123456789abcdef0123456789abcdef0123/recv", "", "")
	if response.Status != 404 {
		t.Fatalf("an ended view answered %d", response.Status)
	}
}
