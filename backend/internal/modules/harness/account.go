package harness

import (
	"encoding/json"
	"strings"
	"time"
)

// AccountOwners stores explicit assignments alongside the provider logins.
// A saved account without an entry is unassigned.
type AccountOwners struct {
	Revision uint64                  `json:"revision"`
	Entries  map[string]AccountOwner `json:"entries"`
}

// AccountOwner binds a saved account to one registration of an email.
// Scope changes with each grant, including reassignment to a former owner.
type AccountOwner struct {
	Email   string `json:"email,omitempty"`
	AddedAt int64  `json:"addedAt,omitempty"`
	Scope   string `json:"scope,omitempty"`
}

// AccountSet is one provider's persisted saved accounts and which of them is
// active. It holds credentials and is never sent to clients; Snapshot gives the
// redacted view.
type AccountSet struct {
	ActiveAccountID string          `json:"activeAccountId,omitempty"`
	Accounts        []AccountRecord `json:"accounts"`
}

// AccountRecord is the private persistence model for one provider credential.
// Credential must never be serialized through an HTTP response.
type AccountRecord struct {
	ID          string          `json:"id"`
	Label       string          `json:"label"`
	Email       string          `json:"email,omitempty"`
	PlanType    string          `json:"planType,omitempty"`
	ValidatedAt time.Time       `json:"validatedAt"`
	Credential  json.RawMessage `json:"credential"`
}

// Account is the redacted account metadata exposed to clients.
type Account struct {
	ModelProvider string     `json:"modelProvider,omitempty"`
	ID            string     `json:"id"`
	Label         string     `json:"label"`
	Email         string     `json:"email,omitempty"`
	PlanType      string     `json:"planType,omitempty"`
	ValidatedAt   *time.Time `json:"validatedAt,omitempty"`
	Active        bool       `json:"active"`
}

// AccountsSnapshot is the redacted, client-facing view of a provider's saved
// accounts and which one is active. For callers who may not manage accounts,
// access filtering keeps only the accounts they may use and sets DefaultAllowed
// to whether they may use the default login.
type AccountsSnapshot struct {
	DefaultAllowed *bool `json:"defaultAllowed,omitempty"`
	// DefaultOnly distinguishes access metadata from saved-account support.
	DefaultOnly     bool      `json:"defaultOnly,omitempty"`
	ActiveAccountID string    `json:"activeAccountId,omitempty"`
	Items           []Account `json:"items"`
}

// Clone returns a deep copy so callers can stage a mutation without sharing
// credential bytes with the committed set.
func (s AccountSet) Clone() AccountSet {
	clone := AccountSet{ActiveAccountID: s.ActiveAccountID}
	clone.Accounts = make([]AccountRecord, len(s.Accounts))
	copy(clone.Accounts, s.Accounts)
	for index := range clone.Accounts {
		clone.Accounts[index].Credential = append(json.RawMessage(nil), s.Accounts[index].Credential...)
	}
	return clone
}

// Find returns the saved account with id.
func (s AccountSet) Find(id string) (AccountRecord, bool) {
	for _, record := range s.Accounts {
		if record.ID == id {
			return record, true
		}
	}
	return AccountRecord{}, false
}

// Replace swaps in record for the saved account with the same ID, and
// reports whether there was one.
func (s *AccountSet) Replace(record AccountRecord) bool {
	for index := range s.Accounts {
		if s.Accounts[index].ID == record.ID {
			s.Accounts[index] = record
			return true
		}
	}
	return false
}

// Remove drops the saved account with id, and reports whether there was one.
func (s *AccountSet) Remove(id string) bool {
	for index, record := range s.Accounts {
		if record.ID == id {
			s.Accounts = append(s.Accounts[:index], s.Accounts[index+1:]...)
			return true
		}
	}
	return false
}

// Snapshot redacts credentials into the client-facing account list.
func (s AccountSet) Snapshot() AccountsSnapshot {
	snapshot := AccountsSnapshot{
		ActiveAccountID: s.ActiveAccountID,
		Items:           make([]Account, 0, len(s.Accounts)),
	}
	for _, record := range s.Accounts {
		var validatedAt *time.Time
		if !record.ValidatedAt.IsZero() {
			value := record.ValidatedAt
			validatedAt = &value
		}
		snapshot.Items = append(snapshot.Items, Account{
			ID: record.ID, Label: record.Label, Email: record.Email,
			PlanType: record.PlanType, ValidatedAt: validatedAt,
			Active: record.ID == s.ActiveAccountID,
		})
	}
	return snapshot
}

// LabelTaken reports whether an account other than exceptID is named label,
// ignoring case.
func (s AccountSet) LabelTaken(label, exceptID string) bool {
	for _, record := range s.Accounts {
		if record.ID != exceptID && strings.EqualFold(record.Label, label) {
			return true
		}
	}
	return false
}
