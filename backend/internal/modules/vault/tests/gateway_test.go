package tests

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/integration/upstream"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/transport"
)

// server is a vault behind its real HTTP routes, whose requests to
// https://example.com arrive at a local TLS server, and those to
// http://example.com at one without TLS.
type server struct {
	*fixture
	url string
}

func newServer(t *testing.T, handler http.HandlerFunc, change ...func(*httptest.Server)) *server {
	t.Helper()
	far := httptest.NewUnstartedServer(handler)
	for _, apply := range change {
		apply(far)
	}
	far.StartTLS()
	t.Cleanup(far.Close)
	unencrypted := httptest.NewServer(handler)
	t.Cleanup(unencrypted.Close)
	listeners := map[string]net.Listener{"example.com:443": far.Listener, "example.com:80": unencrypted.Listener}
	roots := x509.NewCertPool()
	roots.AddCert(far.Certificate())
	client := upstream.New(
		upstream.WithTLS(&tls.Config{RootCAs: roots}),
		upstream.WithDialer(func(ctx context.Context, network, address string) (net.Conn, error) {
			listener, ok := listeners[address]
			if !ok {
				return nil, fmt.Errorf("unexpected connection to %s", address)
			}
			return new(net.Dialer).DialContext(ctx, network, listener.Addr().String())
		}),
	)
	f := newFixture(t)
	// The tests' own requests stand for the container's.
	f.directory.addresses = append(f.directory.addresses, "127.0.0.1")
	mux := http.NewServeMux()
	near := httptest.NewServer(mux)
	t.Cleanup(near.Close)
	opened, err := service.Open(f.dataDir, f.keyPath, service.Dependencies{
		Projects: f.directory, Identities: f.directory, Authorizer: f.permissions, Upstream: client, BaseURL: near.URL, Audit: f.audit,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.Service = opened
	transport.NewGateway(opened).RegisterRoutes(mux)
	management := transport.New(opened)
	mux.HandleFunc("/manage/", func(w http.ResponseWriter, r *http.Request) {
		if err := management.HandleProject(w, r, projectID, member, strings.Split(strings.TrimPrefix(r.URL.Path, "/manage/"), "/")); err != nil {
			http.Error(w, "unmapped: "+err.Error(), http.StatusTeapot)
		}
	})
	return &server{fixture: f, url: near.URL}
}

func call(t *testing.T, method, url, body string, header ...string) (*http.Response, string) {
	t.Helper()
	request, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+1 < len(header); i += 2 {
		request.Header.Set(header[i], header[i+1])
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(content)
}

func TestTheGatewayOverHTTP(t *testing.T) {
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secret {
			http.Error(w, "who are you?", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/moved":
			http.Redirect(w, r, "https://evil.example/", http.StatusFound)
		case "/v1/echo":
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Cache-Control", "public")
			_, _ = io.WriteString(w, r.Method+" "+r.Host+" "+string(body)+" "+r.Header.Get("Authorization")+strings.Repeat("x", 100_000))
		}
	})
	input := newSecret()
	input.BaseURL = "https://example.com/v1"
	s.save(t, "API_TOKEN", input)
	address := s.variables(t)["API_TOKEN_URL"]

	response, body := call(t, "POST", address+"/echo", "hello")
	if response.StatusCode != 200 || !strings.HasPrefix(body, "POST example.com hello Bearer "+placeholder+"xxx") || len(body) < 100_000 {
		t.Fatalf("echo = %d %.120s", response.StatusCode, body)
	}
	if !strings.HasPrefix(response.Header.Get("Content-Security-Policy"), "sandbox") || response.Header.Get("X-Content-Type-Options") != "nosniff" ||
		response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("headers = %v", response.Header)
	}
	if response, _ := call(t, "GET", address+"/moved", ""); response.StatusCode != 302 || response.Header.Get("Location") != "https://evil.example/" {
		t.Fatalf("redirect = %d %v", response.StatusCode, response.Header)
	}
	for _, tc := range []struct {
		name, method, url string
		header            []string
		status            int
	}{
		{"TRACE", "TRACE", address + "/echo", nil, 405},
		{"browser", "GET", address + "/echo", []string{"Sec-Fetch-Site", "none", "Sec-Fetch-Mode", "navigate", "Sec-Fetch-Dest", "document"}, 403},
		{"Node.js", "GET", address + "/echo", []string{"Sec-Fetch-Mode", "cors"}, 200},
		{"outside", "GET", address + "/echo", []string{"X-Forwarded-For", "10.0.0.1, 203.0.113.7"}, 401},
		{"no token", "GET", s.url + vault.GatewayRoute, nil, 401},
		{"unknown key", "GET", strings.TrimSuffix(address, "API_TOKEN") + "OTHER/x", nil, 404},
		{"parent folder", "GET", address + "/a%2F..%2F..%2Fx", nil, 400},
	} {
		if response, body := call(t, tc.method, tc.url, "", tc.header...); response.StatusCode != tc.status {
			t.Errorf("%s = %d %s, want %d", tc.name, response.StatusCode, body, tc.status)
		}
	}
}

// An agent that never finishes its request must not keep it open on the
// server after the secret is gone.
func TestAnUnfinishedRequestEndsWithItsSecret(t *testing.T) {
	received := make(chan struct{})
	s := newServer(t, func(_ http.ResponseWriter, r *http.Request) {
		_, _ = r.Body.Read(make([]byte, 1))
		close(received)
		_, _ = io.Copy(io.Discard, r.Body)
	})
	input := newSecret()
	input.BaseURL = "https://example.com"
	s.save(t, "API_TOKEN", input)
	variables := s.variables(t)
	body, feed := io.Pipe()
	defer feed.Close()
	request, err := http.NewRequest("POST", variables["API_TOKEN_URL"]+"/batch", body)
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		if response, err := http.DefaultClient.Do(request); err == nil {
			_ = response.Body.Close()
		}
	}()
	_, _ = io.WriteString(feed, "start")
	<-received
	if err := s.Delete(context.Background(), projectID, "API_TOKEN"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the request is still open")
	}
}

