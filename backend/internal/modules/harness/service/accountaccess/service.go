// Package accountaccess applies the existing RBAC policy to provider account
// selection and outward metadata. It owns no assignments or credential store.
package accountaccess

import (
	"context"
	"errors"
	"strings"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

// Service decides which provider accounts the caller may use, see, or manage,
// by checking the RBAC policy through an account authorizer. It keeps the
// providers' auth bindings so it can read their account snapshots.
type Service struct {
	authorizer auth.AccountAuthorizer
	bindings   map[service.ProviderID]auth.Binding
	providers  []service.ProviderID
}

// Target is one provider account scope that a policy manager can assign:
// either a provider's default login (empty AccountID) or a saved account.
type Target struct {
	Provider  service.ProviderID `json:"provider"`
	AccountID string             `json:"accountId"`
	Label     string             `json:"label"`
	Scope     rbac.Scope         `json:"scope"`
}

// New returns a Service that checks permissions with authorizer and knows the
// given provider bindings, keeping their order for Targets.
func New(authorizer auth.AccountAuthorizer, bindings []auth.Binding) *Service {
	s := &Service{authorizer: authorizer, bindings: map[service.ProviderID]auth.Binding{}}
	for _, binding := range bindings {
		s.bindings[binding.ID()] = binding
		s.providers = append(s.providers, binding.ID())
	}
	return s
}

// Owners exposes the assignment service when configured by the server.
func (s *Service) Owners() *auth.Ownership {
	if s == nil {
		return nil
	}
	owners, _ := s.authorizer.(*auth.Ownership)
	return owners
}

// CanManage reports whether the caller holds the platform-wide permission to
// manage provider accounts. A denial gives false with no error; other
// authorizer errors are returned, and a nil Service or authorizer gives
// rbac.ErrDenied.
func (s *Service) CanManage(ctx context.Context) (bool, error) {
	if s == nil || s.authorizer == nil {
		return false, rbac.ErrDenied
	}
	err := s.authorizer.Require(ctx, rbac.Check{Permission: auth.PermissionAccountsManage, Scope: rbac.PlatformScope()})
	if errors.Is(err, rbac.ErrDenied) {
		return false, nil
	}
	return err == nil, err
}

// RequireManage returns nil when the caller may manage provider accounts,
// rbac.ErrDenied when not, or the authorizer's error if the check failed.
func (s *Service) RequireManage(ctx context.Context) error {
	allowed, err := s.CanManage(ctx)
	if err != nil {
		return err
	}
	if !allowed {
		return rbac.ErrDenied
	}
	return nil
}

// canUse reports whether the caller may use the provider's account id (an
// empty id means the default host login). A denial gives false with no error;
// a nil Service gives rbac.ErrDenied.
func (s *Service) canUse(ctx context.Context, provider service.ProviderID, id string) (bool, error) {
	if s == nil {
		return false, rbac.ErrDenied
	}
	err := auth.RequireAccountUse(ctx, s.authorizer, provider, id)
	if errors.Is(err, rbac.ErrDenied) {
		return false, nil
	}
	return err == nil, err
}

// Resolve checks the actual selected account. Callers may pin the returned ID
// for a run; the credential owner also re-checks under its account lock.
func (s *Service) Resolve(ctx context.Context, provider service.ProviderID, id string) (string, error) {
	id = strings.TrimSpace(id)
	if s == nil {
		return "", rbac.ErrDenied
	}
	binding, ok := s.bindings[provider]
	if !ok {
		return "", rbac.ErrDenied
	}
	snapshot := binding.Snapshot()
	selected := id
	if selected == "" && snapshot.Accounts != nil {
		if owners := s.Owners(); owners != nil {
			return owners.Select(ctx, provider, *snapshot.Accounts)
		}
		selected = snapshot.Accounts.ActiveAccountID
	}
	allowed, err := s.canUse(ctx, provider, selected)
	if err != nil {
		return "", err
	}
	if !allowed {
		return "", rbac.ErrDenied
	}
	if selected != "" {
		found := false
		if snapshot.Accounts != nil {
			for _, a := range snapshot.Accounts.Items {
				if a.ID == selected {
					found = true
					break
				}
			}
		}
		if !found {
			return "", auth.ErrAccountNotFound
		}
	}
	return selected, nil
}

// Visible hides all unauthorized account metadata and login-flow details.
func (s *Service) Visible(ctx context.Context, provider service.ProviderID, snapshot auth.Snapshot) (auth.Snapshot, error) {
	manage, err := s.CanManage(ctx)
	if err != nil {
		return auth.Snapshot{}, err
	}
	if manage && (s.Owners() == nil || snapshot.Accounts == nil) {
		return snapshot, nil
	}
	visible := auth.Snapshot{}
	if manage {
		visible = snapshot
		visible.ManagedAccounts = snapshot.Accounts
		// Managers can save a host login before assigning it in Users.
		visible.ManagedAuthenticated = snapshot.Authenticated
	}
	if owners := s.Owners(); owners != nil {
		visible.AssignmentRevision = owners.Revision()
	}
	defaultID := ""
	if snapshot.Accounts != nil {
		defaultID = snapshot.Accounts.ActiveAccountID
	}
	defaultAllowed, err := s.canUse(ctx, provider, defaultID)
	if err != nil {
		return visible, err
	}
	visible.Authenticated = defaultAllowed && snapshot.Authenticated
	{
		accounts := auth.AccountsSnapshot{Items: []auth.Account{}, DefaultAllowed: &defaultAllowed, DefaultOnly: snapshot.Accounts == nil}
		var items []auth.Account
		if snapshot.Accounts != nil {
			items = snapshot.Accounts.Items
		}
		for _, account := range items {
			allowed, err := s.canUse(ctx, provider, account.ID)
			if err != nil {
				return auth.Snapshot{}, err
			}
			if allowed {
				accounts.Items = append(accounts.Items, account)
				visible.Authenticated = true
			}
		}
		if s.Owners() != nil && !defaultAllowed && len(accounts.Items) > 0 {
			defaultID = accounts.Items[0].ID
			defaultAllowed = true
			accounts.Items[0].Active = true
		}
		if defaultAllowed {
			accounts.ActiveAccountID = defaultID
		}
		visible.Accounts = &accounts
	}
	return visible, nil
}

// CanViewAccount reports whether the caller may see the provider account id,
// which is allowed exactly when the caller may use it. A denial gives false
// with no error.
func (s *Service) CanViewAccount(ctx context.Context, provider service.ProviderID, id string) (bool, error) {
	return s.canUse(ctx, provider, id)
}

// Targets exposes the assignable account scopes to policy managers. The
// service reuses the policy service's management permissions for this read.
func (s *Service) Targets(ctx context.Context) ([]Target, error) {
	if s == nil || s.authorizer == nil {
		return nil, rbac.ErrDenied
	}
	allowed := false
	for _, key := range []rbac.Key{rbac.PermissionAssignmentsManage, rbac.PermissionRolesManage} {
		err := s.authorizer.Require(ctx, rbac.Check{Permission: key, Scope: rbac.PlatformScope()})
		if err == nil {
			allowed = true
			break
		}
		if !errors.Is(err, rbac.ErrDenied) {
			return nil, err
		}
	}
	if !allowed {
		return nil, rbac.ErrDenied
	}
	out := []Target{}
	for _, provider := range s.providers {
		b := s.bindings[provider]
		out = append(out, Target{Provider: provider, Label: "Default login", Scope: rbac.ProviderAccountScope(string(provider), "")})
		snapshot := b.Snapshot()
		if snapshot.Accounts != nil {
			for _, a := range snapshot.Accounts.Items {
				out = append(out, Target{Provider: provider, AccountID: a.ID, Label: a.Label, Scope: rbac.ProviderAccountScope(string(provider), a.ID)})
			}
		}
	}
	return out, nil
}

// Usable returns labels and IDs of accounts the actor can run with.
func (s *Service) Usable(ctx context.Context, p service.ProviderID) map[string]string {
	b, ok := s.bindings[p]
	if !ok {
		return nil
	}
	out := map[string]string{}
	if _, err := s.Resolve(ctx, p, ""); err == nil {
		out["default"] = "Default"
	}
	if accounts := b.Snapshot().Accounts; accounts != nil {
		for _, a := range accounts.Items {
			if allowed, err := s.canUse(ctx, p, a.ID); err == nil && allowed && a.ID != "" && a.ID != "default" {
				out[a.ID] = a.Label
			}
		}
	}
	return out
}
