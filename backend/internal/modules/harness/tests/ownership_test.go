package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/capability"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// assignmentUsers allows a permissive role so the owner check has to stand
// on its own. Only Iris can manage the assignment directory.
type assignmentUsers map[string]int64

func (u assignmentUsers) Require(ctx context.Context, check coreaccess.Check) error {
	actor, _ := coreaccess.ActorFromContext(ctx)
	if check.Permission == auth.PermissionAccountsManage && actor.Email != "iris@example.test" {
		return coreaccess.ErrDenied
	}
	return nil
}

func (u assignmentUsers) Registration(_ context.Context, email string) (int64, bool, error) {
	stamp, ok := u[email]
	return stamp, ok, nil
}

// assignmentFixture opens the production store with fake opaque credentials.
func assignmentFixture(t *testing.T, dir string, users assignmentUsers) (*auth.Ownership, *auth.AccountService, *accountaccess.Service) {
	t.Helper()
	owners, err := auth.OpenOwnership(dir, users, users, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := authNewAccountFakes(authTwoAccounts(), authTestCredential("w", "t1"))
	svc, err := auth.NewAccountVault(owners, owners).Open(t.Context(), h.config())
	if err != nil {
		t.Fatal(err)
	}
	binding := auth.NewExternalBinding(service.ProviderCodex).WithAccounts(svc)
	return owners, svc, accountaccess.New(owners, []auth.Binding{binding})
}

func TestOwnershipSharedProject(t *testing.T) {
	ctx := t.Context()
	iris := coreaccess.ContextWithActor(ctx, coreaccess.UserActor("iris@example.test"))
	bob := coreaccess.ContextWithActor(ctx, coreaccess.UserActor("bob@example.test"))
	users := assignmentUsers{"iris@example.test": 1, "bob@example.test": 2}
	dir := t.TempDir()
	p := service.ProviderCodex
	if err := auth.OpenCredentials(dir).SaveHarnessAccounts(ctx, p, authTwoAccounts()); err != nil {
		t.Fatal(err)
	}
	owners, svc, access := assignmentFixture(t, dir, users)
	state, err := owners.Assignments(iris)
	if err != nil || len(state.Accounts) != 2 {
		t.Fatal("missing accounts", err)
	}
	if _, err := owners.Assignments(bob); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("member can manage")
	}
	if _, err := access.Resolve(iris, p, ""); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("unassigned default allowed")
	}
	state, err = owners.Assign(iris, " IRIS@example.test ", state.Revision, []string{"codex:work"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := owners.Assign(iris, "bob@example.test", state.Revision, []string{"codex:home", "codex:work"}); !errors.Is(err, auth.ErrAssignmentConflict) {
		t.Fatal(err)
	}
	state, err = owners.Assign(iris, "bob@example.test", state.Revision, []string{"codex:home"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ctx          context.Context
		mine, theirs string
		admin        bool
	}{{iris, "work", "home", true}, {bob, "home", "work", false}} {
		id, err := access.Resolve(tc.ctx, p, "")
		if err != nil || id != tc.mine {
			t.Fatalf("unexpected default %q %v", id, err)
		}
		if _, err := access.Resolve(tc.ctx, p, tc.theirs); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatal("wrong owner accepted")
		}
		if _, _, err := svc.CredentialForRun(tc.ctx, tc.theirs); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatal("credential check bypassed")
		}
		snapshot := svc.AccountsSnapshot()
		visible, err := access.Visible(tc.ctx, p, auth.Snapshot{Accounts: &snapshot, Authenticated: true})
		if err != nil || len(visible.Accounts.Items) != 1 || visible.Accounts.Items[0].ID != tc.mine || visible.Accounts.ActiveAccountID != tc.mine || (visible.ManagedAccounts != nil) != tc.admin {
			t.Fatal("incorrect picker", err)
		}
	}
	run, endScope, release, err := owners.BeginUse(bob, p, "home")
	if err != nil || endScope == "" {
		t.Fatal(err)
	}
	state, err = owners.Assign(iris, "bob@example.test", state.Revision, nil)
	if err != nil || run.Err() == nil {
		t.Fatal("revocation failed")
	}
	if _, err := owners.Assign(iris, "iris@example.test", state.Revision, []string{"codex:home"}); !errors.Is(err, auth.ErrAssignmentBusy) {
		t.Fatal("transferred before release")
	}
	release()
	state, err = owners.Assign(iris, "iris@example.test", state.Revision, []string{"codex:home", "codex:work"})
	if err != nil {
		t.Fatal(err)
	}
	_, nextScope, done, err := owners.BeginUse(iris, p, "home")
	if err != nil || nextScope == endScope {
		t.Fatal("previous grant reused")
	}
	done()
	// Rotating credentials never restores an earlier assignment.
	current, _, err := svc.CredentialForRun(iris, "home")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.CaptureRunCredential(iris, current, authTestCredential("h", "t2")); err != nil {
		t.Fatal(err)
	}
	owners, _, access = assignmentFixture(t, dir, users)
	if _, err := access.Resolve(bob, p, "home"); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("earlier grant restored")
	}
	if _, err := access.Resolve(iris, p, "home"); err != nil {
		t.Fatal(err)
	}
	if err := owners.RemoveUserAccounts(ctx, "iris@example.test"); err != nil {
		t.Fatal(err)
	}
	delete(users, "bob@example.test")
	_, _, access = assignmentFixture(t, dir, users)
	if _, err := access.Resolve(iris, p, "home"); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("removing another user restored a revoked assignment")
	}
}

