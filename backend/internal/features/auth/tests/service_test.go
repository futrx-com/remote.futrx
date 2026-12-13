package tests

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

func authTestOptions() service.Options {
	return service.Options{
		PendingLoginTTL:     5 * time.Minute,
		EnrollmentTTL:       10 * time.Minute,
		RecoveryCodeCount:   10,
		SessionHistoryLimit: 20,
		SetupTokenTTL:       30 * time.Minute,
	}
}

type authTestStore struct {
	local      *auth.LocalAdminCredential
	oauth      auth.OAuthConfig
	key        []byte
	deleteErr  error
	setupToken *auth.SetupTokenRecord
	// setupTokenErr simulates an unreadable token file, which claims must
	// treat as "gate broken", never as "no gate".
	setupTokenErr error
}

func (s *authTestStore) OAuthConfig(context.Context) (auth.OAuthConfig, error) {
	if s.oauth.GoogleClientID == "" {
		return auth.OAuthConfig{}, auth.ErrOAuthConfigNotFound
	}
	return s.oauth, nil
}
func (s *authTestStore) SaveOAuthConfig(_ context.Context, cfg auth.OAuthConfig) error {
	s.oauth = cfg
	return nil
}
func (s *authTestStore) LocalAdmin(context.Context) (*auth.LocalAdminCredential, error) {
	if s.local == nil {
		return nil, nil
	}
	copy := *s.local
	return &copy, nil
}
func (s *authTestStore) CreateLocalAdmin(_ context.Context, credential auth.LocalAdminCredential) error {
	if s.local != nil {
		return auth.ErrLocalAdminAlreadyClaimed
	}
	copy := credential
	s.local = &copy
	return nil
}
func (s *authTestStore) DeleteLocalAdmin(ctx context.Context, expected auth.LocalAdminCredential) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.deleteErr != nil {
		return s.deleteErr
	}
	if s.local == nil {
		return nil
	}
	if *s.local != expected {
		return auth.ErrLocalAdminCredentialChanged
	}
	s.local = nil
	return nil
}
func (s *authTestStore) SetupToken(context.Context) (*auth.SetupTokenRecord, error) {
	if s.setupTokenErr != nil {
		return nil, s.setupTokenErr
	}
	return s.setupToken, nil
}

func (s *authTestStore) SaveSetupToken(_ context.Context, record auth.SetupTokenRecord) error {
	s.setupToken = &record
	return nil
}

func (s *authTestStore) SessionKey(context.Context) ([]byte, error) { return s.key, nil }

// authTestTwoFactorStore is the shared TwoFactorStore fake for this package's
// tests. saveErr/deleteErr inject a failure on the next call without
// disturbing recorded state; beforeSave/beforeDelete let a test observe
// authenticator state (e.g. the cache) at the instant the store call happens,
// which is how the ordering characterization tests in twofactor_test.go pin
// "store before cache" without reaching into private timing.
type authTestTwoFactorStore struct {
	records map[string]auth.TwoFactorRecord

	saveErr   error
	deleteErr error

	saveCalls   int
	deleteCalls int

	beforeSave   func(email string, record auth.TwoFactorRecord)
	beforeDelete func(email string)
}

func newAuthTestTwoFactorStore() *authTestTwoFactorStore {
	return &authTestTwoFactorStore{records: map[string]auth.TwoFactorRecord{}}
}

func (s *authTestTwoFactorStore) Get(_ context.Context, email string) (*auth.TwoFactorRecord, error) {
	record, ok := s.records[service.NormalizeEmail(email)]
	if !ok {
		return nil, nil
	}
	copy := record
	return &copy, nil
}
func (s *authTestTwoFactorStore) Save(_ context.Context, email string, record auth.TwoFactorRecord) error {
	s.saveCalls++
	if s.beforeSave != nil {
		s.beforeSave(email, record)
	}
	if s.saveErr != nil {
		return s.saveErr
	}
	s.records[service.NormalizeEmail(email)] = record
	return nil
}
func (s *authTestTwoFactorStore) Delete(_ context.Context, email string) error {
	s.deleteCalls++
	if s.beforeDelete != nil {
		s.beforeDelete(email)
	}
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.records, service.NormalizeEmail(email))
	return nil
}

