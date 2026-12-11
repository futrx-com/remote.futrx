package tests

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/transport"
)

// The files gate answers before the caller is read, the chat is looked up, or
// the disk is touched, on every path of the chat files routes.
func TestWorkspaceDenialsPrecedeFilesystemOperationsOperations(t *testing.T) {
	for _, tc := range []struct{ path, capability string }{
		{"/api/chats/abcd/files", "files"}, {"/api/chats/abcd/files/search", "files"},
		{"/api/chats/abcd/files/download?path=notes.txt", "files"}, {"/api/chats/abcd/files/download-folder", "files"},
		{"/api/chats/abcd/media-open?path=%2Fworkspace%2Fphoto.png", "files"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			f := newFixture(t)
			f.chats.metas["abcd"] = chatservice.Meta{ID: "abcd", ProjectID: "beef", Cwd: f.hostWS}
			f.policy.err = coreaccess.ErrDenied
			mux := f.mux(t, f.service(), transport.Config{})

			rec := serve(mux, &member, http.MethodGet, tc.path, nil, "")
			checks := f.policy.recorded()
			if rec.Code != 403 || rec.Body.String() != "workspace access denied\n" || f.files.count() != 0 || len(f.access.calledWith()) != 0 ||
				len(checks) != 1 || checks[0].Scope != coreaccess.ProjectScope("beef") || checks[0].Permission != coreaccess.Key("workspace."+tc.capability+".use") {
				t.Fatalf("denial: status=%d body=%q opens=%d lookups=%v checks=%v", rec.Code, rec.Body, f.files.count(), f.access.calledWith(), checks)
			}
			f.policy.err = nil
			rec = serve(mux, &member, http.MethodGet, tc.path, nil, "")
			if rec.Code == http.StatusForbidden || len(f.access.calledWith()) != 1 {
				t.Fatalf("allowed request not passed: %d %q", rec.Code, rec.Body)
			}
		})
	}
}

func TestWorkspaceMissingPolicyFailsClosed(t *testing.T) {
	f := newFixture(t)
	files := service.New(service.Config{}, f.files, f.uploads, service.Dependencies{Chats: f.chats, ChatAccess: f.access})
	mux := f.mux(t, files, transport.Config{})
	rec := serve(mux, &admin, http.MethodGet, "/api/chats/"+hostChat+"/files", nil, "")
	if rec.Code != 403 {
		t.Fatal(rec.Code)
	}
	// So does a workspace access service built without an authorizer.
	files = service.New(service.Config{}, f.files, f.uploads, service.Dependencies{Chats: f.chats, ChatAccess: f.access, WorkspaceAccess: workspaceaccessservice.New(nil)})
	if rec := serve(f.mux(t, files, transport.Config{}), &admin, http.MethodGet, "/api/chats/"+hostChat+"/files", nil, ""); rec.Code != 403 {
		t.Fatal(rec.Code)
	}
}