func TestOwnershipRequiresExplicitAssignment(t *testing.T) {
	ctx := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("iris@example.test"))
	users := assignmentUsers{"iris@example.test": 1}
	dir := t.TempDir()
	set := authTwoAccounts()
	if err := auth.OpenCredentials(dir).SaveHarnessAccounts(ctx, service.ProviderCodex, set); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, harness.AccountsFile)
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	owners, svc, access := assignmentFixture(t, dir, users)
	after, err := os.Stat(file)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("loading accounts rewrote the account file", err)
	}
	state, err := owners.Assignments(ctx)
	if err != nil || len(state.Accounts) != 2 || state.Accounts[0].Owner != "" || state.Accounts[1].Owner != "" {
		t.Fatal("accounts must start unassigned", err)
	}
	accounts := svc.AccountsSnapshot()
	visible, err := access.Visible(ctx, service.ProviderCodex, auth.Snapshot{Authenticated: true, Accounts: &accounts})
	if err != nil || visible.ManagedAccounts == nil || len(visible.ManagedAccounts.Items) != 2 || visible.Authenticated || len(visible.Accounts.Items) != 0 {
		t.Fatal("admin must see saved accounts only in settings", err)
	}
	for _, id := range []string{"", "work", "home"} {
		if _, err := access.Resolve(ctx, service.ProviderCodex, id); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatal("unassigned account resolved", id, err)
		}
		if _, _, err := svc.CredentialForRun(ctx, id); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatal("unassigned credential returned", id, err)
		}
	}
	state, err = owners.Assign(ctx, "iris@example.test", state.Revision, []string{"codex:home"})
	if err != nil {
		t.Fatal(err)
	}
	owners, _, access = assignmentFixture(t, dir, users)
	if id, err := access.Resolve(ctx, service.ProviderCodex, ""); err != nil || id != "home" {
		t.Fatal("explicit assignment did not survive restart", err)
	}
	if _, err := access.Resolve(ctx, service.ProviderCodex, "work"); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("active login bypassed assignment", err)
	}
	if _, err := owners.Assign(ctx, "iris@example.test", state.Revision, nil); err != nil {
		t.Fatal(err)
	}
	owners, _, access = assignmentFixture(t, dir, users)
	stored, err := owners.Owners()
	if err != nil || len(stored.Entries) != 0 {
		t.Fatal("removed assignment still persisted", err)
	}
	if _, err := access.Resolve(ctx, service.ProviderCodex, ""); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("removing the last assignment restored a default")
	}
}

