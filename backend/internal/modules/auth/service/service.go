package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/storage"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// Service is the authentication facade: local and Google sign-in, sessions,
// two-factor authentication, setup tokens, and share passes.
type Service struct {
	users             UserDirectory
	local             *LocalAdminAuthenticator
	google            *GoogleAuthenticator
	setupTokenIssuer  *SetupTokenIssuer
	baseURL           string
	cookieDomain      string
	codec             *SessionCodec
	twoFactor         *TwoFactorAuthenticator
	registry          *SessionRegistry
	pendingLoginCodec SignedPayload[PendingLogin]
	pendingLoginTTL   time.Duration
	// sharePasses signs the cookie a public preview link is exchanged for.
	// It shares the session key but not the session: a share pass proves one
	// slug and port were once granted, never who the caller is.
	sharePasses *sharePassCodec
	audit       coreaudit.Recorder
}

// Store is the persistence Service needs: Google OAuth config, the local admin
// credential, the setup token, and the session key.
type Store interface {
	OAuthConfigStore
	LocalAdminStore
	SetupTokenStore
	SessionKey(context.Context) ([]byte, error)
}

// UserDirectory is the interface auth needs into the users store. It's
// satisfied by *user.Service; declared here as a small port so auth doesn't
// import user (avoids an import cycle if user ever needs auth).
type UserDirectory interface {
	IsAdmin(ctx context.Context, email string) (bool, error)
	IsRegistered(ctx context.Context, email string) (bool, error)
	// AddBootstrapAdmin promotes email to the first admin. Called only when
	// users.json is empty (no admins exist yet); subsequent sign-ins go
	// through IsRegistered.
	AddBootstrapAdmin(ctx context.Context, email string) error
	FirstAdmin(ctx context.Context) (*UserDirectoryEntry, error)
}

// PendingLogin is the signed, stateless payload carried between
// CompletePasswordLogin/CompleteGoogleLogin (once credentials check out but
// before the second factor is checked) and CompleteTwoFactorChallenge.
type PendingLogin struct {
	Email  string            `json:"email"`
	Sub    string            `json:"sub"`
	Method auth.SignInMethod `json:"method"`
	Exp    int64             `json:"exp"`
}

// LoginResult is returned by the Complete*Login methods: either a login
// completed outright (CookieValue set) or it needs a second factor
// (PendingToken set, to be presented back to CompleteTwoFactorChallenge).
type LoginResult struct {
	Completed    bool
	CookieValue  string
	PendingToken string
}

// Options are application-wide account security policies supplied by the
// composition root. Cryptographic protocol parameters remain package-owned.
type Options struct {
	PendingLoginTTL     time.Duration
	EnrollmentTTL       time.Duration
	RecoveryCodeCount   int
	SessionHistoryLimit int
	SetupTokenTTL       time.Duration
}

// Option configures optional Service collaborators.
type Option func(*Service)

// PasswordChange carries the current password, replacement and optional 2FA
// proof only for the lifetime of a password-change request.
type PasswordChange struct {
	Current string
	New     string
	Code    string
}

// WithAudit records sign-ins, the administrator claim, and Google OAuth
// configuration changes to the audit log.
func WithAudit(recorder coreaudit.Recorder) Option {
	return func(s *Service) { s.audit = coreaudit.RecorderOrNop(recorder) }
}

// NormalizeBaseURL strips trailing slashes from baseURL. It returns an error
// when baseURL is empty.
func NormalizeBaseURL(baseURL string) (string, error) {
	if baseURL == "" {
		return "", errors.New("BASE_URL env var required when auth is enabled (e.g. https://remote.example.com)")
	}
	return strings.TrimRight(baseURL, "/"), nil
}

var (
	_ TwoFactorStore       = (*storage.TwoFactorStore)(nil)
	_ SessionRegistryStore = (*storage.SessionStore)(nil)
)

