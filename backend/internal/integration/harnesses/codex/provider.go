package codex

import (
	"context"
	"log"
	"path/filepath"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/codexharness"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

type Provider struct {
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
	var run *accountRun
	var releaseAccount func()
	if req.RequireAccountHome && p.accounts == nil {
		return harness.ErrUnverifiedSession
	}
	if p.accounts != nil {
		saved, isolated, err := p.accounts.CredentialForRun(ctx, req.AccountID)
		if err != nil {
			return err
		}
		if req.RequireAccountHome && (!isolated || saved.AccountID != req.AccountID) {
			return harness.ErrUnverifiedSession
		}
		if isolated {
			run, err = newAccountRun(req, saved)
			if err != nil {
				return err
			}
			// Plan-usage reads leave the account alone until this run has
			// offered its refreshed login back.
			defer p.accounts.BeginIsolatedRun(saved.AccountID)()
		} else {
			releaseAccount, err = p.accounts.BeginRunFor(ctx, req.AccountID)
			if err != nil {
				return err
			}
			defer releaseAccount()
		}
	}
	if emit == nil {
		emit = func(harness.Event) {}
	}
	if run != nil {
		emit = harnessruntime.EmitForAccount(emit, run.saved.AccountID)
	}
	if req.Provider == "" {
		req.Provider = harness.ProviderCodex
	}
	req.SystemInstructions = harness.ProjectInstructions(p.projectPreparer, req.ProjectID, req.ProjectSlug)

	cmd, containerName, err := p.buildCmdForAccount(ctx, req, p.args(req), emit, run)
	if err != nil {
		return err
	}
	if req.RequireAccountHome {
		if err := harnessruntime.VerifyAccountSession(ctx, req.Provider, req.ResumeID, containerName, run.hostHome, run.containerHome); err != nil {
			return err
		}
	}
	if req.ExportsContext() {
		home := filepath.Dir(codexCredentialPath())
		if containerName != "" {
			home = containerCodexDir
		}
		if run != nil {
			home = run.hostHome
			if containerName != "" {
				home = run.containerHome
			}
		}
		err = codexharness.ExportContext(ctx, cmd, req, "Codex", emit, containerName, home)
	} else {
		err = codexharness.Run(ctx, cmd, req, "Codex", emit)
	}
	// An isolated account run refreshes only its private home. Pull that exact
	// home back from a project container, then offer it to the matching vault
	// record without changing another chat's credential files.
	if run != nil {
		credentialTouched := err == nil && containerName == ""
		if err == nil && containerName != "" && p.credentialCollector != nil {
			syncCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
			if syncErr := p.credentialCollector.SyncFromContainer(syncCtx, containerName, run.credentials); syncErr != nil {
				log.Printf("codex[%s] sync isolated auth from %s: %v", req.ConversationID, containerName, syncErr)
			}
			cancel()
			credentialTouched = true
		}
		if credentialTouched {
			credential, readErr := run.hostCredential()
			if readErr != nil {
				log.Printf("codex[%s] read isolated account login: %v", req.ConversationID, readErr)
			} else {
				captureCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
				if captureErr := p.accounts.CaptureRunCredential(captureCtx, run.saved, credential); captureErr != nil {
					log.Printf("codex[%s] keep isolated account login after run: %v", req.ConversationID, captureErr)
				}
				cancel()
			}
		}
		return err
	}

	// A successful legacy run may leave a refreshed login on the host, written by
	// the host CLI or copied back from the project container.
	hostLoginTouched := err == nil && containerName == ""
	if err == nil && containerName != "" && p.credentialCollector != nil {
		syncCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
		defer cancel()
		if syncErr := p.syncCredentialsFromContainer(syncCtx, containerName); syncErr != nil {
			log.Printf("codex[%s] sync auth from %s: %v", req.ConversationID, containerName, syncErr)
		}
		// Check the host login even when the copy failed: the container's
		// login may already have replaced it, as a rejected API-key login
		// does.
		hostLoginTouched = true
	}
	if hostLoginTouched && p.accounts != nil {
		captureCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
		defer cancel()
		if captureErr := p.accounts.CaptureAfterRun(captureCtx); captureErr != nil {
			log.Printf("codex[%s] keep account login after run: %v", req.ConversationID, captureErr)
		}
	}
	return err
}