func TestOwnershipDuplicateAndRegistration(t *testing.T) {
	ctx := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("iris@example.test"))
	users := assignmentUsers{"iris@example.test": 1}
	dir := t.TempDir()
	set := authTwoAccounts()
	if err := auth.OpenCredentials(dir).SaveHarnessAccounts(ctx, service.ProviderCodex, set); err != nil {
		t.Fatal(err)
	}
	owners, _, access := assignmentFixture(t, dir, users)
	if _, err := owners.Assign(ctx, "iris@example.test", owners.Revision(), []string{"codex:work"}); err != nil {
		t.Fatal(err)
	}
	set.Accounts[1].Credential = authTestCredential("w", "different-token")
	if err := owners.SaveHarnessAccounts(ctx, service.ProviderCodex, set); !errors.Is(err, auth.ErrDuplicateLogin) {
		t.Fatal("duplicate account accepted")
	}
	state, err := owners.Assignments(ctx)
	data, _ := json.Marshal(state)
	if err != nil || strings.Contains(string(data), "token") || strings.Contains(string(data), "credential") {
		t.Fatal("assignment response exposed credential")
	}
	users["iris@example.test"] = 9
	if _, err := access.Resolve(ctx, service.ProviderCodex, "work"); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("recreated user inherited account")
	}
}

func TestOwnershipCompetingAdministrators(t *testing.T) {
	ctx := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("iris@example.test"))
	users := assignmentUsers{"iris@example.test": 1, "bob@example.test": 2}
	dir := t.TempDir()
	if err := auth.OpenCredentials(dir).SaveHarnessAccounts(ctx, service.ProviderCodex, authTwoAccounts()); err != nil {
		t.Fatal(err)
	}
	owners, _, _ := assignmentFixture(t, dir, users)
	state, err := owners.Assignments(ctx)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for email := range users {
		go func() { _, err := owners.Assign(ctx, email, state.Revision, []string{"codex:work"}); results <- err }()
	}
	first, second := <-results, <-results
	if first == nil {
		first, second = second, first
	}
	if !errors.Is(first, auth.ErrAssignmentConflict) || second != nil {
		t.Fatal("expected exactly one grant")
	}
}

// assignmentClaude uses the actual adapter's identifiers with fake storage.
type assignmentClaude struct{ *authFakeAccountCredentials }

func (c assignmentClaude) Identity(raw json.RawMessage) auth.AccountIdentity {
	return claude.Adapter{}.AccountIdentity("", raw)
}

