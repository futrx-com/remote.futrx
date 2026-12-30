package service

import (
	"context"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
)

// providerAttempt contains the inputs for one provider invocation. The caller
// passes the prepared history explicitly again when a missing session is retried.
type providerAttempt struct {
	service  *Service
	provider harnessservice.Provider
	input    StartInput
	meta     ChatMeta
	ledger   ledgerRun
	request  harnessservice.RunRequest
	handoff  *Handoff
	// started is set once the attempt starts the provider's CLI; an error
	// before then is Remote refusing the message, not the CLI exiting.
	started bool
}

// setupVerifier verifies a project's setup after a repair run. The project
// service implements it.
type setupVerifier interface {
	VerifySetup(context.Context, project.ID) (project.Meta, error)
}

// execute runs the provider once with the prepared history. It delivers the
// history through the handoff, tracks whether the provider accepted the
// input, and verifies a setup repair before reporting its completion.
func (attempt *providerAttempt) execute(
	ctx context.Context,
	prepared chat.PreparedRun,
	emit func(ChatEvent),
) (runErr error) {
	attempt.started = false
	rnr := attempt.service
	id, meta := attempt.input.ChatID, attempt.meta
	request := attempt.request
	providerID := request.Provider
	var tracking *runDelivery
	if rnr.conversationRuntime != nil {
		tracking = &runDelivery{store: rnr.conversationRuntime, run: prepared.RunReference, nativeID: request.ResumeID}
		defer func() {
			if persistenceErr := rnr.hub.PersistenceError(id); persistenceErr != nil {
				runErr = errors.Join(runErr, persistenceErr)
			}
			runErr = tracking.finish(context.WithoutCancel(ctx), ctx.Err(), runErr)
		}()
	}
	if persistenceErr := rnr.hub.PersistenceError(id); persistenceErr != nil {
		return persistenceErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if rnr.accountAccess != nil {
		if _, err := rnr.accountAccess.Resolve(ctx, providerID, meta.AccountID); err != nil {
			return err
		}
	}
	rnr.audit.recordAccountUse(ctx, attempt.input, meta, providerID, attempt.ledger.runID)
	relay := runEventRelay{
		store: rnr.store, meter: rnr.meter, ctx: ctx, chatID: id, providerID: providerID,
		ledger: attempt.ledger, emit: emit,
	}

	if rnr.conversationRuntime != nil && request.Overrides != nil {
		// Native sessions contain previous instructions and tools. Rebuild only
		// the visible messages, even after changing providers.
		if request.ResumeID != "" || request.Fork || request.NativeCheckpoint != "" {
			return run.ErrCLIOverrides
		}
		events, err := rnr.store.ReadEvents(ctx, id)
		if err != nil {
			return err
		}
		// The user event of this turn has already been saved.
		for n, e := range events {
			if e.TurnID == attempt.ledger.runID {
				events = events[:n]
				break
			}
		}
		request.Prompt = promptWithVisibleHistory(events, request.Prompt)
		if err = rnr.conversationRuntime.RecordRunInput(ctx, prepared.RunReference, harnessservice.PromptContextDelivery); err != nil {
			return err
		}
	} else if rnr.conversationRuntime != nil {
		adapter, ok := attempt.provider.(harnessservice.HistoryInputAdapter)
		if !ok {
			return errors.New(string(providerID) + " does not implement conversation history delivery")
		}
		if prepared.ImportedTurn != nil {
			owner, err := rnr.audit.importedAccount(ctx, prepared)
			if err != nil {
				return err
			}
			if owner != "" && owner != prepared.AccountID {
				source := prepared.Source
				if source != nil && source.Provider == prepared.Provider && source.AccountID == owner && source.EvidenceSeq > prepared.History.AfterSeq {
					return run.ErrHandoffFromImportOwner
				}
				return harness.ErrUnverifiedSession
			}
			if prepared.ImportedTurn.CannotFork {
				return harness.ErrUnverifiedSession
			}
			request.RequireAccountHome = owner == ""
		}
		var method string
		var err error
		request.Prompt, method, err = attempt.handoff.Prepare(ctx, prepared, &request, adapter)
		if err != nil {
			return err
		}
		if err = rnr.conversationRuntime.RecordRunInput(ctx, prepared.RunReference, method); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	var completion *harnessservice.Event
	delivery := attempt.handoff.NewDelivery()
	request.TrackInputAcceptance = tracking != nil
	attempt.started = true
	runErr = attempt.provider.Run(runCtx, request, func(event harnessservice.Event) {
		if request.Overrides != nil {
			// A temporary thread must never be resumed, forked or exported.
			if event.Type == harnessservice.EventSessionUpdated {
				return
			}
			event.SessionID, event.NativeCheckpoint = "", ""
		}
		event = withDefaultProvider(event, providerID)
		if event.AccountID == "" {
			event.AccountID = meta.AccountID
		}
		if delivery.Observe(event) {
			rnr.meter.recordRunUsage(ctx, attempt.ledger, event)
			return
		}
		if tracking != nil {
			tracking.observe(context.WithoutCancel(ctx), event)
			if tracking.acceptanceErr != nil {
				cancelRun()
			}
		}
		if meta.SetupRepair && event.Type == harnessservice.EventRunCompleted {
			completion = &event
			return
		}
		relay.forward(event)
	})
	if err := delivery.Result(ctx, runErr); err != nil {
		return err
	}
	if runErr == nil && meta.SetupRepair {
		verifier, ok := rnr.projects.(setupVerifier)
		if !ok {
			runErr = errors.New("project setup verifier unavailable")
		} else {
			_, runErr = verifier.VerifySetup(ctx, project.ID(meta.ProjectID))
		}
	}
	if completion != nil {
		if runErr != nil {
			// The provider spent these tokens even when setup still fails.
			// Keep its completion for accounting, with a failed turn status
			// and a platform result instead of the agent's success summary.
			completion.Status = "failed"
			relay.emit = func(event ChatEvent) {
				if event.Type == "complete" {
					event.NotificationSummary = "Automatic setup repair did not pass verification. Open the repair chat for details."
				}
				emit(event)
			}
		}
		relay.forward(*completion)
	}
	relay.finish()
	return runErr
}
