package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/backendhost"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// These tests compile and run a real backend process, because the parts most
// likely to break — the generated module, the handshake, the RPC shapes — are
// exactly the parts a mock would replace. Every test gets its own host root,
// removed with the test, and every root shares the Go toolchain's own build
// cache, so only the first compile of a dependency ever pays for it.

// hostTestBackendSource is a Go fixture for the development builder and
// process host.
const hostTestBackendSource = `package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
	"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc"
)

type backend struct{ instance applications.Instance }

func (b *backend) Describe() (applications.Descriptor, error) {
	return applications.Descriptor{
		Name:       "test",
		Version:    "1",
		APIVersion: applications.APIVersion,
		Routes:     []applications.Route{{Method: "GET", Path: "pid"}},
	}, nil
}

func (b *backend) Init(instance applications.Instance) error {
	b.instance = instance
	return nil
}

func (b *backend) Handle(request applications.Request) (applications.Response, error) {
	switch request.Path {
	case "secrets":
		ctx := context.Background()
		vault := request.Secrets()
		if vault == nil { return applications.Text(403, "no grant"), nil }
		items, err := vault.List(ctx)
		if err != nil || len(items) != 1 { return applications.Text(502, "list failed"), nil }
		accounts, err := vault.Mail().Do(ctx, applications.MailRequest{Action: "accounts"})
		if err != nil || len(accounts.Accounts) != 1 { return applications.Text(502, "mail failed"), nil }
		site, err := vault.HTTP(ctx, applications.SecretHTTPRequest{Key:items[0].Key, Method:"GET"})
		if err != nil { return applications.Text(502, err.Error()), nil }
		conn, err := vault.Dial(ctx, "DATA")
		if err != nil { return applications.Text(502, "dial failed"), nil }
		defer conn.Close()
		if _,err := io.WriteString(conn,"ping"); err != nil { return applications.Text(502, "write failed"), nil }
		reply := make([]byte,4)
		if _,err := io.ReadFull(conn,reply); err != nil { return applications.Text(502, "read failed"), nil }
		return applications.Text(200, accounts.Accounts[0].ID+"/"+string(site.Body)+"/"+string(reply)), nil
	case "mail":
		if request.Mail() == nil {
			return applications.Text(http.StatusForbidden, "missing"), nil
		}
		result, err := request.Mail().Do(context.Background(), applications.MailRequest{Action: "accounts"})
		if err != nil {
			return applications.Text(http.StatusBadGateway, err.Error()), nil
		}
		return applications.Text(http.StatusOK, result.Accounts[0].ID), nil
	case "pid":
		return applications.JSON(http.StatusOK, map[string]any{
			"pid":      os.Getpid(),
			"instance": b.instance.ID,
			"project":  b.instance.ProjectID,
			"env":      b.instance.Env,
			"caller":   request.Caller.Email,
			"admin":    request.Caller.IsAdmin,
			"query":    request.QueryValue("q"),
			"body":     string(request.Body),
		}), nil
	case "write":
		path := filepath.Join(b.instance.DataDir, "kept.txt")
		if err := os.WriteFile(path, request.Body, 0o600); err != nil {
			return applications.Errorf(http.StatusInternalServerError, "%v", err), nil
		}
		return applications.Text(http.StatusOK, path), nil
	case "read":
		data, err := os.ReadFile(filepath.Join(b.instance.DataDir, "kept.txt"))
		if err != nil {
			return applications.Errorf(http.StatusNotFound, "%v", err), nil
		}
		return applications.Text(http.StatusOK, string(data)), nil
	case "boom":
		panic("deliberate")
	case "slow":
		select {}
	}
	return applications.Errorf(http.StatusNotFound, "no route %q", request.Path), nil
}

func main() { rpc.Serve(&backend{}) }
`

// hostWrongVersionSource reports a contract version the host does not speak.
const hostWrongVersionSource = `package main

import (
	"github.com/futrx-com/remote.futrx.com/pkg/applications"
	"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc"
)

type backend struct{}

func (backend) Describe() (applications.Descriptor, error) {
	return applications.Descriptor{Name: "old", APIVersion: applications.APIVersion + 1}, nil
}
func (backend) Init(applications.Instance) error { return nil }
func (backend) Handle(applications.Request) (applications.Response, error) {
	return applications.Response{}, nil
}

func main() { rpc.Serve(backend{}) }
`