// Open builds a Service over the auth files in dataDir: the Google OAuth
// client, the local administrator, the setup token, the session key, the
// two-factor records, and the session registry. The session key is created
// on first use. The wiring calls it; tests may use New.
func Open(
	ctx context.Context,
	dataDir string,
	users UserDirectory,
	oauthFactory OAuthProviderFactory,
	baseURL string,
	options Options,
	auditOptions ...Option,
) (*Service, error) {
	twoFactor, err := storage.NewTwoFactorStore(dataDir)
	if err != nil {
		return nil, fmt.Errorf("init two-factor store: %w", err)
	}
	sessionRegistry, err := storage.NewSessionStore(dataDir)
	if err != nil {
		return nil, fmt.Errorf("init session registry store: %w", err)
	}
	store := storage.New(dataDir)
	sessionKey, err := store.SessionKey(ctx)
	if err != nil {
		return nil, err
	}
	return New(ctx, store, users, oauthFactory, baseURL, sessionKey, twoFactor, sessionRegistry, options, auditOptions...)
}

// New validates its dependencies and options and builds a Service, loading the
// local admin credential and any saved Google OAuth config from store.
// Options such as WithAudit are applied last.
func New(
	ctx context.Context,
	store Store,
	users UserDirectory,
	oauthFactory OAuthProviderFactory,
	baseURL string,
	sessionKey []byte,
	twoFactorStore TwoFactorStore,
	sessionRegistryStore SessionRegistryStore,
	options Options,
	auditOptions ...Option,
) (*Service, error) {
	if store == nil {
		return nil, errors.New("auth store is required")
	}
	if oauthFactory == nil {
		return nil, errors.New("OAuth provider factory is required")
	}
	if twoFactorStore == nil {
		return nil, errors.New("two-factor store is required")
	}
	if sessionRegistryStore == nil {
		return nil, errors.New("session registry store is required")
	}
	if err := options.validate(); err != nil {
		return nil, fmt.Errorf("auth options: %w", err)
	}
	baseURL, err := NormalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	if len(sessionKey) == 0 {
		return nil, errors.New("session key is required")
	}
	localAdmin, err := store.LocalAdmin(ctx)
	if err != nil {
		return nil, err
	}
	setupTokens := NewSetupTokenGuard(store, options.SetupTokenTTL, time.Now)
	local := newLocalAdminAuthenticator(store, users, setupTokens, localAdmin)
	setupTokenIssuer := newSetupTokenIssuer(setupTokens, users, local.configured)
	google, err := newGoogleAuthenticator(ctx, store, users, oauthFactory, baseURL, local.isLocalAdmin)
	if err != nil {
		return nil, err
	}
	dummyHash, err := HashPassword("invalid-password-placeholder")
	if err != nil {
		return nil, err
	}
	local.setDummyHash(dummyHash)

	cookieDomain := ""
	if u, err := url.Parse(baseURL); err == nil {
		cookieDomain = u.Hostname()
	}

	service := &Service{
		users:            users,
		local:            local,
		setupTokenIssuer: setupTokenIssuer,
		google:           google,
		baseURL:          baseURL,
		cookieDomain:     cookieDomain,
		codec:            NewSessionCodec(sessionKey),
		twoFactor: NewTwoFactorAuthenticator(
			twoFactorStore,
			"remote.futrx",
			sessionKey,
			options.EnrollmentTTL,
			options.RecoveryCodeCount,
		),
		registry:          NewSessionRegistry(sessionRegistryStore, options.SessionHistoryLimit),
		pendingLoginCodec: NewPendingLoginPayload(sessionKey),
		pendingLoginTTL:   options.PendingLoginTTL,
		sharePasses:       newSharePassCodec(sessionKey),
		audit:             coreaudit.Nop{},
	}
	for _, option := range auditOptions {
		if option != nil {
			option(service)
		}
	}
	return service, nil
}

// combineSignInMethod returns the SignInMethod for base completed with TOTP
// or, when usedRecoveryCode, a recovery code. Other methods are returned as is.
func combineSignInMethod(base auth.SignInMethod, usedRecoveryCode bool) auth.SignInMethod {
	switch base {
	case auth.SignInMethodPassword:
		if usedRecoveryCode {
			return auth.SignInMethodPasswordRecoveryCode
		}
		return auth.SignInMethodPasswordTOTP
	case auth.SignInMethodApple:
		if usedRecoveryCode {
			return auth.SignInMethodAppleRecoveryCode
		}
		return auth.SignInMethodAppleTOTP
	case auth.SignInMethodGoogle:
		if usedRecoveryCode {
			return auth.SignInMethodGoogleRecoveryCode
		}
		return auth.SignInMethodGoogleTOTP
	default:
		return base
	}
}