func TestMediaOpenRoute(t *testing.T) {
	f := newFixture(t)
	mux := f.mux(t, f.service(), transport.Config{})
	media := "/api/chats/" + hostChat + "/media-open?path="

	got := serve(mux, &member, http.MethodGet, media+"%2Fworkspace%2Fphoto.png", nil, "")
	if got.Code != http.StatusOK || got.Body.String() != "\x89PNG-photo" {
		t.Fatalf("media-open = %d %q", got.Code, got.Body)
	}
	for header, want := range map[string]string{
		"Content-Type":            "image/png",
		"Content-Disposition":     "inline; filename=photo.png",
		"Content-Security-Policy": workspacefiles.MediaContentSecurityPolicy,
		"X-Content-Type-Options":  "nosniff",
		"Accept-Ranges":           "bytes",
	} {
		if value := got.Header().Get(header); value != want {
			t.Fatalf("media-open %s = %q, want %q", header, value, want)
		}
	}
	ranged := serve(mux, &member, http.MethodGet, media+"%2Fworkspace%2Fphoto.png", http.Header{"Range": {"bytes=4-"}}, "")
	if ranged.Code != http.StatusPartialContent || ranged.Body.String() != "-photo" {
		t.Fatalf("ranged media-open = %d %q", ranged.Code, ranged.Body)
	}

	if err := os.Symlink(filepath.Join(f.base, "projects", "secret.png"), filepath.Join(f.hostWS, "escape.png")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		caller *coreaccess.Caller
		method string
		path   string
		status int
		body   string
	}{
		{"project member", &member, http.MethodGet, "/api/chats/" + projectChat + "/media-open?path=%2Fworkspace%2Fclip.mp4", http.StatusOK, "mp4-bytes"},
		{"unsupported", &member, http.MethodGet, media + "%2Fworkspace%2Fnotes.txt", http.StatusUnsupportedMediaType, jsonError("file type cannot be opened in browser")},
		{"missing", &member, http.MethodGet, media + "%2Fworkspace%2Fmissing.png", http.StatusNotFound, jsonError("file not found")},
		{"escaping symlink", &member, http.MethodGet, media + "%2Fworkspace%2Fescape.png", http.StatusNotFound, jsonError("file not found")},
		{"traversal", &member, http.MethodGet, media + "%2Fworkspace%2F..%2F..%2Fsecret.png", http.StatusBadRequest, jsonError("path is outside this chat workspace")},
		{"outside", &member, http.MethodGet, media + "%2Fetc%2Fpasswd", http.StatusBadRequest, jsonError("path is outside this chat workspace")},
		{"relative", &member, http.MethodGet, media + "photo.png", http.StatusBadRequest, jsonError("path must be absolute")},
		{"empty", &member, http.MethodGet, media, http.StatusBadRequest, jsonError("path is required")},
		{"method", &member, http.MethodPost, media + "%2Fworkspace%2Fphoto.png", http.StatusMethodNotAllowed, jsonError("method not allowed")},
		{"unauthenticated", nil, http.MethodGet, media + "%2Fworkspace%2Fphoto.png", http.StatusForbidden, "workspace access denied\n"},
		{"denied", &denied, http.MethodGet, media + "%2Fworkspace%2Fphoto.png", http.StatusForbidden, "workspace access denied\n"},
		{"not a project member", &outsider, http.MethodGet, "/api/chats/" + projectChat + "/media-open?path=%2Fworkspace%2Fclip.mp4", http.StatusForbidden, jsonError("not a member of this chat's project")},
		{"unknown chat", &member, http.MethodGet, "/api/chats/deadbeef/media-open?path=%2Fworkspace%2Fphoto.png", http.StatusNotFound, "404 page not found\n"},
	} {
		got := serve(mux, tc.caller, tc.method, tc.path, nil, "")
		if got.Code != tc.status || got.Body.String() != tc.body {
			t.Fatalf("%s: %s %s = %d %q, want %d %q", tc.name, tc.method, tc.path, got.Code, got.Body, tc.status, tc.body)
		}
	}
}

