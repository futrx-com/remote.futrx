package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/transport"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// The route fixture's callers. Only chatRoutesMember belongs to
// chatRoutesProject; chatRoutesAdmin reaches every project.
const (
	chatRoutesAdmin    = "admin@example.com"
	chatRoutesMember   = "member@example.com"
	chatRoutesOutsider = "outsider@example.com"
	chatRoutesProject  = "p1"
)

// chatRoutesFixture serves the chat routes over a real store, with the
// permission service, and project membership faked by chatRoutesProjects.
// Requests carry the caller and actor the auth middleware records.
type chatRoutesFixture struct {
	t           *testing.T
	store       *storage.Store
	permissions *coreaccess.Service
	projects    chatRoutesProjects
	chats       *service.Service
	handler     http.Handler
}

// chatRoutesProjects is the project service as the chat feature sees it:
// membership, the projects a caller may see, and a project's workspace.
type chatRoutesProjects struct{ workspace string }

// chatRoutesIdentities is the user directory: chatRoutesAdmin is the
// administrator and everyone is registered.
type chatRoutesIdentities struct{}

// chatRoutesMembership is project membership as the permission service
// asks for it.
type chatRoutesMembership struct{}

// newChatRoutesFixture returns a fixture with an empty store; serve mounts
// the routes.
func newChatRoutesFixture(t *testing.T) *chatRoutesFixture {
	t.Helper()
	registry := coreaccess.MustRegistry(coreaccess.ManagementDefinitions(), service.PermissionDefinitions())
	policy, err := coreaccess.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	permissions, err := coreaccess.NewService(context.Background(), registry, policy, chatRoutesIdentities{}, chatRoutesMembership{})
	if err != nil {
		t.Fatal(err)
	}
	return &chatRoutesFixture{
		t:           t,
		store:       testStore(t),
		permissions: permissions,
		projects:    chatRoutesProjects{workspace: t.TempDir()},
	}
}

// serve mounts the chat routes over chats. A project listing error fails
// the test.
func (f *chatRoutesFixture) serve(chats *service.Service, config transport.Config) {
	f.chats = chats
	if config.SendProjectError == nil {
		config.SendProjectError = func(_ http.ResponseWriter, err error) { f.t.Errorf("project search: %v", err) }
	}
	mux := http.NewServeMux()
	transport.New(chats, service.NewAccessService(chats, f.projects), config).RegisterRoutes(mux)
	f.handler = mux
}

