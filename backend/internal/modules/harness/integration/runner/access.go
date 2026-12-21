package runner

import (
	"context"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

// access decides who may run a turn and which login it runs on. Without
// saved accounts every turn runs on the CLI's default login, which the
// caller must be allowed to use. With them, a turn runs on the requested or
// active saved account, in that account's isolated CLI home, or on the
// default login while no account is active.
type access struct {
	projectScoped bool
	provider      service.ProviderID
	authorizer    auth.AccountAuthorizer
	// accounts is nil without saved accounts.
	accounts *auth.AccountService
	// keys are an api-key method's keys, or nil; method is that method,
	// and noKey the error of a run without a key the caller may use.
	keys   *auth.APIKeyService
	method adapter.SignInMethod
	noKey  error
}

// grant is the login a turn may run on, how to check that access again,
// and how to give the login back.
type grant struct {
	// account is the saved account the run uses in its own isolated CLI
	// home, or nil for the default login.
	account *auth.RunCredential
	// accountID tags the run's events; empty for the default login.
	accountID string
	// keys are the api-key method's values the run uses, by variable.
	keys map[string]string
	// recheck repeats the access check after a long preparation.
	recheck func(context.Context) error
	// release gives the login back.
	release func()
}

// acquire checks that the caller in ctx may run req and reserves the login
// it runs on until the grant is released. A resume that may only continue in
// its account's isolated home (RequireAccountHome) is refused with
// harness.ErrUnverifiedSession when the run would not use that home.
func (a access) acquire(ctx context.Context, req *service.RunRequest) (grant, error) {
	if a.keys != nil {
		return a.apiKey(ctx, req)
	}
	if a.accounts == nil {
		return a.defaultLogin(ctx, req)
	}
	var saved auth.RunCredential
	var release func()
	var err error
	if a.projectScoped && req.ProjectID != "" {
		saved, release, err = a.accounts.AcquireSession(ctx, req.AccountID, sessionScope(*req))
	} else {
		saved, release, err = a.accounts.AcquireRunInHome(ctx, req.AccountID, accountScope("", *req))
	}
	if err != nil {
		return grant{}, err
	}
	isolated := saved.AccountID != ""
	if req.RequireAccountHome && (!isolated || saved.AccountID != req.AccountID) {
		release()
		return grant{}, harness.ErrUnverifiedSession
	}
	if isolated {
		// Plan-limit reads leave the account alone until this run has
		// offered its refreshed login back.
		return grant{
			account:   &saved,
			accountID: saved.AccountID,
			recheck: func(ctx context.Context) error {
				return a.accounts.RequireRunAccess(ctx, saved.AccountID)
			},
			release: release,
		}, nil
	}
	return grant{
		recheck: func(ctx context.Context) error { return a.accounts.RequireRunAccess(ctx, "") },
		release: release,
	}, nil
}

// apiKey grants the key the caller may use for the requested account, or
// the active one, and pins the run to that account. Keys have no isolated
// home, so a resume that requires one is refused.
func (a access) apiKey(ctx context.Context, req *service.RunRequest) (grant, error) {
	if req.RequireAccountHome {
		return grant{}, harness.ErrUnverifiedSession
	}
	credential, ok, err := a.keys.APIKeyForRun(ctx, req.AccountID)
	if err != nil {
		return grant{}, err
	}
	if !ok {
		return grant{}, a.noKey
	}
	req.AccountID = credential.AccountID
	return grant{
		accountID: credential.AccountID,
		keys:      methodKeys(a.method, credential.Key),
		recheck: func(ctx context.Context) error {
			return a.keys.RequireRunAccess(ctx, credential.AccountID)
		},
		release: func() {},
	}, nil
}

// defaultLogin grants the default login when the caller may use it,
// refusing a named saved account and a resume that needs an isolated home.
func (a access) defaultLogin(ctx context.Context, req *service.RunRequest) (grant, error) {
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
