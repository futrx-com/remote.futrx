package codex

import (
	"context"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/codexharness"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

type Provider struct {
	harness.PortableHistory
	projectPreparer       harness.ProjectPreparer
	credentialCollector   provisioning.CredentialCollector
	profile               provisioning.Profile
	credentialSyncTimeout time.Duration
	// accounts is nil when saved accounts are unavailable.
	accounts *harnessauth.AccountService
}

func newProvider(
	projectPreparer harness.ProjectPreparer,
	credentialCollector provisioning.CredentialCollector,
	profile provisioning.Profile,
	credentialSyncTimeout time.Duration,
	accounts *harnessauth.AccountService,
) *Provider {
	return &Provider{
		projectPreparer:       projectPreparer,
		credentialCollector:   credentialCollector,
		profile:               profile.Clone(),
		credentialSyncTimeout: credentialSyncTimeout,
		accounts:              accounts,
	}
}

func (p *Provider) ID() harness.ProviderID {
	return harness.ProviderCodex
}

func (p *Provider) Parser(req harness.RunRequest) harness.LineParser {
	return NewParser(req)
}

func (p *Provider) Run(ctx context.Context, req harness.RunRequest, emit func(harness.Event)) error {
	subscription := harnessruntime.SubscriptionRun{
		Provider: p.ID(), Accounts: p.accounts, Collector: p.credentialCollector,
		SyncTimeout: p.credentialSyncTimeout, Profile: p.profile,
		ValidateHostLogin: validateSubscriptionCredentials,
	}
	return subscription.Run(ctx, req, emit, newAccountRun, p.execute)
}

func (p *Provider) execute(ctx context.Context, req harness.RunRequest, emit func(harness.Event), run *harnessruntime.AccountHome) (string, error) {
	cmd, containerName, err := p.buildCmdForAccount(ctx, req, p.args(req), emit, run)
	if err != nil {
		return "", err
	}
	err = codexharness.Run(ctx, cmd, req, "Codex", emit)
	return containerName, err
}
