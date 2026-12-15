package auth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/storage"
)

// Ownership serializes assignment and account changes across providers.
// Provider locks may call into this service. It never calls a provider
// while holding its lock. A credential rotation leaves assignments intact.
type Ownership struct {
	*storage.Store
	policy    AccountAuthorizer
	directory OwnerDirectory
	audit     coreaudit.Recorder
	mu        sync.RWMutex
	owners    harness.AccountOwners
	providers map[service.ProviderID]func(json.RawMessage) AccountIdentity
	options   map[string]AccountOption
	active    map[string]map[*accountUse]struct{}
}

// OwnerDirectory resolves the registered user behind an email.
type OwnerDirectory interface {
	Registration(context.Context, string) (int64, bool, error)
}

// AccountOption is one saved login in the administrator's assignment list.
// It never carries credentials or provider identity claims.
type AccountOption struct {
	Provider  service.ProviderID `json:"provider"`
	AccountID string             `json:"accountId"`
	Label     string             `json:"label"`
	Owner     string             `json:"owner,omitempty"`
	Duplicate bool               `json:"duplicate,omitempty"`
}

// AccountAssignments is a revisioned view for optimistic admin edits.
type AccountAssignments struct {
	Revision uint64          `json:"revision"`
	Accounts []AccountOption `json:"accounts"`
}

// accountUse lives until the runner has stopped the CLI and released its home.
type accountUse struct {
	cancel context.CancelFunc
}

// OpenOwnership loads the assignment index. Accounts are indexed as their
// providers open, before requests can reach the server.
func OpenOwnership(dir string, policy AccountAuthorizer, users OwnerDirectory, audit coreaudit.Recorder) (*Ownership, error) {
	store := storage.New(dir)
	owners, err := store.Owners()
	if err != nil {
		return nil, err
	}
	if owners.Entries == nil {
		owners.Entries = make(map[string]harness.AccountOwner)
	}
	return &Ownership{
		Store: store, policy: policy, directory: users, audit: coreaudit.RecorderOrNop(audit),
		owners:    owners,
		providers: make(map[service.ProviderID]func(json.RawMessage) AccountIdentity),
		options:   make(map[string]AccountOption),
		active:    make(map[string]map[*accountUse]struct{}),
	}, nil
}

// register builds the in-memory list of saved accounts without changing
// the account file. Only an explicit assignment grants access.
func (o *Ownership) register(ctx context.Context, p service.ProviderID, identity func(json.RawMessage) AccountIdentity) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	set, err := o.HarnessAccounts(ctx, p)
	if err != nil {
		return err
	}
	o.providers[p] = identity
	return o.index(ctx, p, set, true)
}

// keyIdentity identifies a duplicate API key without storing it in a public record.
func keyIdentity(raw json.RawMessage) AccountIdentity {
	var key string
	if json.Unmarshal(raw, &key) != nil || key == "" {
		return nil
	}
	return AccountIdentity{"key": fmt.Sprintf("%x", sha256.Sum256([]byte(key)))}
}

// SaveHarnessAccounts commits a provider edit and its owner changes atomically.
func (o *Ownership) SaveHarnessAccounts(ctx context.Context, p service.ProviderID, set AccountSet) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.index(ctx, p, set, false)
}

// index rejects duplicate sign-ins, including duplicate subscriptions saved
// under different labels. Existing duplicates stay locked until resolved.
func (o *Ownership) index(ctx context.Context, p service.ProviderID, set AccountSet, opening bool) error {
	identity := o.providers[p]
	if identity == nil {
		return ErrAccountNotFound
	}
	options := maps.Clone(o.options)
	for key, option := range options {
		if option.Provider == p {
			delete(options, key)
		}
	}
	seen := make(map[string]AccountIdentity)
	for _, account := range set.Accounts {
		key := coreaccess.ProviderAccountScope(string(p), account.ID).ID
		option := AccountOption{Provider: p, AccountID: account.ID, Label: account.Label}
		id := identity(account.Credential)
		for other, prior := range seen {
			if !id.Same(prior) {
				continue
			}
			if !opening && (!o.options[key].Duplicate || !o.options[other].Duplicate) {
				return ErrDuplicateLogin
			}
			option.Duplicate = true
			duplicate := options[other]
			duplicate.Duplicate = true
			options[other] = duplicate
		}
		seen[key] = id
		options[key] = option
	}
	if opening {
		o.options = options
		return nil
	}
	next := o.owners
	next.Entries = maps.Clone(next.Entries)
	for key, previous := range o.options {
		if previous.Provider == p {
			if item, exists := options[key]; !exists || item.Duplicate {
				delete(next.Entries, key)
			}
		}
	}
	if !maps.Equal(options, o.options) || !maps.Equal(next.Entries, o.owners.Entries) {
		next.Revision++
	}
	if err := o.SaveOwners(ctx, next, p, &set); err != nil {
		return err
	}
	o.options = options
	o.publish(next)
	return nil
}