// SessionDuration returns how long an issued session stays valid.
func SessionDuration() time.Duration {
	return auth.SessionDuration
}

// TwoFactorEnabled reports whether email has completed TOTP enrollment.
func (s *Service) TwoFactorEnabled(ctx context.Context, email string) bool {
	return s.twoFactor.Enabled(ctx, email)
}

// BeginTwoFactorEnrollment starts TOTP enrollment for email; see
// twoFactorAuthenticator.BeginEnrollment.
func (s *Service) BeginTwoFactorEnrollment(ctx context.Context, email string) (enrollmentToken, secretBase32, otpauthURL string, err error) {
	return s.twoFactor.BeginEnrollment(ctx, email)
}

// ConfirmTwoFactorEnrollment completes TOTP enrollment; see
// twoFactorAuthenticator.ConfirmEnrollment.
func (s *Service) ConfirmTwoFactorEnrollment(ctx context.Context, expectedEmail, enrollmentToken, code string) (recoveryCodes []string, email string, err error) {
	return s.twoFactor.ConfirmEnrollment(ctx, expectedEmail, enrollmentToken, code)
}

// CompleteTwoFactorEnrollment confirms enrollment and keeps an already
// tracked browser session current. Preference lookup and session reissue are
// intentionally best-effort so successful enrollment still returns its
// one-time recovery codes when that follow-up work fails.
func (s *Service) CompleteTwoFactorEnrollment(
	ctx context.Context,
	user User,
	enrollmentToken, code, ip, userAgent string,
) (TwoFactorEnrollmentCompletion, error) {
	recoveryCodes, email, err := s.ConfirmTwoFactorEnrollment(ctx, user.Email, enrollmentToken, code)
	if err != nil {
		return TwoFactorEnrollmentCompletion{}, err
	}

	result := TwoFactorEnrollmentCompletion{RecoveryCodes: recoveryCodes}
	if prefs, err := s.SecurityPreferences(ctx, email); err == nil {
		if prefs.SingleSessionEnabled || prefs.HistoryEnabled || prefs.RecoveryCodeAlertEnabled {
			if cookieValue, err := s.ReissueTrackedSession(ctx, user, ip, userAgent); err == nil {
				result.SessionCookieValue = cookieValue
			}
		}
	}
	return result, nil
}

// DeleteTwoFactorRecord deletes email's two-factor enrollment and recovery
// codes. Removing an account calls it.
func (s *Service) DeleteTwoFactorRecord(ctx context.Context, email string) error {
	return s.twoFactor.store.Delete(ctx, email)
}

// DeleteSessionRecord deletes email's security preferences, active session,
// and sign-in history. Removing an account calls it.
func (s *Service) DeleteSessionRecord(ctx context.Context, email string) error {
	return s.registry.store.Delete(ctx, email)
}

// DisableTwoFactor removes email's 2FA enrollment after verifying proof of
// possession; see twoFactorAuthenticator.Disable.
func (s *Service) DisableTwoFactor(ctx context.Context, email, code string) error {
	return s.twoFactor.Disable(ctx, email, code)
}

// CompleteTwoFactorDisable disables 2FA for an authenticated account, then
// clears the recovery-code alert preference and any pending alert because both
// are meaningful only while 2FA is on. Cleanup remains best-effort after the
// primary disable succeeds.
func (s *Service) CompleteTwoFactorDisable(ctx context.Context, email, code string) error {
	if err := s.DisableTwoFactor(ctx, email, code); err != nil {
		return err
	}
	if prefs, err := s.SecurityPreferences(ctx, email); err == nil && prefs.RecoveryCodeAlertEnabled {
		prefs.RecoveryCodeAlertEnabled = false
		_ = s.SetSecurityPreferences(ctx, email, prefs)
	}
	_ = s.AckSecurityAlert(ctx, email)
	return nil
}

// RegenerateRecoveryCodes replaces email's recovery codes; see
// twoFactorAuthenticator.RegenerateRecoveryCodes.
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, email, code string) ([]string, error) {
	return s.twoFactor.RegenerateRecoveryCodes(ctx, email, code)
}

// SecurityPreferences returns email's current SecurityPreferences.
func (s *Service) SecurityPreferences(ctx context.Context, email string) (auth.SecurityPreferences, error) {
	return s.registry.Preferences(ctx, email)
}