type authTestSessionRegistryStore struct {
	records map[string]auth.SessionRegistryRecord
}

func newAuthTestSessionRegistryStore() *authTestSessionRegistryStore {
	return &authTestSessionRegistryStore{records: map[string]auth.SessionRegistryRecord{}}
}

func (s *authTestSessionRegistryStore) Get(_ context.Context, email string) (*auth.SessionRegistryRecord, error) {
	record, ok := s.records[service.NormalizeEmail(email)]
	if !ok {
		return nil, nil
	}
	copy := record
	return &copy, nil
}
func (s *authTestSessionRegistryStore) Save(_ context.Context, email string, record auth.SessionRegistryRecord) error {
	s.records[service.NormalizeEmail(email)] = record
	return nil
}
func (s *authTestSessionRegistryStore) Delete(_ context.Context, email string) error {
	delete(s.records, service.NormalizeEmail(email))
	return nil
}

type authTestUsers struct {
	roles                map[string]bool
	isRegisteredErr      error
	addBootstrapAdminErr error
	cancelOnIsRegistered context.CancelFunc
}

func newAuthTestUsers() *authTestUsers { return &authTestUsers{roles: make(map[string]bool)} }
func (u *authTestUsers) IsAdmin(_ context.Context, email string) (bool, error) {
	return u.roles[service.NormalizeEmail(email)], nil
}
func (u *authTestUsers) IsRegistered(_ context.Context, email string) (bool, error) {
	if u.cancelOnIsRegistered != nil {
		u.cancelOnIsRegistered()
		u.cancelOnIsRegistered = nil
	}
	if u.isRegisteredErr != nil {
		return false, u.isRegisteredErr
	}
	_, ok := u.roles[service.NormalizeEmail(email)]
	return ok, nil
}
func (u *authTestUsers) AddBootstrapAdmin(_ context.Context, email string) error {
	if u.addBootstrapAdminErr != nil {
		return u.addBootstrapAdminErr
	}
	u.roles[service.NormalizeEmail(email)] = true
	return nil
}
func (u *authTestUsers) FirstAdmin(context.Context) (*service.UserDirectoryEntry, error) {
	admins := make([]string, 0)
	for email, admin := range u.roles {
		if admin {
			admins = append(admins, email)
		}
	}
	if len(admins) == 0 {
		return nil, nil
	}
	sort.Strings(admins)
	return &service.UserDirectoryEntry{Email: admins[0]}, nil
}

type authTestOAuth struct{ user service.User }

func (o authTestOAuth) AuthCodeURL(state string) string { return "https://google.test/?state=" + state }
func (o authTestOAuth) ExchangeUser(context.Context, string) (service.User, error) {
	return o.user, nil
}

// authTestSessionKey is the session key every test Service is built with, so
// tests can sign and verify tokens exactly as that Service does.
const authTestSessionKey = "test-session-key"

// issueSetupTokenForTest mints the token a first-boot claim now requires.
// A claim that an existing administrator authorises does not need one.
// store must be the store svc was built with: the guard keeps all of its
// state there, so a token issued over it is the one svc checks claims against.
func issueSetupTokenForTest(t *testing.T, svc *service.Service, store *authTestStore) string {
	t.Helper()
	token, err := service.NewSetupTokenGuard(store, svc.SetupTokenTTL(), time.Now).Issue(context.Background())
	if err != nil {
		t.Fatalf("issue setup token: %v", err)
	}
	return token
}

func newAuthTestService(t *testing.T, store *authTestStore, users *authTestUsers, googleUser service.User) *service.Service {
	return newAuthTestServiceWithOptions(t, store, users, googleUser, authTestOptions())
}

