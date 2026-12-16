package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// AccountCredentials is the provider-owned half of saved accounts: where the
// CLI keeps its subscription login on the host, how the provider validates a
// credential, and which provider account a credential belongs to.
// AccountService treats the credential bytes as opaque.
type AccountCredentials interface {
	// ReadHost returns the login the host CLI currently uses, or an error
	// wrapping os.ErrNotExist when the host is signed out.
	ReadHost() (json.RawMessage, error)
	// WriteHost makes credential the host CLI's login.
	WriteHost(json.RawMessage) error
	// Validate asks the provider whether credential is a usable subscription
	// login. The returned credential may have been refreshed.
	Validate(context.Context, json.RawMessage) (ValidatedAccount, error)
	// Identity reads the stable account identifiers credential records.
	Identity(json.RawMessage) AccountIdentity
}

// AccountLoginFlow runs the provider's managed login for a saved account.
type AccountLoginFlow interface {
	// Reset makes way for a new account login: it stops a previous provider
	// login or reports that one is still running.
	Reset(context.Context) error
	// Prepare creates the isolated location one account login writes to.
	Prepare() (AccountLogin, error)
	// Start launches the provider login. The provider takes its CLI
	// environment from AccountService.LoginEnv and hands its outcome to
	// AccountService.FinishLogin.
	Start(context.Context) (LoginSnapshot, error)
}

// AccountLogin is one provider login running in an isolated location.
type AccountLogin interface {
	// Env points the provider CLI at the isolated location.
	Env(base []string) []string
	// Finish collects the credential the finished login wrote, then removes
	// the isolated location and undoes any write the CLI made outside it.
	// exitErr and output describe how the CLI ended.
	Finish(exitErr error, output string) (json.RawMessage, error)
	// Abort removes the isolated location without collecting a credential.
	Abort()
}

// AccountConfig describes one provider's saved accounts.
type AccountConfig struct {
	// ModelProvider returns a public vendor ID for a multi-provider CLI.
	ModelProvider func(json.RawMessage) string
	// Import accepts a named credential without reading or changing a host login.
	Import func(string) (json.RawMessage, error)
	// ExclusiveRotation permits a single writer for a rotating login.
	ExclusiveRotation bool
	// Renew exchanges a login in a private host CLI home.
	Renew func(context.Context, json.RawMessage) (json.RawMessage, error)
	// AccessOnly builds a non-renewable copy for each isolated chat.
	AccessOnly func(json.RawMessage, time.Time) (json.RawMessage, bool)
	Provider   service.ProviderID
	// Label names the provider in user-facing errors, such as "Codex".
	Label       string
	Credentials AccountCredentials
	Login       AccountLoginFlow
	// LoginMayWriteHost declares a provider CLI that may write the host
	// credential instead of the isolated one during an account login. Runs
	// and account changes that write the host are then refused while an
	// account login is pending.
	LoginMayWriteHost bool
	// ReplacePendingLogin lets a new account login replace a pending one.
	// Use it when Reset stops the provider login without reporting an
	// outcome, which would otherwise leave the pending login forever.
	ReplacePendingLogin bool
	// Changed is called, without any account lock held, after an account
	// request that may have changed the account list.
	Changed func()
}

// AccountVault opens saved-account services over one persistence store.
// Provider modules receive the vault instead of the store, so the account
// lifecycle stays in this package and providers supply only credential
// mechanics.
type AccountVault struct {
	audit      audit.Recorder
	store      AccountStore
	authorizer AccountAuthorizer
}

// AccountService owns one provider's saved accounts: the committed account
// set, label and activation rules, account logins, isolated run snapshots and
// capture, and legacy run leases.
//
// The account store is the single authority for which account is active.
// Nothing changes when saving it fails; once it succeeds, memory follows it
// and the host login is brought in line. A host write that fails is not
// rolled back: the host is marked stale, the error is reported, and BeginRun
// writes the active account again before any run can use the old login.
type AccountService struct {
	imports    subscribers[APIKeyStatus]
	audit      audit.Recorder
	authorizer AccountAuthorizer
	config     AccountConfig
	store      AccountStore

	// mutationMu serializes account changes, legacy run leases, isolated-run
	// captures, and login completion. Provider validation, which may take
	// seconds, runs under it.
	mutationMu sync.Mutex
	// mu guards the fields below. It is held only briefly so snapshots stay
	// responsive during validation.
	mu          sync.Mutex
	accounts    AccountSet
	login       *pendingAccountLogin
	activeRuns  int
	hostStale   bool
	credentials credentialManager
}

// pendingAccountLogin is an account login in progress: the saved account it
// reconnects (empty for a new account), the label to save it under, and the
// provider login running in its isolated location.
type pendingAccountLogin struct {
	accountID string
	label     string
	login     AccountLogin
}

// RunCredential is an immutable snapshot of one saved account handed to a
// provider adapter for an isolated run. Credential is never exposed through a
// transport; the adapter materializes it only in that run's private home.
type RunCredential struct {
	// AccessOnly credentials cannot be offered back to the account store.
	AccessOnly bool
	AccountID  string
	Credential json.RawMessage
}

// NewAccountVault returns nil when store is nil, which disables saved
// accounts.
func NewAccountVault(store AccountStore, authorizer AccountAuthorizer) *AccountVault {
	if store == nil {
		return nil
	}
	return &AccountVault{store: store, authorizer: authorizer}
}