func TestDownloadRoute(t *testing.T) {
	f := newFixture(t)
	mux := f.mux(t, f.service(), transport.Config{})
	download := "/api/chats/" + hostChat + "/files/download?path="

	got := serve(mux, &member, http.MethodGet, download+"notes.txt", nil, "")
	if got.Code != http.StatusOK || got.Body.String() != "hello notes" ||
		got.Header().Get("Content-Disposition") != "attachment; filename=notes.txt" ||
		got.Header().Get("X-Content-Type-Options") != "nosniff" ||
		got.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("download = %d %q %v", got.Code, got.Body, got.Header())
	}

	for _, tc := range []struct {
		name   string
		method string
		path   string
		status int
		body   string
	}{
		{"nested", http.MethodGet, download + "sub%2Fkeep.txt", http.StatusOK, "kept"},
		{"project chat from src", http.MethodGet, "/api/chats/" + projectChat + "/files/download?path=src%2Fapp.go", http.StatusOK, "package main"},
		{"traversal is collapsed", http.MethodGet, download + "..%2F..%2Fsecret.png", http.StatusNotFound, jsonError("file not found")},
		{"directory", http.MethodGet, download + "sub", http.StatusNotFound, jsonError("file not found")},
		{"empty", http.MethodGet, download, http.StatusBadRequest, jsonError("invalid path")},
		{"method", http.MethodDelete, download + "notes.txt", http.StatusMethodNotAllowed, jsonError("method not allowed")},
		{"trailing slash", http.MethodGet, "/api/chats/" + hostChat + "/files/download/?path=notes.txt", http.StatusNotFound, jsonError("not found")},
		{"files", http.MethodGet, "/api/chats/" + hostChat + "/files", http.StatusNotFound, jsonError("not found")},
		{"files tree", http.MethodPost, "/api/chats/" + hostChat + "/files/search", http.StatusNotFound, jsonError("not found")},
	} {
		got := serve(mux, &member, tc.method, tc.path, nil, "")
		if got.Code != tc.status || got.Body.String() != tc.body {
			t.Fatalf("%s: %s %s = %d %q, want %d %q", tc.name, tc.method, tc.path, got.Code, got.Body, tc.status, tc.body)
		}
	}

	spaced := filepath.Join(f.hostWS, "my notes.txt")
	writeFiles(t, map[string]string{spaced: "spaced"})
	if got := serve(mux, &member, http.MethodGet, download+"my%20notes.txt", nil, ""); got.Header().Get("Content-Disposition") != `attachment; filename="my notes.txt"` {
		t.Fatalf("spaced download disposition = %q", got.Header().Get("Content-Disposition"))
	}
}

// Without a signed-in caller the routes answer 401 once the gate passes, and
// with authentication off every caller is an administrator.
func TestFileRoutesCaller(t *testing.T) {
	f := newFixture(t)
	path := "/api/chats/" + projectChat + "/files/download?path=src%2Fapp.go"

	// The gate passes on the actor alone; the caller is read afterwards.
	request := func(mux http.Handler) (int, string) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req = req.WithContext(coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor(outsider.Email)))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	if code, body := request(f.mux(t, f.service(), transport.Config{})); code != http.StatusUnauthorized || body != jsonError("authentication required") {
		t.Fatalf("no caller = %d %q", code, body)
	}
	if code, body := request(f.mux(t, f.service(), transport.Config{AuthenticationDisabled: true})); code != http.StatusOK || body != "package main" {
		t.Fatalf("authentication off = %d %q", code, body)
	}
	if got := f.access.calledWith(); len(got) != 1 || got[0] != "" {
		t.Fatalf("lookups = %q, want one for the anonymous administrator", got)
	}
}

func TestFileRoutesChatErrors(t *testing.T) {
	storeFailed := errors.New("chat store offline")
	for _, tc := range []struct {
		err    error
		status int
		body   string
	}{
		{coreaccess.ErrDenied, http.StatusForbidden, jsonError("permission denied")},
		{chat.ErrInvalidID, http.StatusBadRequest, jsonError("invalid chat id")},
		{chat.ErrNotFound, http.StatusNotFound, jsonError("chat not found")},
		{chat.ErrProjectAccessDenied, http.StatusForbidden, jsonError("not a member of this chat's project")},
		{storeFailed, http.StatusInternalServerError, jsonError("chat store offline")},
	} {
		f := newFixture(t)
		f.access.err = tc.err
		mux := f.mux(t, f.service(), transport.Config{})
		for _, path := range []string{
			"/api/chats/" + hostChat + "/media-open?path=%2Fworkspace%2Fphoto.png",
			"/api/chats/" + hostChat + "/files/download?path=notes.txt",
			"/api/chats/" + hostChat + "/files/",
		} {
			got := serve(mux, &member, http.MethodPut, path, nil, "")
			if got.Code != tc.status || got.Body.String() != tc.body {
				t.Fatalf("%v: %s = %d %q, want %d %q", tc.err, path, got.Code, got.Body, tc.status, tc.body)
			}
		}
		if f.files.count() != 0 {
			t.Fatalf("%v: a file was opened", tc.err)
		}
	}
}