// hostHangingInitSource never returns from Init.
const hostHangingInitSource = `package main

import (
	"github.com/futrx-com/remote.futrx.com/pkg/applications"
	"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc"
)

type backend struct{}

func (backend) Describe() (applications.Descriptor, error) {
	return applications.Descriptor{APIVersion: applications.APIVersion}, nil
}
func (backend) Init(applications.Instance) error { select {} }
func (backend) Handle(applications.Request) (applications.Response, error) {
	return applications.Response{}, nil
}

func main() { rpc.Serve(backend{}) }
`

// hostFailingDescribeSource cannot describe itself.
const hostFailingDescribeSource = `package main

import (
	"errors"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
	"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc"
)

type backend struct{}

func (backend) Describe() (applications.Descriptor, error) {
	return applications.Descriptor{}, errors.New("describe refused")
}
func (backend) Init(applications.Instance) error { return nil }
func (backend) Handle(applications.Request) (applications.Response, error) {
	return applications.Response{}, nil
}

func main() { rpc.Serve(backend{}) }
`

// hostCatalog is a catalog whose sources a test may replace, as package
// replacement does to the registry.
type hostCatalog struct {
	mu      sync.Mutex
	sources map[string]fs.FS
}

func hostCatalogOf(sources map[string]fs.FS) *hostCatalog {
	if sources == nil {
		sources = map[string]fs.FS{}
	}
	return &hostCatalog{sources: sources}
}

func (c *hostCatalog) BackendSource(applicationID string) (fs.FS, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	source, ok := c.sources[applicationID]
	return source, ok
}

func (c *hostCatalog) set(applicationID string, source fs.FS) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sources[applicationID] = source
}

// hostHookFS runs hook once, the first time the builder reads the source.
type hostHookFS struct {
	fs.FS
	once *sync.Once
	hook func()
}

func (f hostHookFS) Open(name string) (fs.File, error) {
	f.once.Do(f.hook)
	return f.FS.Open(name)
}

func hostSourceFS(main string) fs.FS {
	return fstest.MapFS{"main.go": &fstest.MapFile{Data: []byte(main)}}
}

// hostGoToolOverride mirrors the application edge's configuration injection.
// It keeps the tests able to select a wrapper toolchain without teaching the
// production integration how to read environment variables.
func hostGoToolOverride() string {
	return os.Getenv("REMOTE_APPLICATION_GO")
}

// hostFindGoTool locates a toolchain where the builder would look for one.
func hostFindGoTool(configured string) (string, error) {
	if configured = strings.TrimSpace(configured); configured != "" {
		if _, err := os.Stat(configured); err != nil {
			return "", fmt.Errorf("REMOTE_APPLICATION_GO=%s is not executable", configured)
		}
		return configured, nil
	}
	if path, err := exec.LookPath("go"); err == nil {
		return path, nil
	}
	for _, candidate := range hostGoToolCandidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("no Go toolchain found")
}

// hostGoToolCandidates are the fixed places the builder falls back to.
var hostGoToolCandidates = []string{"/usr/local/go/bin/go", "/usr/lib/go/bin/go"}

// hostRequireToolchain skips a test that compiles a real backend when there
// is no toolchain to compile it with.
func hostRequireToolchain(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("compiles a backend with the Go toolchain")
	}
	if _, err := hostFindGoTool(hostGoToolOverride()); err != nil {
		t.Skipf("no Go toolchain available: %v", err)
	}
}

var (
	hostGoCacheOnce sync.Once
	hostGoCache     string
)

// hostRoot returns a host root for one test, removed with it. Its build cache
// is the toolchain's own GOCACHE, which is safe to share between processes
// and keeps a fresh root from recompiling go-plugin and its dependencies.
func hostRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	hostGoCacheOnce.Do(func() {
		tool, err := hostFindGoTool(hostGoToolOverride())
		if err != nil {
			return
		}
		output, err := exec.Command(tool, "env", "GOCACHE").Output()
		if err != nil {
			return
		}
		if dir := strings.TrimSpace(string(output)); filepath.IsAbs(dir) {
			hostGoCache = dir
		}
	})
	if hostGoCache != "" {
		if err := os.Symlink(hostGoCache, filepath.Join(root, "build-cache")); err != nil {
			t.Fatalf("share the Go build cache: %v", err)
		}
	}
	return root
}