// Open loads config.Provider's saved accounts and reconciles the host login
// with the committed active account.
func (v *AccountVault) Open(ctx context.Context, config AccountConfig) (*AccountService, error) {
	if config.Provider == "" || config.Label == "" || config.Credentials == nil || (config.Login == nil && config.Import == nil) {
		return nil, errors.New("saved accounts need a provider, label, credentials, and login flow")
	}
	if owners, ok := v.authorizer.(*Ownership); ok {
		if err := owners.register(ctx, config.Provider, config.Credentials.Identity); err != nil {
			return nil, err
		}
	}
	accounts, err := v.store.HarnessAccounts(ctx, config.Provider)
	if err != nil {
		return nil, err
	}
	svc := &AccountService{config: config, store: v.store, accounts: accounts, authorizer: v.authorizer, audit: v.audit}
	if err := svc.reconcileHost(); err != nil {
		log.Printf("%s accounts: %v", config.Provider, err)
	}
	return svc, nil
}

var _ AccountController = (*AccountService)(nil)

// AccountsSnapshot returns the saved accounts with credentials redacted,
// marking the active one.
func (s *AccountService) AccountsSnapshot() AccountsSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := s.accounts.Snapshot()
	if s.config.ModelProvider != nil {
		for i, record := range s.accounts.Accounts {
			snapshot.Items[i].ModelProvider = s.config.ModelProvider(record.Credential)
		}
	}
	return snapshot
}