// SetSecurityPreferences overwrites email's SecurityPreferences.
func (s *Service) SetSecurityPreferences(ctx context.Context, email string, prefs auth.SecurityPreferences) error {
	return s.registry.SetPreferences(ctx, email, prefs)
}

// UpdateSecurityPreferences merges a partial preference change, enforces the
// recovery-alert dependency on 2FA, and makes a newly single-session account's
// current browser active immediately. Session reissue remains best-effort.
func (s *Service) UpdateSecurityPreferences(
	ctx context.Context,
	user User,
	update SecurityPreferencesUpdate,
	ip, userAgent string,
) (SecurityPreferencesUpdateResult, error) {
	prefs, err := s.SecurityPreferences(ctx, user.Email)
	if err != nil {
		return SecurityPreferencesUpdateResult{}, err
	}

	turningSingleSessionOn := false
	if update.SingleSessionEnabled != nil {
		if *update.SingleSessionEnabled && !prefs.SingleSessionEnabled {
			turningSingleSessionOn = true
		}
		prefs.SingleSessionEnabled = *update.SingleSessionEnabled
	}
	if update.HistoryEnabled != nil {
		prefs.HistoryEnabled = *update.HistoryEnabled
	}
	if update.RecoveryCodeAlertEnabled != nil {
		if *update.RecoveryCodeAlertEnabled && !s.TwoFactorEnabled(ctx, user.Email) {
			return SecurityPreferencesUpdateResult{}, auth.ErrRecoveryCodeAlertRequiresTwoFactor
		}
		prefs.RecoveryCodeAlertEnabled = *update.RecoveryCodeAlertEnabled
	}

	if err := s.SetSecurityPreferences(ctx, user.Email, prefs); err != nil {
		return SecurityPreferencesUpdateResult{}, err
	}

	result := SecurityPreferencesUpdateResult{}
	if turningSingleSessionOn {
		if cookieValue, err := s.ReissueTrackedSession(ctx, user, ip, userAgent); err == nil {
			result.SessionCookieValue = cookieValue
		}
	}

	result.Summary, err = s.SecuritySummary(ctx, user.Email)
	return result, err
}

// AckSecurityAlert clears email's pending SecurityAlert, if any.
func (s *Service) AckSecurityAlert(ctx context.Context, email string) error {
	return s.registry.AckAlert(ctx, email)
}

// SecuritySummary aggregates 2FA status, SecurityPreferences, sign-in
// history, and any pending alert for the Security settings tab.
func (s *Service) SecuritySummary(ctx context.Context, email string) (SecuritySummary, error) {
	prefs, err := s.registry.Preferences(ctx, email)
	if err != nil {
		return SecuritySummary{}, err
	}
	history, err := s.registry.History(ctx, email)
	if err != nil {
		return SecuritySummary{}, err
	}
	alert, err := s.registry.PendingAlert(ctx, email)
	if err != nil {
		return SecuritySummary{}, err
	}
	return SecuritySummary{
		PasswordSignIn:           s.local.isLocalAdmin(email),
		TwoFactorEnabled:         s.twoFactor.Enabled(ctx, email),
		RecoveryCodesRemaining:   s.twoFactor.RecoveryCodesRemaining(ctx, email),
		SingleSessionEnabled:     prefs.SingleSessionEnabled,
		HistoryEnabled:           prefs.HistoryEnabled,
		RecoveryCodeAlertEnabled: prefs.RecoveryCodeAlertEnabled,
		Sessions:                 history.Entries,
		SecurityAlert:            alert,
	}, nil
}

// ReissueTrackedSession re-signs a new session for an already-authenticated
// user, going through the same IssueSession path a fresh login would. Used
// right after a Security-tab change (enabling 2FA, single-session, etc.) so
// the browser that just made the change is immediately recognized as the
// account's active/tracked session, instead of waiting for its next login.
// The SignInMethod recorded is inferred from the session's Sub (local-admin
// implies password; anything else implies Google) since this isn't a fresh
// credential check.
func (s *Service) ReissueTrackedSession(ctx context.Context, user User, ip, userAgent string) (string, error) {
	var method auth.SignInMethod = auth.SignInMethodGoogle
	if user.Sub == "local-admin" {
		method = auth.SignInMethodPassword
	}
	return s.IssueSession(ctx, user, method, ip, userAgent)
}