func newAuthTestServiceWithOptions(
	t *testing.T,
	store *authTestStore,
	users *authTestUsers,
	googleUser service.User,
	options service.Options,
) *service.Service {
	t.Helper()
	svc, _ := newAuthTestServiceWithTwoFactorStore(t, store, users, googleUser, options)
	return svc
}

// newAuthTestServiceWithTwoFactorStore is newAuthTestServiceWithOptions that
// also returns the two-factor store the Service was built with.
func newAuthTestServiceWithTwoFactorStore(
	t *testing.T,
	store *authTestStore,
	users *authTestUsers,
	googleUser service.User,
	options service.Options,
) (*service.Service, *authTestTwoFactorStore) {
	t.Helper()
	twoFactorStore := newAuthTestTwoFactorStore()
	svc, err := service.New(
		context.Background(),
		store,
		users,
		func(string, string, string) service.OAuthProvider { return authTestOAuth{user: googleUser} },
		"https://remote.example.com",
		[]byte(authTestSessionKey),
		twoFactorStore,
		newAuthTestSessionRegistryStore(),
		options,
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc, twoFactorStore
}

func TestNewAppliesPendingLoginTTL(t *testing.T) {
	options := authTestOptions()
	options.PendingLoginTTL = 42 * time.Second
	svc := newAuthTestServiceWithOptions(t, &authTestStore{}, newAuthTestUsers(), service.User{}, options)
	if got := svc.PendingTwoFactorDuration(); got != 42*time.Second {
		t.Fatalf("pending two-factor duration = %s, want 42s", got)
	}
}

func TestNewAppliesSetupTokenTTL(t *testing.T) {
	options := authTestOptions()
	options.SetupTokenTTL = 42 * time.Second
	svc := newAuthTestServiceWithOptions(t, &authTestStore{}, newAuthTestUsers(), service.User{}, options)
	if got := svc.SetupTokenTTL(); got != 42*time.Second {
		t.Fatalf("setup token TTL = %s, want 42s", got)
	}
}

func TestNewRejectsNonPositiveSetupTokenTTL(t *testing.T) {
	for _, ttl := range []time.Duration{0, -time.Second} {
		options := authTestOptions()
		options.SetupTokenTTL = ttl
		_, err := service.New(
			context.Background(),
			&authTestStore{},
			newAuthTestUsers(),
			func(string, string, string) service.OAuthProvider { return authTestOAuth{} },
			"https://remote.example.com",
			[]byte("test-session-key"),
			newAuthTestTwoFactorStore(),
			newAuthTestSessionRegistryStore(),
			options,
		)
		if err == nil {
			t.Fatalf("New with setup token TTL %s = nil error, want a validation error", ttl)
		}
	}
}

func TestLocalAdminClaimAndLogin(t *testing.T) {
	store := &authTestStore{}
	users := newAuthTestUsers()
	svc := newAuthTestService(t, store, users, service.User{})
	token := issueSetupTokenForTest(t, svc, store)

	claimed, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{
		Email: "Admin@Example.com", Password: "correct horse battery staple", SetupToken: token,
	})
	if err != nil {
		t.Fatalf("ClaimLocalAdmin: %v", err)
	}
	if claimed.Email != "admin@example.com" || !svc.LocalAdminConfigured() {
		t.Fatalf("claimed admin = %#v", claimed)
	}
	if store.local == nil || strings.Contains(store.local.PasswordHash, "correct horse") {
		t.Fatal("local credential did not store only a password hash")
	}
	if _, err := svc.LoginLocal(context.Background(), "admin@example.com", "correct horse battery staple"); err != nil {
		t.Fatalf("LoginLocal: %v", err)
	}
	if _, err := svc.LoginLocal(context.Background(), "admin@example.com", "wrong password"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong password error = %v", err)
	}
	if _, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{
		Email: "other@example.com", Password: "another secure password", SetupToken: token,
	}); !errors.Is(err, auth.ErrLocalAdminAlreadyClaimed) {
		t.Fatalf("second claim error = %v", err)
	}
}