func TestFileRoutesWithoutChats(t *testing.T) {
	f := newFixture(t)
	files := service.New(service.Config{}, f.files, f.uploads, service.Dependencies{WorkspaceAccess: workspaceaccessservice.New(f.policy)})
	got := serve(f.mux(t, files, transport.Config{}), &member, http.MethodGet, "/api/chats/"+hostChat+"/files/download?path=notes.txt", nil, "")
	if got.Code != http.StatusServiceUnavailable || got.Body.String() != "workspace unavailable\n" {
		t.Fatalf("without chats = %d %q", got.Code, got.Body)
	}
}

// tusHeader returns tus request headers for an upload of length bytes with
// metadata, given as raw "key value" pairs whose values are base64 encoded.
func tusHeader(length string, metadata ...string) http.Header {
	header := http.Header{"Tus-Resumable": {"1.0.0"}}
	if length != "" {
		header.Set("Upload-Length", length)
	}
	pairs := make([]string, 0, len(metadata))
	for _, pair := range metadata {
		key, value, ok := strings.Cut(pair, " ")
		if ok {
			pair = key + " " + base64.StdEncoding.EncodeToString([]byte(value))
		}
		pairs = append(pairs, pair)
	}
	if len(pairs) > 0 {
		header.Set("Upload-Metadata", strings.Join(pairs, ","))
	}
	return header
}

// uploadEntries returns the recorded upload audit entries.
func (f *fixture) uploadEntries() []coreaudit.Entry {
	var out []coreaudit.Entry
	for _, entry := range f.audit.recorded() {
		if entry.Action == coreaudit.ActionWorkspaceFileUpload {
			out = append(out, entry)
		}
	}
	return out
}

// upload creates an upload of content into chat as caller and sends it in
// one chunk, returning the upload's path.
func upload(t *testing.T, mux http.Handler, caller *coreaccess.Caller, chat, filename, content string) string {
	t.Helper()
	created := serve(mux, caller, http.MethodPost, workspacefiles.UploadsRoute,
		tusHeader(strconv.Itoa(len(content)), "chatId "+chat, "filename "+filename), "")
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d %q", created.Code, created.Body)
	}
	location := created.Header().Get("Location")
	if !strings.HasPrefix(location, "http://example.com"+workspacefiles.UploadsBasePath) {
		t.Fatalf("Location = %q", location)
	}
	path := strings.TrimPrefix(location, "http://example.com")
	patch := serve(mux, caller, http.MethodPatch, path, http.Header{
		"Tus-Resumable": {"1.0.0"}, "Upload-Offset": {"0"}, "Content-Type": {"application/offset+octet-stream"},
	}, content)
	if patch.Code != http.StatusNoContent || patch.Header().Get("Upload-Offset") != strconv.Itoa(len(content)) {
		t.Fatalf("PATCH = %d %v %q", patch.Code, patch.Header(), patch.Body)
	}
	return path
}