// recordLogin writes one sign-in attempt. The actor is set explicitly because
// a login is exactly the request that has no session to resolve one from, and
// a failed attempt still names the identity that was tried.
func (s *Service) recordLogin(ctx context.Context, method, attemptedEmail string, user User, err error) {
	if s == nil || s.audit == nil {
		return
	}
	action := coreaudit.ActionAuthLoginSuccess
	if err != nil {
		action = coreaudit.ActionAuthLoginFailure
	}
	email := user.Email
	if email == "" {
		email = attemptedEmail
	}
	entry := coreaudit.Result(action, coreaudit.Target{Type: coreaudit.TargetSession}, coreaudit.Meta{"method": method}, err)
	entry.Actor = coreaudit.Actor{Email: coreaudit.NormalizeActorEmail(email), Sub: user.Sub}
	s.audit.Record(ctx, entry)
}

// Logout ends the session cookieValue carries: it revokes the account's
// tracked session and records the sign-out, naming who signed out when the
// cookie still held a valid session.
func (s *Service) Logout(ctx context.Context, cookieValue string) {
	entry := coreaudit.Success(
		coreaudit.ActionAuthLogout,
		coreaudit.Target{Type: coreaudit.TargetSession},
		nil,
	)
	if session, err := s.CurrentSession(ctx, cookieValue); err == nil && session != nil {
		_ = s.RevokeSession(ctx, session.Email)
		entry.Actor = coreaudit.Actor{Email: session.Email, Sub: session.Sub}
	}
	s.Audit().Record(ctx, entry)
}

// Audit exposes the recorder to transport-level flows (logout) that have no
// service call of their own to hang an entry on.
func (s *Service) Audit() coreaudit.Recorder {
	if s == nil || s.audit == nil {
		return coreaudit.Nop{}
	}
	return s.audit
}

// SignSharePass mints the preview share cookie's value. Callers must already
// have validated the underlying share token for this slug and port.
func (s *Service) SignSharePass(pass SharePass) string {
	return s.sharePasses.sign(pass)
}

// VerifySharePass authenticates a preview share cookie value. A valid pass
// proves only that a share link once granted this slug and port; whether that
// link is still live is the share service's question.
func (s *Service) VerifySharePass(cookieValue string) (*SharePass, error) {
	return s.sharePasses.verify(cookieValue)
}

// BaseURL returns the normalized public base URL.
func (s *Service) BaseURL() string {
	return s.baseURL
}

// CookieDomain returns the host name parsed from the base URL, or "" if
// parsing failed.
func (s *Service) CookieDomain() string {
	return s.cookieDomain
}

// AuthCodeURL returns the Google consent URL for state, or
// auth.ErrGoogleOAuthDisabled when Google sign-in is not configured.
func (s *Service) AuthCodeURL(state string) (string, error) {
	return s.google.authCodeURL(state)
}

// LoginGoogle exchanges code for an invited Google user. Only failures are
// audited here; a success is recorded when IssueSession runs.
func (s *Service) LoginGoogle(ctx context.Context, code string) (User, error) {
	user, err := s.google.login(ctx, code)
	attempted := ""
	var notInvited NotInvitedError
	if errors.As(err, &notInvited) {
		attempted = notInvited.Email
	}
	if err != nil {
		s.recordLogin(ctx, "google", attempted, user, err)
	}
	return user, err
}

// EnsureSetupToken issues a token when a claim made now would actually be
// gated on one, and returns an empty string otherwise. Startup calls this on
// every boot: a first-boot server therefore rotates its token each restart, so
// anything that leaked beforehand is already dead. A configured server, and an
// unclaimed one whose directory already has an administrator to authorise the
// claim, both print nothing - a token they would never check is an operator
// sent down a path that cannot complete.
func (s *Service) EnsureSetupToken(ctx context.Context) (string, error) {
	return s.setupTokenIssuer.EnsureSetupToken(ctx)
}

// SetupTokenTTL is how long a freshly issued setup token stays valid, so the
// terminal message can state the real deadline rather than a guess.
func (s *Service) SetupTokenTTL() time.Duration {
	return s.setupTokenIssuer.SetupTokenTTL()
}

