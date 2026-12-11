package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
)

const (
	verifyBaseHost    = "remote.example.test"
	verifyProjectSlug = "alpha"
	projectID         = "aaaa1111"
	verifyPreviewHost = verifyProjectSlug + "--3000.dev." + verifyBaseHost
)

// authStore is an in-memory auth.Store.
type authStore struct {
	mu         sync.Mutex
	oauth      *authservice.OAuthConfig
	local      *authservice.LocalAdminCredential
	setupToken *authservice.SetupTokenRecord
}

// accountRecords is an in-memory per-account record store: the two-factor
// and session registry stores the auth service needs.
type accountRecords[T any] struct {
	mu      sync.Mutex
	records map[string]T
}

// userDirectory registers each email, mapped to whether it is an
// administrator.
type userDirectory map[string]bool

// oauthProvider is a Google provider no test signs in through.
type oauthProvider struct{}

// projectDirectory knows one project, alpha, and its members.
type projectDirectory struct {
	members map[string]bool
}

// projectMembership answers the permission service's membership question from
// a projectDirectory.
type projectMembership struct {
	projects projectDirectory
}

// policyStore is an in-memory permission policy.
type policyStore struct {
	mu    sync.Mutex
	state coreaccess.State
}

// shareAuthorizerStub accepts validToken, grants grant, and reports allows for
// every share pass.
type shareAuthorizerStub struct {
	validToken string
	grant      projectshareservice.AuthorizationGrant
	allows     bool
}

// newAuth returns an auth service for https://remote.example.test over
// in-memory stores, with users as its directory.
func newAuth(t *testing.T, users userDirectory) *authservice.Service {
	t.Helper()
	svc, err := authservice.New(
		context.Background(),
		&authStore{},
		users,
		func(string, string, string) authservice.OAuthProvider { return oauthProvider{} },
		"https://"+verifyBaseHost,
		[]byte("verify-handler-test-key"),
		&accountRecords[authservice.TwoFactorRecord]{records: map[string]authservice.TwoFactorRecord{}},
		&accountRecords[authservice.SessionRegistryRecord]{records: map[string]authservice.SessionRegistryRecord{}},
		authservice.Options{
			PendingLoginTTL:     5 * time.Minute,
			EnrollmentTTL:       10 * time.Minute,
			RecoveryCodeCount:   10,
			SessionHistoryLimit: 20,
			SetupTokenTTL:       30 * time.Minute,
		},
	)
	if err != nil {
		t.Fatalf("New auth service: %v", err)
	}
	return svc
}

// verifyRequest sends one forward-auth request for host and uri, as Caddy
// does, to mux.
func verifyRequest(t *testing.T, mux *http.ServeMux, host, uri string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/auth/verify", nil)
	req.Header.Set("X-Forwarded-Host", host)
	req.Header.Set("X-Forwarded-Uri", uri)
	req.Header.Set("X-Forwarded-Proto", "https")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// responseCookie returns the cookie called name the response sets, or nil.
func responseCookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, cookie := range (&http.Response{Header: rec.Header()}).Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

// OAuthConfig returns the saved configuration, or ErrOAuthConfigNotFound.
func (s *authStore) OAuthConfig(context.Context) (authservice.OAuthConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.oauth == nil {
		return authservice.OAuthConfig{}, auth.ErrOAuthConfigNotFound
	}
	return *s.oauth, nil
}

// SaveOAuthConfig replaces the configuration.
func (s *authStore) SaveOAuthConfig(_ context.Context, cfg authservice.OAuthConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.oauth = &cfg
	return nil
}

// LocalAdmin returns the local administrator, or nil.
func (s *authStore) LocalAdmin(context.Context) (*authservice.LocalAdminCredential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.local == nil {
		return nil, nil
	}
	local := *s.local
	return &local, nil
}

// CreateLocalAdmin saves the local administrator unless one exists.
func (s *authStore) CreateLocalAdmin(_ context.Context, credential authservice.LocalAdminCredential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.local != nil {
		return auth.ErrLocalAdminAlreadyClaimed
	}
	s.local = &credential
	return nil
}

// DeleteLocalAdmin removes the local administrator if it is expected.
func (s *authStore) DeleteLocalAdmin(_ context.Context, expected authservice.LocalAdminCredential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.local != nil && *s.local != expected {
		return auth.ErrLocalAdminCredentialChanged
	}
	s.local = nil
	return nil
}

// SetupToken returns the setup token record, or nil.
func (s *authStore) SetupToken(context.Context) (*authservice.SetupTokenRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.setupToken, nil
}

// SaveSetupToken replaces the setup token record.
func (s *authStore) SaveSetupToken(_ context.Context, record authservice.SetupTokenRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setupToken = &record
	return nil
}

// SessionKey returns a fixed key.
func (s *authStore) SessionKey(context.Context) ([]byte, error) {
	return []byte("verify-handler-test-key"), nil
}

// Get returns a copy of email's record, or nil.
func (r *accountRecords[T]) Get(_ context.Context, email string) (*T, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	record, ok := r.records[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return nil, nil
	}
	return &record, nil
}

// Save replaces email's record.
func (r *accountRecords[T]) Save(_ context.Context, email string, record T) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records[strings.ToLower(strings.TrimSpace(email))] = record
	return nil
}