func TestUploadRoutes(t *testing.T) {
	f := newFixture(t)
	mux := f.mux(t, f.service(), transport.Config{})

	path := upload(t, mux, &member, projectChat, "report.pdf", "payload")
	dest := filepath.Join(f.projectWS, ".uploads", "report.pdf")
	waitFor(t, "the upload to move into the chat", func() bool {
		data, err := os.ReadFile(dest)
		return err == nil && string(data) == "payload"
	})
	entries := f.uploadEntries()
	if len(entries) != 1 || entries[0].Target != (coreaudit.Target{Type: coreaudit.TargetChat, ID: projectChat}) ||
		entries[0].Meta["bytes"] != "7" || !entries[0].OK {
		t.Fatalf("audit = %+v", entries)
	}
	// The finished upload is gone from the upload folder, so tus no longer
	// knows it.
	waitFor(t, "the upload folder to empty", func() bool {
		return serve(mux, &member, http.MethodHead, path, http.Header{"Tus-Resumable": {"1.0.0"}}, "").Code == http.StatusNotFound
	})

	for _, tc := range []struct {
		name   string
		caller *coreaccess.Caller
		header http.Header
		status int
		body   string
	}{
		{"no chat", &member, tusHeader("7", "filename a.txt"), http.StatusBadRequest, jsonError("upload missing chatId in Upload-Metadata")},
		{"empty chat", &member, tusHeader("7", "chatId", "filename a.txt"), http.StatusBadRequest, jsonError("upload missing chatId in Upload-Metadata")},
		{"chat not base64", &member, http.Header{"Tus-Resumable": {"1.0.0"}, "Upload-Length": {"7"}, "Upload-Metadata": {"chatId %%%"}}, http.StatusBadRequest, jsonError("upload missing chatId in Upload-Metadata")},
		{"other key", &member, tusHeader("7", "chatIds "+hostChat), http.StatusBadRequest, jsonError("upload missing chatId in Upload-Metadata")},
		{"not a member", &outsider, tusHeader("7", "chatId "+projectChat), http.StatusForbidden, jsonError("not a member of this chat's project")},
		{"denied the files tool", &denied, tusHeader("7", "chatId "+hostChat), http.StatusForbidden, jsonError("not a member of this chat's project")},
		{"nobody signed in", nil, tusHeader("7", "chatId "+hostChat), http.StatusForbidden, jsonError("not a member of this chat's project")},
		{"unknown chat", &member, tusHeader("7", "chatId deadbeef"), http.StatusInternalServerError, jsonError("chat not found")},
		{"no version", &member, http.Header{"Upload-Length": {"7"}}, http.StatusPreconditionFailed, "Tus-Resumable"},
	} {
		got := serve(mux, tc.caller, http.MethodPost, workspacefiles.UploadsRoute, tc.header, "")
		if got.Code != tc.status || !strings.Contains(got.Body.String(), tc.body) {
			t.Fatalf("%s: create = %d %q, want %d %q", tc.name, got.Code, got.Body, tc.status, tc.body)
		}
	}
	if entries := f.uploadEntries(); len(entries) != 1 {
		t.Fatalf("refused uploads were audited: %+v", entries)
	}

	// Metadata keys are matched exactly and blank pairs are skipped.
	created := serve(mux, &member, http.MethodPost, workspacefiles.UploadsRoute,
		tusHeader("3", "filename a.txt", "", "chatIdx x", "chatId  "+hostChat+" "), "")
	if created.Code != http.StatusCreated {
		t.Fatalf("create with extra metadata = %d %q", created.Code, created.Body)
	}
	if entries := f.uploadEntries(); len(entries) != 2 || entries[1].Target.ID != hostChat || entries[1].Meta["bytes"] != "3" {
		t.Fatalf("audit = %+v", entries)
	}
	second := strings.TrimPrefix(created.Header().Get("Location"), "http://example.com")
	if head := serve(mux, &member, http.MethodHead, second, http.Header{"Tus-Resumable": {"1.0.0"}}, ""); head.Code != http.StatusOK ||
		head.Header().Get("Upload-Offset") != "0" || head.Header().Get("Upload-Length") != "3" {
		t.Fatalf("HEAD = %d %v", head.Code, head.Header())
	}
	if get := serve(mux, &member, http.MethodGet, second, nil, ""); get.Code != http.StatusOK {
		t.Fatalf("GET = %d %q", get.Code, get.Body)
	}
	if put := serve(mux, &member, http.MethodPut, second, http.Header{"Tus-Resumable": {"1.0.0"}}, ""); put.Code != http.StatusMethodNotAllowed || put.Body.String() != "method not allowed\n" {
		t.Fatalf("PUT = %d %q", put.Code, put.Body)
	}
	if del := serve(mux, &member, http.MethodDelete, second, http.Header{"Tus-Resumable": {"1.0.0"}}, ""); del.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d %q", del.Code, del.Body)
	}
	if head := serve(mux, &member, http.MethodHead, second, http.Header{"Tus-Resumable": {"1.0.0"}}, ""); head.Code != http.StatusNotFound {
		t.Fatalf("HEAD after DELETE = %d", head.Code)
	}

	options := serve(mux, nil, http.MethodOptions, workspacefiles.UploadsRoute, nil, "")
	if options.Code != http.StatusOK || options.Header().Get("Tus-Max-Size") != "10737418240" || options.Header().Get("Tus-Version") != "1.0.0" {
		t.Fatalf("OPTIONS = %d %v", options.Code, options.Header())
	}
}