func TestLocalAdminClaimRollsBackAfterDirectoryLookupFailure(t *testing.T) {
	store := &authTestStore{}
	users := newAuthTestUsers()
	svc := newAuthTestService(t, store, users, service.User{})
	token := issueSetupTokenForTest(t, svc, store)
	ctx, cancel := context.WithCancel(context.Background())
	users.cancelOnIsRegistered = cancel
	users.isRegisteredErr = context.Canceled

	if _, err := svc.ClaimLocalAdmin(ctx, service.ClaimRequest{
		Email: "admin@example.com", Password: "correct horse battery staple", SetupToken: token,
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("ClaimLocalAdmin error = %v, want context cancellation", err)
	}
	if store.local != nil || svc.LocalAdminConfigured() {
		t.Fatal("failed claim left a durable or cached local credential")
	}

	users.isRegisteredErr = nil
	if _, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{
		Email: "admin@example.com", Password: "correct horse battery staple", SetupToken: token,
	}); err != nil {
		t.Fatalf("retry ClaimLocalAdmin: %v", err)
	}
}

func TestLocalAdminClaimRollsBackAfterBootstrapFailure(t *testing.T) {
	store := &authTestStore{}
	users := newAuthTestUsers()
	bootstrapErr := errors.New("write users directory")
	users.addBootstrapAdminErr = bootstrapErr
	svc := newAuthTestService(t, store, users, service.User{})
	token := issueSetupTokenForTest(t, svc, store)

	if _, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{
		Email: "admin@example.com", Password: "correct horse battery staple", SetupToken: token,
	}); !errors.Is(err, bootstrapErr) {
		t.Fatalf("ClaimLocalAdmin error = %v, want %v", err, bootstrapErr)
	}
	if store.local != nil || svc.LocalAdminConfigured() {
		t.Fatal("failed bootstrap left a durable or cached local credential")
	}
	if len(users.roles) != 0 {
		t.Fatalf("failed bootstrap created users: %#v", users.roles)
	}

	users.addBootstrapAdminErr = nil
	if _, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{
		Email: "admin@example.com", Password: "correct horse battery staple", SetupToken: token,
	}); err != nil {
		t.Fatalf("retry ClaimLocalAdmin: %v", err)
	}
}

func TestLocalAdminClaimReconcilesAfterRollbackFailure(t *testing.T) {
	directoryErr := errors.New("read users directory")
	rollbackErr := errors.New("delete local credential")
	store := &authTestStore{deleteErr: rollbackErr}
	users := newAuthTestUsers()
	users.isRegisteredErr = directoryErr
	svc := newAuthTestService(t, store, users, service.User{})
	token := issueSetupTokenForTest(t, svc, store)

	_, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{
		Email: "admin@example.com", Password: "correct horse battery staple", SetupToken: token,
	})
	if !errors.Is(err, directoryErr) || !errors.Is(err, rollbackErr) {
		t.Fatalf("ClaimLocalAdmin error = %v, want directory and rollback errors", err)
	}
	if store.local == nil || !svc.LocalAdminConfigured() {
		t.Fatal("rollback failure was not reconciled with the durable credential")
	}
}

func TestGoogleCannotBootstrapAdministrator(t *testing.T) {
	store := &authTestStore{oauth: auth.OAuthConfig{GoogleClientID: "id", GoogleClientSecret: "secret"}}
	users := newAuthTestUsers()
	svc := newAuthTestService(t, store, users, service.User{Email: "stranger@example.com", Sub: "google-user"})

	if _, err := svc.LoginGoogle(context.Background(), "code"); err == nil {
		t.Fatal("uninvited Google user claimed an empty server")
	} else {
		var notInvited service.NotInvitedError
		if !errors.As(err, &notInvited) {
			t.Fatalf("LoginGoogle error = %v", err)
		}
	}
	if len(users.roles) != 0 {
		t.Fatalf("Google login created users: %#v", users.roles)
	}
}