// CredentialForRun resolves accountID without changing the active account or
// canonical host login. Empty accountID selects the configured default. The
// bool is false only when no saved default exists, allowing legacy host login
// behavior to continue until an account is imported.
func (s *AccountService) CredentialForRun(ctx context.Context, accountID string) (RunCredential, bool, error) {
	accountID = strings.TrimSpace(accountID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if accountID == "" {
		accountID = s.accounts.ActiveAccountID
	}
	if err := RequireAccountUse(ctx, s.authorizer, s.config.Provider, accountID); err != nil {
		s.recordAccount(ctx, "harness.credential.acquire", accountID, err)
		return RunCredential{}, false, err
	}
	if accountID == "" {
		return RunCredential{}, false, nil
	}
	record, ok := s.accounts.Find(accountID)
	if !ok {
		return RunCredential{}, false, ErrAccountNotFound
	}
	s.recordAccount(ctx, "harness.credential.acquire", accountID, nil)
	return RunCredential{
		AccountID:  record.ID,
		Credential: append(json.RawMessage(nil), record.Credential...),
	}, true, nil
}

// RequireRunAccess checks again that the caller in ctx may use accountID, or
// the default host login when it is empty, as CredentialForRun did. A run
// calls it after a long preparation, so access revoked meanwhile stops it.
func (s *AccountService) RequireRunAccess(ctx context.Context, accountID string) error {
	return RequireAccountUse(ctx, s.authorizer, s.config.Provider, strings.TrimSpace(accountID))
}

// CaptureRunCredential validates a credential refreshed in an isolated run
// and saves it back to the account that started the run, and to the host when
// that account is the active one. If that account was reconnected while the
// run was active, its newer saved credential wins and the stale run result is
// ignored.
func (s *AccountService) CaptureRunCredential(ctx context.Context, run RunCredential, credential json.RawMessage) error {
	credential = append(json.RawMessage(nil), credential...)
	if run.AccessOnly || run.AccountID == "" || len(credential) == 0 || bytes.Equal(run.Credential, credential) {
		return nil
	}
	s.mutationMu.Lock()
	changed, err := s.captureRunCredentialLocked(ctx, run, credential)
	s.mutationMu.Unlock()
	if changed {
		s.changed()
	}
	return err
}

// captureRunCredentialLocked does the work of CaptureRunCredential; the caller
// must hold mutationMu. It reports whether the account set changed. It returns
// false without an error when the account's saved credential is no longer the
// one the run started with, and ErrAccountIdentityMismatch when the refreshed
// login signs in as another account.
func (s *AccountService) captureRunCredentialLocked(ctx context.Context, run RunCredential, credential json.RawMessage) (bool, error) {
	s.mu.Lock()
	current, ok := s.accounts.Find(run.AccountID)
	s.mu.Unlock()
	if !ok {
		return false, ErrAccountNotFound
	}
	if !bytes.Equal(current.Credential, run.Credential) {
		return false, nil
	}
	if !s.sameAccount(run.Credential, credential) {
		return false, fmt.Errorf("%w: the refreshed %s login no longer belongs to saved account %q", ErrAccountIdentityMismatch, s.config.Label, current.Label)
	}
	validated, err := s.validate(ctx, credential)
	if err != nil {
		return false, fmt.Errorf("validate refreshed %s login: %w", s.config.Label, err)
	}
	if !s.sameAccount(run.Credential, validated.Credential) {
		return false, fmt.Errorf("%w: the validated %s login no longer belongs to saved account %q", ErrAccountIdentityMismatch, s.config.Label, current.Label)
	}

	// The active account's login is also on the host. Refreshing it in a
	// private home rotated the refresh token the host copy holds, so the host
	// gets the refreshed login too; otherwise the host CLI's next refresh
	// fails and the CLI signs the host out. While a run on the host login or
	// a login that may write the host is in progress, the host is marked stale
	// instead and receives the login before the next run.
	s.mu.Lock()
	next := s.accounts.Clone()
	active := next.ActiveAccountID == run.AccountID
	writeHost := active && s.hostWritableLocked() == nil
	s.mu.Unlock()
	next.Replace(newAccountRecord(run.AccountID, current.Label, validated))
	if err := s.commit(ctx, next, writeHost); err != nil {
		// A failed host write leaves the saved login committed and the host
		// marked stale.
		return errors.Is(err, ErrAccountNotApplied), err
	}
	if active && !writeHost {
		s.mu.Lock()
		s.hostStale = true
		s.mu.Unlock()
	}
	return true, nil
}

// importStatusLocked discloses only whether an active login exists.
func (s *AccountService) importStatusLocked() APIKeyStatus {
	return APIKeyStatus{Authenticated: s.accounts.ActiveAccountID != ""}
}

// importAccount saves a single validated credential. Reconnecting an account
// must preserve its identity, including when the account already has an owner.
func (s *AccountService) importAccount(ctx context.Context, label, id, value string) (resultErr error) {
	defer func() { s.recordAccount(ctx, "harness.account.import", id, resultErr) }()
	if err := RequireAccountManagement(ctx, s.authorizer); err != nil {
		return err
	}
	raw, err := s.config.Import(strings.TrimSpace(value))
	if err != nil {
		return ErrInvalidImport
	}
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	s.mu.Lock()
	next := s.accounts.Clone()
	if id != "" {
		if s.credentials.busy(id) {
			s.mu.Unlock()
			return ErrAccountInUse
		}
		defer s.credentials.probe(&s.mu, id)()
	}
	s.mu.Unlock()
	if id != "" {
		record, ok := next.Find(id)
		if !ok {
			return ErrAccountNotFound
		}
		if !s.sameAccount(record.Credential, raw) {
			return ErrAccountIdentityMismatch
		}
		if strings.TrimSpace(label) == "" {
			label = record.Label
		}
	}
	label, err = normalizeAccountLabel(label)
	if err != nil {
		return err
	}
	if err := ensureUniqueLabel(next, label, id); err != nil {
		return err
	}
	for _, record := range next.Accounts {
		if id != record.ID && s.sameAccount(record.Credential, raw) {
			return ErrDuplicateLogin
		}
	}
	validated, err := s.validate(ctx, raw)
	if err != nil || !s.sameAccount(raw, validated.Credential) {
		return ErrInvalidImport
	}
	if id == "" {
		id, err = newAccountID()
		if err != nil {
			return err
		}
		next.Accounts = append(next.Accounts, newAccountRecord(id, label, validated))
		next.ActiveAccountID = id
	} else {
		next.Replace(newAccountRecord(id, label, validated))
	}
	return s.commit(ctx, next, false)
}

// ImportCurrent validates the current host login and saves it as a new
// active account.
func (s *AccountService) ImportCurrent(ctx context.Context, label string) (resultErr error) {
	if s.config.Import != nil {
		return ErrUnsupportedFlow
	}
	defer func() { s.recordAccount(ctx, "harness.account.import", "", resultErr) }()
	if err := RequireAccountManagement(ctx, s.authorizer); err != nil {
		return err
	}

	label, err := normalizeAccountLabel(label)
	if err != nil {
		return err
	}
	credential, err := s.config.Credentials.ReadHost()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s is not signed in", s.config.Label)
		}
		return fmt.Errorf("read current %s credential: %w", s.config.Label, err)
	}
	defer s.changed()
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	s.mu.Lock()
	err = s.hostWritableLocked()
	next := s.accounts.Clone()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if err := ensureUniqueLabel(next, label, ""); err != nil {
		return err
	}
	// A validator can rotate a refresh token. Avoid an independent renewal
	// of the active login when it is already in the account manager.
	if _, managed := s.authorizer.(*Ownership); managed {
		for _, existing := range next.Accounts {
			if s.sameAccount(existing.Credential, credential) {
				return ErrDuplicateLogin
			}
		}
	}
	validated, err := s.validate(ctx, credential)
	if err != nil {
		return err
	}
	id, err := newAccountID()
	if err != nil {
		return err
	}
	next.Accounts = append(next.Accounts, newAccountRecord(id, label, validated))
	next.ActiveAccountID = id
	return s.commit(ctx, next, true)
}

// StartAccountLogin starts a provider login for a new account, or for the
// saved account accountID. The finished login is saved by FinishLogin.
func (s *AccountService) StartAccountLogin(ctx context.Context, label, accountID string) (result LoginSnapshot, resultErr error) {
	if s.config.Login == nil {
		return LoginSnapshot{}, ErrUnsupportedFlow
	}
	defer func() { s.recordAccount(ctx, "harness.account.login", accountID, resultErr) }()
	if err := RequireAccountManagement(ctx, s.authorizer); err != nil {
		return LoginSnapshot{}, err
	}

	label, err := normalizeLoginLabel(label, accountID)
	if err != nil {
		return LoginSnapshot{}, err
	}
	if err := s.config.Login.Reset(ctx); err != nil {
		return LoginSnapshot{}, err
	}
	pending, err := s.beginLogin(label, accountID)
	if err != nil {
		return LoginSnapshot{}, err
	}
	snapshot, err := s.config.Login.Start(ctx)
	if err != nil {
		s.abortLogin(pending)
	}
	return snapshot, err
}

