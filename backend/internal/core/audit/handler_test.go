package audit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
)

// auditTestAdmins are the callers the tests sign in as, mapped to whether
// each is an administrator.
var auditTestAdmins = map[string]bool{
	"admin@example.com":  true,
	"member@example.com": false,
}

// newAuditTestHandler serves the audit routes over a log in a temporary
// folder.
func newAuditTestHandler(t *testing.T) (*http.ServeMux, *Service) {
	t.Helper()
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("New audit store: %v", err)
	}
	auditLog := New(store)
	mux := http.NewServeMux()
	NewHandler(auditLog, HandlerConfig{}).RegisterRoutes(mux)
	return mux, auditLog
}

// auditRequest sends one request as email, or as nobody when email is "".
// The caller is attached as the auth middleware attaches it for a signed-in
// account.
func auditRequest(t *testing.T, mux *http.ServeMux, method, path, email string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if email != "" {
		req = req.WithContext(coretransport.WithCaller(req.Context(), coreaccess.Caller{
			Email: email, Sub: "sub-" + email, IsAdmin: auditTestAdmins[email],
		}))
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// With authentication disabled, every caller reads the log; without a log,
// both routes answer 503 before looking at the caller.
func TestAuditRoutesWithoutAuthenticationOrLog(t *testing.T) {
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	open := http.NewServeMux()
	NewHandler(New(store), HandlerConfig{AuthenticationDisabled: true}).RegisterRoutes(open)
	missing := http.NewServeMux()
	NewHandler(nil, HandlerConfig{}).RegisterRoutes(missing)
	for _, path := range []string{"/api/admin/audit", "/api/admin/audit/export"} {
		if rec := auditRequest(t, open, http.MethodGet, path, ""); rec.Code != http.StatusOK {
			t.Fatalf("open %s = %d (%s), want 200", path, rec.Code, rec.Body)
		}
		if rec := auditRequest(t, missing, http.MethodGet, path, ""); rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("missing log %s = %d (%s), want 503", path, rec.Code, rec.Body)
		}
	}
}

func TestAuditRoutesAreAdminOnly(t *testing.T) {
	mux, _ := newAuditTestHandler(t)

	tests := []struct {
		name  string
		path  string
		email string
		want  int
	}{
		{name: "query without a session", path: "/api/admin/audit", email: "", want: http.StatusUnauthorized},
		{name: "query as a member", path: "/api/admin/audit", email: "member@example.com", want: http.StatusForbidden},
		{name: "query as an admin", path: "/api/admin/audit", email: "admin@example.com", want: http.StatusOK},
		{name: "export without a session", path: "/api/admin/audit/export", email: "", want: http.StatusUnauthorized},
		{name: "export as a member", path: "/api/admin/audit/export", email: "member@example.com", want: http.StatusForbidden},
		{name: "export as an admin", path: "/api/admin/audit/export", email: "admin@example.com", want: http.StatusOK},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := auditRequest(t, mux, http.MethodGet, tc.path, tc.email)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestAuditRoutesRejectNonGetMethods(t *testing.T) {
	mux, _ := newAuditTestHandler(t)

	for _, path := range []string{"/api/admin/audit", "/api/admin/audit/export"} {
		for _, method := range []string{http.MethodPost, http.MethodDelete, http.MethodPut} {
			rec := auditRequest(t, mux, method, path, "admin@example.com")
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want %d", method, path, rec.Code, http.StatusMethodNotAllowed)
			}
		}
	}
}

func TestAuditQueryAppliesFiltersAndPaginates(t *testing.T) {
	mux, auditLog := newAuditTestHandler(t)

	base := time.Now().UTC().Add(-time.Hour)
	for i, action := range []string{"project.create", "project.secret.read", "auth.login.success"} {
		entry := Success(action, Target{Type: "project", ID: "p1"}, nil)
		entry.At = base.Add(time.Duration(i) * time.Minute)
		entry.Actor = Actor{Email: "admin@example.com"}
		auditLog.Record(context.Background(), entry)
	}

	rec := auditRequest(t, mux, http.MethodGet, "/api/admin/audit?action=project.&limit=1", "admin@example.com")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	var page Page
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(page.Entries) != 1 || page.Entries[0].Action != "project.secret.read" {
		t.Fatalf("entries = %+v, want the newest project action first", page.Entries)
	}
	if page.NextCursor == "" {
		t.Fatal("NextCursor is empty, want a resumable page")
	}

	rec = auditRequest(
		t,
		mux, http.MethodGet,
		"/api/admin/audit?action=project.&limit=1&cursor="+page.NextCursor,
		"admin@example.com",
	)
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode page 2: %v", err)
	}
	if len(page.Entries) != 1 || page.Entries[0].Action != "project.create" {
		t.Fatalf("second page = %+v", page.Entries)
	}
}

func TestAuditQueryRejectsUnparseableTimeBounds(t *testing.T) {
	mux, _ := newAuditTestHandler(t)

	for _, query := range []string{"?from=yesterday", "?to=soon"} {
		rec := auditRequest(t, mux, http.MethodGet, "/api/admin/audit"+query, "admin@example.com")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status for %s = %d, want %d", query, rec.Code, http.StatusBadRequest)
		}
	}
}