func TestUploadSizeLimit(t *testing.T) {
	f := newFixture(t)
	f.config = service.Config{UploadMaxBytes: 5}
	mux := f.mux(t, f.service(), transport.Config{})

	if options := serve(mux, nil, http.MethodOptions, workspacefiles.UploadsRoute, nil, ""); options.Header().Get("Tus-Max-Size") != "5" {
		t.Fatalf("Tus-Max-Size = %q", options.Header().Get("Tus-Max-Size"))
	}
	got := serve(mux, &member, http.MethodPost, workspacefiles.UploadsRoute, tusHeader("6", "chatId "+hostChat, "filename big.bin"), "")
	if got.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized create = %d %q", got.Code, got.Body)
	}
	// The gate passed and audited the upload before tus refused its size.
	if entries := f.uploadEntries(); len(entries) != 1 || !entries[0].OK || entries[0].Meta["bytes"] != "6" {
		t.Fatalf("audit = %+v", entries)
	}
	upload(t, mux, &member, hostChat, "small.txt", "12345")
	waitFor(t, "the upload at the limit to arrive", func() bool {
		data, err := os.ReadFile(filepath.Join(f.hostWS, ".uploads", "small.txt"))
		return err == nil && string(data) == "12345"
	})
}

// With authentication off the upload gate is skipped entirely, as it was
// when the wiring passed the absent gate as a typed nil: the chat is not
// even looked up, but a chat ID is still required and the upload audited.
func TestUploadsWithAuthenticationOff(t *testing.T) {
	f := newFixture(t)
	mux := f.mux(t, f.service(), transport.Config{AuthenticationDisabled: true})

	got := serve(mux, &denied, http.MethodPost, workspacefiles.UploadsRoute, tusHeader("1", "chatId deadbeef", "filename a.txt"), "")
	if got.Code != http.StatusCreated || f.chats.gets != 0 || len(f.policy.recorded()) != 0 {
		t.Fatalf("create = %d %q, chat lookups %d, checks %v", got.Code, got.Body, f.chats.gets, f.policy.recorded())
	}
	if entries := f.uploadEntries(); len(entries) != 1 || entries[0].Target.ID != "deadbeef" {
		t.Fatalf("audit = %+v", entries)
	}
	if got := serve(mux, nil, http.MethodPost, workspacefiles.UploadsRoute, tusHeader("1", "filename a.txt"), ""); got.Code != http.StatusBadRequest {
		t.Fatalf("create without a chat = %d %q", got.Code, got.Body)
	}
}

// An upload that cannot be moved into its chat is discarded.
func TestFailedUploadIsDiscarded(t *testing.T) {
	f := newFixture(t)
	writeFiles(t, map[string]string{filepath.Join(f.hostWS, ".uploads", "taken.txt"): "existing"})
	mux := f.mux(t, f.service(), transport.Config{})

	path := upload(t, mux, &member, hostChat, "taken.txt", "new")
	waitFor(t, "the failed upload to be discarded", func() bool {
		return serve(mux, &member, http.MethodHead, path, http.Header{"Tus-Resumable": {"1.0.0"}}, "").Code == http.StatusNotFound
	})
	if data, _ := os.ReadFile(filepath.Join(f.hostWS, ".uploads", "taken.txt")); string(data) != "existing" {
		t.Fatalf("existing upload = %q", data)
	}
	entries, _ := os.ReadDir(f.uploads.Dir())
	if len(entries) != 0 {
		t.Fatalf("upload folder still holds %v", entries)
	}
}
