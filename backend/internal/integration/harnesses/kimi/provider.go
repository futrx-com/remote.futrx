package kimi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
)

var errHeadlessPlanMode = errors.New("Kimi Plan mode requires an interactive terminal. Select Default for Remote chat or use Kimi in the workspace terminal")

type Provider struct {
	accountAuthorizer     harnessauth.AccountAuthorizer
	projectPreparer       harness.ProjectPreparer
	credentialCollector   provisioning.CredentialCollector
	profile               provisioning.Profile
	credentialSyncTimeout time.Duration
}

func newProvider(
	projectPreparer harness.ProjectPreparer,
	credentialCollector provisioning.CredentialCollector,
	profile provisioning.Profile,
	credentialSyncTimeout time.Duration,
	accountAuthorizer harnessauth.AccountAuthorizer,
) *Provider {
	return &Provider{
		projectPreparer:       projectPreparer,
		accountAuthorizer:     accountAuthorizer,
		credentialCollector:   credentialCollector,
		profile:               profile.Clone(),
		credentialSyncTimeout: credentialSyncTimeout,
	}
}

func (p *Provider) ID() harness.ProviderID {
	return harness.ProviderKimi
}

func (p *Provider) Parser(req harness.RunRequest) harness.LineParser {
	return NewParser(req)
}

func (p *Provider) Run(ctx context.Context, req harness.RunRequest, emit func(harness.Event)) error {
	if err := harnessauth.RequireAccountUse(ctx, p.accountAuthorizer, harness.ProviderKimi, ""); err != nil {
		return err
	}
	if strings.TrimSpace(req.AccountID) != "" {
		return harnessauth.ErrAccountNotFound
	}
	if req.Mode == harness.RunModePlan {
		return errHeadlessPlanMode
	}
	if emit == nil {
		emit = func(harness.Event) {}
	}
	if req.Provider == "" {
		req.Provider = harness.ProviderKimi
	}
	// ACP forks the current head for compaction. Ordinary branch recovery
	// needs a historical turn cursor, which Kimi does not expose.
	if req.Fork && !req.ExportsContext() {
		req.ResumeID = ""
	}

	target, binary, err := p.prepareCommand(ctx, req, emit)
	if err != nil {
		return err
	}
	if err := harnessauth.RequireAccountUse(ctx, p.accountAuthorizer, harness.ProviderKimi, ""); err != nil {
		return err
	}
	containerName := target.ContainerName()
	if req.ExportsContext() {
		var result []byte
		result, err = exportKimiContext(ctx, target, binary, req)
		if err != nil {
			err = fmt.Errorf("Kimi did not complete its native compaction export: %w", err)
		}
		if err == nil {
			emit(harness.Event{Type: harness.EventNativeContext, Data: result})
			emit(harness.Event{Type: harness.EventRunCompleted})
		}
	} else {
		cmd := kimiPrintCommand(ctx, target, binary, req, p.args(req))
		// A resume hint identifies the session even if Kimi exits with a context
		// error. Only a successful exit confirms the completion inferred from it.
		var completion *harness.Event
		err = harnessruntime.RunProcess(ctx, cmd, p.Parser(req), func(event harness.Event) {
			if event.Type == harness.EventRunCompleted {
				completion = &event
				return
			}
			emit(event)
		}, harnessruntime.ProcessOptions{
			Name:           "kimi",
			LogID:          req.ConversationID,
			Provider:       harness.ProviderKimi,
			ConversationID: req.ConversationID,
		})
		if completion != nil && err == nil && ctx.Err() == nil {
			emit(*completion)
		}
	}
	if err != nil && kimiContextOverflow(harnessruntime.ErrorStderr(err)) {
		return harness.ErrContextLimit
	}
	if err == nil && containerName != "" && p.credentialCollector != nil {
		syncCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
		defer cancel()
		if syncErr := p.credentialCollector.SyncFromContainer(syncCtx, containerName, p.profile.Credentials); syncErr != nil {
			log.Printf("kimi[%s] sync auth from %s: %v", req.ConversationID, containerName, syncErr)
		}
	}
	return err
}

func kimiContextOverflow(stderr string) bool {
	line, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	diagnostic, ok := strings.CutPrefix(line, "error: failed to run prompt: ")
	diagnostic = strings.TrimPrefix(diagnostic, "compaction.failed: ")
	return (ok && strings.HasPrefix(diagnostic, "APIContextOverflowError:")) || compaction.LimitDiagnostic(line)
}
