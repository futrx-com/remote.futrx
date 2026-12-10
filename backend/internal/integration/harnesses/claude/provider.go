package claude

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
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
	return harness.ProviderClaude
}

func (p *Provider) Parser(req harness.RunRequest) harness.LineParser {
	return NewParser(req)
}

func (p *Provider) Run(ctx context.Context, req harness.RunRequest, emit func(harness.Event)) error {
	if req.NativeCheckpoint != "" && (!req.Fork || req.ResumeID == "") {
		return fmt.Errorf("Claude native checkpoint requires a source session and fork")
	}
	if req.NativeCheckpoint != "" {
		req.TrackInputAcceptance = true
	}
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
		req.Provider = harness.ProviderClaude
	}

	target, binary, err := p.prepareCommand(ctx, req, emit, run)
	if err != nil {
		return err
	}
	containerName := target.ContainerName()
	if req.RequireAccountHome {
		if err := harnessruntime.VerifyAccountSession(ctx, req.Provider, req.ResumeID, containerName, run.hostHome, run.containerHome); err != nil {
			return err
		}
	}
	args, cleanup, err := p.runArgs(ctx, target, req)
	if err != nil {
		return err
	}
	if cleanup != nil {
		defer cleanup()
	}
	missingSession := false
	missingCheckpoint := false
	inputStarted := false
	runEmit := func(event harness.Event) {
		switch event.Type {
		case harness.EventInputAccepted, harness.EventAssistantTextDelta, harness.EventToolStarted, harness.EventReasoningDelta:
			inputStarted = true
		}
		if req.ResumeID != "" && event.Type == harness.EventRunFailed && isMissingSessionMessage(event.Message, req.ResumeID) {
			missingSession = true
		}
		if event.Type == harness.EventRunFailed && isUnavailableCheckpointMessage(event.Message, req.NativeCheckpoint) {
			missingCheckpoint = true
		}
		emit(event)
	}
	opts := harnessruntime.ProcessOptions{Name: "claude", LogID: req.ConversationID, Provider: req.Provider, ConversationID: req.ConversationID}
	if req.ExportsContext() {
		err = exportClaudeContext(ctx, target, binary, req, args, runEmit, opts)
	} else {
		cmd := target.Command(ctx, binary, args...)
		cmd.Stdin = strings.NewReader(req.Prompt)
		err = harnessruntime.RunProcess(ctx, cmd, p.Parser(req), runEmit, opts)
	}
	if !inputStarted && (missingCheckpoint || isUnavailableCheckpointMessage(harnessruntime.ErrorStderr(err), req.NativeCheckpoint)) {
		return fmt.Errorf("%w: Claude cannot fork at the selected message", harness.ErrNativeCheckpointUnavailable)
	}
	if !inputStarted && req.ResumeID != "" && (missingSession || isMissingSessionMessage(harnessruntime.ErrorStderr(err), req.ResumeID)) {
		return fmt.Errorf("%w: Claude cannot resume the selected session", harness.ErrSessionNotFound)
	}
	// An isolated account run refreshes only its private home. Pull that exact
	// home back from a project container, then offer it to the matching vault
	// record without changing another chat's credential files.
	if run != nil {
		credentialTouched := err == nil && containerName == ""
		if err == nil && containerName != "" && p.credentialCollector != nil {
			syncCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
			if syncErr := p.credentialCollector.SyncFromContainer(syncCtx, containerName, run.credentials); syncErr != nil {
				log.Printf("claude[%s] sync isolated auth from %s: %v", req.ConversationID, containerName, syncErr)
			}
			cancel()
			credentialTouched = true
		}
		if credentialTouched {
			credential, readErr := run.hostCredential()
			if readErr != nil {
				log.Printf("claude[%s] read isolated account login: %v", req.ConversationID, readErr)
			} else {
				captureCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
				if captureErr := p.accounts.CaptureRunCredential(captureCtx, run.saved, credential); captureErr != nil {
					log.Printf("claude[%s] keep isolated account login after run: %v", req.ConversationID, captureErr)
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
		if syncErr := p.credentialCollector.SyncFromContainer(syncCtx, containerName, p.profile.Credentials); syncErr != nil {
			log.Printf("claude[%s] sync auth from %s: %v", req.ConversationID, containerName, syncErr)
		}
		// Check the host login even when the copy failed: one of the two
		// files may already have been replaced.
		hostLoginTouched = true
	}
	// A login copied back from a project container is untrusted: the account
	// service saves it only once it validates as the active account.
	if hostLoginTouched && p.accounts != nil {
		captureCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
		defer cancel()
		if captureErr := p.accounts.CaptureAfterRun(captureCtx); captureErr != nil {
			log.Printf("claude[%s] keep account login after run: %v", req.ConversationID, captureErr)
		}
	}
	return err
}

// Keep recovery narrow: authentication/tool/model errors mentioning a missing
// resource must not silently launch a new native session.
func isMissingSessionMessage(message, sessionID string) bool {
	return sessionID != "" && strings.Contains(message, "No conversation found with session ID: "+sessionID)
}

func isUnavailableCheckpointMessage(message, checkpoint string) bool {
	if checkpoint == "" {
		return false
	}
	if strings.Contains(message, "No message found with message.uuid of: "+checkpoint) {
		return true
	}
	// Older CLIs reject an unsupported flag before launching the run. Never
	// retry by dropping just the boundary: that would restore discarded turns.
	return strings.Contains(message, "unknown option '--resume-session-at")
}