// hostNewHost builds a host that compiles with the real toolchain over a
// fresh root.
func hostNewHost(t *testing.T, catalog backendhost.SourceCatalog, options backendhost.Options) (*backendhost.Host, string) {
	t.Helper()
	hostRequireToolchain(t)
	root := hostRoot(t)
	options.GoTool = hostGoToolOverride()
	options.Environ = os.Environ
	host := backendhost.NewDevelopment(root, catalog, options)
	t.Cleanup(host.Shutdown)
	return host, root
}

func hostInstance(applicationID, instanceID string) api.Instance {
	return api.Instance{
		ID:                 instanceID,
		ApplicationID:      applicationID,
		ApplicationName:    "Test Application",
		ApplicationVersion: "2.4.0",
		Scope:              applications.ScopeProject,
		ProjectID:          "project-1",
		Env:                map[string]string{"TOKEN": "secret-value"},
	}
}

func hostCall(t *testing.T, host *backendhost.Host, instance api.Instance, request api.Request) api.Response {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	response, err := host.Call(ctx, instance, request)
	if err != nil {
		t.Fatalf("call %q: %v", request.Path, err)
	}
	return response
}

func TestHostMailCallbackIsScopedToOneCall(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"inbox": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	instance := hostInstance("inbox", "inbox-1")
	request := api.Request{Path: "mail", Method: "POST"}
	call := func(id string) api.MailFunc {
		return func(_ context.Context, in api.MailRequest) (api.MailResult, error) {
			if in.Action != "accounts" || id == "" {
				return api.MailResult{}, errors.New("private provider details")
			}
			return api.MailResult{Accounts: []api.MailAccount{{ID: id}}}, nil
		}
	}
	for _, id := range []string{"a", "b"} {
		response := hostCall(t, host, instance, request.WithMail(call(id)))
		if response.Status != 200 || string(response.Body) != id {
			t.Fatalf("mail response = %d %q", response.Status, response.Body)
		}
	}
	if response := hostCall(t, host, instance, request); response.Status != 403 {
		t.Fatal("a later call inherited mail access")
	}
	response := hostCall(t, host, instance, request.WithMail(call("")))
	if response.Status != 502 || string(response.Body) != api.ErrMailUnavailable.Error() {
		t.Fatalf("provider error was not sanitized: %d %q", response.Status, response.Body)
	}
}

func hostPID(t *testing.T, response api.Response) int {
	t.Helper()
	var body struct {
		PID int `json:"pid"`
	}
	if err := json.Unmarshal(response.Body, &body); err != nil {
		t.Fatalf("decode pid response %q: %v", response.Body, err)
	}
	if body.PID == 0 {
		t.Fatalf("pid response = %s", response.Body)
	}
	return body.PID
}

// hostProcessAlive reports whether a backend process still exists. The host
// reaps the processes it kills, so a stopped backend's pid is gone.
func hostProcessAlive(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return process.Signal(syscall.Signal(0)) == nil
}

func TestHostCompilesAndServesABackend(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	spec := hostInstance("test-application", "instance-1")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	descriptor, err := host.Ensure(ctx, spec)
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if descriptor.Name != "Test Application" || descriptor.Version != "2.4.0" || descriptor.APIVersion != api.APIVersion {
		t.Fatalf("descriptor = %+v", descriptor)
	}
	if len(descriptor.Routes) != 1 || descriptor.Routes[0].Path != "pid" {
		t.Errorf("routes = %+v", descriptor.Routes)
	}
	if descriptor.PublishesEvents || descriptor.SubscribesEvents {
		t.Errorf("a backend with no event capability reports %+v", descriptor)
	}

	response := hostCall(t, host, spec, api.Request{
		Method: "POST",
		Path:   "pid",
		Query:  map[string][]string{"q": {"asked"}},
		Body:   []byte("payload"),
		Caller: api.Caller{Email: "admin@example.com", IsAdmin: true},
	})
	if response.Status != 200 {
		t.Fatalf("status = %d, body %s", response.Status, response.Body)
	}
	// The backend sees the instance it was initialized with and the caller the
	// service stamped, including the install's secret env — that combination is
	// the whole reason a backend can do anything useful.
	for _, want := range []string{
		`"instance":"instance-1"`,
		`"project":"project-1"`,
		`"caller":"admin@example.com"`,
		`"admin":true`,
		`"query":"asked"`,
		`"body":"payload"`,
		`"TOKEN":"secret-value"`,
	} {
		if !strings.Contains(string(response.Body), want) {
			t.Errorf("response %s does not contain %s", response.Body, want)
		}
	}
}