// ClaimLocalAdmin claims the local administrator account and audits the
// attempt, whether it succeeds or fails.
func (s *Service) ClaimLocalAdmin(ctx context.Context, req ClaimRequest) (User, error) {
	user, err := s.local.claim(ctx, req)
	if s.audit != nil {
		entry := coreaudit.Result(
			coreaudit.ActionAuthAdminClaim,
			coreaudit.Target{Type: coreaudit.TargetUser, ID: coreaudit.NormalizeActorEmail(req.Email), Name: coreaudit.NormalizeActorEmail(req.Email)},
			nil,
			err,
		)
		entry.Actor = coreaudit.Actor{
			Email:   coreaudit.NormalizeActorEmail(req.Email),
			Sub:     user.Sub,
			IsAdmin: err == nil,
		}
		s.audit.Record(ctx, entry)
	}
	return user, err
}

// LoginLocal checks the local administrator's email and password. Only
// failures are audited here; a success is recorded when IssueSession runs.
func (s *Service) LoginLocal(ctx context.Context, email, password string) (User, error) {
	user, err := s.local.login(email, password)
	if err != nil {
		s.recordLogin(ctx, "local", email, user, err)
	}
	return user, err
}

// ConfigureGoogleOAuth validates, saves, and applies new Google OAuth client
// credentials, and audits the change with its client ID.
func (s *Service) ConfigureGoogleOAuth(ctx context.Context, cfg auth.OAuthConfig) error {
	err := s.google.configure(ctx, cfg)
	if s.audit != nil {
		s.audit.Record(ctx, coreaudit.Result(
			coreaudit.ActionSettingsGoogleOAuth,
			coreaudit.Target{Type: coreaudit.TargetServer, ID: "google-oauth", Name: "Google sign-in"},
			coreaudit.Meta{"clientId": strings.TrimSpace(cfg.GoogleClientID)},
			err,
		))
	}
	return err
}

// GoogleOAuthEnabled reports whether Google sign-in is configured.
func (s *Service) GoogleOAuthEnabled() bool {
	return s.google.enabled()
}

// GoogleClientID returns the configured Google OAuth client ID, or "" if none.
func (s *Service) GoogleClientID() string {
	return s.google.clientID()
}

// LocalAdminConfigured reports whether the local administrator has been
// claimed.
func (s *Service) LocalAdminConfigured() bool {
	return s.local.configured()
}

// IsLocalAdmin reports whether email belongs to the local administrator.
func (s *Service) IsLocalAdmin(email string) bool {
	return s.local.isLocalAdmin(email)
}

// IssueSession signs a new session for user, first consulting the account's
// SecurityPreferences: if any of the three flags (single-session, history,
// recovery-code alert) is on, it registers the sign-in with the session registry
// and embeds the resulting session id; otherwise it behaves exactly like
// SignSession (no registry write, no per-request registry lookup cost for
// accounts that opt into nothing).
func (s *Service) IssueSession(ctx context.Context, user User, method auth.SignInMethod, ip, userAgent string) (cookieValue string, resultErr error) {
	defer func() {
		callerCtx := coreaudit.EnsureCaller(ctx, coreaudit.Caller{IP: ip, UserAgent: userAgent})
		s.recordLogin(callerCtx, string(method), user.Email, user, resultErr)
	}()
	prefs, err := s.registry.Preferences(ctx, user.Email)
	if err != nil {
		return "", err
	}
	sid := ""
	if prefs.SingleSessionEnabled || prefs.HistoryEnabled || prefs.RecoveryCodeAlertEnabled {
		sid, err = s.registry.IssueForAccount(ctx, user.Email, method, ip, userAgent)
		if err != nil {
			return "", err
		}
	}
	return s.codec.Sign(user, sid), nil
}

// CompletePasswordLogin verifies credentials and either issues a session
// outright (2FA off for this account) or returns a pending token that must
// be completed via CompleteTwoFactorChallenge.
func (s *Service) CompletePasswordLogin(ctx context.Context, email, password, ip, userAgent string) (LoginResult, error) {
	user, err := s.LoginLocal(ctx, email, password)
	if err != nil {
		return LoginResult{}, err
	}
	return s.completeLogin(ctx, user, auth.SignInMethodPassword, ip, userAgent)
}

// CompleteGoogleLogin is the Google analogue of CompletePasswordLogin.
func (s *Service) CompleteGoogleLogin(ctx context.Context, code, ip, userAgent string) (LoginResult, error) {
	user, err := s.LoginGoogle(ctx, code)
	if err != nil {
		return LoginResult{}, err
	}
	return s.completeLogin(ctx, user, auth.SignInMethodGoogle, ip, userAgent)
}