// Delete forgets email's record.
func (r *accountRecords[T]) Delete(_ context.Context, email string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.records, strings.ToLower(strings.TrimSpace(email)))
	return nil
}

// IsAdmin reports whether email is a registered administrator.
func (d userDirectory) IsAdmin(_ context.Context, email string) (bool, error) {
	return d[coreaccess.NormalizeEmail(email)], nil
}

// IsRegistered reports whether email is registered.
func (d userDirectory) IsRegistered(_ context.Context, email string) (bool, error) {
	_, ok := d[coreaccess.NormalizeEmail(email)]
	return ok, nil
}

// AddBootstrapAdmin is never called.
func (userDirectory) AddBootstrapAdmin(context.Context, string) error { return nil }

// FirstAdmin reports no administrator, which no test depends on.
func (userDirectory) FirstAdmin(context.Context) (*authservice.UserDirectoryEntry, error) {
	return nil, nil
}

// AuthCodeURL returns a fixed consent URL.
func (oauthProvider) AuthCodeURL(string) string { return "https://accounts.example.test" }

// ExchangeUser returns no user.
func (oauthProvider) ExchangeUser(context.Context, string) (authservice.User, error) {
	return authservice.User{}, nil
}

// GetBySlug returns alpha, or project.ErrNotFound for any other slug.
func (d projectDirectory) GetBySlug(_ context.Context, slug string) (projectservice.Meta, error) {
	if slug != verifyProjectSlug {
		return projectservice.Meta{}, project.ErrNotFound
	}
	return projectservice.Meta{ID: projectID, Slug: slug}, nil
}

// HasAccess reports whether email is a member of alpha.
func (d projectDirectory) HasAccess(_ context.Context, id projectservice.ID, email string) (bool, error) {
	return id == projectID && d.members[coreaccess.NormalizeEmail(email)], nil
}

// HasAccess reports whether email is a member of projectID.
func (m projectMembership) HasAccess(ctx context.Context, projectID, email string) (bool, error) {
	return m.projects.HasAccess(ctx, projectservice.ID(projectID), email)
}

// Load returns the policy.
func (p *policyStore) Load(context.Context) (coreaccess.State, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state, nil
}

// Mutate applies change to the policy.
func (p *policyStore) Mutate(_ context.Context, change func(coreaccess.State) (coreaccess.State, []coreaccess.AuditEvent, error)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	next, _, err := change(p.state)
	if err != nil {
		return err
	}
	p.state = next
	return nil
}

// ShareablePort applies the share service's own port policy.
func (s *shareAuthorizerStub) ShareablePort(port int) error {
	return projectshareservice.ShareablePort(port)
}

// Validate accepts only validToken.
func (s *shareAuthorizerStub) Validate(
	_ context.Context, _ string, _ int, token string,
) (projectshareservice.AuthorizationGrant, bool) {
	if s.validToken == "" || token != s.validToken {
		return projectshareservice.AuthorizationGrant{}, false
	}
	return s.grant, true
}

// Allows reports allows.
func (s *shareAuthorizerStub) Allows(context.Context, string, int, projectshareservice.ID) bool {
	return s.allows
}
