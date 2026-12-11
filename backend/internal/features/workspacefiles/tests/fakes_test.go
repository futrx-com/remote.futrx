package tests

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/transport"
)

const (
	hostChat    = "c0ffee01"
	projectChat = "c0ffee02"
	project     = "beef1234"
)

var (
	member   = coreaccess.Caller{Email: "member@example.com"}
	outsider = coreaccess.Caller{Email: "outsider@example.com"}
	denied   = coreaccess.Caller{Email: "denied@example.com"}
	admin    = coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}
)

// fakeChats is an in-memory chat service.
type fakeChats struct {
	mu        sync.Mutex
	metas     map[chatservice.ID]chatservice.Meta
	getErr    error
	targets   map[chatservice.ID]string
	targetErr error
	gets      int
}

// Get returns the chat, servicechat.ErrNotFound, or getErr.
func (c *fakeChats) Get(_ context.Context, id chatservice.ID) (chatservice.Meta, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gets++
	if c.getErr != nil {
		return chatservice.Meta{}, c.getErr
	}
	meta, ok := c.metas[id]
	if !ok {
		return chatservice.Meta{}, chat.ErrNotFound
	}
	return meta, nil
}

// UploadTarget returns the chat's uploads folder or targetErr.
func (c *fakeChats) UploadTarget(_ context.Context, id chatservice.ID) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.targetErr != nil {
		return "", c.targetErr
	}
	return c.targets[id], nil
}

// fakeChatAccess answers chat lookups for a caller and records them.
type fakeChatAccess struct {
	mu    sync.Mutex
	chats *fakeChats
	err   error
	calls []string
}

// Get returns the chat for an administrator or a project member, and
// servicechat.ErrProjectAccessDenied otherwise; err overrides both.
func (a *fakeChatAccess) Get(ctx context.Context, id chatservice.ID, email string, isAdmin bool) (chatservice.Meta, error) {
	a.mu.Lock()
	a.calls = append(a.calls, email)
	err := a.err
	a.mu.Unlock()
	if err != nil {
		return chatservice.Meta{}, err
	}
	meta, err := a.chats.Get(ctx, id)
	if err != nil {
		return chatservice.Meta{}, err
	}
	if meta.ProjectID != "" && !isAdmin && email != member.Email {
		return chatservice.Meta{}, chat.ErrProjectAccessDenied
	}
	return meta, nil
}

// calledWith returns the emails the lookups were made for.
func (a *fakeChatAccess) calledWith() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.calls...)
}

// fakeProjects makes member@example.com the only member of project.
type fakeProjects struct {
	err   error
	asked []string
}

// HasAccess reports membership, or err.
func (p *fakeProjects) HasAccess(_ context.Context, id projectservice.ID, email string) (bool, error) {
	p.asked = append(p.asked, email)
	if p.err != nil {
		return false, p.err
	}
	return id == project && email == member.Email, nil
}

// fakePolicy decides permission checks: without an actor it answers
// coreaccess.ErrActorRequired, for a denied actor coreaccess.ErrDenied, and
// err when set.
type fakePolicy struct {
	mu     sync.Mutex
	deny   map[string]bool
	err    error
	checks []coreaccess.Check
}

// Require records check and decides it.
func (p *fakePolicy) Require(ctx context.Context, check coreaccess.Check) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.checks = append(p.checks, check)
	actor, ok := coreaccess.ActorFromContext(ctx)
	switch {
	case !ok:
		return coreaccess.ErrActorRequired
	case p.err != nil:
		return p.err
	case p.deny[actor.Email]:
		return coreaccess.ErrDenied
	}
	return nil
}

// recorded returns the checks made so far.
func (p *fakePolicy) recorded() []coreaccess.Check {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]coreaccess.Check(nil), p.checks...)
}

// fakeAudit keeps recorded entries.
type fakeAudit struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

// Record keeps entry.
func (a *fakeAudit) Record(_ context.Context, entry coreaudit.Entry) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, entry)
}

// recorded returns the entries so far.
func (a *fakeAudit) recorded() []coreaudit.Entry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]coreaudit.Entry(nil), a.entries...)
}

// countingFiles is the real file store, counting opens.
type countingFiles struct {
	mu    sync.Mutex
	inner service.FileStore
	opens int
}

