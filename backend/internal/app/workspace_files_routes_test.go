package app

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	auth "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	authstorage "github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	chatstorage "github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/service"
)

// These tests pin the workspace file routes (media-open, files/download, the
// files subtree the workspace gate guards, and the tus uploads) as
// NewHTTPHandler wires them. Authentication is off, as when the auth service
// is absent, so the test puts the actor into the request context itself.

const (
	filesHostChat    = "c0ffee01"
	filesProjectChat = "c0ffee02"
	filesProject     = "beef1234"
	filesMediaCSP    = "default-src 'none'; img-src 'self' data: blob:; media-src 'self' data: blob:; style-src 'unsafe-inline'"
)

// filesPolicy denies the workspace files tool to denied@example.com, to the
// actors denied later, and to requests without an actor, and records every
// check.
type filesPolicy struct {
	mu     sync.Mutex
	denied map[string]bool
	checks []rbac.Check
}

// deny refuses the files tool to email.
func (p *filesPolicy) deny(email string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.denied == nil {
		p.denied = map[string]bool{}
	}
	p.denied[email] = true
}

// allow stops refusing the files tool to email.
func (p *filesPolicy) allow(email string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.denied, email)
}

// Require records check and decides it for the actor in ctx.
func (p *filesPolicy) Require(ctx context.Context, check rbac.Check) error {
	p.mu.Lock()
	p.checks = append(p.checks, check)
	p.mu.Unlock()
	actor, ok := rbac.ActorFromContext(ctx)
	if !ok {
		return rbac.ErrActorRequired
	}
	if actor.Email == "denied@example.com" || p.denied[actor.Email] {
		return rbac.ErrDenied
	}
	return nil
}

// last returns the most recent check.
func (p *filesPolicy) last() rbac.Check {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.checks) == 0 {
		return rbac.Check{}
	}
	return p.checks[len(p.checks)-1]
}

// filesAuditStore keeps appended audit entries in memory.
type filesAuditStore struct {
	mu      sync.Mutex
	entries []serviceaudit.Entry
}

// Append keeps entry.
func (s *filesAuditStore) Append(entry serviceaudit.Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, entry)
	return nil
}

// Query is unused by these tests.
func (*filesAuditStore) Query(serviceaudit.Query) (serviceaudit.Page, error) {
	return serviceaudit.Page{}, nil
}

// Export is unused by these tests.
func (*filesAuditStore) Export(context.Context, time.Time, time.Time, io.Writer) error { return nil }

// Prune is unused by these tests.
func (*filesAuditStore) Prune(time.Time) (int, error) { return 0, nil }

// snapshot returns the entries recorded so far.
func (s *filesAuditStore) snapshot() []serviceaudit.Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]serviceaudit.Entry(nil), s.entries...)
}

// filesProjects resolves the one project's workspace.
type filesProjects struct{ workspace string }

// WorkspaceForProject returns the project's workspace.
func (p filesProjects) WorkspaceForProject(_ context.Context, id chatservice.ProjectID) (string, error) {
	if id != filesProject {
		return "", chat.ErrProjectNotFound
	}
	return p.workspace, nil
}

// filesFixture is the wired handler over a host chat, a project chat, and
// their workspaces.
type filesFixture struct {
	handler   http.Handler
	policy    *filesPolicy
	audit     *filesAuditStore
	hostWS    string
	projectWS string
	secret    string
}

func newFilesFixture(t *testing.T) *filesFixture {
	t.Helper()
	return newFilesFixtureWithUploadLimit(t, "")
}

