package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	auth "github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
	authstorage "github.com/futrx-com/remote.futrx.com/internal/modules/auth/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	chatstorage "github.com/futrx-com/remote.futrx.com/internal/modules/chat/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/modules/project/storage"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	"github.com/gorilla/websocket"
)

// These tests pin the chat routes (/api/chats, its resources, and the
// searches) and the chat WebSocket (/ws/chat/{id}) as the wiring mounts them:
// through newHTTPHandler without authentication, and through newChats behind
// the real auth middleware. The HTTP responses are recorded in a golden file;
// regenerate it with UPDATE_CHAT_GOLDEN=1 only when a behaviour change is
// intended.

const chatGoldenFile = "testdata/chat_routes.golden.json"

// chatSeedT is when the seeded history happened: long enough ago that the
// workspace search's recency bonus is zero, so scores are reproducible.
const chatSeedT int64 = 1_700_000_000_000

// --- Setup: the only part of this file that names the chat packages. -------

// chatRouteRepository is the chat store as the wiring hands it to the run
// hub and the run service: the repository and its history version, without
// the store's conversation runtime.
type chatRouteRepository struct {
	chatservice.Repository
	chatservice.HistoryVersionSource
}

// chatRouteProjects resolves a project's workspace the way the wiring does,
// naming a deleted project with the chat service's own error.
type chatRouteProjects struct{ projects *projectservice.Service }

// WorkspaceForProject returns the project's workspace folder.
func (p chatRouteProjects) WorkspaceForProject(ctx context.Context, id chat.ProjectID) (string, error) {
	cwd, err := p.projects.WorkspaceForProject(ctx, project.ID(id))
	if errors.Is(err, project.ErrNotFound) {
		return "", chat.ErrProjectNotFound
	}
	return cwd, err
}

// chatRouteProviders is the agent catalog's policy: Claude runs everywhere
// and Codex only in projects. A chat created without an agent gets Claude
// outside a project and Codex in one.
type chatRouteProviders struct{}

// HasProvider reports whether provider is installed.
func (chatRouteProviders) HasProvider(provider string) bool {
	return provider == string(harnessservice.ProviderClaude) || provider == string(harnessservice.ProviderCodex)
}

// SupportsScope reports whether provider runs in scope.
func (chatRouteProviders) SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool {
	return provider == string(harnessservice.ProviderClaude) || scope == harnessmodule.ScopeProject
}

// DefaultProvider returns the agent a new chat in scope gets.
func (chatRouteProviders) DefaultProvider(scope harnessmodule.ExecutionScope) harnessservice.ProviderID {
	if scope == harnessmodule.ScopeProject {
		return harnessservice.ProviderCodex
	}
	return harnessservice.ProviderClaude
}

// newChatRouteServices builds the chat, run hub, and run services over a new
// SQLite chat store, with the collaborators newServices gives them, and
// the seeding helpers the tests use.
func newChatRouteServices(t *testing.T, f *chatRouteFixture) {
	t.Helper()
	store, err := chatstorage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	repository := chatRouteRepository{Repository: store, HistoryVersionSource: store}
	registry := harnessservice.NewRegistry()
	for _, agent := range []harnessservice.Provider{f.agent, chatRouteCodex{f.agent}} {
		if err := registry.Register(agent); err != nil {
			t.Fatal(err)
		}
	}
	runs := runservice.NewHub(repository)
	prompt := runservice.New(repository, f.projects, runs, registry, runservice.WithAudit(f.auditLog))
	chats := chatservice.New(
		repository,
		chatRouteProjects{projects: f.projects},
		runs,
		chatservice.WithAudit(f.auditLog),
		chatservice.WithTranscriptEventSource(store),
		chatservice.WithTranscriptEventWindowSource(store),
		chatservice.WithTranscriptReader(store),
		chatservice.WithCopiedEventAppender(store),
		chatservice.WithAuthorizer(f.policy),
		chatservice.WithProviderPolicy(chatRouteProviders{}),
		chatservice.WithTranscriptSearchSource(store),
		chatservice.WithBranchForker(store),
		chatservice.WithBranchRewinder(store),
	)
	f.services.Chats = chats
	f.services.ChatAccess = chatservice.NewAccessService(chats, f.projects)
	f.services.Runs = runs
	f.services.Prompt = prompt

	ctx := context.Background()
	f.createChat = func(id, title, provider, projectID string, at int64) {
		t.Helper()
		meta := chat.Meta{
			ID: chat.ID(id), Title: title, Provider: chat.Provider(provider),
			ProjectID: chat.ProjectID(projectID), Cwd: f.root + "/host", CreatedAt: at, LastMessageAt: at,
		}
		if _, err := store.Create(ctx, meta); err != nil {
			t.Fatal(err)
		}
	}
	f.appendEvent = func(id string, at int64, eventType, turn, text string) {
		t.Helper()
		if _, err := store.AppendEvent(ctx, chat.ID(id), chat.Event{T: at, Type: eventType, TurnID: turn, Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	f.setLastMessageAt = func(id string, at int64) {
		t.Helper()
		if _, err := store.Update(ctx, chat.ID(id), func(meta *chat.Meta) {
			meta.LastMessageAt = at
		}); err != nil {
			t.Fatal(err)
		}
	}
	f.startRun = func(id string) func() {
		runID, ok := runs.StartRun(chat.ID(id), func() {})
		if !ok {
			t.Fatalf("chat %s is already running", id)
		}
		return func() { runs.FinishRun(chat.ID(id), runID) }
	}
}

// --- End of setup. ---------------------------------------------------------

// chatRouteFixture is the wired services over seeded chats: a host chat, a
// chat in project Alpha (member@example.com is a member), and a chat in
// project Beta (owner@example.com only).
type chatRouteFixture struct {
	services serverServices
	projects *projectservice.Service
	auth     *authservice.Service
	alpha    string
	beta     string
	root     string
	policy   *chatRoutePolicy
	audit    *chatRouteAuditStore
	auditLog *coreaudit.Service
	agent    *chatRouteAgent

	createChat       func(id, title, provider, projectID string, at int64)
	appendEvent      func(id string, at int64, eventType, turn, text string)
	setLastMessageAt func(id string, at int64)
	startRun         func(id string) (finish func())
}

// chatRoutePolicy refuses chat creation to denied@example.com and to requests
// without an actor, and records every check as "permission scope".
type chatRoutePolicy struct {
	mu     sync.Mutex
	checks []string
}

// Require records check and decides it for the actor in ctx.
func (p *chatRoutePolicy) Require(ctx context.Context, check coreaccess.Check) error {
	actor, ok := coreaccess.ActorFromContext(ctx)
	p.mu.Lock()
	p.checks = append(p.checks, fmt.Sprintf("%s %s:%s by %s", check.Permission, check.Scope.Kind, check.Scope.ID, actor.Email))
	p.mu.Unlock()
	if !ok {
		return coreaccess.ErrActorRequired
	}
	if actor.Email == "denied@example.com" {
		return coreaccess.ErrDenied
	}
	return nil
}

// recorded returns the checks made so far.
func (p *chatRoutePolicy) recorded() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.checks...)
}

// chatRouteAuditStore keeps appended audit entries in memory.
type chatRouteAuditStore struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

// Append keeps entry.
func (s *chatRouteAuditStore) Append(entry coreaudit.Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, entry)
	return nil
}