func TestAuditExportStreamsJSONLAttachment(t *testing.T) {
	mux, auditLog := newAuditTestHandler(t)

	entry := Success("project.create", Target{Type: "project", ID: "p1"}, nil)
	entry.Actor = Actor{Email: "admin@example.com"}
	auditLog.Record(context.Background(), entry)

	rec := auditRequest(t, mux, http.MethodGet, "/api/admin/audit/export", "admin@example.com")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/x-ndjson" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "audit-log.jsonl") {
		t.Fatalf("Content-Disposition = %q", got)
	}
	body := strings.TrimSpace(rec.Body.String())
	if !strings.Contains(body, `"action":"project.create"`) {
		t.Fatalf("export body = %q", body)
	}
	if strings.Count(body, "\n") != 0 {
		t.Fatalf("export returned %d lines, want exactly one", strings.Count(body, "\n")+1)
	}
}

func TestAuditExportPreservesFiltersAndOrderAcrossPages(t *testing.T) {
	mux, auditLog := newAuditTestHandler(t)
	start := time.Date(2026, time.June, 1, 0, 0, 0, 0, time.UTC)
	const count = 501
	for i := 0; i < count; i++ {
		entry := Success("agent.run.start", Target{Type: "chat", ID: "chat-a"}, Meta{
			"projectId": "project-a",
			"accountId": "<&>",
		})
		entry.At = start.Add(time.Duration(i) * time.Second)
		entry.Actor = Actor{Email: "admin@example.com"}
		auditLog.Record(context.Background(), entry)
	}
	for _, excluded := range []Entry{
		{ProjectID: "project-b", Actor: Actor{Email: "admin@example.com"}, Action: "agent.run.start", Target: Target{ID: "chat-a"}},
		{ProjectID: "project-a", Actor: Actor{Email: "member@example.com"}, Action: "agent.run.start", Target: Target{ID: "chat-a"}},
		{ProjectID: "project-a", Actor: Actor{Email: "admin@example.com"}, Action: "project.secret.set", Target: Target{ID: "chat-a"}},
		{ProjectID: "project-a", Actor: Actor{Email: "admin@example.com"}, Action: "agent.run.start", Target: Target{ID: "chat-b"}},
		{ProjectID: "project-a", At: start.Add(-time.Second), Actor: Actor{Email: "admin@example.com"}, Action: "agent.run.start", Target: Target{ID: "chat-a"}},
		{ProjectID: "project-a", At: start.Add(count * time.Second), Actor: Actor{Email: "admin@example.com"}, Action: "agent.run.start", Target: Target{ID: "chat-a"}},
	} {
		if excluded.At.IsZero() {
			excluded.At = start
		}
		auditLog.Record(context.Background(), excluded)
	}
	query := url.Values{
		"project": {" project-a "},
		"actor":   {" ADMIN@example.com "},
		"action":  {" agent. "},
		"target":  {" chat-a "},
		"from":    {start.Format(time.RFC3339)},
		"to":      {start.Add(count * time.Second).Format(time.RFC3339)},
		// An export controls its own paging and ignores table pagination.
		"limit":  {"1"},
		"cursor": {"invalid"},
	}
	rec := auditRequest(t, mux, http.MethodGet, "/api/admin/audit/export?"+query.Encode(), "admin@example.com")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	lines := strings.Split(strings.TrimSuffix(rec.Body.String(), "\n"), "\n")
	if len(lines) != count {
		t.Fatalf("exported %d entries, want %d", len(lines), count)
	}
	for i, line := range lines {
		var entry Entry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		if want := start.Add(time.Duration(count-1-i) * time.Second); !entry.At.Equal(want) {
			t.Fatalf("entry %d timestamp = %s, want %s", i, entry.At, want)
		}
		if !strings.Contains(line, `"accountId":"\u003c\u0026\u003e"`) {
			t.Fatalf("entry %d lost JSON escaping: %s", i, line)
		}
	}
}

func TestParseAuditTimeAcceptsRFC3339AndMillis(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want time.Time
		fail bool
	}{
		{name: "empty is unbounded", raw: "", want: time.Time{}},
		{name: "rfc3339", raw: "2026-08-17T10:00:00Z", want: time.Date(2026, 8, 17, 10, 0, 0, 0, time.UTC)},
		{name: "unix millis", raw: "1755424800000", want: time.UnixMilli(1755424800000).UTC()},
		{name: "garbage", raw: "not-a-time", fail: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseAuditTime(tc.raw)
			if tc.fail {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseAuditTime: %v", err)
			}
			if !got.Equal(tc.want) {
				t.Fatalf("time = %s, want %s", got, tc.want)
			}
		})
	}
}
