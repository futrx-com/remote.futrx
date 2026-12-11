package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/previewaccess"
	previewaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/service"
	previewaccesstransport "github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/transport"

	"github.com/futrx-com/remote.futrx.com/internal/app"
	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	authstorage "github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
	projectsharestorage "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	userstorage "github.com/futrx-com/remote.futrx.com/internal/features/user/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filepermissions"
	httpmiddleware "github.com/futrx-com/remote.futrx.com/internal/transport/http/middleware"
)

// previewGoldenFile is the recorded answer of the edge proxy's forward-auth
// check for every kind of host. Regenerate it with UPDATE_PREVIEW_GOLDEN=1
// only when a behavior change is intended.
const previewGoldenFile = "testdata/preview_access_routes.golden.json"

// previewGoldenStep is one forward-auth request and its normalized answer.
type previewGoldenStep struct {
	Name        string   `json:"name"`
	Request     string   `json:"request"`
	Status      int      `json:"status"`
	ContentType string   `json:"contentType,omitempty"`
	Location    string   `json:"location,omitempty"`
	Cookies     []string `json:"cookies,omitempty"`
	Body        string   `json:"body,omitempty"`
}

// previewMembership answers project membership for the permission service
// from the project access store.
type previewMembership struct {
	access projectservice.AccessRepository
}

// HasAccess reports whether email belongs to projectID.
func (m previewMembership) HasAccess(ctx context.Context, projectID, email string) (bool, error) {
	return m.access.Has(ctx, projectservice.ID(projectID), coreaccess.NormalizeEmail(email))
}

// previewMaxAge matches the Max-Age attribute of a Set-Cookie header.
var previewMaxAge = regexp.MustCompile(`Max-Age=(\d+)`)

