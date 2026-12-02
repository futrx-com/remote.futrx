package claude

import (
	"context"
	"fmt"
	"strings"
	"time"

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
	subscription := harnessruntime.SubscriptionRun{
		Provider: p.ID(), Accounts: p.accounts, Collector: p.credentialCollector,
		SyncTimeout: p.credentialSyncTimeout, Profile: p.profile,
	}
	return subscription.Run(ctx, req, emit, newAccountRun, p.execute)
}

func (p *Provider) execute(ctx context.Context, req harness.RunRequest, emit func(harness.Event), run *harnessruntime.AccountHome) (string, error) {
	cmd, containerName, err := p.buildCmdForAccount(ctx, req, p.args(req), emit, run)
	if err != nil {
		return "", err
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
	err = harnessruntime.RunProcess(ctx, cmd, p.Parser(req), runEmit, harnessruntime.ProcessOptions{
		Name:           "claude",
		LogID:          req.ConversationID,
		Provider:       harness.ProviderClaude,
		ConversationID: req.ConversationID,
	})
	if !inputStarted && (missingCheckpoint || isUnavailableCheckpointMessage(harnessruntime.ErrorStderr(err), req.NativeCheckpoint)) {
		return "", fmt.Errorf("%w: Claude cannot fork at the selected message", harness.ErrNativeCheckpointUnavailable)
	}
	if !inputStarted && req.ResumeID != "" && (missingSession || isMissingSessionMessage(harnessruntime.ErrorStderr(err), req.ResumeID)) {
		return "", fmt.Errorf("%w: Claude cannot resume the selected session", harness.ErrSessionNotFound)
	}
	return containerName, err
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