// beginLogin records a pending login for a new account named label, or for
// saved account accountID (keeping its label when label is empty), and prepares
// the login's isolated location. It fails with ErrAccountInUse while a run
// holds the account, ErrAccountLoginInProgress while another login is pending
// (unless ReplacePendingLogin lets it abort that one), ErrAccountNotFound for
// an unknown accountID, or on a label collision.
func (s *AccountService) beginLogin(label, accountID string) (*pendingAccountLogin, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRuns > 0 {
		return nil, ErrAccountInUse
	}
	if s.login != nil {
		if !s.config.ReplacePendingLogin {
			return nil, fmt.Errorf("a %s %w", s.config.Label, ErrAccountLoginInProgress)
		}
		s.login.login.Abort()
		s.login = nil
	}
	if accountID != "" {
		record, ok := s.accounts.Find(accountID)
		if !ok {
			return nil, ErrAccountNotFound
		}
		if label == "" {
			label = record.Label
		}
	}
	if err := ensureUniqueLabel(s.accounts, label, accountID); err != nil {
		return nil, err
	}
	login, err := s.config.Login.Prepare()
	if err != nil {
		return nil, fmt.Errorf("prepare %s login: %w", s.config.Label, err)
	}
	s.login = &pendingAccountLogin{accountID: accountID, label: label, login: login}
	return s.login, nil
}

// abortLogin clears pending and removes its isolated location if it is still
// the pending login; a login that already finished or was replaced is left
// alone.
func (s *AccountService) abortLogin(pending *pendingAccountLogin) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	s.mu.Lock()
	current := s.login == pending
	if current {
		s.login = nil
	}
	s.mu.Unlock()
	if current {
		pending.login.Abort()
	}
}

// LoginEnv returns the provider CLI environment while an account login is
// pending, and false otherwise.
func (s *AccountService) LoginEnv(base []string) ([]string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.login == nil {
		return nil, false
	}
	return s.login.login.Env(base), true
}

// FinishLogin validates and saves what a pending account login wrote. The
// new account becomes active unless a run holds the current one. It reports
// handled=false when no account login is pending, leaving the outcome to the
// provider's plain login.
//
// The provider calls FinishLogin from its login completion, which then
// publishes the finished login state; FinishLogin therefore does not call
// Changed.
func (s *AccountService) FinishLogin(exitErr error, output string) (bool, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	s.mu.Lock()
	pending := s.login
	s.login = nil
	s.mu.Unlock()
	if pending == nil {
		return false, nil
	}

	credential, err := pending.login.Finish(exitErr, output)
	if err != nil {
		return true, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), accountValidationTimeout)
	defer cancel()
	validated, err := s.validate(ctx, credential)
	if err != nil {
		return true, shortError(err)
	}

	s.mu.Lock()
	next := s.accounts.Clone()
	activate := s.activeRuns == 0
	s.mu.Unlock()
	id := pending.accountID
	if id == "" {
		if id, err = newAccountID(); err != nil {
			return true, errors.New("could not create an account identifier")
		}
		next.Accounts = append(next.Accounts, newAccountRecord(id, pending.label, validated))
	} else {
		saved, ok := next.Find(id)
		if !ok {
			return true, ErrAccountNotFound
		}
		if !s.sameAccount(saved.Credential, validated.Credential) {
			return true, fmt.Errorf("%w: this login is not saved %s account %q; add it as a new account instead", ErrAccountIdentityMismatch, s.config.Label, saved.Label)
		}
		next.Replace(newAccountRecord(id, pending.label, validated))
	}
	// Reconnecting the active account keeps its identity, so its new login
	// reaches the host even while a run holds the account.
	apply := activate || id == next.ActiveAccountID
	if activate {
		next.ActiveAccountID = id
	}
	return true, shortError(s.commit(ctx, next, apply))
}

// ActivateAccount validates the saved account accountID and makes it the
// host login.
func (s *AccountService) ActivateAccount(ctx context.Context, accountID string) (resultErr error) {
	defer func() { s.recordAccount(ctx, "harness.account.activate", accountID, resultErr) }()
	if err := RequireAccountManagement(ctx, s.authorizer); err != nil {
		return err
	}

	defer s.changed()
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	s.mu.Lock()
	err := s.hostWritableLocked()
	// Validation can itself renew the target credential. Exclude runs and
	// probes through commit, without waiting while holding mutationMu.
	if err == nil && s.config.ExclusiveRotation {
		if s.credentials.busy(accountID) {
			err = ErrAccountInUse
		} else {
			defer s.credentials.probe(&s.mu, accountID)()
		}
	}
	_, ok := s.accounts.Find(accountID)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if !ok {
		return ErrAccountNotFound
	}
	// The active account's host login may be newer than its saved copy;
	// keep it before activation replaces it.
	if err := s.captureLocked(ctx); err != nil {
		log.Printf("%s accounts: keep the active account's login: %v", s.config.Provider, err)
	}
	s.mu.Lock()
	record, _ := s.accounts.Find(accountID)
	s.mu.Unlock()
	validated, err := s.validate(ctx, record.Credential)
	if err != nil {
		return err
	}
	if !s.sameAccount(record.Credential, validated.Credential) {
		return fmt.Errorf("%w: the saved %s login %q now signs in as another account; reconnect it", ErrAccountIdentityMismatch, s.config.Label, record.Label)
	}

	s.mu.Lock()
	next := s.accounts.Clone()
	s.mu.Unlock()
	next.Replace(newAccountRecord(accountID, record.Label, validated))
	next.ActiveAccountID = accountID
	return s.commit(ctx, next, true)
}