func TestOwnershipClaude(t *testing.T) {
	iris := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("iris@example.test"))
	bob := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("bob@example.test"))
	users := assignmentUsers{"iris@example.test": 1, "bob@example.test": 2}
	dir := t.TempDir()
	p := service.ProviderClaude
	set := authTwoAccounts()
	set.Accounts[0].Credential = json.RawMessage(`{"oauthAccount":{"accountUuid":"abc","emailAddress":"old@example.test"}}`)
	set.Accounts[1].Credential = json.RawMessage(`{"oauthAccount":{"accountUuid":"abc","emailAddress":"new@example.test"}}`)
	if err := auth.OpenCredentials(dir).SaveHarnessAccounts(iris, p, set); err != nil {
		t.Fatal(err)
	}
	o, err := auth.OpenOwnership(dir, users, users, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := authNewAccountFakes(set, set.Accounts[0].Credential)
	cfg := h.config()
	cfg.Provider, cfg.Label, cfg.Credentials = p, "Claude", assignmentClaude{h.credentials}
	svc, err := auth.NewAccountVault(o, o).Open(iris, cfg)
	if err != nil {
		t.Fatal(err)
	}
	state, err := o.Assignments(iris)
	if err != nil || len(state.Accounts) != 2 || !state.Accounts[0].Duplicate || !state.Accounts[1].Duplicate {
		t.Fatal("same UUID under different labels should not be offered", err)
	}
	if _, err := o.Assign(iris, "iris@example.test", state.Revision, []string{"claude:work"}); !errors.Is(err, auth.ErrAssignmentConflict) {
		t.Fatal("legacy duplicate granted")
	}
	if err := svc.DeleteAccount(iris, "home"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ImportCurrent(iris, "Third"); !errors.Is(err, auth.ErrDuplicateLogin) || len(h.credentials.validations()) != 0 {
		t.Fatal("duplicate revalidated", err)
	}
	if _, err := o.Assign(iris, "bob@example.test", o.Revision(), []string{"claude:work"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.CredentialForRun(iris, "work"); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("administrator used someone else's login")
	}
	if _, ok, err := svc.CredentialForRun(bob, "work"); err != nil || !ok {
		t.Fatal("assigned login unavailable", err)
	}
}

func TestOwnershipAPIKeyAndAdminRoute(t *testing.T) {
	iris := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("iris@example.test"))
	bob := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("bob@example.test"))
	users := assignmentUsers{"iris@example.test": 1}
	o, err := auth.OpenOwnership(t.TempDir(), users, users, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := service.ProviderID("withclaude-example")
	keys, err := auth.NewAPIKeyService(iris, p, o, nil, o)
	if err != nil {
		t.Fatal(err)
	}
	if err := keys.EnableAccounts(iris, auth.NewAccountVault(o, o), "Demo"); err != nil {
		t.Fatal(err)
	}
	if err := keys.SetAccount(iris, "First", "", "test-only-key"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := keys.APIKeyForRun(iris, ""); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("saving an API key granted the admin access", err)
	}
	users["bob@example.test"] = 2
	if err := keys.SetAccount(iris, "Second", "", "test-only-key"); !errors.Is(err, auth.ErrDuplicateLogin) {
		t.Fatal("duplicate key accepted", err)
	}
	bindings := []auth.Binding{auth.NewAPIKeyBinding(p, keys)}
	access := accountaccess.New(o, bindings)
	mux := http.NewServeMux()
	transport.New(transport.Services{AccountAccess: access, Bindings: bindings}, transport.Config{}).RegisterRoutes(mux)
	request := func(ctx context.Context, admin bool, method, body string, want int) auth.AccountAssignments {
		t.Helper()
		actor, _ := coreaccess.ActorFromContext(ctx)
		ctx = coretransport.WithCaller(ctx, coreaccess.Caller{Email: actor.Email, IsAdmin: admin})
		r := httptest.NewRequestWithContext(ctx, method, "/api/admin/harness-accounts", strings.NewReader(body))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), "test-only-key") {
			t.Fatalf("unexpected HTTP response %d (wanted %d)", w.Code, want)
		}
		var result auth.AccountAssignments
		if want == http.StatusOK && json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal("malformed response")
		}
		return result
	}
	request(bob, false, "GET", "", 403)
	state := request(iris, true, "GET", "", 200)
	if len(state.Accounts) != 1 {
		t.Fatal("missing API key")
	}
	id := state.Accounts[0].AccountID
	body, _ := json.Marshal(map[string]any{"email": "bob@example.test", "revision": state.Revision, "keys": []string{string(p) + ":" + id}})
	request(bob, false, "PUT", string(body), 403)
	result := request(iris, true, "PUT", string(body), 200)
	if len(result.Accounts) != 1 || result.Accounts[0].Owner != "bob@example.test" {
		t.Fatal("missing API key owner")
	}
	request(iris, true, "PUT", string(body), 409)
	if _, _, err := keys.APIKeyForRun(iris, id); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("API key ownership bypassed")
	}
	if key, ok, err := keys.APIKeyForRun(bob, id); err != nil || !ok || key.Key != "test-only-key" {
		t.Fatal("wrong key", err)
	}
}

func TestOwnershipCatalogByUserAndRevision(t *testing.T) {
	iris := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("iris@example.test"))
	bob := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("bob@example.test"))
	users := assignmentUsers{"iris@example.test": 1, "bob@example.test": 2}
	dir := t.TempDir()
	if err := auth.OpenCredentials(dir).SaveHarnessAccounts(iris, service.ProviderCodex, authTwoAccounts()); err != nil {
		t.Fatal(err)
	}
	owners, _, _ := assignmentFixture(t, dir, users)
	p := &capabilityCatalogTestProvider{id: service.ProviderCodex, label: "Codex"}
	registry := capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{p}}
	catalog := capability.New(registry, capabilityCatalogTestProjects{project: project.Meta{
		ID: "abcd", ContainerName: "remote-abcd", Status: project.StatusRunning,
	}}, nil, capabilityTestSettings(), capability.WithAccountScope(owners.CacheScope))
	read := func(ctx context.Context, want int) {
		t.Helper()
		if _, err := catalog.List(ctx, capability.ListQuery{ProjectID: "abcd"}); err != nil || p.callCount() != want {
			t.Fatalf("got %d discoveries, want %d, err %v", p.callCount(), want, err)
		}
	}
	read(iris, 1)
	read(iris, 1)
	read(bob, 2)
	read(bob, 2)
	if _, err := owners.Assign(iris, "bob@example.test", owners.Revision(), []string{"codex:home"}); err != nil {
		t.Fatal(err)
	}
	read(bob, 3)
}

