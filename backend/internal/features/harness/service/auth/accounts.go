package auth

import (
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// AccountRecord is the private persistence model for one provider credential,
// harness.AccountRecord. It lives in the feature root because storage writes
// it.
type AccountRecord = harness.AccountRecord

// AccountSet is one provider's persisted saved accounts and which of them is
// active, harness.AccountSet. It lives in the feature root because storage
// writes it.
type AccountSet = harness.AccountSet

// AccountStore persists opaque provider credentials. Saved-account services
// write through it; provider integrations interpret and validate Credential
// through their provider-specific adapters.
type AccountStore interface {
	HarnessAccounts(context.Context, service.ProviderID) (AccountSet, error)
	SaveHarnessAccounts(context.Context, service.ProviderID, AccountSet) error
}

// ValidatedAccount is what a provider learned while validating a credential.
// Credential is the validated copy, which the provider CLI may have refreshed.
type ValidatedAccount struct {
	Email      string
	PlanType   string
	Credential json.RawMessage
}

// AccountIdentity holds the stable identifiers a credential records for its
// provider account, under provider-defined keys such as "account" or
// "email". Unknown identifiers are absent.
type AccountIdentity map[string]string

// Account is the redacted account metadata exposed to clients,
// harness.Account.
type Account = harness.Account

// AccountsSnapshot is the redacted, client-facing view of a provider's saved
// accounts and which one is active, harness.AccountsSnapshot.
type AccountsSnapshot = harness.AccountsSnapshot

// AccountController is the optional multi-account capability attached to a
// provider auth binding. AccountService implements it; transport can expose
// it without knowing credential formats or provider login policy.
type AccountController interface {
	AccountsSnapshot() AccountsSnapshot
	ImportCurrent(context.Context, string) error
	StartAccountLogin(context.Context, string, string) (LoginSnapshot, error)
	ActivateAccount(context.Context, string) error
	DeleteAccount(context.Context, string) error
}

// Known reports whether the identity records any identifier.
func (a AccountIdentity) Known() bool {
	for _, value := range a {
		if value != "" {
			return true
		}
	}
	return false
}

// Same reports whether two identities name one account: they share at least
// one identifier and agree on every identifier both record. An identity with
// no identifiers matches nothing.
func (a AccountIdentity) Same(b AccountIdentity) bool {
	shared := false
	for key, value := range a {
		other := b[key]
		if value == "" || other == "" {
			continue
		}
		if value != other {
			return false
		}
		shared = true
	}
	return shared
}

// ensureUniqueLabel rejects a case-insensitive label collision with any
// account in accounts other than exceptID.
func ensureUniqueLabel(accounts AccountSet, label, exceptID string) error {
	if accounts.LabelTaken(label, exceptID) {
		return fmt.Errorf("%w: an account named %q already exists", ErrAccountLabelConflict, label)
	}
	return nil
}

// normalizeAccountLabel trims a user-supplied label and enforces its bounds.
func normalizeAccountLabel(label string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return "", ErrAccountLabelRequired
	}
	if len([]rune(label)) > 64 {
		return "", fmt.Errorf("%w: account label must be 64 characters or fewer", ErrAccountLabelInvalid)
	}
	return label, nil
}

// normalizeLoginLabel normalizes the label of an account login. Reconnecting
// a saved account (accountID set) may leave the label blank to keep the saved
// one, which the caller then fills in.
func normalizeLoginLabel(label, accountID string) (string, error) {
	if accountID != "" && strings.TrimSpace(label) == "" {
		return "", nil
	}
	return normalizeAccountLabel(label)
}

// newAccountID returns a random opaque account identifier.
func newAccountID() (string, error) {
	value := make([]byte, 16)
	if _, err := crand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}
