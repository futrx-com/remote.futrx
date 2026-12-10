package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// APIKeyStore persists provider API keys without exposing them through auth
// snapshots or capability responses. An empty key means the provider has not
// been configured.
type APIKeyStore interface {
	HarnessAPIKey(context.Context, service.ProviderID) (string, error)
	SaveHarnessAPIKey(context.Context, service.ProviderID, string) error
	DeleteHarnessAPIKey(context.Context, service.ProviderID) error
}

// APIKeyValidator verifies a credential with its provider before the service
// persists it or publishes an authenticated status.
type APIKeyValidator interface {
	ValidateAPIKey(context.Context, string) error
}

// APIKeyFormatValidator lets a provider reject a previously stored credential
// locally when its supported credential class changes. It must not perform
// network I/O; remote validation remains part of ValidateAPIKey on mutation.
type APIKeyFormatValidator interface {
	ValidateAPIKeyFormat(string) error
}

// APIKeyValidatorFunc adapts a plain function to the APIKeyValidator interface.
type APIKeyValidatorFunc func(context.Context, string) error

// APIKeyStatus is the only public state for a managed API key. The credential
// itself is write-only at the transport boundary.
type APIKeyStatus struct {
	Authenticated bool `json:"authenticated"`
}

// APIKeyService owns one provider's stored API-key accounts and broadcasts
// configured/unconfigured transitions to auth subscribers.
type APIKeyService struct {
	id            service.ProviderID
	store         APIKeyStore
	validator     APIKeyValidator
	accountsStore AccountStore
	accountLabel  string
	authorizer    AccountAuthorizer

	mutationMu sync.Mutex
	mu         sync.RWMutex
	key        string
	accounts   AccountSet
	subs       map[chan APIKeyStatus]struct{}
}

// RunAPIKey is a private runtime credential paired with its resolved account.
// It is never returned by an auth transport.
type RunAPIKey struct {
	AccountID string
	Key       string
}

// ValidateAPIKey calls f with ctx and key and returns its error.
func (f APIKeyValidatorFunc) ValidateAPIKey(ctx context.Context, key string) error {
	return f(ctx, key)
}

// EnableAccounts promotes this service from one replaceable key to named API
// key accounts backed by the shared private account store. A legacy
// key is migrated as the active "Default" account on first use.
func (s *APIKeyService) EnableAccounts(ctx context.Context, vault *AccountVault, providerLabel string) error {
	if s == nil || vault == nil || vault.store == nil {
		return nil
	}
	providerLabel = strings.TrimSpace(providerLabel)
	if providerLabel == "" {
		return errors.New("API key accounts need a provider label")
	}
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	accounts, err := vault.store.HarnessAccounts(ctx, s.id)
	if err != nil {
		return err
	}

	s.mu.Lock()
	legacyKey := s.key
	s.mu.Unlock()
	if len(accounts.Accounts) == 0 && legacyKey != "" {
		credential, marshalErr := json.Marshal(legacyKey)
		if marshalErr != nil {
			return marshalErr
		}
		id, idErr := newAccountID()
		if idErr != nil {
			return idErr
		}
		accounts = AccountSet{
			ActiveAccountID: id,
			Accounts: []AccountRecord{{
				ID: id, Label: "Default", ValidatedAt: time.Now().UTC(), Credential: credential,
			}},
		}
		if err := vault.store.SaveHarnessAccounts(ctx, s.id, accounts); err != nil {
			return err
		}
	}
	// Once a usable account-set copy exists, the legacy singleton is only a
	// duplicate secret. Retry its removal on every startup in case an earlier
	// migration committed the account set but could not clean up the old file.
	if legacyKey != "" && s.store != nil {
		if _, ok := apiKeyFromAccounts(accounts, ""); ok {
			if err := s.store.DeleteHarnessAPIKey(ctx, s.id); err != nil {
				log.Printf("%s API key accounts: remove migrated legacy key: %v", s.id, err)
			}
		}
	}
	s.mu.Lock()
	s.accountsStore = vault.store
	s.accountLabel = providerLabel
	s.accounts = accounts
	s.key = ""
	s.mu.Unlock()
	return nil
}

// AccountsEnabled reports whether EnableAccounts has switched the service to
// named API key accounts. A nil service reports false.
func (s *APIKeyService) AccountsEnabled() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.accountsStore != nil
}