// publish cancels former owners after the new state is durable. A new
// grant cannot start while a former owner's execution is winding down.
func (o *Ownership) publish(next harness.AccountOwners) {
	for key, uses := range o.active {
		if o.owners.Entries[key] != next.Entries[key] {
			for use := range uses {
				use.cancel()
			}
		}
	}
	o.owners = next
}

// Require enforces normal permissions and the one-owner rule, including
// for administrators. Trusted quota probes still use their system actor.
func (o *Ownership) Require(ctx context.Context, check coreaccess.Check) error {
	if err := o.policy.Require(ctx, check); err != nil {
		return err
	}
	if check.Permission != PermissionAccountUse {
		return nil
	}
	actor, ok := coreaccess.ActorFromContext(ctx)
	if !ok {
		return coreaccess.ErrActorRequired
	}
	if actor.IsSystem() {
		return nil
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.check(ctx, actor.Email, check.Scope.ID)
}

// check requires an explicit grant to the caller's current registration.
func (o *Ownership) check(ctx context.Context, email, key string) error {
	if email == "" || strings.HasSuffix(key, ":default") {
		return coreaccess.ErrDenied
	}
	owner := o.owners.Entries[key]
	option, exists := o.options[key]
	if !exists || option.Duplicate || owner.Email != email || owner.Scope == "" {
		return coreaccess.ErrDenied
	}
	added, ok, err := o.directory.Registration(ctx, email)
	if err != nil {
		return err
	}
	if !ok || owner.AddedAt != added {
		return coreaccess.ErrDenied
	}
	return nil
}

// Assignments returns labels and current owners only to account managers.
func (o *Ownership) Assignments(ctx context.Context) (AccountAssignments, error) {
	if err := RequireAccountManagement(ctx, o); err != nil {
		return AccountAssignments{}, err
	}
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.snapshot(), nil
}

// snapshot uses a stable order so the picker remains stable after an edit.
func (o *Ownership) snapshot() AccountAssignments {
	result := AccountAssignments{Revision: o.owners.Revision, Accounts: make([]AccountOption, 0, len(o.options))}
	for _, key := range slices.Sorted(maps.Keys(o.options)) {
		item := o.options[key]
		item.Owner = o.owners.Entries[key].Email
		result.Accounts = append(result.Accounts, item)
	}
	return result
}

// Assign replaces one user's complete list in a single write. The revision
// prevents a stale form from silently removing another administrator's edit.
func (o *Ownership) Assign(ctx context.Context, email string, revision uint64, selected []string) (AccountAssignments, error) {
	if err := RequireAccountManagement(ctx, o); err != nil {
		return AccountAssignments{}, err
	}
	email = coreaccess.NormalizeEmail(email)
	o.mu.Lock()
	defer o.mu.Unlock()
	if revision != o.owners.Revision {
		return AccountAssignments{}, ErrAssignmentConflict
	}
	added, ok, err := o.directory.Registration(ctx, email)
	if err != nil {
		return AccountAssignments{}, err
	}
	if email == "" || !ok {
		return AccountAssignments{}, ErrAccountNotFound
	}
	wanted := make(map[string]bool)
	for _, key := range selected {
		item, exists := o.options[key]
		if !exists {
			return AccountAssignments{}, ErrAccountNotFound
		}
		owner := o.owners.Entries[key]
		if item.Duplicate || (owner.Email != "" && owner.Email != email) {
			return AccountAssignments{}, ErrAssignmentConflict
		}
		if owner.Email == "" && len(o.active[key]) != 0 {
			return AccountAssignments{}, ErrAssignmentBusy
		}
		wanted[key] = true
	}
	return o.replace(ctx, email, added, wanted)
}

// RemoveUserAccounts releases all grants before the user is deleted.
func (o *Ownership) RemoveUserAccounts(ctx context.Context, email string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	_, err := o.replace(ctx, coreaccess.NormalizeEmail(email), 0, nil)
	return err
}

// replace commits an already authorized user edit and records each change.
func (o *Ownership) replace(ctx context.Context, email string, added int64, wanted map[string]bool) (AccountAssignments, error) {
	next := o.owners
	next.Entries = maps.Clone(next.Entries)
	var changed []string
	for key, owner := range next.Entries {
		if owner.Email == email && email != "" && !wanted[key] {
			delete(next.Entries, key)
			changed = append(changed, key)
		}
	}
	for key := range wanted {
		owner := next.Entries[key]
		if owner.Email == email && owner.AddedAt == added && owner.Scope != "" {
			continue
		}
		scope, err := newAccountID()
		if err != nil {
			return AccountAssignments{}, err
		}
		next.Entries[key] = harness.AccountOwner{Email: email, AddedAt: added, Scope: scope}
		changed = append(changed, key)
	}
	if len(changed) == 0 {
		return o.snapshot(), nil
	}
	next.Revision++
	if err := o.SaveOwners(ctx, next, "", nil); err != nil {
		return AccountAssignments{}, err
	}
	o.publish(next)
	for _, key := range changed {
		action := "harness.account.unassign"
		if wanted[key] {
			action = "harness.account.assign"
		}
		o.audit.Record(ctx, coreaudit.Success(action, coreaudit.Target{Type: coreaudit.TargetAgent, ID: key}, coreaudit.Meta{"email": email}))
	}
	return o.snapshot(), nil
}

// Select resolves an omitted account in the caller's own list. Preserve
// an authorized active account, otherwise take the first permitted login.
func (o *Ownership) Select(ctx context.Context, p service.ProviderID, snapshot AccountsSnapshot) (string, error) {
	if len(snapshot.Items) == 0 {
		return "", RequireAccountUse(ctx, o, p, "")
	}
	for _, item := range snapshot.Items {
		if item.ID == snapshot.ActiveAccountID && RequireAccountUse(ctx, o, p, item.ID) == nil {
			return item.ID, nil
		}
	}
	for _, item := range snapshot.Items {
		if err := RequireAccountUse(ctx, o, p, item.ID); err == nil {
			return item.ID, nil
		} else if !errors.Is(err, coreaccess.ErrDenied) {
			return "", err
		}
	}
	return "", coreaccess.ErrDenied
}

// BeginUse pins a grant to the lifetime of a chat, including preparation.
// A revocation cancels the context before another owner can take over.
func (o *Ownership) BeginUse(ctx context.Context, p service.ProviderID, id string) (context.Context, string, func(), error) {
	if err := RequireAccountUse(ctx, o, p, id); err != nil {
		return ctx, "", nil, err
	}
	actor, ok := coreaccess.ActorFromContext(ctx)
	if !ok || actor.IsSystem() {
		return ctx, "", nil, coreaccess.ErrDenied
	}
	key := coreaccess.ProviderAccountScope(string(p), id).ID
	o.mu.Lock()
	defer o.mu.Unlock()
	if err := o.check(ctx, actor.Email, key); err != nil {
		return ctx, "", nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	use := &accountUse{cancel: cancel}
	if o.active[key] == nil {
		o.active[key] = make(map[*accountUse]struct{})
	}
	o.active[key][use] = struct{}{}
	end := sync.OnceFunc(func() {
		cancel()
		o.mu.Lock()
		defer o.mu.Unlock()
		delete(o.active[key], use)
		if len(o.active[key]) == 0 {
			delete(o.active, key)
		}
	})
	return ctx, o.owners.Entries[key].Scope, end, nil
}

// Revision lets clients refresh dormant harnesses when a grant changes.
func (o *Ownership) Revision() uint64 {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.owners.Revision
}

// CacheScope partitions discovery and in-flight requests by actor and grants.
func (o *Ownership) CacheScope(ctx context.Context) string {
	actor, _ := coreaccess.ActorFromContext(ctx)
	return fmt.Sprintf("%s:%d", actor.Name(), o.Revision())
}