// TestOwnershipClaudeProject runs the real provider and project preparation
// with a synthetic lxc command, fake subscriptions and one project container.
func TestOwnershipClaudeProject(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	claudeInstallFakeClaude(t, claudeFakeAuthStatus)
	claudeInstallFakeLXC(t)
	iris := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("iris@example.test"))
	bob := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("bob@example.test"))
	users := assignmentUsers{"iris@example.test": 1, "bob@example.test": 2}
	dir := t.TempDir()
	set := authTwoAccounts()
	set.Accounts[0].Credential = claudeChatLogin("iris-uuid", "iris@example.test")
	set.Accounts[1].Credential = claudeChatLogin("bob-uuid", "bob@example.test")
	if err := auth.OpenCredentials(dir).SaveHarnessAccounts(iris, service.ProviderClaude, set); err != nil {
		t.Fatal(err)
	}
	owners, err := auth.OpenOwnership(dir, users, users, nil)
	if err != nil {
		t.Fatal(err)
	}
	credentials := &claudeRecordingCredentials{}
	containers := claudeContainerDependencies()
	containers.Credentials = credentials
	provider := claudeNewTestRuntime(module.BuildDependencies{
		Projects: claudeFakeClaudeProjects{project: service.Project{
			ID: "project", ContainerName: "shared-project", Status: service.ProjectStatusRunning,
		}},
		Containers: containers, Accounts: auth.NewAccountVault(owners, owners), AccountAuthorizer: owners,
	}).Lookup(service.ProviderClaude)
	for email, key := range map[string]string{"iris@example.test": "claude:work", "bob@example.test": "claude:home"} {
		if _, err := owners.Assign(iris, email, owners.Revision(), []string{key}); err != nil {
			t.Fatal(err)
		}
	}
	req := service.RunRequest{ProjectID: "project", ConversationID: "chat", AccountID: "work"}
	if err := provider.Run(bob, req, nil); !errors.Is(err, coreaccess.ErrDenied) || len(credentials.seeded) != 0 {
		t.Fatal("cross-account request reached project preparation", err)
	}
	req.AccountID = ""
	for _, test := range []struct {
		ctx      context.Context
		identity string
	}{{iris, "iris-uuid"}, {bob, "bob-uuid"}} {
		if err := provider.Run(test.ctx, req, nil); err != nil {
			t.Fatal(err)
		}
		home := credentials.seeded[len(credentials.seeded)-1]
		if claudeHomeIdentity(t, home.HostDir)["account"] != test.identity {
			t.Fatal("wrong account for blank selection")
		}
		raw := claudeReadFile(t, filepath.Join(home.HostDir, ".credentials.json"))
		if strings.Contains(raw, "saved") || !strings.Contains(raw, "fresh") {
			t.Fatal("project should get only the access token")
		}
	}
	if len(credentials.seeded) != 2 || credentials.seeded[0].ContainerDir == credentials.seeded[1].ContainerDir {
		t.Fatal("two logins did not get distinct directories")
	}
}

func TestOwnershipHostLoginRequiresAssignment(t *testing.T) {
	iris := coreaccess.ContextWithActor(t.Context(), coreaccess.UserActor("iris@example.test"))
	users := assignmentUsers{"iris@example.test": 1}
	owners, svc, access := assignmentFixture(t, t.TempDir(), users)
	accounts := svc.AccountsSnapshot()
	visible, err := access.Visible(iris, service.ProviderCodex, auth.Snapshot{Authenticated: true, Accounts: &accounts})
	if err != nil || visible.Authenticated || !visible.ManagedAuthenticated || visible.ManagedAccounts == nil {
		t.Fatal("host login should be available only for import", err)
	}
	if _, err := access.Resolve(iris, service.ProviderCodex, ""); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatal("default available before import")
	}
	if err := svc.ImportCurrent(iris, "Saved"); err != nil {
		t.Fatal(err)
	}
	state, err := owners.Assignments(iris)
	if err != nil || len(state.Accounts) != 1 || state.Accounts[0].Owner != "" {
		t.Fatal("host login assigned automatically", err)
	}
}