// NewAPIKeyService creates provider id's API key service and loads its stored
// key. A stored key the validator's APIKeyFormatValidator rejects is ignored,
// as if none were stored. A nil store leaves the service without a key, and its
// mutations then fail with ErrAPIKeyStoreUnavailable. It returns an error only
// when reading the store fails.
func NewAPIKeyService(
	ctx context.Context,
	id service.ProviderID,
	store APIKeyStore,
	validator APIKeyValidator,
	authorizer AccountAuthorizer,
) (*APIKeyService, error) {
	svc := &APIKeyService{
		id: id, store: store, validator: validator, authorizer: authorizer,
		subs: make(map[chan APIKeyStatus]struct{}),
	}
	if store == nil {
		return svc, nil
	}
	key, err := store.HarnessAPIKey(ctx, id)
	if err != nil {
		return nil, err
	}
	svc.key = strings.TrimSpace(key)
	if formatValidator, ok := validator.(APIKeyFormatValidator); ok {
		if err := formatValidator.ValidateAPIKeyFormat(svc.key); err != nil {
			svc.key = ""
		}
	}
	return svc, nil
}

// Authenticated reports whether a usable key is configured: the active
// account's key once accounts are enabled, otherwise the single stored key. A
// nil service reports false.
func (s *APIKeyService) Authenticated() bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.accountsStore != nil {
		_, ok := apiKeyFromAccounts(s.accounts, "")
		return ok
	}
	return s.key != ""
}