// One process per instance is the contract the whole module rests on: state a
// backend keeps between requests is only meaningful if the process is the same.
func TestHostReusesOneProcessPerInstance(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	spec := hostInstance("test-application", "instance-reuse")

	first := string(hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"}).Body)
	second := string(hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"}).Body)
	if first != second {
		t.Errorf("two calls hit different processes:\n%s\n%s", first, second)
	}

	other := hostInstance("test-application", "instance-other")
	third := string(hostCall(t, host, other, api.Request{Method: "GET", Path: "pid"}).Body)
	if third == first {
		t.Error("two instances share one process; they must not")
	}
}

// Callers that reach a stopped instance at the same moment share one launch
// rather than each starting, and then orphaning, a process of their own.
func TestHostConcurrentFirstCallsShareOneLaunch(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	spec := hostInstance("test-application", "instance-first-calls")

	const callers = 6
	pids := make(chan int, callers)
	failures := make(chan error, callers)
	var group sync.WaitGroup
	for range callers {
		group.Add(1)
		go func() {
			defer group.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			response, err := host.Call(ctx, spec, api.Request{Method: "GET", Path: "pid"})
			if err != nil {
				failures <- err
				return
			}
			var body struct {
				PID int `json:"pid"`
			}
			if err := json.Unmarshal(response.Body, &body); err != nil {
				failures <- err
				return
			}
			pids <- body.PID
		}()
	}
	group.Wait()
	close(pids)
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	seen := map[int]bool{}
	for pid := range pids {
		seen[pid] = true
	}
	if len(seen) != 1 {
		t.Fatalf("concurrent first calls reached %d processes, want 1: %v", len(seen), seen)
	}
}

func TestHostStopEndsTheProcessAndCallRestartsIt(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	spec := hostInstance("test-application", "instance-restart")

	before := hostPID(t, hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"}))
	if err := host.Stop(context.Background(), spec.ID); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if hostProcessAlive(before) {
		t.Errorf("stop left process %d running", before)
	}
	// A call after a stop starts the backend again rather than failing, which is
	// what lets installed backends survive a server restart with no sweep.
	after := hostPID(t, hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"}))
	if before == after {
		t.Errorf("stop did not end the process: %d", after)
	}
}

// The server stops every backend on its way out so none outlives it.
func TestHostShutdownStopsEveryBackend(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	first := hostPID(t, hostCall(t, host, hostInstance("test-application", "instance-a"), api.Request{Path: "pid"}))
	second := hostPID(t, hostCall(t, host, hostInstance("test-application", "instance-b"), api.Request{Path: "pid"}))

	host.Shutdown()

	for _, pid := range []int{first, second} {
		if hostProcessAlive(pid) {
			t.Errorf("backend %d outlived shutdown", pid)
		}
	}
}

// A stopping server reaches Shutdown twice: from its signal handler and from
// main's deferred cleanup. Whichever call returns first, no backend may still
// be running then, or the process exits and leaves it behind.
func TestHostConcurrentShutdownsEachWaitForEveryBackend(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	var pids []int
	for _, id := range []string{"instance-a", "instance-b", "instance-c"} {
		pids = append(pids, hostPID(t, hostCall(t, host, hostInstance("test-application", id), api.Request{Path: "pid"})))
	}

	const callers = 4
	release := make(chan struct{})
	survivors := make(chan []int, callers)
	for range callers {
		go func() {
			<-release
			host.Shutdown()
			var running []int
			for _, pid := range pids {
				if hostProcessAlive(pid) {
					running = append(running, pid)
				}
			}
			survivors <- running
		}()
	}
	close(release)
	for range callers {
		if running := <-survivors; len(running) > 0 {
			t.Errorf("a Shutdown returned while backends %v were still running", running)
		}
	}
}

func TestHostInvalidatesOnlyProcessesFromTheReplacedApplication(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{
		"test-application":  hostSourceFS(hostTestBackendSource),
		"other-application": hostSourceFS(hostTestBackendSource),
	}), backendhost.Options{})
	replaced := hostInstance("test-application", "instance-invalidated")
	other := hostInstance("other-application", "instance-unrelated")

	before := hostPID(t, hostCall(t, host, replaced, api.Request{Method: "GET", Path: "pid"}))
	otherBefore := hostPID(t, hostCall(t, host, other, api.Request{Method: "GET", Path: "pid"}))

	host.InvalidateApplication(replaced.ApplicationID)
	// Invalidation waits for the processes it terminates, so the replaced
	// application's process is gone by the time it returns.
	if hostProcessAlive(before) {
		t.Fatal("invalidated process is still running")
	}
	if !hostProcessAlive(otherBefore) {
		t.Fatal("unrelated application process was invalidated")
	}

	after := hostPID(t, hostCall(t, host, replaced, api.Request{Method: "GET", Path: "pid"}))
	otherAfter := hostPID(t, hostCall(t, host, other, api.Request{Method: "GET", Path: "pid"}))
	if after == before {
		t.Fatalf("invalidated application reused pid %d", after)
	}
	if otherAfter != otherBefore {
		t.Fatalf("unrelated application moved from pid %d to %d", otherBefore, otherAfter)
	}
}

// A launch that began from the application's old package must not be
// published once the package is replaced: the replacement is what serves.
func TestLaunchCannotSurviveApplicationInvalidation(t *testing.T) {
	replacement := hostSourceFS(strings.Replace(hostTestBackendSource,
		`"pid":      os.Getpid(),`, `"pid":      os.Getpid(), "package": "replacement",`, 1))
	catalog := hostCatalogOf(nil)
	host, _ := hostNewHost(t, catalog, backendhost.Options{})
	spec := hostInstance("test-application", "instance-stale-launch")

	// This launch begins under the original package; package replacement swaps
	// the source and invalidates the application while it is being built.
	catalog.set(spec.ApplicationID, hostHookFS{
		FS:   hostSourceFS(hostTestBackendSource),
		once: &sync.Once{},
		hook: func() {
			catalog.set(spec.ApplicationID, replacement)
			host.InvalidateApplication(spec.ApplicationID)
		},
	})

	response := hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"})
	if !strings.Contains(string(response.Body), `"package":"replacement"`) {
		t.Fatalf("the launch begun before invalidation was published: %s", response.Body)
	}
	if hostPID(t, response) == 0 {
		t.Fatal("current generation did not launch")
	}
}

func TestHostRestartsWhenInstanceConfigurationChanges(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	spec := hostInstance("test-application", "instance-reconfigured")

	first := hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"})
	before := hostPID(t, first)
	spec.ProjectID = "project-2"
	second := hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"})
	after := hostPID(t, second)

	if after == before {
		t.Fatalf("changed configuration reused pid %d", after)
	}
	if hostProcessAlive(before) {
		t.Errorf("the process initialized with the old configuration is still running")
	}
	if !strings.Contains(string(second.Body), `"project":"project-2"`) {
		t.Fatalf("backend kept stale initialization: %s", second.Body)
	}
}

// Stop keeps a backend's data; only Remove discards it. That split is what
// makes stop and start safe to use freely on an app someone relies on.
func TestStopKeepsBackendDataAndRemoveDiscardsIt(t *testing.T) {
	host, root := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	spec := hostInstance("test-application", "instance-data")

	written := hostCall(t, host, spec, api.Request{
		Method: "POST", Path: "write", Body: []byte("durable"),
	})
	if written.Status != 200 {
		t.Fatalf("write: %s", written.Body)
	}
	dataDir := filepath.Dir(string(written.Body))
	if want := filepath.Join(root, "data", spec.ID); dataDir != want {
		t.Errorf("backend data directory = %s, want %s", dataDir, want)
	}
	if err := host.Stop(context.Background(), spec.ID); err != nil {
		t.Fatalf("stop: %v", err)
	}
	read := hostCall(t, host, spec, api.Request{Method: "GET", Path: "read"})
	if string(read.Body) != "durable" {
		t.Errorf("after stop, read = %q (%d)", read.Body, read.Status)
	}

	for _, invalid := range []string{"", ".", "..", "nested/path"} {
		if err := host.Remove(t.Context(), invalid); err == nil {
			t.Fatalf("accepted invalid removal target %q", invalid)
		}
	}
	if err := host.Remove(context.Background(), spec.ID); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
		t.Errorf("data directory %s survived uninstall", dataDir)
	}
	gone := hostCall(t, host, spec, api.Request{Method: "GET", Path: "read"})
	if gone.Status != 404 {
		t.Errorf("after remove, read = %d %s", gone.Status, gone.Body)
	}
}

// A panicking route must cost one request, not the process. Every other
// request in flight on that backend depends on it.
func TestPanickingRouteFailsOneCallAndKeepsTheProcess(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	spec := hostInstance("test-application", "instance-panic")

	before := string(hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"}).Body)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := host.Call(ctx, spec, api.Request{Method: "GET", Path: "boom"}); err == nil {
		t.Fatal("a panicking route reported success")
	} else if !strings.Contains(err.Error(), "panicked") {
		t.Errorf("error = %v, want it to mention the panic", err)
	}

	after := string(hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"}).Body)
	if before != after {
		t.Errorf("the backend restarted after a panic:\n%s\n%s", before, after)
	}
}

// A backend that never answers must not hold the caller's connection: the
// deadline belongs to the host, since the transport has no notion of one.
func TestCallRespectsTheCallerDeadline(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	spec := hostInstance("test-application", "instance-timeout")

	// Start the backend first so the deadline covers only the call.
	before := hostPID(t, hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"}))

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := host.Call(ctx, spec, api.Request{Method: "GET", Path: "slow"}); err == nil {
		t.Fatal("a call that never answers reported success")
	} else if !strings.Contains(err.Error(), "timed out") {
		t.Errorf("error = %v, want a timeout", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("the deadline was not enforced: waited %s", elapsed)
	}
	// An abandoned call leaves the backend healthy for the next request.
	if after := hostPID(t, hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"})); after != before {
		t.Errorf("a timed-out call replaced the process: %d then %d", before, after)
	}
}

func TestBackendInitializationRespectsTheCallerDeadline(t *testing.T) {
	host, root := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"hanging-init": hostSourceFS(hostHangingInitSource)}), backendhost.Options{})
	spec := hostInstance("hanging-init", "instance-hanging-init")

	// Populate the build cache under a generous deadline so this assertion
	// exercises the uncancellable Init RPC rather than compiler cancellation.
	builder := backendhost.NewBuilder(root, hostGoToolOverride(), os.Environ)
	if _, err := builder.Build(context.Background(), spec.ApplicationID, hostSourceFS(hostHangingInitSource)); err != nil {
		t.Fatalf("prebuild: %v", err)
	}
	for attempt := range 2 {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		started := time.Now()
		_, err := host.Ensure(ctx, spec)
		cancel()
		// The second attempt proves the timed-out initialization was never
		// published: it has to launch, and time out, all over again.
		if err == nil || !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("attempt %d: ensure error = %v, want timeout", attempt, err)
		}
		if elapsed := time.Since(started); elapsed > 5*time.Second {
			t.Fatalf("attempt %d: backend initialization ignored deadline for %s", attempt, elapsed)
		}
	}
}