// Query is unused by these tests.
func (*chatRouteAuditStore) Query(coreaudit.Query) (coreaudit.Page, error) {
	return coreaudit.Page{}, nil
}

// Export is unused by these tests.
func (*chatRouteAuditStore) Export(context.Context, time.Time, time.Time, io.Writer) error {
	return nil
}

// Prune is unused by these tests.
func (*chatRouteAuditStore) Prune(time.Time) (int, error) { return 0, nil }

// snapshot returns the entries recorded so far.
func (s *chatRouteAuditStore) snapshot() []coreaudit.Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]coreaudit.Entry(nil), s.entries...)
}

// chatRouteAgent is the Claude agent the run service starts. A prompt
// containing "wait" runs until it is cancelled and records the interaction
// answers it receives; any other prompt answers "pong" and completes.
type chatRouteAgent struct {
	last    harnessservice.RunRequest
	mu      sync.Mutex
	callers []coreaudit.Caller
	answers []harnessservice.InteractionResponse
}

// ID names the agent.
func (*chatRouteAgent) ID() harnessservice.ProviderID { return harnessservice.ProviderClaude }

// Capabilities reports none.
func (*chatRouteAgent) Capabilities(context.Context, harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{}, nil
}

// HistoryInput lets the same fake exercise the durable conversation runtime.
func (*chatRouteAgent) HistoryInput(history harness.History, prompt string) (string, string, error) {
	return harnessservice.PromptWithHistory(history, prompt)
}

// Run records the audit caller on ctx and answers the prompt.
func (a *chatRouteAgent) Run(ctx context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	caller, _ := coreaudit.CallerFrom(ctx)
	a.mu.Lock()
	a.last = req
	a.callers = append(a.callers, caller)
	a.mu.Unlock()
	if req.TrackInputAcceptance {
		emit(harnessservice.Event{Type: harnessservice.EventInputAccepted, Status: "ack"})
	}
	if req.Overrides != nil && len(req.Overrides.Tools) > 0 {
		emit(harnessservice.Event{Type: harnessservice.EventAssistantTextDelta, Text: "before<notification_summary>private</notification_summary>"})
		emit(harnessservice.Event{Type: harnessservice.EventInteractionRequest, ToolName: "app/tool", InteractionID: "native", Input: json.RawMessage(`{"name":"lookup","arguments":{"id":7}}`)})
		select {
		case answer := <-req.InteractionResponses:
			if answer.ID != "native" || string(answer.Result) != `{"output":"ok"}` {
				return errors.New("bad result")
			}
		case <-ctx.Done():
			return ctx.Err()
		}
		emit(harnessservice.Event{Type: harnessservice.EventAssistantTextDelta, Text: "after"})
		emit(harnessservice.Event{Type: harnessservice.EventRunCompleted})
		return nil
	}
	if strings.Contains(req.Prompt, "wait") {
		for {
			select {
			case answer := <-req.InteractionResponses:
				a.mu.Lock()
				a.answers = append(a.answers, answer)
				a.mu.Unlock()
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	emit(harnessservice.Event{T: time.Now().UnixMilli(), Type: harnessservice.EventAssistantTextDelta, Text: "pong"})
	emit(harnessservice.Event{T: time.Now().UnixMilli(), Type: harnessservice.EventRunCompleted})
	return nil
}

// chatRouteCodex is the same agent registered as Codex.
type chatRouteCodex struct{ *chatRouteAgent }

// ID names the agent.
func (chatRouteCodex) ID() harnessservice.ProviderID { return harnessservice.ProviderCodex }

// recorded returns the audit callers the runs carried and the answers.
func (a *chatRouteAgent) recorded() ([]coreaudit.Caller, []harnessservice.InteractionResponse) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]coreaudit.Caller(nil), a.callers...), append([]harnessservice.InteractionResponse(nil), a.answers...)
}

// chatRouteIdentities registers everyone and makes admin@example.com the
// only administrator.
type chatRouteIdentities struct{ authservice.UserDirectory }

// IsAdmin reports whether email is the administrator.
func (chatRouteIdentities) IsAdmin(_ context.Context, email string) (bool, error) {
	return email == "admin@example.com", nil
}

// IsRegistered registers everyone.
func (chatRouteIdentities) IsRegistered(context.Context, string) (bool, error) { return true, nil }