// completeLogin finishes a first-factor login: with 2FA enabled it returns a
// signed pending token for CompleteTwoFactorChallenge, otherwise it issues
// the session cookie.
func (s *Service) completeLogin(ctx context.Context, user User, method auth.SignInMethod, ip, userAgent string) (LoginResult, error) {
	if s.twoFactor.Enabled(ctx, user.Email) {
		token := s.pendingLoginCodec.Sign(PendingLogin{
			Email:  user.Email,
			Sub:    user.Sub,
			Method: method,
			Exp:    time.Now().Add(s.pendingLoginTTL).Unix(),
		})
		return LoginResult{Completed: false, PendingToken: token}, nil
	}
	cookieValue, err := s.IssueSession(ctx, user, method, ip, userAgent)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Completed: true, CookieValue: cookieValue}, nil
}

// CompleteTwoFactorChallenge verifies a pending login's second factor and,
// on success, issues the real session with the combined SignInMethod
// (e.g. "password+totp", "google+recovery-code").
func (s *Service) CompleteTwoFactorChallenge(ctx context.Context, pendingToken, code, ip, userAgent string) (LoginResult, error) {
	pending, err := s.pendingLoginCodec.Verify(pendingToken)
	if err != nil {
		s.recordLogin(ctx, "two-factor", "", User{}, auth.ErrInvalidPendingLogin)
		return LoginResult{}, auth.ErrInvalidPendingLogin
	}
	usedRecoveryCode, err := s.twoFactor.VerifyChallenge(ctx, pending.Email, code)
	if err != nil {
		s.recordLogin(ctx, string(pending.Method)+"+two-factor", pending.Email, User{}, err)
		return LoginResult{}, err
	}
	method := combineSignInMethod(pending.Method, usedRecoveryCode)
	cookieValue, err := s.IssueSession(ctx, User{Email: pending.Email, Sub: pending.Sub}, method, ip, userAgent)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{Completed: true, CookieValue: cookieValue}, nil
}

// CurrentSession verifies cookieValue and returns its session. It rejects a
// missing cookie, a non-password session for the local administrator, and a
// session superseded under single-session mode.
func (s *Service) CurrentSession(ctx context.Context, cookieValue string) (*Session, error) {
	if cookieValue == "" {
		return nil, errors.New("missing session cookie")
	}
	session, err := s.codec.Verify(cookieValue)
	if err != nil {
		return nil, err
	}
	// Once the local administrator exists, invalidate any older Google-backed
	// sessions for that email. The owner account must remain password-only;
	// invited users may continue using Google.
	if s.IsLocalAdmin(session.Email) && session.Sub != "local-admin" {
		return nil, auth.ErrLocalAdminPasswordOnly
	}
	if err := s.registry.IsActive(ctx, *session); err != nil {
		return nil, err
	}
	return session, nil
}

// RevokeSession replaces email's active session id with an unissued id (used
// on logout), a no-op for an account with no session registry record.
func (s *Service) RevokeSession(ctx context.Context, email string) error {
	return s.registry.Revoke(ctx, email)
}

// IsAdmin reports whether email is the local administrator or an admin in the
// users directory.
func (s *Service) IsAdmin(ctx context.Context, email string) (bool, error) {
	if s.IsLocalAdmin(email) {
		return true, nil
	}
	if s.users == nil {
		return false, nil
	}
	return s.users.IsAdmin(ctx, email)
}

// IsRegistered returns true if email has a row in the users store. Used by
// the API middleware so members (not just admins) can reach /api/*.
func (s *Service) IsRegistered(ctx context.Context, email string) (bool, error) {
	if s.IsLocalAdmin(email) {
		return true, nil
	}
	if s.users == nil {
		return false, nil
	}
	return s.users.IsRegistered(ctx, email)
}