func TestLegacyAdminMustAuthorizeLocalPasswordSetup(t *testing.T) {
	store := &authTestStore{oauth: auth.OAuthConfig{GoogleClientID: "id", GoogleClientSecret: "secret"}}
	users := newAuthTestUsers()
	users.roles["admin@example.com"] = true
	svc := newAuthTestService(t, store, users, service.User{})

	if _, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{Email: "admin@example.com", Password: "correct horse battery staple"}); !errors.Is(err, auth.ErrAdminClaimUnauthorized) {
		t.Fatalf("unauthorized legacy claim error = %v", err)
	}
	if _, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{Email: "admin@example.com", Password: "correct horse battery staple", AuthorizedEmail: "admin@example.com"}); err != nil {
		t.Fatalf("authorized legacy claim: %v", err)
	}
}

func TestConfigureGoogleOAuthAtRuntime(t *testing.T) {
	store := &authTestStore{}
	svc := newAuthTestService(t, store, newAuthTestUsers(), service.User{})
	if svc.GoogleOAuthEnabled() {
		t.Fatal("Google OAuth started enabled")
	}
	if err := svc.ConfigureGoogleOAuth(context.Background(), auth.OAuthConfig{
		GoogleClientID: "client-id", GoogleClientSecret: "client-secret",
	}); err != nil {
		t.Fatalf("ConfigureGoogleOAuth: %v", err)
	}
	if !svc.GoogleOAuthEnabled() || svc.GoogleClientID() != "client-id" {
		t.Fatal("Google OAuth was not enabled at runtime")
	}
}

func TestLocalAdministratorCannotUseGoogleLogin(t *testing.T) {
	store := &authTestStore{oauth: auth.OAuthConfig{GoogleClientID: "id", GoogleClientSecret: "secret"}}
	users := newAuthTestUsers()
	svc := newAuthTestService(t, store, users, service.User{Email: "admin@example.com", Sub: "google-admin"})
	token := issueSetupTokenForTest(t, svc, store)
	if _, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{
		Email: "admin@example.com", Password: "correct horse battery staple", SetupToken: token,
	}); err != nil {
		t.Fatalf("ClaimLocalAdmin: %v", err)
	}
	if _, err := svc.LoginGoogle(context.Background(), "code"); !errors.Is(err, auth.ErrLocalAdminPasswordOnly) {
		t.Fatalf("local admin Google login error = %v", err)
	}
}

func TestClaimInvalidatesLegacyGoogleAdminSession(t *testing.T) {
	store := &authTestStore{}
	users := newAuthTestUsers()
	users.roles["admin@example.com"] = true
	svc := newAuthTestService(t, store, users, service.User{})
	legacySession := service.NewSessionCodec([]byte(authTestSessionKey)).Sign(service.User{Email: "admin@example.com", Sub: "google-subject"}, "")

	if _, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{
		Email:           "admin@example.com",
		Password:        "correct horse battery staple",
		AuthorizedEmail: "admin@example.com",
	}); err != nil {
		t.Fatalf("ClaimLocalAdmin: %v", err)
	}
	if _, err := svc.CurrentSession(context.Background(), legacySession); !errors.Is(err, auth.ErrLocalAdminPasswordOnly) {
		t.Fatalf("legacy Google session error = %v, want %v", err, auth.ErrLocalAdminPasswordOnly)
	}

	localSession := service.NewSessionCodec([]byte(authTestSessionKey)).Sign(service.User{Email: "admin@example.com", Sub: "local-admin"}, "")
	if _, err := svc.CurrentSession(context.Background(), localSession); err != nil {
		t.Fatalf("local admin session: %v", err)
	}
}

func (s *authTestStore) ReplaceLocalAdmin(ctx context.Context, expected, next auth.LocalAdminCredential) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	expected.Email = service.NormalizeEmail(expected.Email)
	next.Email = service.NormalizeEmail(next.Email)
	if expected.Email == "" || expected.PasswordHash == "" || next.Email == "" || next.PasswordHash == "" {
		return errors.New("local admin credential is incomplete")
	}
	if s.local == nil || *s.local != expected {
		return auth.ErrLocalAdminCredentialChanged
	}
	copy := next
	s.local = &copy
	return nil
}