// newChatRouteFixture builds the services and seeds the chats:
//
//   - c0ffee01 "Release notes" (Claude, host): two turns.
//   - c0ffee02 "Alpha planning" (Codex, project Alpha): one turn.
//   - c0ffee03 "Beta secrets" (Claude, project Beta): one turn.
func newChatRouteFixture(t *testing.T) *chatRouteFixture {
	t.Helper()
	ctx := context.Background()
	f := &chatRouteFixture{
		policy: &chatRoutePolicy{},
		audit:  &chatRouteAuditStore{},
		agent:  &chatRouteAgent{},
	}
	f.auditLog = coreaudit.New(f.audit)

	// Project IDs are random, and search results order by them, so the
	// projects are made again until Alpha's ID sorts before Beta's.
	for f.alpha == "" || f.alpha > f.beta {
		f.root = t.TempDir()
		repo, err := projectstorage.NewWithWorkspaceRoot(t.TempDir(), f.root)
		if err != nil {
			t.Fatal(err)
		}
		access, err := projectstorage.NewAccessStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		f.projects = projectservice.New(repo, projectservice.ContainerDependencies{}, nil, access, projectservice.WithAuthorizer(&chatRoutePolicy{}))
		system := coreaccess.ContextWithSystemActor(ctx)
		alpha, err := f.projects.Create(system, projectservice.CreateInput{Name: "Alpha"}, "member@example.com")
		if err != nil {
			t.Fatal(err)
		}
		beta, err := f.projects.Create(system, projectservice.CreateInput{Name: "Beta"}, "owner@example.com")
		if err != nil {
			t.Fatal(err)
		}
		f.alpha, f.beta = string(alpha.ID), string(beta.ID)
	}
	f.services.Projects = f.projects
	f.services.Audit = f.auditLog

	newChatRouteServices(t, f)

	f.createChat("c0ffee01", "Release notes", "claude", "", chatSeedT)
	f.appendEvent("c0ffee01", chatSeedT+1000, "user", "t1", "hello world")
	f.appendEvent("c0ffee01", chatSeedT+1001, "assistant_text", "t1", "Hi there, ")
	f.appendEvent("c0ffee01", chatSeedT+1002, "assistant_text", "t1", "world")
	f.appendEvent("c0ffee01", chatSeedT+1003, "complete", "t1", "")
	f.appendEvent("c0ffee01", chatSeedT+2000, "user", "t2", "second question about **markdown** and hello")
	f.appendEvent("c0ffee01", chatSeedT+2001, "assistant_text", "t2", "an answer")
	f.appendEvent("c0ffee01", chatSeedT+2002, "complete", "t2", "")
	f.createChat("c0ffee02", "Alpha planning", "codex", f.alpha, chatSeedT+3000)
	f.appendEvent("c0ffee02", chatSeedT+5000, "user", "p1", "hello alpha")
	f.appendEvent("c0ffee02", chatSeedT+5001, "assistant_text", "p1", "alpha reply")
	f.createChat("c0ffee03", "Beta secrets", "claude", f.beta, chatSeedT+4000)
	f.appendEvent("c0ffee03", chatSeedT+6000, "user", "b1", "hello beta")

	twoFactor, err := authstorage.NewTwoFactorStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := authstorage.NewSessionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f.auth, err = authservice.New(ctx, authstorage.New(t.TempDir()), chatRouteIdentities{},
		func(string, string, string) authservice.OAuthProvider { return nil }, "https://remote.test",
		[]byte("chat-routes-test-key"), twoFactor, sessions, authservice.Options{
			PendingLoginTTL: time.Minute, EnrollmentTTL: time.Minute, RecoveryCodeCount: 5,
			SessionHistoryLimit: 10, SetupTokenTTL: time.Hour,
		})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// open returns the chat routes and socket as newHTTPHandler mounts them
// without authentication.
func (f *chatRouteFixture) open(t *testing.T) http.Handler {
	t.Helper()
	handler, err := newHTTPHandler(httpDependencies{
		Services:       f.services,
		Static:         fstest.MapFS{},
		DataDir:        t.TempDir(),
		PublicHostname: "remote.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

// authenticated returns the chat routes and socket as newChats builds them
// with the auth service, behind the real auth middleware.
func (f *chatRouteFixture) authenticated(t *testing.T) http.Handler {
	t.Helper()
	services := f.services
	services.Auth = f.auth
	chats, socket := newChats(httpDependencies{Services: services}, f.auditLog)
	mux := http.NewServeMux()
	chats.RegisterRoutes(mux)
	socket.RegisterRoutes(mux, websocket.Upgrader{})
	return newAuthMiddleware(f.auth).Wrap(mux)
}

// session signs email in and returns its session cookie value.
func (f *chatRouteFixture) session(t *testing.T, email string) string {
	t.Helper()
	value, err := f.auth.IssueSession(context.Background(), authservice.User{Email: email, Sub: "sub-" + email}, auth.SignInMethodPassword, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// chatRouteStep is one recorded request and its response.
type chatRouteStep struct {
	Name        string `json:"name"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	Status      int    `json:"status"`
	ContentType string `json:"contentType,omitempty"`
	Body        string `json:"body"`
}

// chatRouteAudit is one recorded audit entry, without its time.
type chatRouteAudit struct {
	Actor  coreaudit.Actor  `json:"actor"`
	Action string           `json:"action"`
	Target coreaudit.Target `json:"target"`
	Meta   coreaudit.Meta   `json:"meta,omitempty"`
	OK     bool             `json:"ok"`
	Error  string           `json:"error,omitempty"`
}

// chatRouteGolden is the golden file: every step, the permission checks
// made, and the audit entries written.
type chatRouteGolden struct {
	Steps  []chatRouteStep  `json:"steps"`
	Checks []string         `json:"checks"`
	Audit  []chatRouteAudit `json:"audit"`
}

// chatRouteRecorder sends requests and records them with every value that
// changes from run to run replaced by a stable name.
type chatRouteRecorder struct {
	t       *testing.T
	start   int64
	names   map[string]string
	created int
	steps   []chatRouteStep
	last    *httptest.ResponseRecorder
}

// chatNowishMillis matches the Unix-millisecond times around now.
var chatNowishMillis = regexp.MustCompile(`\b1[0-9]{12}\b`)

// normalize replaces the temporary folders, generated IDs, and the times of
// this run in s.
func (r *chatRouteRecorder) normalize(s string) string {
	for value, name := range r.names {
		s = strings.ReplaceAll(s, value, name)
	}
	return chatNowishMillis.ReplaceAllStringFunc(s, func(match string) string {
		value, _ := strconv.ParseInt(match, 10, 64)
		if value >= r.start-int64(time.Hour/time.Millisecond) && value <= time.Now().UnixMilli()+int64(time.Hour/time.Millisecond) {
			return "<now>"
		}
		return match
	})
}

// send serves one request and records it. who is an actor email for the open
// routes and a session cookie value for the authenticated ones.
func (r *chatRouteRecorder) send(name string, handler http.Handler, who, method, path, body string, cookie bool) *httptest.ResponseRecorder {
	r.t.Helper()
	request := httptest.NewRequest(method, "https://remote.test"+path, strings.NewReader(body))
	if who != "" {
		if cookie {
			request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: who})
		} else {
			request = request.WithContext(coreaccess.ContextWithActor(request.Context(), coreaccess.UserActor(who)))
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	r.last = recorder
	r.steps = append(r.steps, chatRouteStep{
		Name:        name,
		Method:      method,
		Path:        r.normalize(path),
		Status:      recorder.Code,
		ContentType: recorder.Header().Get("Content-Type"),
		Body:        r.normalize(recorder.Body.String()),
	})
	return recorder
}

// createdID names the chat the last response created and returns its ID.
func (r *chatRouteRecorder) createdID() string {
	r.t.Helper()
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(r.last.Body.Bytes(), &created); err != nil || created.ID == "" {
		r.t.Fatalf("no chat in %s: %v", r.last.Body, err)
	}
	r.created++
	r.names[created.ID] = fmt.Sprintf("<created-%d>", r.created)
	// The step was recorded before the ID had a name.
	step := &r.steps[len(r.steps)-1]
	step.Body = r.normalize(step.Body)
	return created.ID
}

// TestChatRoutesMatchTheGolden pins every chat HTTP route: status codes,
// JSON bodies, permission checks, and audit entries, without authentication
// and behind the auth middleware.
func TestChatRoutesMatchTheGolden(t *testing.T) {
	f := newChatRouteFixture(t)
	open, server := f.open(t), f.authenticated(t)
	r := &chatRouteRecorder{t: t, start: time.Now().UnixMilli(), names: map[string]string{
		f.root: "<root>", f.alpha: "<alpha>", f.beta: "<beta>",
	}}
	send := func(name, actor, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		return r.send(name, open, actor, method, path, body, false)
	}
	const member, chat, alphaChat = "member@example.com", "/api/chats/c0ffee01", "/api/chats/c0ffee02"

	// The collection.
	send("list", member, http.MethodGet, "/api/chats", "")
	send("list wrong method", member, http.MethodPut, "/api/chats", "")
	send("create invalid json", member, http.MethodPost, "/api/chats", "{")
	send("create empty body", member, http.MethodPost, "/api/chats", "")
	emptyChat := r.createdID()
	send("create host chat", member, http.MethodPost, "/api/chats",
		`{"title":"  Spaced title  ","provider":"CLAUDE","model":"opus","mode":"plan","reasoningEffort":" High ","serviceTier":"Fast","approvalPolicy":"never","sandboxPolicy":"read-only","cwd":" /srv/work ","selectedSkills":[{"name":"review"},{"command":"review"},{"name":"lint","provider":"codex","source":"project"}]}`)
	hostChat := r.createdID()
	send("create invalid provider", member, http.MethodPost, "/api/chats", `{"provider":"nope"}`)
	send("create denied", "denied@example.com", http.MethodPost, "/api/chats", `{"title":"no"}`)
	send("create without actor", "", http.MethodPost, "/api/chats", `{"title":"no"}`)
	send("create project chat", member, http.MethodPost, "/api/chats", `{"title":"In Alpha","projectId":"`+f.alpha+`"}`)
	projectChat := r.createdID()
	send("create in unknown project", member, http.MethodPost, "/api/chats", `{"projectId":"deadbeef"}`)
	send("create in unknown project with cwd", member, http.MethodPost, "/api/chats", `{"projectId":"deadbeef","cwd":"/srv/elsewhere"}`)
	orphanChat := r.createdID()
	// Requests can finish in the same millisecond. Give the fixture distinct
	// activity times to keep the expected newest-first order deterministic.
	for i, id := range []string{emptyChat, hostChat, projectChat, orphanChat} {
		f.setLastMessageAt(id, r.start+int64(i))
	}
	send("list after creating", member, http.MethodGet, "/api/chats", "")

	// One chat.
	send("get invalid id", member, http.MethodGet, "/api/chats/NOT-HEX", "")
	send("get unknown", member, http.MethodGet, "/api/chats/deadbeef", "")
	send("get", member, http.MethodGet, chat, "")
	send("get project chat", member, http.MethodGet, alphaChat, "")
	send("chat wrong method", member, http.MethodPost, chat, "")
	send("unknown subresource", member, http.MethodGet, chat+"/nope", "")
	send("unknown subresource of unknown chat", member, http.MethodGet, "/api/chats/deadbeef/nope", "")
	send("update invalid json", member, http.MethodPatch, chat, "{")
	send("update", member, http.MethodPatch, chat,
		`{"title":" Renamed ","model":"sonnet","mode":"plan","reasoningEffort":"LOW","serviceTier":" Flex ","approvalPolicy":"bogus","sandboxPolicy":"workspace-write","selectedSkills":[{"name":"ship"}]}`)
	send("update invalid provider", member, http.MethodPatch, chat, `{"provider":"nope"}`)
	send("update provider outside its scope", member, http.MethodPatch, chat, `{"provider":"codex"}`)
	send("update project chat provider", member, http.MethodPatch, alphaChat, `{"provider":"claude","accountId":" team ","selectedSkills":[{"name":"plan"}]}`)
	send("update project chat account", member, http.MethodPatch, alphaChat, `{"accountId":"other"}`)
	send("update empty", member, http.MethodPatch, chat, `{}`)
	send("mark read", member, http.MethodPost, chat+"/read", "")
	send("mark read wrong method", member, http.MethodGet, chat+"/read", "")
	send("mark unread", member, http.MethodPost, chat+"/unread", "")
	send("mark unread wrong method", member, http.MethodGet, chat+"/unread", "")
	send("mark unread without messages", member, http.MethodPost, "/api/chats/"+emptyChat+"/unread", "")

	// History.
	send("events", member, http.MethodGet, chat+"/events", "")
	send("events page", member, http.MethodGet, chat+"/events?limit=2", "")
	send("events before", member, http.MethodGet, chat+"/events?limit=2&before=4", "")
	send("events bad numbers", member, http.MethodGet, chat+"/events?limit=lots&before=soon", "")
	send("events wrong method", member, http.MethodPost, chat+"/events", "")
	send("transcript", member, http.MethodGet, chat+"/transcript", "")
	send("transcript one turn", member, http.MethodGet, chat+"/transcript?limit=1", "")
	send("transcript older turn", member, http.MethodGet, chat+"/transcript?limit=1&before=5", "")
	send("transcript around a message", member, http.MethodGet, chat+"/transcript?limit=1&anchor=1&newer=0", "")
	send("transcript newer than a message", member, http.MethodGet, chat+"/transcript?limit=1&anchor=1&newer=1", "")
	send("transcript byte limit", member, http.MethodGet, chat+"/transcript?bytes=1", "")
	send("transcript wrong method", member, http.MethodPost, chat+"/transcript", "")
	send("transcript content unknown", member, http.MethodGet, chat+"/transcript/content?id=bogus", "")
	send("transcript content without id", member, http.MethodGet, chat+"/transcript/content", "")
	send("transcript content wrong method", member, http.MethodPost, chat+"/transcript/content?id=bogus", "")
	send("search chat", member, http.MethodGet, chat+"/search?q=world", "")
	send("search chat markdown", member, http.MethodGet, chat+"/search?q=markdown", "")
	send("search chat page", member, http.MethodGet, chat+"/search?q=hello&limit=1", "")
	send("search chat next page", member, http.MethodGet, chat+"/search?q=hello&limit=1&before=5", "")
	send("search chat empty query", member, http.MethodGet, chat+"/search?q=+", "")
	send("search chat long query", member, http.MethodGet, chat+"/search?q="+strings.Repeat("x", 513), "")
	send("search chat wrong method", member, http.MethodPost, chat+"/search?q=world", "")

	// Fork, rewind, and delete.
	send("fork", member, http.MethodPost, chat+"/fork", "")
	fork := r.createdID()
	send("fork events", member, http.MethodGet, "/api/chats/"+fork+"/events", "")
	send("fork wrong method", member, http.MethodGet, chat+"/fork", "")
	send("fork denied", "denied@example.com", http.MethodPost, chat+"/fork", "")
	send("fork project chat", member, http.MethodPost, alphaChat+"/fork", "")
	// Forks get random IDs, which would order equal search hits at random.
	send("delete project fork", member, http.MethodDelete, "/api/chats/"+r.createdID(), "")
	send("rewind invalid json", member, http.MethodPost, "/api/chats/"+fork+"/rewind", "{")
	send("rewind without time", member, http.MethodPost, "/api/chats/"+fork+"/rewind", `{"beforeT":0}`)
	send("rewind wrong method", member, http.MethodGet, "/api/chats/"+fork+"/rewind", "")
	finish := f.startRun(fork)
	send("rewind while running", member, http.MethodPost, "/api/chats/"+fork+"/rewind", fmt.Sprintf(`{"beforeT":%d}`, chatSeedT+2000))
	finish()
	send("rewind", member, http.MethodPost, "/api/chats/"+fork+"/rewind", fmt.Sprintf(`{"beforeT":%d}`, chatSeedT+2000))
	send("events after rewind", member, http.MethodGet, "/api/chats/"+fork+"/events", "")
	send("source events after rewind", member, http.MethodGet, chat+"/events?limit=1", "")
	send("delete", member, http.MethodDelete, "/api/chats/"+emptyChat, "")
	send("get deleted", member, http.MethodGet, "/api/chats/"+emptyChat, "")
	send("delete unknown", member, http.MethodDelete, "/api/chats/deadbeef", "")
	f.startRun(fork)
	send("delete while running", member, http.MethodDelete, "/api/chats/"+fork, "")
	send("get deleted while running", member, http.MethodGet, "/api/chats/"+fork, "")

	// Searching across chats sees only the seeded chats, whose times are
	// fixed, so scores and order are reproducible.
	for _, id := range []string{hostChat, projectChat, orphanChat} {
		send("delete created chat", member, http.MethodDelete, "/api/chats/"+id, "")
	}
	const search, metadata = "/api/chats/search", "/api/chats/search-metadata"
	send("search all", member, http.MethodGet, search+"?q=hello", "")
	send("search all first page", member, http.MethodGet, search+"?q=hello&limit=1", "")
	send("search all next page", member, http.MethodGet, search+fmt.Sprintf("?q=hello&limit=2&before=%d:c0ffee03:1", chatSeedT+6000), "")
	send("search all bad cursor", member, http.MethodGet, search+"?q=hello&before=bogus", "")
	send("search all empty", member, http.MethodGet, search+"?q=", "")
	send("search all long query", member, http.MethodGet, search+"?q="+strings.Repeat("x", 513), "")
	send("search all wrong method", member, http.MethodPut, search, "")
	send("search all by provider", member, http.MethodPost, search, `{"query":"hello","facets":{"provider":["claude"]}}`)
	send("search all by project", member, http.MethodPost, search, `{"query":"hello","facets":{"project":["`+f.alpha+`"," unassigned"]}}`)
	send("search all by date", member, http.MethodPost, search, fmt.Sprintf(`{"query":"hello","dateField":"createdAt","from":%d,"to":%d}`, chatSeedT, chatSeedT+3500))
	send("search all page by post", member, http.MethodPost, search, fmt.Sprintf(`{"query":"hello","limit":1,"before":"%d:c0ffee03:1"}`, chatSeedT+6000))
	send("search all bad facet", member, http.MethodPost, search, `{"query":"hello","facets":{"bogus":["x"]}}`)
	send("search all bad date field", member, http.MethodPost, search, `{"query":"hello","dateField":"bogus"}`)
	send("search all invalid json", member, http.MethodPost, search, "{")
	send("search all bad cursor by post", member, http.MethodPost, search, `{"query":"hello","before":"1:2"}`)
	send("metadata", member, http.MethodPost, metadata, `{"query":"","withCounts":true}`)
	send("metadata query", member, http.MethodPost, metadata, `{"query":"alpha plan","sort":"title"}`)
	send("metadata sorted oldest", member, http.MethodPost, metadata, `{"sort":"oldest","facets":{"provider":["claude"]},"withCounts":true}`)
	send("metadata unread", member, http.MethodPost, metadata, `{"facets":{"status":["unread"]}}`)
	send("metadata by project", member, http.MethodPost, metadata, `{"facets":{"project":["`+f.alpha+`"]},"withCounts":true}`)
	send("metadata bad sort", member, http.MethodPost, metadata, `{"sort":"bogus"}`)
	send("metadata bad facet", member, http.MethodPost, metadata, `{"facets":{"bogus":["x"]}}`)
	send("metadata long query", member, http.MethodPost, metadata, `{"query":"`+strings.Repeat("x", 513)+`"}`)
	send("metadata invalid json", member, http.MethodPost, metadata, "{")
	send("metadata wrong method", member, http.MethodGet, metadata, "")

	// Behind the auth middleware.
	admin, alphaMember, outsider := f.session(t, "admin@example.com"), f.session(t, member), f.session(t, "outsider@example.com")
	authed := func(name, cookie, method, path, body string) {
		t.Helper()
		r.send(name, server, cookie, method, path, body, true)
	}
	authed("auth anonymous list", "", http.MethodGet, "/api/chats", "")
	authed("auth admin list", admin, http.MethodGet, "/api/chats", "")
	authed("auth member list", alphaMember, http.MethodGet, "/api/chats", "")
	authed("auth outsider list", outsider, http.MethodGet, "/api/chats", "")
	authed("auth outsider host chat", outsider, http.MethodGet, chat, "")
	authed("auth outsider project chat", outsider, http.MethodGet, alphaChat, "")
	authed("auth outsider project events", outsider, http.MethodGet, alphaChat+"/events", "")
	authed("auth outsider project delete", outsider, http.MethodDelete, alphaChat, "")
	authed("auth member project chat", alphaMember, http.MethodGet, alphaChat, "")
	authed("auth member other project chat", alphaMember, http.MethodGet, "/api/chats/c0ffee03", "")
	authed("auth admin other project chat", admin, http.MethodGet, "/api/chats/c0ffee03", "")
	authed("auth outsider search", outsider, http.MethodGet, search+"?q=hello", "")
	authed("auth member search", alphaMember, http.MethodGet, search+"?q=hello", "")
	authed("auth outsider search by project", outsider, http.MethodPost, search, `{"query":"hello","facets":{"project":["`+f.alpha+`"]}}`)
	authed("auth outsider metadata", outsider, http.MethodPost, metadata, `{"withCounts":true}`)
	authed("auth member metadata", alphaMember, http.MethodPost, metadata, `{"withCounts":true}`)
	authed("auth admin metadata", admin, http.MethodPost, metadata, `{"withCounts":true}`)
	authed("auth outsider create in project", outsider, http.MethodPost, "/api/chats", `{"projectId":"`+f.alpha+`"}`)
	authed("auth member create in project", alphaMember, http.MethodPost, "/api/chats", `{"title":"Member chat","projectId":"`+f.alpha+`"}`)
	r.createdID()
	authed("auth admin create in project", admin, http.MethodPost, "/api/chats", `{"title":"Admin chat","projectId":"`+f.beta+`"}`)
	r.createdID()
	authed("auth outsider create host chat", outsider, http.MethodPost, "/api/chats", `{"title":"Outsider chat"}`)
	outsiderChat := r.createdID()
	authed("auth outsider delete own chat", outsider, http.MethodDelete, "/api/chats/"+outsiderChat, "")

	got := chatRouteGolden{Steps: r.steps}
	for _, check := range f.policy.recorded() {
		got.Checks = append(got.Checks, r.normalize(check))
	}
	for _, entry := range f.audit.snapshot() {
		raw, err := json.Marshal(chatRouteAudit{Actor: entry.Actor, Action: entry.Action, Target: entry.Target, Meta: entry.Meta, OK: entry.OK, Error: entry.Error})
		if err != nil {
			t.Fatal(err)
		}
		var line chatRouteAudit
		if err := json.Unmarshal([]byte(r.normalize(string(raw))), &line); err != nil {
			t.Fatal(err)
		}
		got.Audit = append(got.Audit, line)
	}
	assertChatGolden(t, got)
}

// assertChatGolden compares got with the golden file, or records it when
// UPDATE_CHAT_GOLDEN=1.
func assertChatGolden(t *testing.T, got chatRouteGolden) {
	t.Helper()
	encoded, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	encoded = append(encoded, '\n')
	if os.Getenv("UPDATE_CHAT_GOLDEN") == "1" {
		if err := os.WriteFile(chatGoldenFile, encoded, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(chatGoldenFile)
	if err != nil {
		t.Fatalf("read %s (run with UPDATE_CHAT_GOLDEN=1 to record it): %v", chatGoldenFile, err)
	}
	if bytes.Equal(want, encoded) {
		return
	}
	var wantGolden chatRouteGolden
	if err := json.Unmarshal(want, &wantGolden); err != nil {
		t.Fatal(err)
	}
	for i := range max(len(wantGolden.Steps), len(got.Steps)) {
		var w, g chatRouteStep
		if i < len(wantGolden.Steps) {
			w = wantGolden.Steps[i]
		}
		if i < len(got.Steps) {
			g = got.Steps[i]
		}
		if w != g {
			t.Fatalf("step %d differs:\nwant %+v\n got %+v", i, w, g)
		}
	}
	t.Fatalf("checks or audit differ from %s:\n%s", chatGoldenFile, encoded)
}

// chatSocket is a client connection to the chat socket that collects what
// the server sends.
type chatSocket struct {
	t        *testing.T
	conn     *websocket.Conn
	messages chan map[string]any
}

// dialChat opens the chat socket for path on server.
func dialChat(t *testing.T, server *httptest.Server, path string, header http.Header) *chatSocket {
	t.Helper()
	conn, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+path, header)
	if err != nil {
		body := ""
		if response != nil {
			raw, _ := io.ReadAll(response.Body)
			body = fmt.Sprintf(" (%d %q)", response.StatusCode, raw)
		}
		t.Fatalf("dial %s: %v%s", path, err, body)
	}
	s := &chatSocket{t: t, conn: conn, messages: make(chan map[string]any, 256)}
	go func() {
		defer close(s.messages)
		for {
			var message map[string]any
			if err := conn.ReadJSON(&message); err != nil {
				return
			}
			s.messages <- message
		}
	}()
	t.Cleanup(func() { _ = conn.Close() })
	return s
}

// send writes message as JSON.
func (s *chatSocket) send(message string) {
	s.t.Helper()
	if err := s.conn.WriteMessage(websocket.TextMessage, []byte(message)); err != nil {
		s.t.Fatal(err)
	}
}

// expect reads messages until one has every field in want, and returns it.
func (s *chatSocket) expect(want map[string]any) map[string]any {
	s.t.Helper()
	timeout := time.After(5 * time.Second)
	var seen []map[string]any
	for {
		select {
		case message, ok := <-s.messages:
			if !ok {
				s.t.Fatalf("socket closed before %v; got %v", want, seen)
			}
			if chatMessageHas(message, want) {
				return message
			}
			seen = append(seen, message)
		case <-timeout:
			s.t.Fatalf("no message with %v; got %v", want, seen)
		}
	}
}

// chatMessageHas reports whether message holds every field of want, compared
// as JSON.
func chatMessageHas(message, want map[string]any) bool {
	for key, value := range want {
		got, _ := json.Marshal(message[key])
		expected, _ := json.Marshal(value)
		if !bytes.Equal(got, expected) {
			return false
		}
	}
	return true
}

// chatSocketRequest answers a plain HTTP request to the socket route.
func chatSocketRequest(t *testing.T, handler http.Handler, cookie, path string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "https://remote.test"+path, nil)
	if cookie != "" {
		request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: cookie})
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Code, recorder.Body.String()
}

// runEntries returns the agent run audit entries recorded so far.
func (f *chatRouteFixture) runEntries() []coreaudit.Entry {
	var out []coreaudit.Entry
	for _, entry := range f.audit.snapshot() {
		if strings.HasPrefix(entry.Action, "agent.") {
			out = append(out, entry)
		}
	}
	return out
}

// TestChatSocketRoute pins the chat socket without authentication: its
// refusals before the upgrade, the replay and sync message, prompts and their
// acknowledgements, cancelling, answering an interaction, and the audit
// caller a run carries.
func TestChatSocketRoute(t *testing.T) {
	f := newChatRouteFixture(t)
	handler := f.open(t)
	for _, tc := range []struct {
		path   string
		status int
		body   string
	}{
		{"/ws/chat/NOT-HEX", http.StatusBadRequest, "invalid chat id\n"},
		{"/ws/chat/abc", http.StatusBadRequest, "invalid chat id\n"},
		{"/ws/chat/deadbeef", http.StatusNotFound, "chat not found\n"},
		{"/ws/chat/c0ffee01", http.StatusBadRequest, "Bad Request\n"},
	} {
		if status, body := chatSocketRequest(t, handler, "", tc.path); status != tc.status || body != tc.body {
			t.Fatalf("GET %s = %d %q, want %d %q", tc.path, status, body, tc.status, tc.body)
		}
	}

	server := httptest.NewServer(handler)
	defer server.Close()
	header := http.Header{"X-Forwarded-For": {"203.0.113.9, 10.0.0.1"}, "User-Agent": {"chat-route-test"}}

	// A replay starts after since and ends with the sync message.
	socket := dialChat(t, server, "/ws/chat/c0ffee01?since=5", header)
	socket.expect(map[string]any{"seq": 6, "type": "assistant_text", "text": "an answer"})
	socket.expect(map[string]any{"seq": 7, "type": "complete"})
	sync := socket.expect(map[string]any{"type": "sync"})
	if sync["running"] != nil || sync["historyVersion"] == "" {
		t.Fatalf("sync = %v", sync)
	}

	// A prompt is acknowledged, stored with its author, and answered. The
	// client cannot choose the author.
	socket.send(`{"type":"prompt","text":"ping","clientId":"q-1","userEmail":"spoofed@example.com"}`)
	socket.expect(map[string]any{"type": "system", "subtype": "prompt_accepted", "data": map[string]any{"clientId": "q-1"}})
	user := socket.expect(map[string]any{"type": "user", "text": "ping"})
	if user["userEmail"] != nil {
		t.Fatalf("user event = %v", user)
	}
	socket.expect(map[string]any{"type": "assistant_text", "text": "pong"})
	socket.expect(map[string]any{"type": "complete"})

	// A second prompt while one runs is rejected; cancel stops the run.
	socket.send(`{"type":"prompt","text":"wait for me"}`)
	socket.expect(map[string]any{"type": "user", "text": "wait for me"})
	waitFor(t, "the waiting run", func() bool { callers, _ := f.agent.recorded(); return len(callers) == 2 })
	socket.send(`{"type":"prompt","text":"again","clientId":"q-2"}`)
	socket.expect(map[string]any{"type": "error", "message": "a previous prompt is still running — cancel first"})
	socket.expect(map[string]any{"type": "system", "subtype": "prompt_rejected", "data": map[string]any{"clientId": "q-2"}})
	socket.send(`{"type":"interaction_response","interactionId":"ask-1","result":{"answer":"yes"}}`)
	socket.send(`{"type":"interaction_response","interactionId":"ask-2","error":{"message":"no"}}`)
	waitFor(t, "the interaction answers", func() bool { _, answers := f.agent.recorded(); return len(answers) == 2 })
	socket.send(`{"type":"interaction_response","interactionId":"","result":{}}`)
	socket.expect(map[string]any{"type": "error", "message": "no active agent interaction for this chat"})
	socket.send(`not json`)
	socket.send(`{"type":"unknown"}`)
	// A stop the user asked for is not an error.
	socket.send(`{"type":"cancel"}`)
	socket.expect(map[string]any{"type": "sync"})
	socket.send(`{"type":"cancel"}`)
	socket.expect(map[string]any{"type": "error", "message": "no prompt is currently running"})
	socket.send(`{"type":"interaction_response","interactionId":"ask-3","result":{"answer":"late"}}`)
	socket.expect(map[string]any{"type": "error", "message": "no active agent interaction for this chat"})

	_, answers := f.agent.recorded()
	if len(answers) != 2 || answers[0].ID != "ask-1" || string(answers[0].Result) != `{"answer":"yes"}` || answers[0].Error != nil ||
		answers[1].ID != "ask-2" || string(answers[1].Error) != `{"message":"no"}` || answers[1].Result != nil {
		t.Fatalf("answers = %+v", answers)
	}
	// Without authentication the run is the administrator's, from the
	// forwarded client address.
	want := coreaudit.Caller{Actor: coreaudit.Actor{IsAdmin: true}, IP: "203.0.113.9", UserAgent: "chat-route-test"}
	callers, _ := f.agent.recorded()
	for _, caller := range callers {
		if caller != want {
			t.Fatalf("run caller = %+v, want %+v", caller, want)
		}
	}
	entries := f.runEntries()
	if len(entries) == 0 {
		t.Fatal("no run audit entries")
	}
	for _, entry := range entries {
		if entry.Actor != want.Actor || entry.IP != want.IP || entry.UserAgent != want.UserAgent {
			t.Fatalf("run audit entry = %+v", entry)
		}
	}
}

// TestChatSocketRouteWithAuthentication pins the chat socket behind the auth
// middleware: anonymous callers, project membership, and that a run carries
// the signed-in caller.
func TestChatSocketRouteWithAuthentication(t *testing.T) {
	f := newChatRouteFixture(t)
	handler := f.authenticated(t)
	admin, member, outsider := f.session(t, "admin@example.com"), f.session(t, "member@example.com"), f.session(t, "outsider@example.com")
	for _, tc := range []struct {
		cookie, path string
		status       int
		body         string
	}{
		{"", "/ws/chat/c0ffee02", http.StatusUnauthorized, "authentication required\n"},
		{outsider, "/ws/chat/NOT-HEX", http.StatusBadRequest, "invalid chat id\n"},
		{outsider, "/ws/chat/deadbeef", http.StatusNotFound, "chat not found\n"},
		{outsider, "/ws/chat/c0ffee02", http.StatusForbidden, "not a member of this project\n"},
		{member, "/ws/chat/c0ffee03", http.StatusForbidden, "not a member of this project\n"},
		{outsider, "/ws/chat/c0ffee01", http.StatusBadRequest, "Bad Request\n"},
		{member, "/ws/chat/c0ffee02", http.StatusBadRequest, "Bad Request\n"},
		{admin, "/ws/chat/c0ffee03", http.StatusBadRequest, "Bad Request\n"},
	} {
		if status, body := chatSocketRequest(t, handler, tc.cookie, tc.path); status != tc.status || body != tc.body {
			t.Fatalf("GET %s = %d %q, want %d %q", tc.path, status, body, tc.status, tc.body)
		}
	}

	server := httptest.NewServer(handler)
	defer server.Close()
	header := http.Header{
		"Cookie":     {auth.SessionCookieName + "=" + member},
		"User-Agent": {"member-browser"},
	}
	socket := dialChat(t, server, "/ws/chat/c0ffee02", header)
	socket.expect(map[string]any{"type": "user", "text": "hello alpha"})
	socket.expect(map[string]any{"type": "sync"})
	socket.send(`{"type":"prompt","text":"ping","clientId":"m-1","userEmail":"spoofed@example.com","actor":{"email":"spoofed@example.com"}}`)
	socket.expect(map[string]any{"type": "system", "subtype": "prompt_accepted"})
	socket.expect(map[string]any{"type": "user", "text": "ping", "userEmail": "member@example.com"})
	socket.expect(map[string]any{"type": "complete"})
	socket.send(`{"type":"cancel"}`)
	socket.expect(map[string]any{"type": "error", "message": "no prompt is currently running"})

	callers, _ := f.agent.recorded()
	if len(callers) != 1 {
		t.Fatalf("runs = %+v", callers)
	}
	caller := callers[0]
	if caller.Actor.Email != "member@example.com" || caller.Actor.IsAdmin || caller.Actor.Sub != "sub-member@example.com" ||
		caller.IP != "127.0.0.1" || caller.UserAgent != "member-browser" {
		t.Fatalf("run caller = %+v", caller)
	}
	// A cancellation names the socket's caller; the run's own entries name
	// the run's actor, which has no session subject.
	cancelled := false
	for _, entry := range f.runEntries() {
		actor := coreaudit.Actor{Email: caller.Actor.Email}
		if entry.Action == coreaudit.ActionAgentRunCancel {
			actor, cancelled = caller.Actor, true
		}
		if entry.Actor != actor || entry.IP != caller.IP || entry.UserAgent != caller.UserAgent {
			t.Fatalf("run audit entry = %+v, want caller %+v", entry, caller)
		}
	}
	if !cancelled {
		t.Fatal("the cancellation was not audited")
	}

	// The administrator reaches a project they are not a member of.
	adminSocket := dialChat(t, server, "/ws/chat/c0ffee03", http.Header{"Cookie": {auth.SessionCookieName + "=" + admin}})
	adminSocket.expect(map[string]any{"type": "user", "text": "hello beta"})
	adminSocket.expect(map[string]any{"type": "sync"})
}