// DeleteAccount removes a saved account other than the active one.
func (s *AccountService) DeleteAccount(ctx context.Context, accountID string) (resultErr error) {
	defer func() { s.recordAccount(ctx, "harness.account.delete", accountID, resultErr) }()
	if err := RequireAccountManagement(ctx, s.authorizer); err != nil {
		return err
	}

	defer s.changed()
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()

	s.mu.Lock()
	active := accountID == s.accounts.ActiveAccountID
	next := s.accounts.Clone()
	s.mu.Unlock()
	if active {
		return ErrActiveAccountDelete
	}
	if !next.Remove(accountID) {
		return ErrAccountNotFound
	}
	return s.commit(ctx, next, false)
}

// BeginRun leases the active account for one provider run so it cannot be
// switched underneath the CLI. The host login is first brought in line with
// the active account: a login left stale by a failed write, a signed-out
// host, or a login for another account is replaced. The run is refused while
// that write keeps failing.
func (s *AccountService) BeginRun() (func(), error) {
	return s.BeginRunFor(context.Background(), "")
}

// BeginRunFor leases accountID for one provider run. Selecting a different
// saved account is atomic with taking the lease, so another run cannot start
// between applying that account to the host and the caller launching its CLI.
// The selected account becomes the provider's active account (the most recent
// run selection) and is published to auth subscribers. Empty accountID keeps
// the current active account.
func (s *AccountService) BeginRunFor(ctx context.Context, accountID string) (func(), error) {
	accountID = strings.TrimSpace(accountID)
	s.mutationMu.Lock()
	release, changed, err := s.beginRunLocked(ctx, accountID)
	s.mutationMu.Unlock()
	if changed {
		s.changed()
	}
	return release, err
}

// beginRunLocked does the work of BeginRunFor; the caller must hold mutationMu.
// It returns the lease release and whether the active account changed. For the
// active account it reconciles the host login and takes the lease. For another
// saved account it refuses while a run holds the current one, keeps the
// outgoing account's refreshed login, validates the target, commits it as
// active and writes it to the host before taking the lease. It refuses while an
// account login that may write the host is pending, and when the caller may not
// use the account.
func (s *AccountService) beginRunLocked(ctx context.Context, accountID string) (func(), bool, error) {
	s.mu.Lock()
	if s.config.LoginMayWriteHost && s.login != nil {
		s.mu.Unlock()
		return nil, false, fmt.Errorf("%s %w", s.config.Label, ErrAccountLoginInProgress)
	}
	activeAccountID := s.accounts.ActiveAccountID
	effectiveID := accountID
	if effectiveID == "" {
		effectiveID = activeAccountID
	}
	if err := RequireAccountUse(ctx, s.authorizer, s.config.Provider, effectiveID); err != nil {
		s.mu.Unlock()
		return nil, false, err
	}
	if accountID == "" || accountID == activeAccountID {
		if err := s.reconcileHostLocked(); err != nil {
			s.mu.Unlock()
			return nil, false, err
		}
		release := s.leaseRunLocked()
		s.mu.Unlock()
		return release, false, nil
	}
	if s.activeRuns > 0 {
		s.mu.Unlock()
		return nil, false, ErrAccountInUse
	}
	record, ok := s.accounts.Find(accountID)
	s.mu.Unlock()
	if !ok {
		return nil, false, ErrAccountNotFound
	}

	// Preserve a refresh made by the outgoing account before replacing the
	// canonical host credential. As with explicit activation, a transient
	// capture failure does not make a valid saved target unusable.
	if err := s.captureLocked(ctx); err != nil {
		log.Printf("%s accounts: keep the active account's login before run: %v", s.config.Provider, err)
	}
	validated, err := s.validate(ctx, record.Credential)
	if err != nil {
		return nil, false, err
	}
	if !s.sameAccount(record.Credential, validated.Credential) {
		return nil, false, fmt.Errorf("%w: the saved %s login %q now signs in as another account; reconnect it", ErrAccountIdentityMismatch, s.config.Label, record.Label)
	}

	s.mu.Lock()
	next := s.accounts.Clone()
	s.mu.Unlock()
	next.Replace(newAccountRecord(accountID, record.Label, validated))
	next.ActiveAccountID = accountID
	if err := s.commit(ctx, next, true); err != nil {
		return nil, false, err
	}

	s.mu.Lock()
	release := s.leaseRunLocked()
	s.mu.Unlock()
	return release, true, nil
}

// leaseRunLocked increments the lease count and returns an idempotent release.
// s.mu must be held by the caller.
func (s *AccountService) leaseRunLocked() func() {
	s.activeRuns++
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.activeRuns--
			s.mu.Unlock()
		})
	}
}

// AcquireRun reserves the requested or active login before taking a snapshot.
// A probe or previous turn may replace its credentials while this run waits.
// The caller must release after capturing any rotation, even on failure.
func (s *AccountService) AcquireRun(ctx context.Context, id string) (RunCredential, func(), error) {
	return s.AcquireRunInHome(ctx, id, "")
}

// AcquireRunInHome allows concurrent runs in distinct isolated homes when
// the provider can issue an access-only login. Callers without a private
// home still wait for exclusive use of a rotating credential.
func (s *AccountService) AcquireRunInHome(ctx context.Context, id, home string) (RunCredential, func(), error) {
	return s.acquireRun(ctx, id, home, false)
}

// AcquireSession reserves a single native writer. Project-scoped adapters
// coordinate credential writes separately from the duration of a turn.
func (s *AccountService) AcquireSession(ctx context.Context, id, session string) (RunCredential, func(), error) {
	return s.acquireRun(ctx, id, session, true)
}