// do sends a request as email, or anonymously when email is empty.
func (f *chatRoutesFixture) do(t *testing.T, email, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if email != "" {
		request = request.WithContext(callerContext(email))
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

// callerContext carries email as the signed-in caller and the permission
// actor, as the auth middleware records them.
func callerContext(email string) context.Context {
	ctx := coretransport.WithCaller(context.Background(), coreaccess.Caller{
		Email: email, Sub: "sub-" + email, IsAdmin: email == chatRoutesAdmin,
	})
	return coreaccess.ContextWithActor(ctx, coreaccess.UserActor(email))
}

// adminContext acts as the administrator.
func adminContext() context.Context {
	return coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor(chatRoutesAdmin))
}

// HasAccess reports whether email is a member of the project.
func (chatRoutesProjects) HasAccess(_ context.Context, id projectservice.ID, email string) (bool, error) {
	return id == chatRoutesProject && email == chatRoutesMember, nil
}

// ListVisible returns the project to its member and the administrator.
func (chatRoutesProjects) ListVisible(_ context.Context, email string, isAdmin bool) ([]projectservice.Meta, error) {
	if !isAdmin && email != chatRoutesMember {
		return []projectservice.Meta{}, nil
	}
	return []projectservice.Meta{{ID: chatRoutesProject, Name: "Members Only", Slug: "members-only"}}, nil
}

// WorkspaceForProject returns the project's workspace folder.
func (p chatRoutesProjects) WorkspaceForProject(_ context.Context, id service.ProjectID) (string, error) {
	if id != chatRoutesProject {
		return "", chat.ErrProjectNotFound
	}
	return p.workspace, nil
}

// IsAdmin reports whether email is the administrator.
func (chatRoutesIdentities) IsAdmin(_ context.Context, email string) (bool, error) {
	return email == chatRoutesAdmin, nil
}

// IsRegistered reports every user as registered.
func (chatRoutesIdentities) IsRegistered(context.Context, string) (bool, error) {
	return true, nil
}

// HasAccess reports whether email is a member of the project.
func (chatRoutesMembership) HasAccess(_ context.Context, projectID, email string) (bool, error) {
	return projectID == chatRoutesProject && email == chatRoutesMember, nil
}

func TestHTTPHostAndProjectChatCreationAndForkHonorPolicy(t *testing.T) {
	for _, projectScope := range []bool{false, true} {
		f := newChatRoutesFixture(t)
		chats := service.New(f.store, f.projects, nil, service.WithAuthorizer(f.permissions))
		f.serve(chats, transport.Config{})
		input := service.CreateInput{Title: "Allowed", Provider: chat.ProviderClaude}
		scope, key := coreaccess.PlatformScope(), coreaccess.Key(chat.PermissionHostCreate)
		if projectScope {
			input.ProjectID = chatRoutesProject
			scope = coreaccess.ProjectScope(chatRoutesProject)
			key = chat.PermissionProjectCreate
		}
		body, _ := json.Marshal(input)
		response := f.do(t, chatRoutesMember, "POST", "/api/chats", string(body))
		if response.Code != 201 {
			t.Fatalf("allowed create: %d %s", response.Code, response.Body)
		}
		var created service.Meta
		if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		forkPath := "/api/chats/" + string(created.ID) + "/fork"
		response = f.do(t, chatRoutesMember, "POST", forkPath, "")
		if response.Code != 201 {
			t.Fatalf("allowed fork: %d %s", response.Code, response.Body)
		}
		before, err := chats.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.permissions.SetAssignment(adminContext(), coreaccess.AssignmentInput{UserEmail: chatRoutesMember, Permission: key, Effect: coreaccess.Deny, Scope: scope}); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"/api/chats", forkPath} {
			response = f.do(t, chatRoutesMember, "POST", path, string(body))
			if response.Code != 403 {
				t.Fatalf("denied %s: %d %s", path, response.Code, response.Body)
			}
		}
		after, err := chats.List(context.Background())
		if err != nil || len(after) != len(before) {
			t.Fatalf("denied chat side effects: %v %v", after, err)
		}
	}
}

func TestHTTPChatCreationIgnoresTmuxSession(t *testing.T) {
	f := newChatRoutesFixture(t)
	f.serve(service.New(f.store, f.projects, nil, service.WithAuthorizer(f.permissions)), transport.Config{})

	// Older clients may still send tmuxSession. The key is ignored, whatever
	// its value, rather than rejected.
	for _, session := range []string{"main", "not a session name!"} {
		body, _ := json.Marshal(map[string]string{"title": "Old client", "provider": "claude", "tmuxSession": session})
		response := f.do(t, chatRoutesMember, "POST", "/api/chats", string(body))
		if response.Code != 201 {
			t.Fatalf("create with tmuxSession %q: %d %s", session, response.Code, response.Body)
		}
		var created map[string]json.RawMessage
		if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if _, ok := created["tmuxSession"]; ok {
			t.Fatalf("created chat echoes tmuxSession: %s", response.Body)
		}
	}
}