// A backend built against a different contract is refused at connect time, so
// the mismatch is one clear error instead of an unreadable failure later.
func TestBackendWithAWrongContractVersionIsRefused(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"old-application": hostSourceFS(hostWrongVersionSource)}), backendhost.Options{})
	spec := hostInstance("old-application", "instance-old")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	_, err := host.Ensure(ctx, spec)
	if err == nil {
		t.Fatal("a mismatched contract version was accepted")
	}
	if !strings.Contains(err.Error(), "contract version") {
		t.Errorf("error = %v", err)
	}
}

func TestBackendThatCannotDescribeItselfIsRefused(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"silent-application": hostSourceFS(hostFailingDescribeSource)}), backendhost.Options{})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	_, err := host.Ensure(ctx, hostInstance("silent-application", "instance-silent"))
	if err == nil || !strings.Contains(err.Error(), "describe backend silent-application") ||
		!strings.Contains(err.Error(), "describe refused") {
		t.Fatalf("ensure error = %v, want the describe failure", err)
	}
}

// An application with no backend source is refused before anything is built,
// whichever entry point reaches it.
func TestEnsureRejectsAnImageWithNoBackendSource(t *testing.T) {
	host := backendhost.NewDevelopment(t.TempDir(), hostCatalogOf(nil), backendhost.Options{})
	t.Cleanup(host.Shutdown)
	spec := hostInstance("missing", "instance-missing")

	if _, err := host.Ensure(context.Background(), spec); !errors.Is(err, applications.ErrNoBackend) {
		t.Fatalf("ensure error = %v, want ErrNoBackend", err)
	}
	if _, err := host.Call(context.Background(), spec, api.Request{Path: "pid"}); !errors.Is(err, applications.ErrNoBackend) {
		t.Fatalf("call error = %v, want ErrNoBackend", err)
	}
	if err := host.Notify(context.Background(), spec, api.Event{Name: "started"}); !errors.Is(err, applications.ErrNoBackend) {
		t.Fatalf("notify error = %v, want ErrNoBackend", err)
	}
	// Stopping or removing an instance that never ran is not an error.
	if err := host.Stop(context.Background(), spec.ID); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := host.Remove(context.Background(), spec.ID); err != nil {
		t.Fatalf("remove: %v", err)
	}
}