// OpenFile counts the open and delegates it.
func (f *countingFiles) OpenFile(root, relative string) (io.ReadSeekCloser, string, time.Time, error) {
	f.mu.Lock()
	f.opens++
	f.mu.Unlock()
	return f.inner.OpenFile(root, relative)
}

// count returns how many files were opened.
func (f *countingFiles) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opens
}

// fixture is a host chat and a project chat with their workspaces, and the
// feature built over fakes of everything outside it.
type fixture struct {
	base      string
	hostWS    string
	projectWS string
	chats     *fakeChats
	access    *fakeChatAccess
	projects  *fakeProjects
	policy    *fakePolicy
	audit     *fakeAudit
	files     *countingFiles
	uploads   *storage.Uploads
	config    service.Config
}

// newFixture lays out the workspaces: the host chat works in its workspace
// root, and the project chat in src/ of the project's workspace.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	base := t.TempDir()
	f := &fixture{
		base:      base,
		hostWS:    filepath.Join(base, "projects", "host", "workspace"),
		projectWS: filepath.Join(base, "projects", "proj", "workspace"),
		policy:    &fakePolicy{deny: map[string]bool{denied.Email: true}},
		audit:     &fakeAudit{},
		projects:  &fakeProjects{},
		files:     &countingFiles{inner: storage.New()},
	}
	writeFiles(t, map[string]string{
		filepath.Join(f.hostWS, "photo.png"):          "\x89PNG-photo",
		filepath.Join(f.hostWS, "notes.txt"):          "hello notes",
		filepath.Join(f.hostWS, "sub", "keep.txt"):    "kept",
		filepath.Join(f.projectWS, "clip.mp4"):        "mp4-bytes",
		filepath.Join(f.projectWS, "src", "app.go"):   "package main",
		filepath.Join(base, "projects", "secret.png"): "top secret",
	})
	f.chats = &fakeChats{
		metas: map[chatservice.ID]chatservice.Meta{
			hostChat:    {ID: hostChat, Cwd: f.hostWS},
			projectChat: {ID: projectChat, Cwd: filepath.Join(f.projectWS, "src"), ProjectID: project},
		},
		targets: map[chatservice.ID]string{
			hostChat:    filepath.Join(f.hostWS, ".uploads"),
			projectChat: filepath.Join(f.projectWS, ".uploads"),
		},
	}
	f.access = &fakeChatAccess{chats: f.chats}
	uploads, err := storage.NewUploads(filepath.Join(base, "data"))
	if err != nil {
		t.Fatal(err)
	}
	f.uploads = uploads
	return f
}

// service builds the feature's service over the fixture's fakes.
func (f *fixture) service() *service.Service {
	return service.New(f.config, f.files, f.uploads, service.Dependencies{
		Chats:           f.chats,
		ChatAccess:      f.access,
		Projects:        f.projects,
		WorkspaceAccess: workspaceaccessservice.New(f.policy),
	}, service.WithAudit(f.audit))
}

// mux mounts the feature's routes built over svc.
func (f *fixture) mux(t *testing.T, svc *service.Service, config transport.Config) *http.ServeMux {
	t.Helper()
	handler, err := transport.New(svc, config)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	return mux
}

// writeFiles creates each file with its content, and its folders.
func writeFiles(t *testing.T, files map[string]string) {
	t.Helper()
	for path, content := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// signedIn returns ctx carrying caller as both the signed-in caller and the
// permission actor, as the auth middleware attaches them.
func signedIn(ctx context.Context, caller coreaccess.Caller) context.Context {
	ctx = coretransport.WithCaller(ctx, caller)
	return coreaccess.ContextWithActor(ctx, coreaccess.UserActor(caller.Email))
}

// serve sends one request to mux as caller, or as nobody when caller is nil.
func serve(mux http.Handler, caller *coreaccess.Caller, method, path string, header http.Header, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for key, values := range header {
		request.Header[key] = values
	}
	if caller != nil {
		request = request.WithContext(signedIn(request.Context(), *caller))
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

// jsonError is the body of a JSON error response.
func jsonError(message string) string {
	return `{"error":"` + message + `"}` + "\n"
}

// waitFor polls until done reports true or a few seconds pass.
func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// assertMissing fails unless path does not exist.
func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s still exists (stat error %v)", path, err)
	}
}