// acquireRun reserves the writer before reading the latest saved credential.
func (s *AccountService) acquireRun(ctx context.Context, id, home string, session bool) (RunCredential, func(), error) {
	id = strings.TrimSpace(id)
	if id == "" {
		s.mu.Lock()
		id = s.accounts.ActiveAccountID
		s.mu.Unlock()
	}
	requestedHome := home
	if id == "" || (s.config.AccessOnly == nil && (!session || s.config.ExclusiveRotation)) {
		home = ""
	}
	release, err := s.credentials.reserve(ctx, &s.mu, id, s.config.ExclusiveRotation || session, home)
	if err != nil {
		return RunCredential{}, nil, err
	}
	if id == "" {
		// A host lease prevents an account switch until the turn ends. If a
		// saved login became active while waiting, resolve it again in isolation.
		end, err := s.BeginRunFor(ctx, "")
		if err != nil {
			release()
			return RunCredential{}, nil, err
		}
		s.mu.Lock()
		active := s.accounts.ActiveAccountID
		s.mu.Unlock()
		if active != "" {
			end()
			release()
			return s.acquireRun(ctx, active, requestedHome, session)
		}
		return RunCredential{}, func() { end(); release() }, nil
	}
	var saved RunCredential
	if s.config.ExclusiveRotation && home != "" {
		saved, _, err = s.currentAccess(ctx, id)
		s.recordAccount(ctx, "harness.credential.acquire", id, err)
	} else {
		saved, _, err = s.CredentialForRun(ctx, id)
	}
	if err != nil {
		release()
		return RunCredential{}, nil, err
	}
	return saved, release, nil
}

// CurrentAccess re-reads a projection under the destination's write lock.
// Callers hold an active reservation for this account.
func (s *AccountService) CurrentAccess(ctx context.Context, id string) (RunCredential, error) {
	if s.config.AccessOnly == nil {
		return RunCredential{}, ErrRenewalRequired
	}
	run, _, err := s.currentAccess(ctx, id)
	return run, err
}

// currentAccess hands out only a projected credential. Waiting is local to
// this account and a cancelled caller leaves a started exchange intact.
func (s *AccountService) currentAccess(ctx context.Context, id string) (RunCredential, <-chan struct{}, error) {
	for {
		if err := ctx.Err(); err != nil {
			return RunCredential{}, nil, err
		}
		if err := s.RequireRunAccess(ctx, id); err != nil {
			return RunCredential{}, nil, err
		}
		s.mu.Lock()
		record, ok := s.accounts.Find(id)
		runs := s.credentials.runs[id]
		if !ok || runs == nil {
			s.mu.Unlock()
			return RunCredential{}, nil, ErrAccountNotFound
		}
		updated := runs.updated
		access, ok := s.config.AccessOnly(record.Credential, time.Now().Add(minAccessLifetime))
		if ok && len(access) > 0 {
			s.mu.Unlock()
			return RunCredential{AccountID: id, AccessOnly: true, Credential: access}, updated, nil
		}
		if s.config.Renew == nil || time.Now().Before(runs.retryAt) {
			s.mu.Unlock()
			return RunCredential{}, updated, ErrRenewalRequired
		}
		work, start := s.credentials.renewal(id, record.Credential)
		s.mu.Unlock()
		if start {
			go s.renewLogin(context.WithoutCancel(ctx), id, work)
		}
		select {
		case <-ctx.Done():
			return RunCredential{}, nil, ctx.Err()
		case <-updated: // The vault changed, possibly through a reconnect.
		case <-work.done:
			if work.err != nil {
				return RunCredential{}, updated, work.err
			}
		}
	}
}

// renewLogin owns one exchange even when all waiting chats disconnect.
// A CLI may already have consumed the previous token. Retain a verified
// replacement across transient save failures and retry saving it first.
func (s *AccountService) renewLogin(parent context.Context, id string, work *loginRenewal) {
	ctx, cancel := context.WithTimeout(parent, accountValidationTimeout)
	defer cancel()
	if len(work.candidate) == 0 {
		candidate, err := s.config.Renew(ctx, bytes.Clone(work.source))
		if err == nil && !bytes.Equal(candidate, work.source) && s.sameAccount(work.source, candidate) {
			work.candidate = bytes.Clone(candidate)
		}
	}
	changed, err := s.saveRenewal(parent, id, work)
	s.mu.Lock()
	m := &s.credentials
	delete(m.renewals, id)
	if err != nil {
		if runs := m.runs[id]; runs != nil {
			runs.retryAt = time.Now().Add(accessCheckInterval)
		}
		if !changed && len(work.candidate) > 0 {
			if m.pending == nil {
				m.pending = make(map[string]json.RawMessage)
			}
			if current, ok := s.accounts.Find(id); ok && bytes.Equal(current.Credential, work.source) {
				m.pending[id] = work.candidate
			}
		}
	}
	work.err = err
	close(work.done)
	m.notify()
	s.mu.Unlock()
	if changed {
		s.changed()
	}
}