// The compiled binary is cached by a fingerprint of its inputs, so editing a
// backend produces a new binary and leaves no stale one behind.
func TestBuildIsCachedByFingerprintAndPrunesStaleBinaries(t *testing.T) {
	hostRequireToolchain(t)
	builder := backendhost.NewBuilder(hostRoot(t), hostGoToolOverride(), os.Environ)
	ctx := context.Background()

	first, err := builder.Build(ctx, "img", hostSourceFS(hostTestBackendSource))
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	built, err := os.Stat(first)
	if err != nil {
		t.Fatalf("stat build: %v", err)
	}
	if built.Mode().Perm()&0o100 == 0 {
		t.Errorf("binary mode = %s, want executable", built.Mode())
	}
	again, err := builder.Build(ctx, "img", hostSourceFS(hostTestBackendSource))
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if first != again {
		t.Errorf("identical source produced two binaries:\n%s\n%s", first, again)
	}
	if cached, err := os.Stat(again); err != nil || !os.SameFile(built, cached) || !cached.ModTime().Equal(built.ModTime()) {
		t.Errorf("identical source was compiled again: %v", err)
	}

	edited, err := builder.Build(ctx, "img", hostSourceFS(
		strings.Replace(hostTestBackendSource, `Name:       "test"`, `Name:       "edited"`, 1)))
	if err != nil {
		t.Fatalf("build edited: %v", err)
	}
	if edited == first {
		t.Fatal("edited source reused the old binary")
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Errorf("the superseded binary %s was not pruned", filepath.Base(first))
	}
}