func TestManagingOverHTTPNeverShowsTheValue(t *testing.T) {
	s := newServer(t, nil)
	body := `{"value":"` + secret + `","baseUrl":"https://example.com"}`
	response, saved := call(t, "PUT", s.url+"/manage/API_TOKEN", body)
	if response.StatusCode != 200 {
		t.Fatalf("save = %d %s", response.StatusCode, saved)
	}
	var secrets []vault.Secret
	response, listed := call(t, "GET", s.url+"/manage/", "")
	if err := json.Unmarshal([]byte(listed), &secrets); err != nil || response.StatusCode != 200 || len(secrets) != 1 ||
		secrets[0].AddressVariable != "API_TOKEN_URL" || secrets[0].UpdatedBy != member {
		t.Fatalf("list = %d %s", response.StatusCode, listed)
	}
	for _, text := range []string{saved, listed} {
		if strings.Contains(text, secret) || strings.Contains(text, "sealed") || strings.Contains(text, "value") {
			t.Fatalf("answer = %s", text)
		}
	}
	s.directory.plain["PLAIN"] = true
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"PUT", "API_TOKEN", strings.Replace(body, secret, "", 1), 200},
		{"PUT", "API_TOKEN", strings.Replace(strings.Replace(body, secret, "", 1), "example.com", "evil.example", 1), 400},
		{"PUT", "PLAIN", body, 409},
		{"PUT", "API_TOKEN", "{", 400},
		{"POST", "API_TOKEN", "", 405},
		{"POST", "", "", 405},
		{"DELETE", "API_TOKEN", "", 200},
		{"DELETE", "API_TOKEN", "", 404},
	} {
		if response, answer := call(t, tc.method, s.url+"/manage/"+tc.path, tc.body); response.StatusCode != tc.status {
			t.Errorf("%s %s = %d %s, want %d", tc.method, tc.path, response.StatusCode, answer, tc.status)
		}
	}
	s.permissions.denied = true
	if response, _ := call(t, "GET", s.url+"/manage/", ""); response.StatusCode != http.StatusTeapot {
		t.Fatalf("a permission error must reach the project routes, got %d", response.StatusCode)
	}
}

// The value goes unencrypted only to a site that was saved that way.
func TestAnUnencryptedSite(t *testing.T) {
	encrypted := make(chan bool, 1)
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		encrypted <- r.TLS != nil
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, "https://example.com/moved", http.StatusMovedPermanently)
			return
		}
		_, _ = io.WriteString(w, r.Host+" "+r.Header.Get("X-Key"))
	})
	for _, site := range []string{"http://example.com", "https://example.com"} {
		s.save(t, "API_TOKEN", secretFor(site))
		address := s.variables(t)["API_TOKEN_URL"]
		response, body := call(t, "GET", address+"/echo", "", "X-Key", placeholder)
		if want := "example.com " + placeholder; response.StatusCode != 200 || body != want {
			t.Errorf("%s: got %d %q, want %q", site, response.StatusCode, body, want)
		}
		if got := <-encrypted; got != strings.HasPrefix(site, "https:") {
			t.Errorf("%s: encrypted = %v", site, got)
		}
	}

	// A redirect to the encrypted address is another site, so it is passed on.
	s.save(t, "API_TOKEN", secretFor("http://example.com"))
	response, _ := call(t, "GET", s.variables(t)["API_TOKEN_URL"]+"/moved", "")
	if <-encrypted || response.StatusCode != http.StatusMovedPermanently || response.Header.Get("Location") != "https://example.com/moved" {
		t.Errorf("redirect: got %d to %q", response.StatusCode, response.Header.Get("Location"))
	}
}