// saveRenewal compares with the original login under the mutation lock.
// No second validation call is made here. The private CLI just performed
// the exchange and another validation could consume the new token.
func (s *AccountService) saveRenewal(parent context.Context, id string, work *loginRenewal) (bool, error) {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	s.mu.Lock()
	current, ok := s.accounts.Find(id)
	next := s.accounts.Clone()
	active := next.ActiveAccountID == id
	apply := active && s.hostWritableLocked() == nil
	s.mu.Unlock()
	if !ok {
		return false, ErrAccountNotFound
	}
	if !bytes.Equal(current.Credential, work.source) {
		return false, nil
	}
	if len(work.candidate) == 0 {
		return false, ErrRenewalRequired
	}
	current.Credential = work.candidate
	next.Replace(current)
	ctx, cancel := context.WithTimeout(parent, accountValidationTimeout)
	defer cancel()
	if err := s.commit(ctx, next, apply); err != nil && !errors.Is(err, ErrAccountNotApplied) {
		return false, ErrRenewalRequired
	}
	if active && !apply {
		s.mu.Lock()
		s.hostStale = true
		s.mu.Unlock()
	}
	if access, usable := s.config.AccessOnly(work.candidate, time.Now().Add(minAccessLifetime)); !usable || len(access) == 0 {
		return true, ErrRenewalRequired
	}
	return true, nil
}

// WatchAccess keeps a live home up to date. Check after preparation, on
// each saved change, and as expiry approaches. Stop joins the writer before
// the caller can release or reuse this home.
func (s *AccountService) WatchAccess(ctx context.Context, run RunCredential, deliver func(context.Context, RunCredential, RunCredential) error) (stop func(), err error) {
	if !run.AccessOnly {
		return func() {}, nil
	}
	refresh := func(ctx context.Context) (<-chan struct{}, error) {
		next, updated, err := s.currentAccess(ctx, run.AccountID)
		if err != nil {
			return updated, err
		}
		if !bytes.Equal(next.Credential, run.Credential) {
			if err := deliver(ctx, run, next); err != nil {
				return updated, ErrRenewalRequired
			}
			run = next
		}
		return updated, nil
	}
	updated, err := refresh(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(accessCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-updated:
			case <-ticker.C:
			}
			var err error
			updated, err = refresh(ctx)
			if err != nil && !errors.Is(err, ErrRenewalRequired) {
				return
			}
		}
	}()
	return func() { cancel(); <-done }, nil
}

// BeginIsolatedRun shares an independent login with other isolated runs.
func (s *AccountService) BeginIsolatedRun(accountID string) func() {
	release, _ := s.credentials.reserve(context.Background(), &s.mu, accountID, s.config.ExclusiveRotation, "")
	return release
}

// WithIdleIsolatedAccount skips busy accounts and excludes runs and other
// probes until read has reconciled the login.
func (s *AccountService) WithIdleIsolatedAccount(accountID string, read func()) bool {
	s.mu.Lock()
	if s.credentials.busy(accountID) {
		s.mu.Unlock()
		return false
	}
	release := s.credentials.probe(&s.mu, accountID)
	s.mu.Unlock()
	defer release()
	read()
	return true
}

// WithIdleHostLogin runs read against the host login while no account change
// can rewrite it: activations, imports, and finished logins wait until read
// returns. It returns false without running read while a legacy run, or an
// account login that may write the host, is using the host login.
func (s *AccountService) WithIdleHostLogin(expectedActiveAccountID string, read func()) bool {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	s.mu.Lock()
	busy := s.activeRuns > 0 || (s.config.LoginMayWriteHost && s.login != nil) ||
		s.accounts.ActiveAccountID != expectedActiveAccountID ||
		s.credentials.busy(expectedActiveAccountID)
	if busy {
		s.mu.Unlock()
		return false
	}
	defer s.credentials.probe(&s.mu, expectedActiveAccountID)()
	s.mu.Unlock()
	read()
	return true
}

// CaptureAfterRun keeps a login the provider CLI refreshed during a run.
// Call it after a successful run has synchronized credentials back from its
// project container.
func (s *AccountService) CaptureAfterRun(ctx context.Context) error {
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	return s.captureLocked(ctx)
}

// captureLocked saves the host login into the active account when it
// changed. A run may just have copied that login back from an untrusted
// project container, so it is saved only after the provider validates it
// and only while it still signs in as the active account. A login for any
// other account is replaced with the saved one, so it neither enters the
// vault nor reaches other containers. A login that fails validation is left
// on the host but not saved, because the failure may be transient and the
// saved copy may hold a refresh token the CLI has since rotated.
func (s *AccountService) captureLocked(ctx context.Context) error {
	if s.config.Import != nil {
		return nil
	}
	s.mu.Lock()
	active, ok := s.accounts.Find(s.accounts.ActiveAccountID)
	stale := s.hostStale
	s.mu.Unlock()
	if !ok {
		return nil
	}
	if stale {
		// The host has not received the committed login yet, so what it
		// holds is older, not refreshed.
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.applyLocked()
	}
	current, err := s.config.Credentials.ReadHost()
	if err != nil {
		return fmt.Errorf("read %s credential: %w", s.config.Label, err)
	}
	if bytes.Equal(current, active.Credential) {
		return nil
	}
	if !s.sameAccount(active.Credential, current) {
		return s.restoreActive(active)
	}
	validated, err := s.validate(ctx, current)
	if err != nil {
		return fmt.Errorf("validate refreshed %s login: %w", s.config.Label, err)
	}
	if !s.sameAccount(active.Credential, validated.Credential) {
		return s.restoreActive(active)
	}

	s.mu.Lock()
	next := s.accounts.Clone()
	s.mu.Unlock()
	next.Replace(newAccountRecord(active.ID, active.Label, validated))
	return s.commit(ctx, next, !bytes.Equal(validated.Credential, current))
}