func TestBuildReportsCompilerErrors(t *testing.T) {
	hostRequireToolchain(t)
	root := hostRoot(t)
	builder := backendhost.NewBuilder(root, hostGoToolOverride(), os.Environ)
	_, err := builder.Build(context.Background(), "broken", hostSourceFS("package main\nfunc main() { undefined() }\n"))
	if err == nil {
		t.Fatal("source that does not compile produced a binary")
	}
	if !strings.Contains(err.Error(), "undefined") {
		t.Errorf("error does not carry the compiler's message: %v", err)
	}
	// The generated module survives a failed compile so it can be inspected.
	if matches, _ := filepath.Glob(filepath.Join(root, "build", "broken-*", "src", "main.go")); len(matches) != 1 {
		t.Errorf("the failed build's source was not kept for inspection: %v", matches)
	}
}

// Concurrent calls must not cross: each caller has to get the answer to its
// own request, even while other requests to the same process are in flight and
// some of them are panicking. A backend serves one instance for every user who
// can reach it, so a crossed response would be one user's data handed to
// another — the one failure here that would be worse than an outage.
func TestConcurrentCallsDoNotCrossResponses(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	spec := hostInstance("test-application", "instance-concurrent")

	// Start the backend once so every goroutine below races on calling, not on
	// launching.
	hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"})

	const callers = 40
	var group sync.WaitGroup
	failures := make(chan string, callers*2)

	for i := range callers {
		group.Add(1)
		go func() {
			defer group.Done()
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()

			// Every other caller asks the backend to panic, so the well-behaved
			// callers are answering alongside failing ones throughout.
			if i%2 == 1 {
				if _, err := host.Call(ctx, spec, api.Request{
					Method: "GET", Path: "boom",
				}); err == nil || !strings.Contains(err.Error(), "panicked") {
					failures <- fmt.Sprintf("caller %d: boom returned %v", i, err)
				}
				return
			}

			marker := fmt.Sprintf("caller-%d", i)
			response, err := host.Call(ctx, spec, api.Request{
				Method: "POST",
				Path:   "pid",
				Query:  map[string][]string{"q": {marker}},
				Body:   []byte(marker),
				Caller: api.Caller{Email: marker + "@example.com"},
			})
			if err != nil {
				failures <- fmt.Sprintf("caller %d: %v", i, err)
				return
			}
			// The echoed body, query, and caller must all be this caller's.
			for _, field := range []string{
				fmt.Sprintf(`"body":%q`, marker),
				fmt.Sprintf(`"query":%q`, marker),
				fmt.Sprintf(`"caller":"%s@example.com"`, marker),
			} {
				if !strings.Contains(string(response.Body), field) {
					failures <- fmt.Sprintf(
						"caller %d got another caller's answer: wanted %s in %s",
						i, field, response.Body)
				}
			}
		}()
	}
	group.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
}