// Status reports sign-in configuration and claim state, plus the caller's
// identity and any pending security alert when cookieValue holds a valid
// session.
func (s *Service) Status(ctx context.Context, cookieValue string) Status {
	status := Status{
		LocalAdminConfigured: s.LocalAdminConfigured(),
		GoogleOAuthEnabled:   s.GoogleOAuthEnabled(),
		GoogleClientID:       s.GoogleClientID(),
	}
	if email, ok := s.local.adminEmail(); ok {
		status.Claimed = true
		status.AdminEmail = email
	}
	if !status.Claimed && s.users != nil {
		if first, _ := s.users.FirstAdmin(ctx); first != nil {
			status.Claimed = true
			status.AdminEmail = first.Email
		}
	}

	session, err := s.CurrentSession(ctx, cookieValue)
	if err != nil {
		return status
	}
	status.Authenticated = true
	status.Email = session.Email
	status.Sub = session.Sub
	status.IsAdmin, _ = s.IsAdmin(ctx, session.Email)
	status.IsRegistered, _ = s.IsRegistered(ctx, session.Email)
	if prefs, _ := s.registry.Preferences(ctx, session.Email); prefs.RecoveryCodeAlertEnabled {
		if alert, _ := s.registry.PendingAlert(ctx, session.Email); alert != nil {
			status.SecurityAlert = alert
		}
	}
	return status
}

// PendingTwoFactorDuration returns how long a pending 2FA login token stays
// valid.
func (s *Service) PendingTwoFactorDuration() time.Duration {
	return s.pendingLoginTTL
}

// expired reports whether the pending login's expiry has passed at now.
func (p PendingLogin) expired(now time.Time) bool {
	return now.Unix() > p.Exp
}

// validate returns an error if any TTL, count, or limit is not positive.
func (o Options) validate() error {
	if o.PendingLoginTTL <= 0 {
		return errors.New("pending login TTL must be positive")
	}
	if o.EnrollmentTTL <= 0 {
		return errors.New("enrollment TTL must be positive")
	}
	if o.RecoveryCodeCount <= 0 {
		return errors.New("recovery code count must be positive")
	}
	if o.SessionHistoryLimit <= 0 {
		return errors.New("session history limit must be positive")
	}
	if err := validateSetupTokenTTL(o.SetupTokenTTL); err != nil {
		return err
	}
	return nil
}

// ChangePassword proves account ownership, invalidates older sessions, then
// replaces the credential and issues a new session for the current browser.
func (s *Service) ChangePassword(ctx context.Context, user User, change PasswordChange, ip, userAgent string) (string, error) {
	// Hold one lock across the complete workflow: a losing concurrent request
	// must verify against the winning credential before it can revoke anything.
	s.local.claimMu.Lock()
	defer s.local.claimMu.Unlock()

	expected, err := s.local.verifyPassword(user.Email, change.Current)
	if err != nil {
		return "", err
	}
	record, err := s.twoFactor.Load(ctx, expected.Email)
	if err != nil {
		return "", auth.ErrPasswordNotChanged
	}
	if record != nil {
		if change.Code == "" {
			return "", auth.ErrTwoFactorCodeRequired
		}
		if _, err := s.twoFactor.VerifyChallenge(ctx, expected.Email, change.Code); err != nil {
			if errors.Is(err, auth.ErrInvalidTwoFactorCode) || errors.Is(err, auth.ErrTwoFactorCodeReused) {
				return "", err
			}
			return "", auth.ErrPasswordNotChanged
		}
	}
	if change.New == change.Current {
		return "", auth.ErrPasswordReuse
	}
	hash, err := HashPassword(change.New)
	if err != nil {
		if errors.Is(err, auth.ErrPasswordTooShort) || errors.Is(err, auth.ErrPasswordTooLong) {
			return "", err
		}
		return "", auth.ErrPasswordNotChanged
	}
	if err := s.registry.RevokeSessionsBefore(ctx, expected.Email, time.Now()); err != nil {
		return "", auth.ErrPasswordNotChanged
	}
	if err := s.local.replacePassword(ctx, expected, hash); err != nil {
		if errors.Is(err, auth.ErrLocalAdminCredentialChanged) {
			return "", auth.ErrLocalAdminCredentialChanged
		}
		return "", auth.ErrPasswordNotChangedSessionsRevoked
	}
	// Use the credential's canonical account identity, rather than propagating
	// arbitrary caller metadata into the replacement password session.
	cookie, err := s.IssueSession(ctx, localAdminUser(expected.Email), auth.SignInMethodPassword, ip, userAgent)
	if err != nil {
		return "", auth.ErrPasswordChangedSessionFailed
	}
	return cookie, nil
}