func TestWorkspaceSearchRoutesScopeMetadataCountsAndMessages(t *testing.T) {
	f := newChatRoutesFixture(t)
	ctx := context.Background()
	for _, meta := range []service.Meta{
		{ID: "aaaa", Title: "Private chat", ProjectID: chatRoutesProject, Provider: chat.ProviderClaude},
		{ID: "bbbb", Title: "Public chat", Provider: chat.ProviderCodex},
	} {
		if _, err := f.store.Create(ctx, meta); err != nil {
			t.Fatal(err)
		}
		if _, err := f.store.AppendEvent(ctx, meta.ID, service.Event{Type: "user", Text: "searchneedle", T: 1000}); err != nil {
			t.Fatal(err)
		}
	}
	f.serve(service.New(f.store, nil, nil, service.WithTranscriptSearchSource(f.store)), transport.Config{})

	response := f.do(t, chatRoutesOutsider, "POST", "/api/chats/search-metadata", `{"withCounts":true}`)
	var metadata service.WorkspaceSearchResult
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &metadata) != nil ||
		metadata.Total != 1 || len(metadata.Hits) != 1 || metadata.Hits[0].Chat.ID != "bbbb" ||
		metadata.Counts["provider"]["claude"] != 0 {
		t.Fatalf("outsider metadata: %d %s", response.Code, response.Body)
	}

	response = f.do(t, chatRoutesMember, "POST", "/api/chats/search-metadata", `{"query":"members only"}`)
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &metadata) != nil ||
		len(metadata.Hits) != 1 || metadata.Hits[0].Chat.ID != "aaaa" || metadata.Hits[0].MatchedField != "project" {
		t.Fatalf("member metadata: %d %s", response.Code, response.Body)
	}

	messageSearch := func(email string, want service.ID) {
		t.Helper()
		response := f.do(t, email, "POST", "/api/chats/search", `{"query":"searchneedle","facets":{"provider":["claude"]}}`)
		var hits []service.ChatSearchHit
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &hits) != nil {
			t.Fatalf("message search: %d %s", response.Code, response.Body)
		}
		if want == "" && len(hits) != 0 || want != "" && (len(hits) != 1 || hits[0].ChatID != want) {
			t.Fatalf("message scope for %s: %+v", email, hits)
		}
	}
	messageSearch(chatRoutesMember, "aaaa")
	messageSearch(chatRoutesOutsider, "")

	response = f.do(t, chatRoutesMember, "GET", "/api/chats/search?q=searchneedle", "")
	var hits []service.ChatSearchHit
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &hits) != nil || len(hits) != 2 {
		t.Fatalf("legacy message search: %d %s", response.Code, response.Body)
	}
	response = f.do(t, chatRoutesMember, "POST", "/api/chats/search-metadata", `{"facets":{"invalid":[]}}`)
	if response.Code != 400 {
		t.Fatalf("invalid filter: %d %s", response.Code, response.Body)
	}
}