// newFilesFixtureWithUploadLimit is newFilesFixture with UPLOAD_MAX_BYTES
// set to uploadMaxBytes, as the command reads it from the environment.
func newFilesFixtureWithUploadLimit(t *testing.T, uploadMaxBytes string) *filesFixture {
	t.Helper()
	ctx := context.Background()
	base := t.TempDir()
	f := &filesFixture{
		policy:    &filesPolicy{},
		audit:     &filesAuditStore{},
		hostWS:    filepath.Join(base, "projects", "host", "workspace"),
		projectWS: filepath.Join(base, "projects", "proj", "workspace"),
		secret:    filepath.Join(base, "outside-secret.png"),
	}
	for path, content := range map[string]string{
		filepath.Join(f.hostWS, "photo.png"):          "\x89PNG-photo",
		filepath.Join(f.hostWS, "notes.txt"):          "hello notes",
		filepath.Join(f.hostWS, "my notes.txt"):       "spaced",
		filepath.Join(f.hostWS, "sub", "keep.txt"):    "kept",
		filepath.Join(f.projectWS, "src", "app.go"):   "package main",
		filepath.Join(f.projectWS, "clip.mp4"):        "mp4-bytes",
		f.secret:                                      "top secret",
		filepath.Join(base, "outside-secret.txt"):     "top secret",
		filepath.Join(f.projectWS, "src", "keep.txt"): "nested",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(f.secret, filepath.Join(f.hostWS, "escape.png")); err != nil {
		t.Fatal(err)
	}

	store, err := chatstorage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for _, meta := range []chatservice.Meta{
		{ID: filesHostChat, Title: "Host chat", Cwd: f.hostWS},
		{ID: filesProjectChat, Title: "Project chat", Cwd: filepath.Join(f.projectWS, "src"), ProjectID: filesProject},
	} {
		if _, err := store.Create(ctx, meta); err != nil {
			t.Fatal(err)
		}
	}
	chats := chatservice.New(store, filesProjects{workspace: f.projectWS}, nil)
	handler, err := NewHTTPHandler(Dependencies{
		Services: service.Services{
			Chats:           chats,
			ChatAccess:      chatservice.NewAccessService(chats, nil),
			WorkspaceAccess: workspaceaccessservice.New(f.policy),
			Audit:           serviceaudit.New(f.audit),
		},
		Static:         fstest.MapFS{},
		DataDir:        t.TempDir(),
		PublicHostname: "remote.test",
		UploadMaxBytes: uploadMaxBytes,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.handler = handler
	return f
}

// send serves one request as actor, or as nobody when actor is empty.
func (f *filesFixture) send(actor, method, path string, header http.Header, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "https://remote.test"+path, strings.NewReader(body))
	request.Header.Set("Origin", "https://remote.test")
	for key, values := range header {
		request.Header[key] = values
	}
	if actor != "" {
		request = request.WithContext(rbac.ContextWithActor(request.Context(), rbac.UserActor(actor)))
	}
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	return recorder
}

// jsonError is the body coretransport.SendErr writes.
func jsonError(message string) string {
	return `{"error":"` + message + `"}` + "\n"
}

func TestWorkspaceMediaOpenRoute(t *testing.T) {
	f := newFilesFixture(t)
	media := "/api/chats/" + filesHostChat + "/media-open?path="

	got := f.send("member@example.com", http.MethodGet, media+"%2Fworkspace%2Fphoto.png", nil, "")
	if got.Code != http.StatusOK || got.Body.String() != "\x89PNG-photo" {
		t.Fatalf("media-open = %d %q", got.Code, got.Body)
	}
	for header, want := range map[string]string{
		"Content-Type":            "image/png",
		"Content-Disposition":     "inline; filename=photo.png",
		"Content-Security-Policy": filesMediaCSP,
		"X-Content-Type-Options":  "nosniff",
		"Accept-Ranges":           "bytes",
		"Content-Length":          "10",
	} {
		if value := got.Header().Get(header); value != want {
			t.Fatalf("media-open %s = %q, want %q", header, value, want)
		}
	}
	if got.Header().Get("Last-Modified") == "" {
		t.Fatal("media-open has no Last-Modified")
	}
	if check := f.policy.last(); check.Permission != "workspace.hostfiles.use" || check.Scope != rbac.PlatformScope() {
		t.Fatalf("host chat check = %+v", check)
	}

	ranged := f.send("member@example.com", http.MethodGet, media+"%2Fworkspace%2Fphoto.png", http.Header{"Range": {"bytes=0-3"}}, "")
	if ranged.Code != http.StatusPartialContent || ranged.Body.String() != "\x89PNG" || ranged.Header().Get("Content-Range") != "bytes 0-3/10" {
		t.Fatalf("ranged media-open = %d %q %q", ranged.Code, ranged.Body, ranged.Header().Get("Content-Range"))
	}

	for _, tc := range []struct {
		name, path string
		status     int
		body       string
	}{
		{"host path", strings.ReplaceAll(f.hostWS+"/photo.png", "/", "%2F"), http.StatusOK, "\x89PNG-photo"},
		{"line suffix", "%2Fworkspace%2Fphoto.png:12:3", http.StatusOK, "\x89PNG-photo"},
		{"line fragment", "%2Fworkspace%2Fphoto.png%23L4", http.StatusOK, "\x89PNG-photo"},
		{"unsupported", "%2Fworkspace%2Fnotes.txt", http.StatusUnsupportedMediaType, jsonError("file type cannot be opened in browser")},
		{"missing", "%2Fworkspace%2Fmissing.png", http.StatusNotFound, jsonError("file not found")},
		{"escaping symlink", "%2Fworkspace%2Fescape.png", http.StatusNotFound, jsonError("file not found")},
		{"empty", "", http.StatusBadRequest, jsonError("path is required")},
		{"relative", "photo.png", http.StatusBadRequest, jsonError("path must be absolute")},
		{"outside", "%2Fetc%2Fpasswd.png", http.StatusBadRequest, jsonError("path is outside this chat workspace")},
		{"traversal", "%2Fworkspace%2F..%2Foutside-secret.png", http.StatusBadRequest, jsonError("path is outside this chat workspace")},
		{"directory", "%2Fworkspace%2Fsub", http.StatusUnsupportedMediaType, jsonError("file type cannot be opened in browser")},
	} {
		got := f.send("member@example.com", http.MethodGet, media+tc.path, nil, "")
		if got.Code != tc.status || got.Body.String() != tc.body {
			t.Fatalf("%s: media-open = %d %q, want %d %q", tc.name, got.Code, got.Body, tc.status, tc.body)
		}
	}

	for _, method := range []string{http.MethodPost, http.MethodHead, http.MethodDelete} {
		got := f.send("member@example.com", method, media+"%2Fworkspace%2Fphoto.png", nil, "")
		if got.Code != http.StatusMethodNotAllowed || (method != http.MethodHead && got.Body.String() != jsonError("method not allowed")) {
			t.Fatalf("%s media-open = %d %q", method, got.Code, got.Body)
		}
	}

	project := f.send("member@example.com", http.MethodGet, "/api/chats/"+filesProjectChat+"/media-open?path=%2Fworkspace%2Fclip.mp4", nil, "")
	if project.Code != http.StatusOK || project.Header().Get("Content-Type") != "video/mp4" || project.Body.String() != "mp4-bytes" {
		t.Fatalf("project media-open = %d %q %q", project.Code, project.Header().Get("Content-Type"), project.Body)
	}
	if check := f.policy.last(); check.Permission != "workspace.files.use" || check.Scope != rbac.ProjectScope(filesProject) {
		t.Fatalf("project chat check = %+v", check)
	}
}

func TestWorkspaceFilesDownloadRoute(t *testing.T) {
	f := newFilesFixture(t)
	download := "/api/chats/" + filesHostChat + "/files/download?path="

	got := f.send("member@example.com", http.MethodGet, download+"notes.txt", nil, "")
	if got.Code != http.StatusOK || got.Body.String() != "hello notes" {
		t.Fatalf("download = %d %q", got.Code, got.Body)
	}
	for header, want := range map[string]string{
		"Content-Type":           "text/plain; charset=utf-8",
		"Content-Disposition":    "attachment; filename=notes.txt",
		"X-Content-Type-Options": "nosniff",
		"Accept-Ranges":          "bytes",
	} {
		if value := got.Header().Get(header); value != want {
			t.Fatalf("download %s = %q, want %q", header, value, want)
		}
	}

	for _, tc := range []struct {
		name, path string
		status     int
		body       string
	}{
		{"leading slash", "%2Fnotes.txt", http.StatusOK, "hello notes"},
		{"nested", "sub%2Fkeep.txt", http.StatusOK, "kept"},
		{"traversal is collapsed", "..%2Foutside-secret.txt", http.StatusNotFound, jsonError("file not found")},
		{"escaping symlink", "escape.png", http.StatusNotFound, jsonError("file not found")},
		{"directory", "sub", http.StatusNotFound, jsonError("file not found")},
		{"missing", "missing.txt", http.StatusNotFound, jsonError("file not found")},
		{"empty", "", http.StatusBadRequest, jsonError("invalid path")},
		{"blank", "%20%20", http.StatusBadRequest, jsonError("invalid path")},
		{"root", "%2F", http.StatusBadRequest, jsonError("invalid path")},
	} {
		got := f.send("member@example.com", http.MethodGet, download+tc.path, nil, "")
		if got.Code != tc.status || got.Body.String() != tc.body {
			t.Fatalf("%s: download = %d %q, want %d %q", tc.name, got.Code, got.Body, tc.status, tc.body)
		}
	}

	spaced := f.send("member@example.com", http.MethodGet, download+"my%20notes.txt", nil, "")
	if spaced.Code != http.StatusOK || spaced.Header().Get("Content-Disposition") != `attachment; filename="my notes.txt"` {
		t.Fatalf("spaced download = %d %q", spaced.Code, spaced.Header().Get("Content-Disposition"))
	}

	nested := f.send("member@example.com", http.MethodGet, "/api/chats/"+filesProjectChat+"/files/download?path=src%2Fkeep.txt", nil, "")
	if nested.Code != http.StatusOK || nested.Body.String() != "nested" {
		t.Fatalf("project download = %d %q", nested.Code, nested.Body)
	}

	for _, method := range []string{http.MethodPost, http.MethodPut} {
		got := f.send("member@example.com", method, download+"notes.txt", nil, "")
		if got.Code != http.StatusMethodNotAllowed || got.Body.String() != jsonError("method not allowed") {
			t.Fatalf("%s download = %d %q", method, got.Code, got.Body)
		}
	}
}

func TestWorkspaceFilesGate(t *testing.T) {
	f := newFilesFixture(t)
	gated := []string{
		"/api/chats/" + filesHostChat + "/media-open?path=%2Fworkspace%2Fphoto.png",
		"/api/chats/" + filesHostChat + "/files/download?path=notes.txt",
		"/api/chats/" + filesHostChat + "/files",
		"/api/chats/" + filesHostChat + "/files/",
		"/api/chats/" + filesHostChat + "/files/search",
		"/api/chats/" + filesHostChat + "/files/download-folder",
		"/api/chats/" + filesHostChat + "/files/download/extra",
	}
	for _, path := range gated {
		for _, actor := range []string{"denied@example.com", ""} {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				got := f.send(actor, method, path, nil, "")
				if got.Code != http.StatusForbidden || got.Body.String() != "workspace access denied\n" ||
					got.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
					t.Fatalf("%s %s as %q = %d %q", method, path, actor, got.Code, got.Body)
				}
			}
		}
		for _, chat := range []string{"deadbeef", "zz"} {
			missing := strings.Replace(path, filesHostChat, chat, 1)
			got := f.send("member@example.com", http.MethodGet, missing, nil, "")
			if got.Code != http.StatusNotFound || got.Body.String() != "404 page not found\n" {
				t.Fatalf("GET %s = %d %q", missing, got.Code, got.Body)
			}
		}
	}

	for _, path := range gated[2:] {
		for _, method := range []string{http.MethodGet, http.MethodDelete} {
			got := f.send("member@example.com", method, path, nil, "")
			if got.Code != http.StatusNotFound || got.Body.String() != jsonError("not found") {
				t.Fatalf("%s %s = %d %q, want the chat router's not found", method, path, got.Code, got.Body)
			}
		}
	}

	// Paths the gate never matched reach the chat router whoever asks.
	for _, path := range []string{
		"/api/chats/" + filesHostChat + "/media-open/",
		"/api/chats/" + filesHostChat + "/filesystem",
		"/api/chats/" + filesHostChat + "/media",
	} {
		got := f.send("denied@example.com", http.MethodGet, path, nil, "")
		if got.Code != http.StatusNotFound || got.Body.String() != jsonError("not found") {
			t.Fatalf("GET %s = %d %q", path, got.Code, got.Body)
		}
	}
	got := f.send("denied@example.com", http.MethodGet, "/api/chats/"+filesHostChat, nil, "")
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"id":"`+filesHostChat+`"`) {
		t.Fatalf("chat = %d %q", got.Code, got.Body)
	}
}

// tusHeader returns tus request headers for an upload of length bytes with
// metadata, which maps keys to plain values.
func tusHeader(length string, metadata map[string]string) http.Header {
	header := http.Header{"Tus-Resumable": {"1.0.0"}}
	if length != "" {
		header.Set("Upload-Length", length)
	}
	pairs := make([]string, 0, len(metadata))
	for key, value := range metadata {
		pairs = append(pairs, key+" "+base64.StdEncoding.EncodeToString([]byte(value)))
	}
	if len(pairs) > 0 {
		header.Set("Upload-Metadata", strings.Join(pairs, ","))
	}
	return header
}

// uploadEntries returns the upload audit entries.
func (f *filesFixture) uploadEntries() []serviceaudit.Entry {
	var out []serviceaudit.Entry
	for _, entry := range f.audit.snapshot() {
		if entry.Action == serviceaudit.ActionWorkspaceFileUpload {
			out = append(out, entry)
		}
	}
	return out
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

func TestWorkspaceUploadRoutes(t *testing.T) {
	f := newFilesFixture(t)

	missing := f.send("member@example.com", http.MethodPost, "/api/uploads", tusHeader("7", map[string]string{"filename": "notes.txt"}), "")
	if missing.Code != http.StatusBadRequest || missing.Body.String() != jsonError("upload missing chatId in Upload-Metadata") {
		t.Fatalf("upload without chat = %d %q", missing.Code, missing.Body)
	}
	if len(f.uploadEntries()) != 0 {
		t.Fatalf("a refused upload was audited: %+v", f.uploadEntries())
	}
	unversioned := f.send("member@example.com", http.MethodPost, "/api/uploads", http.Header{"Upload-Length": {"7"}}, "")
	if unversioned.Code != http.StatusPreconditionFailed {
		t.Fatalf("upload without Tus-Resumable = %d %q", unversioned.Code, unversioned.Body)
	}
	options := f.send("", http.MethodOptions, "/api/uploads", nil, "")
	if options.Code != http.StatusOK || options.Header().Get("Tus-Version") != "1.0.0" || options.Header().Get("Tus-Max-Size") != "10737418240" {
		t.Fatalf("OPTIONS = %d %v", options.Code, options.Header())
	}

	created := f.send("member@example.com", http.MethodPost, "/api/uploads",
		tusHeader("7", map[string]string{"chatId": filesHostChat, "filename": "upload.txt"}), "")
	location := created.Header().Get("Location")
	if created.Code != http.StatusCreated || !strings.HasPrefix(location, "https://remote.test/api/uploads/") {
		t.Fatalf("create = %d %q %q", created.Code, location, created.Body)
	}
	entries := f.uploadEntries()
	if len(entries) != 1 || entries[0].Target != (serviceaudit.Target{Type: serviceaudit.TargetChat, ID: filesHostChat}) ||
		entries[0].Meta["bytes"] != "7" || !entries[0].OK || entries[0].Error != "" {
		t.Fatalf("upload audit = %+v", entries)
	}
	uploadPath := strings.TrimPrefix(location, "https://remote.test")

	head := f.send("member@example.com", http.MethodHead, uploadPath, http.Header{"Tus-Resumable": {"1.0.0"}}, "")
	if head.Code != http.StatusOK || head.Header().Get("Upload-Offset") != "0" || head.Header().Get("Upload-Length") != "7" {
		t.Fatalf("HEAD = %d %v", head.Code, head.Header())
	}
	patch := f.send("member@example.com", http.MethodPatch, uploadPath, http.Header{
		"Tus-Resumable": {"1.0.0"}, "Upload-Offset": {"0"}, "Content-Type": {"application/offset+octet-stream"},
	}, "payload")
	if patch.Code != http.StatusNoContent || patch.Header().Get("Upload-Offset") != "7" {
		t.Fatalf("PATCH = %d %v %q", patch.Code, patch.Header(), patch.Body)
	}
	dest := filepath.Join(f.hostWS, ".uploads", "upload.txt")
	waitFor(t, "the finished upload to move into the chat", func() bool {
		data, err := os.ReadFile(dest)
		return err == nil && string(data) == "payload"
	})
	if data, err := os.ReadFile(filepath.Join(f.hostWS, ".uploads", ".gitignore")); err != nil || string(data) != "*\n" {
		t.Fatalf("uploads .gitignore = %q, %v", data, err)
	}
	if info, err := os.Stat(dest); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("upload mode = %v, %v", info, err)
	}

	// With authentication off the upload gate lets every request through: it
	// asks neither who is calling nor whether the chat exists.
	f.policy.mu.Lock()
	checks := len(f.policy.checks)
	f.policy.mu.Unlock()
	ungated := f.send("denied@example.com", http.MethodPost, "/api/uploads",
		tusHeader("3", map[string]string{"chatId": "deadbeef", "filename": "x.txt"}), "")
	if ungated.Code != http.StatusCreated {
		t.Fatalf("ungated create = %d %q", ungated.Code, ungated.Body)
	}
	f.policy.mu.Lock()
	if len(f.policy.checks) != checks {
		t.Fatalf("upload asked the policy: %+v", f.policy.checks[checks:])
	}
	f.policy.mu.Unlock()
	if entries := f.uploadEntries(); len(entries) != 2 || entries[1].Target.ID != "deadbeef" || entries[1].Meta["bytes"] != "3" {
		t.Fatalf("ungated upload audit = %+v", entries)
	}

	terminated := f.send("member@example.com", http.MethodDelete,
		strings.TrimPrefix(ungated.Header().Get("Location"), "https://remote.test"), http.Header{"Tus-Resumable": {"1.0.0"}}, "")
	if terminated.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d %q", terminated.Code, terminated.Body)
	}

	// The audit entry is written before tus checks the size, so a refused
	// oversized upload is still recorded as a success.
	tooLarge := f.send("member@example.com", http.MethodPost, "/api/uploads",
		tusHeader("10737418241", map[string]string{"chatId": filesHostChat, "filename": "big.bin"}), "")
	if tooLarge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized create = %d %q", tooLarge.Code, tooLarge.Body)
	}
	if entries := f.uploadEntries(); len(entries) != 3 || !entries[2].OK || entries[2].Meta["bytes"] != "10737418241" {
		t.Fatalf("oversized upload audit = %+v", entries)
	}
}

func TestWorkspaceUploadFinalizeFailureLeavesNothing(t *testing.T) {
	f := newFilesFixture(t)
	if err := os.MkdirAll(filepath.Join(f.hostWS, ".uploads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.hostWS, ".uploads", "taken.txt"), []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	created := f.send("member@example.com", http.MethodPost, "/api/uploads",
		tusHeader("3", map[string]string{"chatId": filesHostChat, "filename": "taken.txt"}), "")
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %q", created.Code, created.Body)
	}
	uploadPath := strings.TrimPrefix(created.Header().Get("Location"), "https://remote.test")
	patch := f.send("member@example.com", http.MethodPatch, uploadPath, http.Header{
		"Tus-Resumable": {"1.0.0"}, "Upload-Offset": {"0"}, "Content-Type": {"application/offset+octet-stream"},
	}, "new")
	if patch.Code != http.StatusNoContent {
		t.Fatalf("PATCH = %d %q", patch.Code, patch.Body)
	}
	waitFor(t, "the failed upload to be discarded", func() bool {
		head := f.send("member@example.com", http.MethodHead, uploadPath, http.Header{"Tus-Resumable": {"1.0.0"}}, "")
		return head.Code == http.StatusNotFound
	})
	if data, _ := os.ReadFile(filepath.Join(f.hostWS, ".uploads", "taken.txt")); string(data) != "existing" {
		t.Fatalf("existing upload = %q, want it untouched", data)
	}
}

func TestWorkspaceUploadMaxBytesFromEnvironment(t *testing.T) {
	for _, tc := range []struct {
		value   string
		maxSize string
	}{
		{"5", "5"},
		// fmt.Sscan reads the leading number, so a unit suffix is ignored.
		{"10GB", "10"},
		{"0", "10737418240"},
		{"-3", "10737418240"},
		{"lots", "10737418240"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			// The command reads UPLOAD_MAX_BYTES and passes it in.
			f := newFilesFixtureWithUploadLimit(t, tc.value)
			options := f.send("", http.MethodOptions, "/api/uploads", nil, "")
			if got := options.Header().Get("Tus-Max-Size"); got != tc.maxSize {
				t.Fatalf("Tus-Max-Size = %q, want %q", got, tc.maxSize)
			}
		})
	}
}

// filesIdentities registers everyone and makes admin@example.com the only
// administrator.
type filesIdentities struct{ authservice.UserDirectory }

// IsAdmin reports whether email is the administrator.
func (filesIdentities) IsAdmin(_ context.Context, email string) (bool, error) {
	return email == "admin@example.com", nil
}

// IsRegistered registers everyone.
func (filesIdentities) IsRegistered(context.Context, string) (bool, error) { return true, nil }

// filesMembers makes member@example.com the only member of the project.
type filesMembers struct{}

// HasAccess reports project membership.
func (filesMembers) HasAccess(_ context.Context, id projectservice.ID, email string) (bool, error) {
	return id == filesProject && email == "member@example.com", nil
}

// The workspace file routes behind the real auth middleware, as
// NewHTTPHandler puts them when the auth service is configured: the session
// cookie becomes the caller and the actor the gates decide for.
func TestWorkspaceFilesRoutesWithAuthentication(t *testing.T) {
	ctx := context.Background()
	f := &filesFixture{policy: &filesPolicy{}, audit: &filesAuditStore{}}
	base := t.TempDir()
	f.hostWS = filepath.Join(base, "projects", "host", "workspace")
	f.projectWS = filepath.Join(base, "projects", "proj", "workspace")
	for path, content := range map[string]string{
		filepath.Join(f.hostWS, "photo.png"):   "\x89PNG-photo",
		filepath.Join(f.projectWS, "clip.mp4"): "mp4-bytes",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store, err := chatstorage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for _, meta := range []chatservice.Meta{
		{ID: filesHostChat, Cwd: f.hostWS},
		{ID: filesProjectChat, Cwd: f.projectWS, ProjectID: filesProject},
	} {
		if _, err := store.Create(ctx, meta); err != nil {
			t.Fatal(err)
		}
	}
	twoFactor, err := authstorage.NewTwoFactorStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := authstorage.NewSessionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	authService, err := authservice.New(ctx, authstorage.New(t.TempDir()), filesIdentities{},
		func(string, string, string) authservice.OAuthProvider { return nil }, "https://remote.test",
		[]byte("workspace-files-test-key"), twoFactor, sessions, authservice.Options{
			PendingLoginTTL: time.Minute, EnrollmentTTL: time.Minute, RecoveryCodeCount: 5,
			SessionHistoryLimit: 10, SetupTokenTTL: time.Hour,
		})
	if err != nil {
		t.Fatal(err)
	}
	chats := chatservice.New(store, filesProjects{workspace: f.projectWS}, nil)
	files, err := newWorkspaceFiles(Dependencies{
		Services: service.Services{
			Auth:            authService,
			Chats:           chats,
			ChatAccess:      chatservice.NewAccessService(chats, filesMembers{}),
			WorkspaceAccess: workspaceaccessservice.New(f.policy),
		},
		DataDir: t.TempDir(),
	}, serviceaudit.New(f.audit))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	files.RegisterRoutes(mux)
	server := newAuthMiddleware(authService).Wrap(mux)

	cookie := func(email string) string {
		t.Helper()
		value, err := authService.IssueSession(ctx, authservice.User{Email: email}, auth.SignInMethodPassword, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	sessionsByEmail := map[string]string{}
	for _, email := range []string{"admin@example.com", "member@example.com", "outsider@example.com", "denied@example.com"} {
		sessionsByEmail[email] = cookie(email)
	}
	send := func(email, method, path string, header http.Header) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "https://remote.test"+path, nil)
		for key, values := range header {
			request.Header[key] = values
		}
		if email != "" {
			request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: sessionsByEmail[email]})
		}
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, request)
		return recorder
	}

	hostMedia := "/api/chats/" + filesHostChat + "/media-open?path=%2Fworkspace%2Fphoto.png"
	projectMedia := "/api/chats/" + filesProjectChat + "/media-open?path=%2Fworkspace%2Fclip.mp4"
	for _, tc := range []struct {
		email, path string
		status      int
		body        string
	}{
		{"", hostMedia, http.StatusUnauthorized, "authentication required\n"},
		{"member@example.com", hostMedia, http.StatusOK, "\x89PNG-photo"},
		{"member@example.com", projectMedia, http.StatusOK, "mp4-bytes"},
		{"admin@example.com", projectMedia, http.StatusOK, "mp4-bytes"},
		{"outsider@example.com", projectMedia, http.StatusForbidden, jsonError("not a member of this chat's project")},
		{"denied@example.com", hostMedia, http.StatusForbidden, "workspace access denied\n"},
	} {
		got := send(tc.email, http.MethodGet, tc.path, nil)
		if got.Code != tc.status || got.Body.String() != tc.body {
			t.Fatalf("%s GET %s = %d %q, want %d %q", tc.email, tc.path, got.Code, got.Body, tc.status, tc.body)
		}
	}

	create := func(email, chat string) *httptest.ResponseRecorder {
		return send(email, http.MethodPost, "/api/uploads", tusHeader("4", map[string]string{"chatId": chat, "filename": "a.txt"}))
	}
	if got := create("", filesHostChat); got.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous upload = %d %q", got.Code, got.Body)
	}
	// The administrator skips the membership check but not the files tool.
	f.policy.deny("admin@example.com")
	if got := create("admin@example.com", filesProjectChat); got.Code != http.StatusForbidden || got.Body.String() != jsonError("not a member of this chat's project") {
		t.Fatalf("denied administrator upload = %d %q", got.Code, got.Body)
	}
	if check := f.policy.last(); check.Permission != "workspace.files.use" || check.Scope != rbac.ProjectScope(filesProject) {
		t.Fatalf("administrator upload check = %+v", check)
	}
	f.policy.allow("admin@example.com")
	if got := create("admin@example.com", filesProjectChat); got.Code != http.StatusCreated {
		t.Fatalf("administrator upload = %d %q", got.Code, got.Body)
	}
	// Projects are not wired here, so nobody but an administrator is a
	// member of a project for uploads.
	if got := create("member@example.com", filesProjectChat); got.Code != http.StatusForbidden {
		t.Fatalf("member upload without projects = %d %q", got.Code, got.Body)
	}
	if got := create("member@example.com", filesHostChat); got.Code != http.StatusCreated {
		t.Fatalf("member upload outside a project = %d %q", got.Code, got.Body)
	}
	if got := create("denied@example.com", filesHostChat); got.Code != http.StatusForbidden {
		t.Fatalf("denied upload = %d %q", got.Code, got.Body)
	}
	if got := create("member@example.com", "deadbeef"); got.Code != http.StatusInternalServerError || got.Body.String() != jsonError("chat not found") {
		t.Fatalf("upload into an unknown chat = %d %q", got.Code, got.Body)
	}
	entries := f.uploadEntries()
	if len(entries) != 2 || entries[0].Actor.Email != "admin@example.com" || entries[1].Actor.Email != "member@example.com" ||
		entries[0].Target.ID != filesProjectChat || entries[1].Target.ID != filesHostChat {
		t.Fatalf("upload audit = %+v", entries)
	}
}