// Once a backend process is running, ordinary calls should reuse it. Deleting
// the cached executable makes an unexpected development build observable
// because it would recreate the file.
func TestServingARequestDoesNotRebuild(t *testing.T) {
	host, root := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	spec := hostInstance("test-application", "instance-nobuild")

	before := hostPID(t, hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"}))
	binaries := filepath.Join(root, "bin")
	if err := os.RemoveAll(binaries); err != nil {
		t.Fatalf("remove binaries: %v", err)
	}

	for range 25 {
		if pid := hostPID(t, hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"})); pid != before {
			t.Fatalf("request moved from pid %d to %d", before, pid)
		}
	}
	if _, err := os.Stat(binaries); !os.IsNotExist(err) {
		t.Errorf("the builder ran while serving requests: %v", err)
	}

	// A crashed backend must still be rebuilt-and-relaunched on the next call,
	// so the fast path cannot be a blanket skip.
	if err := host.Stop(context.Background(), spec.ID); err != nil {
		t.Fatalf("stop: %v", err)
	}
	hostCall(t, host, spec, api.Request{Method: "GET", Path: "pid"})
	if entries, err := os.ReadDir(binaries); err != nil || len(entries) != 1 {
		t.Errorf("relaunch did not consult the builder: %v %v", entries, err)
	}
}

// A binary that is not a backend at all fails its handshake with a clear
// error, and the host keeps nothing of it.
func TestHostReportsABinaryThatIsNotABackend(t *testing.T) {
	tool, _ := hostFakeGo(t, hostFakeNotABackend)
	host := backendhost.NewDevelopment(t.TempDir(), hostCatalogOf(map[string]fs.FS{"impostor": hostSourceFS("package main")}),
		backendhost.Options{GoTool: tool, Environ: os.Environ})
	t.Cleanup(host.Shutdown)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, err := host.Ensure(ctx, hostInstance("impostor", "instance-impostor"))
	if err == nil || !strings.Contains(err.Error(), "start backend impostor") {
		t.Fatalf("ensure error = %v, want a failed start", err)
	}
}

func TestHostReportsBuildAndDataDirectoryFailures(t *testing.T) {
	catalog := hostCatalogOf(map[string]fs.FS{"test-application": hostSourceFS("package main")})
	spec := hostInstance("test-application", "instance-failures")

	missing := filepath.Join(t.TempDir(), "no-such-go")
	host := backendhost.NewDevelopment(t.TempDir(), catalog, backendhost.Options{GoTool: missing, Environ: os.Environ})
	t.Cleanup(host.Shutdown)
	if _, err := host.Ensure(context.Background(), spec); err == nil ||
		!strings.Contains(err.Error(), "REMOTE_APPLICATION_GO="+missing+" is not executable") {
		t.Fatalf("ensure with a missing toolchain = %v", err)
	}

	tool, _ := hostFakeGo(t, hostFakeSucceed)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "data"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	host = backendhost.NewDevelopment(root, catalog, backendhost.Options{GoTool: tool, Environ: os.Environ})
	t.Cleanup(host.Shutdown)
	if _, err := host.Ensure(context.Background(), spec); err == nil ||
		!strings.Contains(err.Error(), "create backend data directory") {
		t.Fatalf("ensure without a data directory = %v", err)
	}
}
