package runner

import (
	"context"
	"fmt"
	"log"
	"os"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// quotaProvider is the provider of a harness whose manifest claims
// Platform.Quota: it also reads every login's plan limits on demand.
type quotaProvider struct {
	*provider
	usage planUsage
}

// planUsage reads plan limits through an adapter's QuotaReader: each saved
// account's in a private home, and the default login's on the host; or, for
// an api-key harness, each key's.
type planUsage struct {
	reader   adapter.QuotaReader
	provider *provider
	// store keeps the saved accounts, or is nil without them.
	store *accountStore
}

var _ service.PlanUsageReader = (*quotaProvider)(nil)

// newPlanUsage returns the plan-limit reads of p through reader, with the
// saved accounts store keeps, or none when store is nil.
func newPlanUsage(reader adapter.QuotaReader, p *provider, store *accountStore) planUsage {
	return planUsage{reader: reader, provider: p, store: store}
}

// ReadPlanUsage asks the CLI for each login's plan limits.
//
// Saved accounts are read one at a time, each in a private home, except
// while a run uses one: the run reports that account's limits itself, and
// a read could refresh the login the run still holds. A login the CLI
// refreshed while reading is offered back to its account. The default
// login is read only while no saved account is active, because only then
// do runs use it, and account changes wait for that read.
func (q *quotaProvider) ReadPlanUsage(ctx context.Context) []service.AccountPlanUsage {
	return q.usage.read(ctx)
}

// read returns the readings ReadPlanUsage describes.
func (r planUsage) read(ctx context.Context) []service.AccountPlanUsage {
	if r.provider.keys != nil {
		return r.readKeys(ctx)
	}
	var usages []service.AccountPlanUsage
	readHost := true
	if r.store != nil {
		snapshot := r.store.accounts.AccountsSnapshot()
		for _, account := range snapshot.Items {
			r.store.accounts.WithIdleIsolatedAccount(account.ID, func() {
				usages = append(usages, r.readAccount(ctx, account.ID))
			})
		}
		readHost = snapshot.ActiveAccountID == ""
	}
	if !readHost {
		return usages
	}
	readHostLogin := func() {
		if !r.hostSignedIn() {
			return
		}
		windows, err := r.readQuota(ctx, adapter.Login{
			Method: r.provider.method.ID, Machine: hostMachine(r.provider.manifest, r.provider.method, r.provider.host, os.TempDir()),
		})
		usages = append(usages, service.AccountPlanUsage{Windows: windows, Err: err})
	}
	if r.store == nil {
		readHostLogin()
	} else {
		r.store.accounts.WithIdleHostLogin("", readHostLogin)
	}
	return usages
}

// readKeys reads the plan limits of an api-key harness: each saved key's,
// or the one key's. A key needs no CLI home, so a read runs nowhere.
func (r planUsage) readKeys(ctx context.Context) []service.AccountPlanUsage {
	keys, method := r.provider.keys, r.provider.method
	if !keys.AccountsEnabled() {
		key, ok := keys.APIKey()
		if !ok {
			return nil
		}
		windows, err := r.readQuota(ctx, adapter.Login{Method: method.ID, Keys: methodKeys(method, key)})
		return []service.AccountPlanUsage{{Windows: windows, Err: err}}
	}
	snapshot := keys.AccountsSnapshot()
	usages := make([]service.AccountPlanUsage, 0, len(snapshot.Items))
	for _, account := range snapshot.Items {
		usage := service.AccountPlanUsage{AccountID: account.ID}
		if key, ok := keys.APIKeyFor(account.ID); ok {
			usage.Windows, usage.Err = r.readQuota(ctx, adapter.Login{Method: method.ID, AccountID: account.ID, Keys: methodKeys(method, key)})
		} else {
			usage.Err = r.provider.access.noKey
		}
		usages = append(usages, usage)
	}
	return usages
}

// readAccount reads saved account accountID's plan limits in a private
// home, as the system, since a read has no user, and then offers the login
// the CLI left there back to the account, by the same rules as a run's.
func (r planUsage) readAccount(ctx context.Context, accountID string) service.AccountPlanUsage {
	usage := service.AccountPlanUsage{AccountID: accountID}
	saved, _, err := r.store.accounts.CredentialForRun(rbac.ContextWithSystemActor(ctx), accountID)
	if err != nil {
		usage.Err = err
		return usage
	}
	root, home, err := r.store.privateHome("usage")
	if err != nil {
		usage.Err = fmt.Errorf("prepare the %s usage read: %w", r.provider.manifest.Label, err)
		return usage
	}
	defer os.RemoveAll(root)
	files := homeLoginFiles(r.provider.method, home)
	if err := r.store.writeLogin(files, saved.Credential); err != nil {
		usage.Err = err
		return usage
	}
	usage.Windows, usage.Err = r.readQuota(ctx, adapter.Login{
		Method: r.provider.method.ID, AccountID: accountID, Machine: r.store.machine(home, os.TempDir()),
	})
	if usage.Err == nil && len(usage.Windows) == 0 {
		usage.Err = fmt.Errorf("%w: %s did not report plan limits for this account", ErrNoPlanLimits, r.provider.manifest.Label)
	}
	refreshed, err := r.store.readLogin(files)
	if err != nil {
		return usage
	}
	r.provider.withTimeout(func(ctx context.Context) {
		if err := r.store.accounts.CaptureRunCredential(ctx, saved, refreshed); err != nil {
			log.Printf("%s plan usage: keep the refreshed login of account %s: %v", r.provider.manifest.ID, accountID, err)
		}
	})
	return usage
}

// readQuota asks the adapter for login's plan limits, within the time one
// account's read may take.
func (r planUsage) readQuota(ctx context.Context, login adapter.Login) ([]service.Quota, error) {
	ctx, cancel := context.WithTimeout(ctx, service.PlanUsageAccountReadTimeout)
	defer cancel()
	return r.reader.ReadQuota(ctx, login)
}

// hostSignedIn reports whether the host holds a login with plan limits to
// read: one the adapter's AccountKeeper reads as an account's login, when
// it keeps accounts, and its CredentialChecker accepts, when it can tell,
// such as not an API key where a subscription is needed; without either,
// the login's files.
func (r planUsage) hostSignedIn() bool {
	p := r.provider
	keeper, keeps := p.harness.(adapter.AccountKeeper)
	checker, checks := p.harness.(adapter.CredentialChecker)
	if !keeps && !checks {
		return loginPresent(p.manifest, p.method, p.host)
	}
	if keeps {
		files, err := hostLoginFiles(p.manifest, p.method, p.host).read()
		if err != nil {
			return false
		}
		if _, err := keeper.ReadLogin(p.method.ID, files); err != nil {
			return false
		}
	}
	if checks {
		ctx, cancel := context.WithTimeout(context.Background(), loginCheckTimeout)
		defer cancel()
		return checker.CheckLogin(ctx, adapter.Login{Method: p.method.ID, Machine: hostMachine(p.manifest, p.method, p.host, p.host.Home)}) == nil
	}
	return true
}