// TestPreviewAccessRoutesMatchTheGolden drives /auth/verify, the check Caddy
// makes before every request to a project's dev URLs, through the browser and
// auth middleware over real auth, user, project, permission, workspace access,
// and share link services, and compares every answer with the golden file.
func TestPreviewAccessRoutesMatchTheGolden(t *testing.T) {
	ctx := context.Background()
	const base = "https://remote.example.com"
	dataDir := t.TempDir()

	usersStore, err := userstorage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	users := userservice.New(usersStore)
	for _, seeded := range []userservice.User{
		{Email: "admin@example.com", Role: user.RoleAdmin},
		{Email: "member@example.com"},
		{Email: "outsider@example.com"},
	} {
		if err := usersStore.Add(ctx, seeded); err != nil {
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
	oauth := authRoutesOAuth{mu: &sync.Mutex{}}
	auth, err := authservice.New(
		ctx, authstorage.New(t.TempDir()), authRoutesDirectory{users: users},
		func(string, string, string) authservice.OAuthProvider { return oauth },
		base, []byte("preview-routes-session-key"), twoFactor, sessions,
		authservice.Options{
			PendingLoginTTL: 5 * time.Minute, EnrollmentTTL: 10 * time.Minute, RecoveryCodeCount: 4,
			SessionHistoryLimit: 5, SetupTokenTTL: 30 * time.Minute,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	repos, err := app.NewProjectRepositories(dataDir, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	permissionStore, err := filepermissions.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	registry, err := coreaccess.NewRegistry(
		coreaccess.ManagementDefinitions(), projectservice.PermissionDefinitions(), workspaceaccessservice.PermissionDefinitions(),
	)
	if err != nil {
		t.Fatal(err)
	}
	permissions, err := coreaccess.NewService(ctx, registry, permissionStore, auth, previewMembership{access: repos.Access})
	if err != nil {
		t.Fatal(err)
	}
	adminCtx := coreaccess.ContextWithActor(ctx, coreaccess.UserActor("admin@example.com"))
	projects := projectservice.New(
		repos.Projects, projectservice.ContainerDependencies{}, nil, repos.Access,
		projectservice.WithAuthorizer(permissions),
	)
	project, err := projects.Create(adminCtx, projectservice.CreateInput{Name: "Members Only"}, "member@example.com")
	if err != nil {
		t.Fatal(err)
	}
	shareStore, err := projectsharestorage.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	shares := projectshareservice.New(shareStore, projects)
	created, err := shares.Create(ctx, project.ID, projectshareservice.CreateInput{Port: 3000, Label: "demo"}, "member@example.com")
	if err != nil {
		t.Fatal(err)
	}
	workspace := workspaceaccessservice.New(permissions)

	// The forward-auth check as the server mounts it, and two variants: one
	// without workspace access checks and one without share links.
	serve := func(verify httptransportRegistrar) http.Handler {
		mux := http.NewServeMux()
		verify.RegisterRoutes(mux)
		return httpmiddleware.NewBrowserProtection(base).Wrap(httpmiddleware.NewAuth(auth).Wrap(mux))
	}
	server := serve(previewaccesstransport.New(previewaccessservice.New(auth, projects,
		previewaccessservice.WithWorkspaceAccess(workspace), previewaccessservice.WithShares(shares))))
	noWorkspace := serve(previewaccesstransport.New(previewaccessservice.New(auth, projects,
		previewaccessservice.WithShares(shares))))
	noShares := serve(previewaccesstransport.New(previewaccessservice.New(auth, projects,
		previewaccessservice.WithWorkspaceAccess(workspace))))

	signIn := func(email string) string {
		t.Helper()
		cookie, err := auth.IssueSession(ctx, authservice.User{Email: email}, authfeature.SignInMethodGoogle, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return cookie
	}
	sessionCookies := map[string]string{
		"admin":    signIn("admin@example.com"),
		"member":   signIn("member@example.com"),
		"outsider": signIn("outsider@example.com"),
		"stranger": signIn("stranger@example.com"),
		"forged":   "not-a-session",
	}

	norm := &authNormalizer{aliases: map[string]string{}}
	norm.alias(string(project.ID))
	norm.alias(created.Token)
	shareCookie := ""
	var steps []previewGoldenStep

	type request struct {
		host, uri, proto string
		session          string
		share            string
	}
	send := func(name string, handler http.Handler, req request) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/auth/verify", nil)
		r.RemoteAddr = "127.0.0.1:4000"
		if req.host != "" {
			r.Header.Set("X-Forwarded-Host", req.host)
		}
		if req.uri != "" {
			r.Header.Set("X-Forwarded-Uri", req.uri)
		}
		if req.proto != "" {
			r.Header.Set("X-Forwarded-Proto", req.proto)
		}
		described := fmt.Sprintf("host=%s uri=%s proto=%s", req.host, req.uri, req.proto)
		if req.session != "" {
			r.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: sessionCookies[req.session]})
			described += " session=" + req.session
		}
		if req.share != "" {
			r.AddCookie(&http.Cookie{Name: previewaccess.ShareCookieName, Value: req.share})
			described += " share-cookie"
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, r)

		response := recorder.Result()
		step := previewGoldenStep{
			Name:        name,
			Request:     norm.scrub(described),
			Status:      response.StatusCode,
			ContentType: response.Header.Get("Content-Type"),
			Location:    norm.scrub(response.Header.Get("Location")),
			Body:        norm.scrub(recorder.Body.String()),
		}
		for _, cookie := range response.Cookies() {
			if cookie.Name == previewaccess.ShareCookieName && cookie.Value != "" {
				shareCookie = cookie.Value
				norm.alias(cookie.Value)
			}
		}
		for _, raw := range response.Header.Values("Set-Cookie") {
			raw = previewMaxAge.ReplaceAllStringFunc(raw, func(attribute string) string {
				seconds, _ := strconv.Atoi(strings.TrimPrefix(attribute, "Max-Age="))
				if want := int(projectshare.DefaultTTL.Seconds()); seconds < want-5 || seconds > want {
					t.Fatalf("%s: Max-Age=%d, want about %d", name, seconds, want)
				}
				return "Max-Age=<share-ttl>"
			})
			step.Cookies = append(step.Cookies, norm.scrub(raw))
		}
		steps = append(steps, step)
		return recorder
	}

	preview := func(port int) string { return fmt.Sprintf("%s--%d.dev.remote.example.com", project.Slug, port) }
	https := "https"

	// The main application and other non-preview hosts need a registered
	// session.
	send("base signed out", server, request{host: "remote.example.com", uri: "/x", proto: https})
	send("base signed out without a forwarded uri", server, request{host: "remote.example.com", proto: https})
	send("base signed out over http", server, request{host: "remote.example.com", uri: "/x", proto: "http"})
	send("base signed out without a forwarded proto", server, request{host: "remote.example.com", uri: "/x"})
	send("foreign host signed out", server, request{host: "evil.example.net", uri: "/", proto: https})
	send("base forged session", server, request{host: "remote.example.com", uri: "/", proto: https, session: "forged"})
	send("base member", server, request{host: "remote.example.com", uri: "/", proto: https, session: "member"})
	send("base admin", server, request{host: "remote.example.com", uri: "/", proto: https, session: "admin"})
	send("base unregistered", server, request{host: "remote.example.com", uri: "/", proto: https, session: "stranger"})
	send("unrelated subdomain member", server, request{host: "other.remote.example.com", uri: "/", proto: https, session: "member"})
	send("preview on another base domain member", server, request{host: project.Slug + "--3000.dev.attacker.test", uri: "/", proto: https, session: "member"})
	send("preview on another base domain unregistered", server, request{host: project.Slug + "--3000.dev.attacker.test", uri: "/", proto: https, session: "stranger"})

	// A project's preview host needs project membership, or an administrator.
	send("preview signed out", server, request{host: preview(3000), uri: "/dashboard?tab=1", proto: https})
	send("preview forged session", server, request{host: preview(3000), uri: "/", proto: https, session: "forged"})
	send("preview member", server, request{host: preview(3000), uri: "/", proto: https, session: "member"})
	send("preview admin", server, request{host: preview(3000), uri: "/", proto: https, session: "admin"})
	send("preview outsider", server, request{host: preview(3000), uri: "/", proto: https, session: "outsider"})
	send("preview unregistered", server, request{host: preview(3000), uri: "/", proto: https, session: "stranger"})
	send("preview upper-case host member", server, request{host: strings.ToUpper(preview(3000)), uri: "/", proto: https, session: "member"})
	send("unknown project signed out", server, request{host: "missing--3000.dev.remote.example.com", uri: "/", proto: https})
	send("unknown project member", server, request{host: "missing--3000.dev.remote.example.com", uri: "/", proto: https, session: "member"})
	send("unknown project admin", server, request{host: "missing--3000.dev.remote.example.com", uri: "/", proto: https, session: "admin"})
	send("preview three-digit port member", server, request{host: project.Slug + "--300.dev.remote.example.com", uri: "/", proto: https, session: "member"})
	send("preview five-digit port member", server, request{host: preview(51730), uri: "/", proto: https, session: "member"})

	// A share link admits anyone to its one port and is exchanged for a
	// cookie on the first visit.
	token := created.Token
	send("share token wrong", server, request{host: preview(3000), uri: "/?share=wrong", proto: https})
	send("share token on another port", server, request{host: preview(5173), uri: "/?share=" + token, proto: https})
	send("share token on the browser devtools port", server, request{host: preview(9222), uri: "/?share=" + token, proto: https})
	send("share token on the ide port", server, request{host: preview(8842), uri: "/?share=" + token, proto: https})
	send("share token below the preview ports", server, request{host: project.Slug + "--1000.dev.remote.example.com", uri: "/?share=" + token, proto: https})
	send("share token on the main application", server, request{host: "remote.example.com", uri: "/?share=" + token, proto: https})
	send("share token on another base domain", server, request{host: project.Slug + "--3000.dev.attacker.test", uri: "/?share=" + token, proto: https})
	send("share token over http", server, request{host: preview(3000), uri: "/?share=" + token, proto: "http"})
	send("share token without shares", noShares, request{host: preview(3000), uri: "/?share=" + token, proto: https})
	send("share token", server, request{host: preview(3000), uri: "/dashboard?share=" + token + "&keep=1", proto: https})
	firstPass := shareCookie
	send("share token at the root", server, request{host: preview(3000), uri: "?share=" + token, proto: https})
	send("share token without a forwarded proto", server, request{host: preview(3000), uri: "/a/b?share=" + token, proto: ""})
	send("share token upper-case host", server, request{host: strings.ToUpper(preview(3000)), uri: "/?share=" + token, proto: https})
	send("share token with a member session", server, request{host: preview(3000), uri: "/?share=" + token, proto: https, session: "member"})
	send("share token with an outsider session", server, request{host: preview(3000), uri: "/?share=" + token, proto: https, session: "outsider"})
	send("share token with a bad forwarded uri", server, request{host: preview(3000), uri: "::not a uri?share=" + token, proto: https})
	send("share cookie", server, request{host: preview(3000), uri: "/assets/app.js", proto: https, share: firstPass})
	send("share cookie on another port", server, request{host: preview(5173), uri: "/", proto: https, share: firstPass})
	send("share cookie on another project", server, request{host: "missing--3000.dev.remote.example.com", uri: "/", proto: https, share: firstPass})
	send("share cookie on the main application", server, request{host: "remote.example.com", uri: "/", proto: https, share: firstPass})
	send("share cookie with an outsider session", server, request{host: preview(3000), uri: "/", proto: https, session: "outsider", share: firstPass})
	send("share cookie forged", server, request{host: preview(3000), uri: "/", proto: https, share: "bogus.signature"})
	send("share cookie without shares", noShares, request{host: preview(3000), uri: "/", proto: https, share: firstPass})
	links, err := shares.List(ctx, project.ID)
	if err != nil || len(links) != 1 {
		t.Fatalf("share links = %v, %v", links, err)
	}
	if err := shares.Revoke(ctx, project.ID, links[0].ID); err != nil {
		t.Fatal(err)
	}
	send("revoked share cookie", server, request{host: preview(3000), uri: "/", proto: https, share: firstPass})
	send("revoked share token", server, request{host: preview(3000), uri: "/?share=" + token, proto: https})
	send("revoked share cookie with a member session", server, request{host: preview(3000), uri: "/", proto: https, session: "member", share: firstPass})

	// The workspace tool ports also need the workspace permission, checked
	// against the current policy on every request.
	for _, port := range []int{8842, 8843, 8844, 9222} {
		for _, who := range []string{"", "forged", "member", "admin", "outsider", "stranger"} {
			send(fmt.Sprintf("workspace %d %s", port, who), server, request{host: preview(port), uri: "/", proto: https, session: who})
		}
		send(fmt.Sprintf("workspace %d unknown project", port), server, request{host: fmt.Sprintf("missing--%d.dev.remote.example.com", port), uri: "/", proto: https, session: "member"})
		send(fmt.Sprintf("workspace %d member without workspace access", port), noWorkspace, request{host: preview(port), uri: "/", proto: https, session: "member"})
		send(fmt.Sprintf("workspace %d admin without workspace access", port), noWorkspace, request{host: preview(port), uri: "/", proto: https, session: "admin"})
	}
	for _, key := range []coreaccess.Key{
		workspaceaccess.IDEPermission, "workspace.terminal.use", "workspace.files.use", "workspace.browser.use",
	} {
		if _, err := permissions.SetAssignment(adminCtx, coreaccess.AssignmentInput{
			UserEmail: "member@example.com", Permission: key, Effect: coreaccess.Deny, Scope: coreaccess.ProjectScope(string(project.ID)),
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, port := range []int{8842, 8843, 8844, 9222} {
		send(fmt.Sprintf("workspace %d member denied", port), server, request{host: preview(port), uri: "/", proto: https, session: "member"})
		send(fmt.Sprintf("workspace %d admin with the member denied", port), server, request{host: preview(port), uri: "/", proto: https, session: "admin"})
	}
	send("preview member with workspace tools denied", server, request{host: preview(3000), uri: "/", proto: https, session: "member"})

	got, err := json.MarshalIndent(steps, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("UPDATE_PREVIEW_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(previewGoldenFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(previewGoldenFile, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(previewGoldenFile)
	if err != nil {
		t.Fatalf("read %s (run with UPDATE_PREVIEW_GOLDEN=1 to record it): %v", previewGoldenFile, err)
	}
	if string(got) != string(want) {
		gotLines, wantLines := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
		for i := 0; i < len(gotLines) && i < len(wantLines); i++ {
			if gotLines[i] != wantLines[i] {
				t.Fatalf("preview access differs from %s at line %d:\n got: %s\nwant: %s", previewGoldenFile, i+1, gotLines[i], wantLines[i])
			}
		}
		t.Fatalf("preview access differs from %s in length: got %d lines, want %d", previewGoldenFile, len(gotLines), len(wantLines))
	}
}

// httptransportRegistrar is anything that mounts routes on a mux.
type httptransportRegistrar interface {
	RegisterRoutes(mux *http.ServeMux)
}
