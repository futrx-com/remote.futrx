package runtime

import (
	"context"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// Access decides who may run a CLI's turn and reserves the account it runs
// as. Build one with DefaultLoginAccess, SavedAccountAccess, or APIKeyAccess;
// every CLI uses one of these three.
type Access interface {
	// acquire checks the caller in ctx may run req, settles the account the
	// run uses (rewriting req.AccountID when the strategy resolves it), and
	// reserves it until the grant is released.
	acquire(ctx context.Context, req *service.RunRequest) (grant, error)
}

// grant is the account a turn may run as, with how to check that access
// again and how to give the account back.
type grant struct {
	// account is the saved account the run uses in its own isolated CLI
	// home, or nil.
	account *auth.RunCredential
	// apiKey is the key an API-key CLI runs with.
	apiKey string
	// accountID tags the run's events; empty for the default login.
	accountID string
	// recheck repeats the access check after a long preparation.
	recheck func(context.Context) error
	// release gives the reserved account back.
	release func()
}

// defaultLoginAccess runs every turn on the CLI's default host login.
type defaultLoginAccess struct {
	provider   service.ProviderID
	authorizer auth.AccountAuthorizer
}

// savedAccountAccess runs a turn on a saved account in its own isolated CLI
// home, or on the host login when no saved account is active.
type savedAccountAccess struct {
	accounts *auth.AccountService
}

// APIKeyRunner is the API-key service a CLI that signs in with keys runs
// with; auth.APIKeyService implements it.
type APIKeyRunner interface {
	// APIKeyForRun returns the key the caller may run accountID with, and
	// false when there is none.
	APIKeyForRun(ctx context.Context, accountID string) (auth.RunAPIKey, bool, error)
	// RequireRunAccess checks again that the caller may use accountID.
	RequireRunAccess(ctx context.Context, accountID string) error
}

// apiKeyAccess runs a turn with an API key the caller may use.
type apiKeyAccess struct {
	keys    APIKeyRunner
	missing error
}

// DefaultLoginAccess is the access of a CLI that runs only on its default host
// login: the caller must be allowed to use it, a run may not name a saved
// account, and a resume that requires an isolated account home is refused.
func DefaultLoginAccess(provider service.ProviderID, authorizer auth.AccountAuthorizer) Access {
	return defaultLoginAccess{provider: provider, authorizer: authorizer}
}

// SavedAccountAccess is the access of a CLI with saved accounts: a run uses the
// requested or active saved account in its own isolated home, or the host
// login when no saved account is active. Without accounts it falls back to
// DefaultLoginAccess.
func SavedAccountAccess(provider service.ProviderID, accounts *auth.AccountService, authorizer auth.AccountAuthorizer) Access {
	if accounts == nil {
		return DefaultLoginAccess(provider, authorizer)
	}
	return savedAccountAccess{accounts: accounts}
}

// APIKeyAccess is the access of a CLI that signs in with API keys: a run uses
// the key the caller may use for the requested account, and missing is
// returned when there is none. Keys have no isolated home, so a resume that
// requires one is refused.
func APIKeyAccess(keys APIKeyRunner, missing error) Access {
	return apiKeyAccess{keys: keys, missing: missing}
}

// acquire checks the default login, refuses a named account, and refuses a
// resume that requires an isolated account home.
func (a defaultLoginAccess) acquire(ctx context.Context, req *service.RunRequest) (grant, error) {
	if err := auth.RequireAccountUse(ctx, a.authorizer, a.provider, ""); err != nil {
		return grant{}, err
	}
	if strings.TrimSpace(req.AccountID) != "" {
		return grant{}, auth.ErrAccountNotFound
	}
	if req.RequireAccountHome {
		return grant{}, harness.ErrUnverifiedSession
	}
	return grant{
		recheck: func(ctx context.Context) error {
			return auth.RequireAccountUse(ctx, a.authorizer, a.provider, "")
		},
		release: func() {},
	}, nil
}

// acquire takes the run's saved account, or reserves the host login, and
// refuses a resume that requires a home the run would not use.
func (a savedAccountAccess) acquire(ctx context.Context, req *service.RunRequest) (grant, error) {
	saved, isolated, err := a.accounts.CredentialForRun(ctx, req.AccountID)
	if err != nil {
		return grant{}, err
	}
	if req.RequireAccountHome && (!isolated || saved.AccountID != req.AccountID) {
		return grant{}, harness.ErrUnverifiedSession
	}
	if isolated {
		// Plan-usage reads leave the account alone until this run has
		// offered its refreshed login back.
		return grant{
			account:   &saved,
			accountID: saved.AccountID,
			recheck: func(ctx context.Context) error {
				return a.accounts.RequireRunAccess(ctx, saved.AccountID)
			},
			release: a.accounts.BeginIsolatedRun(saved.AccountID),
		}, nil
	}
	release, err := a.accounts.BeginRunFor(ctx, req.AccountID)
	if err != nil {
		return grant{}, err
	}
	return grant{
		recheck: func(ctx context.Context) error {
			return a.accounts.RequireRunAccess(ctx, "")
		},
		release: release,
	}, nil
}

// acquire takes the key the caller may use and pins the run to its account.
func (a apiKeyAccess) acquire(ctx context.Context, req *service.RunRequest) (grant, error) {
	if req.RequireAccountHome {
		return grant{}, harness.ErrUnverifiedSession
	}
	if a.keys == nil {
		return grant{}, a.missing
	}
	credential, ok, err := a.keys.APIKeyForRun(ctx, req.AccountID)
	if err != nil {
		return grant{}, err
	}
	if !ok {
		return grant{}, a.missing
	}
	req.AccountID = credential.AccountID
	return grant{
		apiKey:    credential.Key,
		accountID: credential.AccountID,
		recheck: func(ctx context.Context) error {
			return a.keys.RequireRunAccess(ctx, credential.AccountID)
		},
		release: func() {},
	}, nil
}