// APIKey returns the key runs use by default (the active account's key once
// accounts are enabled) and false when none is configured. It does not check
// account-use permission; APIKeyForRun does.
func (s *APIKeyService) APIKey() (string, bool) {
	if s == nil {
		return "", false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.accountsStore != nil {
		return apiKeyFromAccounts(s.accounts, "")
	}
	return s.key, s.key != ""
}

// APIKeyFor resolves accountID to an API key without changing global state.
// Empty accountID uses the most recently activated account.
func (s *APIKeyService) APIKeyFor(accountID string) (string, bool) {
	if s == nil {
		return "", false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.accountsStore == nil {
		return s.key, s.key != "" && strings.TrimSpace(accountID) == ""
	}
	return apiKeyFromAccounts(s.accounts, strings.TrimSpace(accountID))
}

// APIKeyForRun authorizes the actual selected account while holding the same
// lock used to acquire its key. A changed default cannot substitute a different
// account between permission evaluation and credential acquisition.
func (s *APIKeyService) APIKeyForRun(ctx context.Context, accountID string) (RunAPIKey, bool, error) {
	if s == nil {
		return RunAPIKey{}, false, ErrAPIKeyStoreUnavailable
	}
	accountID = strings.TrimSpace(accountID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.accountsStore != nil && accountID == "" {
		accountID = s.accounts.ActiveAccountID
	}
	if err := RequireAccountUse(ctx, s.authorizer, s.id, accountID); err != nil {
		return RunAPIKey{}, false, err
	}
	if s.accountsStore == nil {
		if accountID != "" {
			return RunAPIKey{}, false, ErrAccountNotFound
		}
		return RunAPIKey{Key: s.key}, s.key != "", nil
	}
	key, ok := apiKeyFromAccounts(s.accounts, accountID)
	return RunAPIKey{AccountID: accountID, Key: key}, ok, nil
}

// RequireRunAccess rechecks the exact account paired with an acquired key.
// It deliberately does not resolve an empty ID again: that credential belongs
// to the default scope even if a saved account became active during setup.
func (s *APIKeyService) RequireRunAccess(ctx context.Context, accountID string) error {
	if s == nil {
		return ErrAPIKeyStoreUnavailable
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := RequireAccountUse(ctx, s.authorizer, s.id, accountID); err != nil {
		return err
	}
	if s.accountsStore == nil {
		if accountID == "" && s.key != "" {
			return nil
		}
	} else if accountID != "" {
		if _, ok := apiKeyFromAccounts(s.accounts, accountID); ok {
			return nil
		}
	}
	return ErrAccountNotFound
}

// apiKeyFromAccounts decodes the API key saved for accountID, or for the active
// account when accountID is empty. It returns false when the account is missing
// or its credential is not a non-empty JSON string.
func apiKeyFromAccounts(accounts AccountSet, accountID string) (string, bool) {
	if accountID == "" {
		accountID = accounts.ActiveAccountID
	}
	record, ok := accounts.Find(accountID)
	if !ok {
		return "", false
	}
	var key string
	if err := json.Unmarshal(record.Credential, &key); err != nil {
		return "", false
	}
	key = strings.TrimSpace(key)
	return key, key != ""
}

// Status returns the public status, which reveals only whether a key is
// configured.
func (s *APIKeyService) Status() APIKeyStatus {
	return APIKeyStatus{Authenticated: s.Authenticated()}
}

// Subscribe registers a status channel and immediately delivers the current
// status. A subscriber whose buffer is full when a change is broadcast is
// dropped and its channel closed. The returned function unsubscribes and closes
// the channel.
func (s *APIKeyService) Subscribe() (<-chan APIKeyStatus, func()) {
	ch := make(chan APIKeyStatus, subscriptionBuffer)
	s.mu.Lock()
	if s.subs == nil {
		s.subs = make(map[chan APIKeyStatus]struct{})
	}
	s.subs[ch] = struct{}{}
	authenticated := s.key != ""
	if s.accountsStore != nil {
		_, authenticated = apiKeyFromAccounts(s.accounts, "")
	}
	status := APIKeyStatus{Authenticated: authenticated}
	s.mu.Unlock()
	ch <- status

	cancel := func() {
		s.mu.Lock()
		if _, ok := s.subs[ch]; ok {
			delete(s.subs, ch)
			close(ch)
		}
		s.mu.Unlock()
	}
	return ch, cancel
}

// Set validates key with the provider, saves it in place of the previous key,
// and broadcasts the new status. With accounts enabled it instead replaces the
// active account's key, or creates an account under the provider label when
// none is active. It requires account-management permission.
func (s *APIKeyService) Set(ctx context.Context, key string) error {
	if s != nil && s.AccountsEnabled() {
		s.mu.RLock()
		active := s.accounts.ActiveAccountID
		label := ""
		if active == "" {
			label = s.accountLabel
		}
		s.mu.RUnlock()
		return s.SetAccount(ctx, label, active, key)
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return ErrAPIKeyRequired
	}
	if s == nil || s.store == nil {
		return ErrAPIKeyStoreUnavailable
	}
	if err := RequireAccountManagement(ctx, s.authorizer); err != nil {
		return err
	}
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	if s.validator != nil {
		if err := s.validator.ValidateAPIKey(ctx, key); err != nil {
			return err
		}
	}
	if err := s.store.SaveHarnessAPIKey(ctx, s.id, key); err != nil {
		return err
	}
	s.mu.Lock()
	s.key = key
	s.broadcastLocked()
	s.mu.Unlock()
	return nil
}

// SetAccount validates and saves a named API key account. accountID replaces
// an existing account; an empty ID creates and activates a new one.
func (s *APIKeyService) SetAccount(ctx context.Context, label, accountID, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return ErrAPIKeyRequired
	}
	if s == nil || !s.AccountsEnabled() {
		return ErrAPIKeyStoreUnavailable
	}
	if err := RequireAccountManagement(ctx, s.authorizer); err != nil {
		return err
	}
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	if s.validator != nil {
		if err := s.validator.ValidateAPIKey(ctx, key); err != nil {
			return err
		}
	}
	credential, err := json.Marshal(key)
	if err != nil {
		return err
	}

	s.mu.RLock()
	next := s.accounts.Clone()
	store := s.accountsStore
	s.mu.RUnlock()
	if accountID == "" {
		label, err = normalizeAccountLabel(label)
		if err != nil {
			return err
		}
		if err := next.ensureUniqueLabel(label, ""); err != nil {
			return err
		}
		accountID, err = newAccountID()
		if err != nil {
			return err
		}
		next.Accounts = append(next.Accounts, AccountRecord{ID: accountID, Label: label, Credential: credential, ValidatedAt: time.Now().UTC()})
	} else {
		record, ok := next.Find(accountID)
		if !ok {
			return ErrAccountNotFound
		}
		if strings.TrimSpace(label) == "" {
			label = record.Label
		} else if label, err = normalizeAccountLabel(label); err != nil {
			return err
		}
		if err := next.ensureUniqueLabel(label, accountID); err != nil {
			return err
		}
		next.replace(AccountRecord{ID: accountID, Label: label, Credential: credential, ValidatedAt: time.Now().UTC()})
	}
	next.ActiveAccountID = accountID
	if err := store.SaveHarnessAccounts(ctx, s.id, next); err != nil {
		return err
	}
	s.mu.Lock()
	s.accounts = next
	s.broadcastLocked()
	s.mu.Unlock()
	return nil
}

// Delete removes the stored key, or every saved API key account once accounts
// are enabled, and broadcasts the signed-out status. It requires
// account-management permission.
func (s *APIKeyService) Delete(ctx context.Context) error {
	if s == nil || s.store == nil {
		return ErrAPIKeyStoreUnavailable
	}
	if err := RequireAccountManagement(ctx, s.authorizer); err != nil {
		return err
	}
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	if s.AccountsEnabled() {
		s.mu.RLock()
		store := s.accountsStore
		s.mu.RUnlock()
		if err := store.SaveHarnessAccounts(ctx, s.id, AccountSet{}); err != nil {
			return err
		}
		s.mu.Lock()
		s.accounts = AccountSet{}
		s.broadcastLocked()
		s.mu.Unlock()
		return nil
	}
	if err := s.store.DeleteHarnessAPIKey(ctx, s.id); err != nil {
		return err
	}
	s.mu.Lock()
	s.key = ""
	s.broadcastLocked()
	s.mu.Unlock()
	return nil
}

// broadcastLocked sends the current status to every subscriber, dropping and
// closing any whose buffer is full. The caller must hold s.mu for writing.
func (s *APIKeyService) broadcastLocked() {
	authenticated := s.key != ""
	if s.accountsStore != nil {
		_, authenticated = apiKeyFromAccounts(s.accounts, "")
	}
	status := APIKeyStatus{Authenticated: authenticated}
	for ch := range s.subs {
		select {
		case ch <- status:
		default:
			delete(s.subs, ch)
			close(ch)
		}
	}
}

// AccountsSnapshot returns the saved API key accounts with keys redacted. It is
// empty until accounts are enabled.
func (s *APIKeyService) AccountsSnapshot() AccountsSnapshot {
	if s == nil {
		return AccountsSnapshot{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.accounts.Snapshot()
}

// ImportCurrent always returns ErrUnsupportedFlow: an API key has no host login
// to import.
func (s *APIKeyService) ImportCurrent(context.Context, string) error {
	return ErrUnsupportedFlow
}

// StartAccountLogin always returns ErrUnsupportedFlow: API key accounts are
// added with SetAccount, not a provider login.
func (s *APIKeyService) StartAccountLogin(context.Context, string, string) (LoginSnapshot, error) {
	return LoginSnapshot{}, ErrUnsupportedFlow
}

// ActivateAccount makes saved account accountID the active one, without
// revalidating its key, and broadcasts the new status. It requires
// account-management permission, and returns ErrUnsupportedFlow when accounts
// are not enabled and ErrAccountNotFound for an unknown ID.
func (s *APIKeyService) ActivateAccount(ctx context.Context, accountID string) error {
	if s == nil || !s.AccountsEnabled() {
		return ErrUnsupportedFlow
	}
	if err := RequireAccountManagement(ctx, s.authorizer); err != nil {
		return err
	}
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	s.mu.RLock()
	next := s.accounts.Clone()
	store := s.accountsStore
	s.mu.RUnlock()
	if _, ok := next.Find(accountID); !ok {
		return ErrAccountNotFound
	}
	next.ActiveAccountID = accountID
	if err := store.SaveHarnessAccounts(ctx, s.id, next); err != nil {
		return err
	}
	s.mu.Lock()
	s.accounts = next
	s.broadcastLocked()
	s.mu.Unlock()
	return nil
}

// DeleteAccount removes saved account accountID and broadcasts the new status.
// It refuses the active account with ErrActiveAccountDelete, requires
// account-management permission, and returns ErrUnsupportedFlow when accounts
// are not enabled.
func (s *APIKeyService) DeleteAccount(ctx context.Context, accountID string) error {
	if s == nil || !s.AccountsEnabled() {
		return ErrUnsupportedFlow
	}
	if err := RequireAccountManagement(ctx, s.authorizer); err != nil {
		return err
	}
	s.mutationMu.Lock()
	defer s.mutationMu.Unlock()
	s.mu.RLock()
	next := s.accounts.Clone()
	store := s.accountsStore
	s.mu.RUnlock()
	if accountID == next.ActiveAccountID {
		return ErrActiveAccountDelete
	}
	if !next.remove(accountID) {
		return ErrAccountNotFound
	}
	if err := store.SaveHarnessAccounts(ctx, s.id, next); err != nil {
		return fmt.Errorf("save %s API key accounts: %w", s.id, err)
	}
	s.mu.Lock()
	s.accounts = next
	s.broadcastLocked()
	s.mu.Unlock()
	return nil
}

var _ AccountController = (*APIKeyService)(nil)