// restoreActive replaces a host login that does not belong to the active
// account with the active account's saved login.
func (s *AccountService) restoreActive(active AccountRecord) error {
	mismatch := fmt.Errorf("%w: the host %s login is not saved account %q, which was restored", ErrAccountIdentityMismatch, s.config.Label, active.Label)
	s.mu.Lock()
	defer s.mu.Unlock()
	return errors.Join(mismatch, s.applyLocked())
}

// reconcileHost makes the host login match the committed active account
// when the service opens.
func (s *AccountService) reconcileHost() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reconcileHostLocked()
}

// reconcileHostLocked keeps a host login for the active account, because
// the CLI may have refreshed it after the saved copy was taken; the next
// capture validates and saves it. A stale, missing, or foreign host login is
// replaced with the active account's saved login.
func (s *AccountService) reconcileHostLocked() error {
	if s.config.Import != nil {
		return nil
	}
	active, ok := s.accounts.Find(s.accounts.ActiveAccountID)
	if !ok {
		return nil
	}
	if !s.hostStale {
		if current, err := s.config.Credentials.ReadHost(); err == nil && s.sameAccount(active.Credential, current) {
			return nil
		}
	}
	return s.applyLocked()
}

// hostWritableLocked refuses an account change that writes the host while a
// run holds the account or while a login may write the host itself.
func (s *AccountService) hostWritableLocked() error {
	if s.activeRuns > 0 {
		return ErrAccountInUse
	}
	if s.config.LoginMayWriteHost && s.login != nil {
		return fmt.Errorf("a %s %w", s.config.Label, ErrAccountLoginInProgress)
	}
	return nil
}

// commit saves next as the account set and, with apply, writes its active
// account to the host.
func (s *AccountService) commit(ctx context.Context, next AccountSet, apply bool) error {
	if err := s.store.SaveHarnessAccounts(ctx, s.config.Provider, next); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.credentials.committed(s.accounts, next)
	s.accounts = next
	if s.config.Import != nil {
		s.imports.broadcast(s.importStatusLocked())
		return nil
	}
	if !apply {
		return nil
	}
	return s.applyLocked()
}

// applyLocked writes the committed active account to the host and records
// whether the host is stale.
func (s *AccountService) applyLocked() error {
	active, ok := s.accounts.Find(s.accounts.ActiveAccountID)
	if !ok {
		s.hostStale = false
		return nil
	}
	if err := s.config.Credentials.WriteHost(active.Credential); err != nil {
		s.hostStale = true
		return fmt.Errorf("%s account %q is selected but %w: %v; Remote retries before the next run", s.config.Label, active.Label, ErrAccountNotApplied, err)
	}
	s.hostStale = false
	return nil
}

// validate runs provider validation and requires the validated login to
// identify its account, which later captures and activations compare against.
func (s *AccountService) validate(ctx context.Context, credential json.RawMessage) (ValidatedAccount, error) {
	validated, err := s.config.Credentials.Validate(ctx, credential)
	if err != nil {
		return ValidatedAccount{}, err
	}
	if !s.config.Credentials.Identity(validated.Credential).Known() {
		return ValidatedAccount{}, fmt.Errorf("could not tell which %s account this login belongs to", s.config.Label)
	}
	return validated, nil
}

// sameAccount reports whether candidate signs in as the same provider account
// as saved, comparing the identities the provider reads from each credential.
func (s *AccountService) sameAccount(saved, candidate json.RawMessage) bool {
	return s.config.Credentials.Identity(saved).Same(s.config.Credentials.Identity(candidate))
}

// changed calls the configured Changed hook, if any, to report that the account
// list may have changed. Callers invoke it without holding an account lock.
func (s *AccountService) changed() {
	if s.config.Changed != nil {
		s.config.Changed()
	}
}

// newAccountRecord builds the saved record for a validated login, stamped as
// validated now and holding its own copy of the credential.
func newAccountRecord(id, label string, validated ValidatedAccount) AccountRecord {
	return AccountRecord{
		ID: id, Label: label, Email: validated.Email, PlanType: validated.PlanType,
		ValidatedAt: time.Now().UTC(),
		Credential:  append(json.RawMessage(nil), validated.Credential...),
	}
}

// shortError bounds provider error text copied into login state.
func shortError(err error) error {
	if err == nil || len(err.Error()) <= accountErrorLimit {
		return err
	}
	return errors.New(err.Error()[:accountErrorLimit] + "...")
}

// WithAudit attaches the existing trail before any account service is opened.
func (v *AccountVault) WithAudit(recorder audit.Recorder) *AccountVault {
	if v != nil {
		v.audit = recorder
	}
	return v
}

// recordAccount writes an audit entry for account action on account id, marked
// failed when err is set. It records nothing without an audit recorder or when
// ctx carries no caller, and never copies err's text into the trail.
func (s *AccountService) recordAccount(ctx context.Context, action, id string, err error) {
	if s.audit == nil {
		return
	}
	if caller, ok := audit.CallerFrom(ctx); !ok || caller.Actor.Empty() {
		return
	}
	entry := audit.Success(action, audit.Target{Type: audit.TargetAgent, ID: string(s.config.Provider)}, audit.Meta{"provider": string(s.config.Provider), "accountId": id})
	entry.OK = err == nil
	if err != nil {
		entry.Error = "account operation failed"
	}
	s.audit.Record(ctx, entry)
}