// TestChatRoutesServeOneChatAndItsHistory walks one chat through every
// route: reading it, its events, transcript, and search, editing,
// rewinding, forking, marking it read and unread, and deleting it, with the
// error answers on the way.
func TestChatRoutesServeOneChatAndItsHistory(t *testing.T) {
	f := newChatRoutesFixture(t)
	chats := service.New(f.store, f.projects, nil,
		service.WithAuthorizer(f.permissions),
		service.WithTranscriptEventSource(f.store),
		service.WithTranscriptEventWindowSource(f.store),
		service.WithTranscriptReader(f.store),
		service.WithTranscriptSearchSource(f.store),
		service.WithCopiedEventAppender(f.store),
		service.WithBranchForker(f.store),
		service.WithBranchRewinder(f.store),
	)
	f.serve(chats, transport.Config{})
	ctx := context.Background()
	if _, err := f.store.Create(ctx, service.Meta{ID: "c0ffee01", Title: "History", Provider: chat.ProviderClaude}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.Create(ctx, service.Meta{ID: "c0ffee02", Title: "Members", ProjectID: chatRoutesProject, Provider: chat.ProviderClaude}); err != nil {
		t.Fatal(err)
	}
	for _, event := range []service.Event{
		{T: 100, Type: "user", TurnID: "one", Text: "first needle"},
		{T: 200, Type: "assistant_text", TurnID: "one", MessageID: "m1", Text: "first answer"},
		{T: 300, Type: "complete", TurnID: "one"},
		{T: 400, Type: "user", TurnID: "two", Text: "second needle"},
		{T: 500, Type: "complete", TurnID: "two"},
	} {
		if _, err := f.store.AppendEvent(ctx, "c0ffee01", event); err != nil {
			t.Fatal(err)
		}
	}
	type step struct {
		email, method, path, body string
		status                    int
		contains                  string
	}
	for _, s := range []step{
		{"", "GET", "/api/chats", "", 401, "authentication required"},
		{"", "GET", "/api/chats/c0ffee01", "", 401, "authentication required"},
		{"", "POST", "/api/chats/search-metadata", "{}", 401, "authentication required"},
		{"", "GET", "/api/chats/search?q=x", "", 401, "authentication required"},
		{chatRoutesOutsider, "GET", "/api/chats", "", 200, `"c0ffee01"`},
		{chatRoutesOutsider, "PUT", "/api/chats", "", 405, "method not allowed"},
		{chatRoutesOutsider, "POST", "/api/chats", "{", 400, "invalid json"},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee02", "", 403, ""},
		{chatRoutesOutsider, "GET", "/api/chats/NOT-HEX", "", 400, ""},
		{chatRoutesOutsider, "GET", "/api/chats/deadbeef", "", 404, "chat not found"},
		{chatRoutesMember, "GET", "/api/chats/c0ffee02", "", 200, `"Members"`},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01", "", 200, `"History"`},
		{chatRoutesOutsider, "PUT", "/api/chats/c0ffee01", "", 405, "method not allowed"},
		{chatRoutesOutsider, "PATCH", "/api/chats/c0ffee01", "{", 400, "invalid json"},
		{chatRoutesOutsider, "PATCH", "/api/chats/c0ffee01", `{"title":"Renamed"}`, 200, `"Renamed"`},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01/events?limit=2&before=5", "", 200, `"hasMore":true`},
		{chatRoutesOutsider, "POST", "/api/chats/c0ffee01/events", "", 405, "method not allowed"},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01/transcript?limit=1&bytes=x", "", 200, `"second needle"`},
		{chatRoutesOutsider, "POST", "/api/chats/c0ffee01/transcript", "", 405, "method not allowed"},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01/transcript/content?id=missing", "", 404, "transcript content not found"},
		{chatRoutesOutsider, "POST", "/api/chats/c0ffee01/transcript/content", "", 405, "method not allowed"},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01/search?q=needle&limit=1", "", 200, `"second`},
		{chatRoutesOutsider, "POST", "/api/chats/c0ffee01/search", "", 405, "method not allowed"},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01/unknown", "", 404, "not found"},
		{chatRoutesOutsider, "POST", "/api/chats/c0ffee01/read", "", 200, `"c0ffee01"`},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01/read", "", 405, "method not allowed"},
		{chatRoutesOutsider, "POST", "/api/chats/c0ffee01/unread", "", 200, `"c0ffee01"`},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01/unread", "", 405, "method not allowed"},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01/rewind", "", 405, "method not allowed"},
		{chatRoutesOutsider, "POST", "/api/chats/c0ffee01/rewind", "{", 400, "invalid json"},
		{chatRoutesOutsider, "POST", "/api/chats/c0ffee01/rewind", `{"beforeT":0}`, 400, ""},
		{chatRoutesOutsider, "POST", "/api/chats/c0ffee01/rewind", `{"beforeT":400}`, 200, `"first answer"`},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01/fork", "", 405, "method not allowed"},
		{chatRoutesOutsider, "POST", "/api/chats/c0ffee01/fork", "", 201, `"Renamed`},
		{chatRoutesOutsider, "PUT", "/api/chats/search", "", 405, "method not allowed"},
		{chatRoutesOutsider, "POST", "/api/chats/search", "{", 400, "invalid search request"},
		{chatRoutesOutsider, "POST", "/api/chats/search", `{"query":"needle","facets":{"invalid":[]}}`, 400, ""},
		{chatRoutesOutsider, "GET", "/api/chats/search?q=needle&before=bad", "", 400, ""},
		{chatRoutesOutsider, "GET", "/api/chats/search-metadata", "", 405, "method not allowed"},
		{chatRoutesOutsider, "POST", "/api/chats/search-metadata", "{", 400, "invalid search request"},
		{chatRoutesOutsider, "DELETE", "/api/chats/c0ffee01", "", 200, `"ok":true`},
		{chatRoutesOutsider, "GET", "/api/chats/c0ffee01", "", 404, "chat not found"},
	} {
		response := f.do(t, s.email, s.method, s.path, s.body)
		if response.Code != s.status || !strings.Contains(response.Body.String(), s.contains) {
			t.Fatalf("%s %s as %q = %d %s, want %d containing %q", s.method, s.path, s.email, response.Code, response.Body, s.status, s.contains)
		}
	}
}

// TestChatRoutesWithoutAuthenticationTreatEveryCallerAsAdministrator pins
// the routes of a server running without the auth service.
func TestChatRoutesWithoutAuthenticationTreatEveryCallerAsAdministrator(t *testing.T) {
	f := newChatRoutesFixture(t)
	if _, err := f.store.Create(context.Background(), service.Meta{ID: "c0ffee02", Title: "Members", ProjectID: chatRoutesProject}); err != nil {
		t.Fatal(err)
	}
	f.serve(service.New(f.store, f.projects, nil, service.WithTranscriptSearchSource(f.store)), transport.Config{AuthenticationDisabled: true})
	for _, path := range []string{"/api/chats", "/api/chats/c0ffee02"} {
		if response := f.do(t, "", "GET", path, ""); response.Code != 200 || !strings.Contains(response.Body.String(), `"Members"`) {
			t.Fatalf("GET %s = %d %s", path, response.Code, response.Body)
		}
	}
	if response := f.do(t, "", "POST", "/api/chats/search", `{"query":"x","facets":{"project":["members-only"]}}`); response.Code != 200 {
		t.Fatalf("project-narrowed search = %d %s", response.Code, response.Body)
	}
}

// TestChatRoutesAnswerProjectAndServiceErrors pins how the routes answer a
// project listing failure, a project the caller may not create chats in,
// and an unexpected store error.
func TestChatRoutesAnswerProjectAndServiceErrors(t *testing.T) {
	f := newChatRoutesFixture(t)
	projectErr := errors.New("project listing failed")
	broken := failingProjects{chatRoutesProjects: f.projects, err: projectErr}
	chats := service.New(f.store, f.projects, nil, service.WithTranscriptSearchSource(f.store))
	var answered error
	mux := http.NewServeMux()
	transport.New(chats, service.NewAccessService(chats, broken), transport.Config{
		SendProjectError: func(w http.ResponseWriter, err error) {
			answered = err
			http.Error(w, "projects unavailable", http.StatusBadGateway)
		},
	}).RegisterRoutes(mux)
	f.handler = mux
	for _, s := range []struct{ path, body string }{
		{"/api/chats/search-metadata", `{}`},
		{"/api/chats/search", `{"query":"x","facets":{"project":["members-only"]}}`},
	} {
		response := f.do(t, chatRoutesMember, "POST", s.path, s.body)
		if response.Code != http.StatusBadGateway || !errors.Is(answered, projectErr) {
			t.Fatalf("POST %s = %d %s (%v)", s.path, response.Code, response.Body, answered)
		}
	}
	body := `{"title":"Elsewhere","projectId":"` + chatRoutesProject + `"}`
	if response := f.do(t, chatRoutesOutsider, "POST", "/api/chats", body); response.Code != 403 {
		t.Fatalf("non-member create = %d %s", response.Code, response.Body)
	}
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	if response := f.do(t, chatRoutesOutsider, "GET", "/api/chats", ""); response.Code != 500 {
		t.Fatalf("closed store = %d %s", response.Code, response.Body)
	}
}

// failingProjects lists projects with err.
type failingProjects struct {
	chatRoutesProjects
	err error
}

// ListVisible fails with the fixture's error.
func (p failingProjects) ListVisible(context.Context, string, bool) ([]projectservice.Meta, error) {
	return nil, p.err
}

// runningChats reports every chat as running.
type runningChats struct{}

// IsRunning reports true.
func (runningChats) IsRunning(service.ID) bool { return true }

// Cancel does nothing.
func (runningChats) Cancel(context.Context, service.ID) error { return nil }

// brokenMembership fails every membership check.
type brokenMembership struct{ chatRoutesProjects }

// HasAccess fails.
func (brokenMembership) HasAccess(context.Context, projectservice.ID, string) (bool, error) {
	return false, errors.New("membership unavailable")
}

// TestChatRoutesRefuseToRewindARunningChat pins the 409 for rewinding a chat
// while its run is active.
func TestChatRoutesRefuseToRewindARunningChat(t *testing.T) {
	f := newChatRoutesFixture(t)
	if _, err := f.store.Create(context.Background(), service.Meta{ID: "c0ffee01", Title: "Busy"}); err != nil {
		t.Fatal(err)
	}
	f.serve(service.New(f.store, f.projects, runningChats{}, service.WithBranchRewinder(f.store)), transport.Config{})
	response := f.do(t, chatRoutesOutsider, "POST", "/api/chats/c0ffee01/rewind", `{"beforeT":10}`)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), chat.ErrChatRunning.Error()) {
		t.Fatalf("rewind of a running chat = %d %s", response.Code, response.Body)
	}
}