func TestTheGatewayReachesOnlyPublicAddresses(t *testing.T) {
	far := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a private server was reached") }))
	defer far.Close()
	_, port, _ := net.SplitHostPort(far.Listener.Addr().String())
	hosts := []string{
		"127.0.0.1:" + port, "localhost:" + port, "[::1]:" + port, "[::ffff:127.0.0.1]:" + port, "0.0.0.0:" + port,
		"10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "224.0.0.1", "255.255.255.255",
		"[fd00::1]", "[fe80::1]", "[64:ff9b::7f00:1]", "[2002:7f00:1::]", "[::]", "[fec0::1]", "[::7f00:1]",
	}
	own, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range own {
		if network, ok := addr.(*net.IPNet); ok && !network.IP.IsLinkLocalUnicast() {
			hosts = append(hosts, net.JoinHostPort(network.IP.String(), port))
		}
	}
	for _, host := range hosts {
		f := newFixture(t)
		opened, err := service.Open(f.dataDir, f.keyPath, service.Dependencies{
			Projects: f.directory, Identities: f.directory, Authorizer: f.permissions, Upstream: upstream.New(), BaseURL: "https://remote.test", Audit: f.audit,
		})
		if err != nil {
			t.Fatal(err)
		}
		f.Service = opened
		for _, scheme := range []string{"https://", "http://"} {
			f.save(t, "API_TOKEN", secretFor(scheme+host))
			_, err = f.send(f.token(t), "API_TOKEN", "GET", "/")
			wantError(t, scheme+host, err, vault.ErrBlockedAddress)
		}
	}
}

// A real Git clones and pushes through the gateway, using the SSH address a
// repository already has, and never holds the token.
func TestGitWorksThroughTheGateway(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	run := func(dir string, env map[string]string, args ...string) (string, error) {
		command := exec.Command(git, args...)
		command.Dir = dir
		command.Env = append(os.Environ(), "HOME="+root, "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
			"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
		for name, value := range env {
			command.Env = append(command.Env, name+"="+value)
		}
		output, err := command.CombinedOutput()
		return string(output), err
	}
	must := func(output string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
	}
	bare := filepath.Join("repos", "owner", "open.git")
	must(run(root, nil, "init", "--bare", "--initial-branch=main", bare))
	must(run(root, nil, "-C", bare, "config", "http.receivepack", "true"))
	backend := &cgi.Handler{Path: git, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + filepath.Join(root, "repos"), "GIT_HTTP_EXPORT_ALL=1"}}
	chunked := false
	s := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if user, password, _ := r.BasicAuth(); user != "x-access-token" || password != secret {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		// Go's CGI server takes no chunked bodies; Git hosts do.
		if r.ContentLength < 0 {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read push: %v", err)
			}
			r.Body, r.ContentLength, r.TransferEncoding = io.NopCloser(bytes.NewReader(body)), int64(len(body)), nil
			chunked = true
		}
		backend.ServeHTTP(w, r)
	})
	s.save(t, "GIT_TOKEN", secretFor("https://example.com"))
	variables := s.variables(t)

	must(run(root, variables, "clone", "git@example.com:owner/open.git", "work"))
	work := filepath.Join(root, "work")
	// Larger than Git's post buffer, so the push is sent in chunks.
	if err := os.WriteFile(filepath.Join(work, "file"), randomBytes(3<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	must(run(work, nil, "add", "file"))
	must(run(work, nil, "commit", "-m", "first"))
	must(run(work, variables, "push", "origin", "HEAD:main"))
	if !chunked {
		t.Error("the push was not sent in chunks")
	}
	must(run(root, variables, "clone", "https://example.com/owner/open", "again"))
	if _, err := os.Stat(filepath.Join(root, "again", "file")); err != nil {
		t.Fatalf("the pushed file did not come back: %v", err)
	}
	must(run(root, variables, "ls-remote", "ssh://git@example.com/owner/open.git"))
	config, err := os.ReadFile(filepath.Join(work, ".git", "config"))
	if err != nil || strings.Contains(string(config), vault.GatewayRoute) || strings.Contains(string(config), secret) {
		t.Fatalf("the clone kept a gateway address or the token: %v\n%s", err, config)
	}
}
