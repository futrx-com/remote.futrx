package compaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	"github.com/futrx-com/remote.futrx.com/internal/service/project"
)

type Providers interface {
	Lookup(harness.ProviderID) harness.Provider
}
type ModelWindows interface {
	ContextWindow(context.Context, string, string, harness.ProviderID, string) (int, error)
}
type Projects interface {
	Get(context.Context, project.ID) (project.Meta, error)
}
type Accounts interface {
	Resolve(context.Context, harness.ProviderID, string) (string, error)
}
type Progress interface {
	BeginHandoffCompaction(chat.ID, chat.Provider, chat.Provider) func()
}

type Dependencies struct {
	Providers Providers
	Windows   ModelWindows
	Projects  Projects
	Accounts  Accounts
	Progress  Progress
}

type Service struct{ deps Dependencies }

func New(deps Dependencies) *Service { return &Service{deps: deps} }

// Usage starts an accounting stream only for a native compaction that performs inference.
type Usage func(context.Context, chat.NativeSource) func(harness.Event)

// NewHandoff creates an independent operation for one user send. Retries reuse
// its source snapshot; concurrent chats never share a child or a capacity decision.
func (s *Service) NewHandoff(usage Usage) *Handoff { return &Handoff{service: s, usage: usage} }

type Handoff struct {
	receiver          Config
	service           *Service
	usage             Usage
	source            chat.NativeSource
	child             Compactor
	direct, compacted json.RawMessage
	retryCompacted    bool
	retryableDelivery bool
	incoming          *incomingHistory
	incomingAfterSeq  int64
	giverUnavailable  bool
}

const directDelivery = "native_context_direct"

// Prepare reads before compacting. The only reasons to compact are a measured
// overflow on the actual outgoing prompt or a safe native rejection on delivery.
func (h *Handoff) Prepare(ctx context.Context, run chat.PreparedRun, dst *harness.RunRequest, adapter harness.HistoryInputAdapter) (string, string, error) {
	h.retryableDelivery = false
	h.receiver = configFor(adapter)
	if run.Source == nil {
		return adapter.HistoryInput(run.History, dst.Prompt)
	}
	if h.child == nil || h.source != *run.Source {
		child, err := h.service.newCompactor(ctx, *dst, *run.Source)
		if err != nil {
			return "", "", err
		}
		h.child, h.source, h.direct, h.compacted = child, *run.Source, nil, nil
		h.retryCompacted, h.giverUnavailable, h.incoming = false, false, nil
	}
	capacity := h.service.capacity(ctx, *dst, h.receiver)
	if h.direct == nil {
		items, err := readExport(ctx, h.source, h.child.Read, nil)
		if err != nil {
			return "", "", err
		}
		h.direct = items
	}
	unseen := func() json.RawMessage {
		return unseenNativeContext(h.direct, run.History, dst.Provider, run.FirstUnseenPrompt)
	}
	render := func(items json.RawMessage, method string) (string, string, error) {
		history := run.History
		history.Records = nil
		if len(items) > 0 {
			history.Records = []conversation.Record{{Kind: "handoff_context", Provider: string(h.source.Provider), Seq: history.ThroughSeq, Data: items}}
		}
		dst.HistoryPrefix = ""
		input, _, err := adapter.HistoryInput(history, dst.Prompt)
		var staged string
		if len(items) > 0 && h.receiver.NativeHistoryImport && errors.Is(err, harness.ErrPromptTransportLimit) {
			dst.HistoryPrefix, _, err = harness.PromptWithHistory(history, "")
			input, method = dst.Prompt, harness.StagedContextDelivery
			staged = harness.StagedHistoryPreamble + dst.HistoryPrefix
		}
		if err != nil {
			return "", "", err
		}
		var instructions string
		if run.ContextTokens == 0 {
			instructions = dst.Instructions.Text()
		}
		err = capacity.check(run.ContextTokens, instructions, staged, input)
		if errors.Is(err, errUnmeasured) {
			// The receiver decides whether an unmeasured candidate fits.
			err = nil
		}
		return input, method, err
	}
	// The current request must fit on its own, including turn/start limits.
	// Only retained history can be staged, reduced or trimmed.
	if _, _, err := render(nil, directDelivery); err != nil {
		if !handoffTooLarge(err) {
			return "", "", err
		}
		return "", "", fmt.Errorf("current request does not fit the receiver: %w", err)
	}
	if !h.retryCompacted {
		input, method, err := render(unseen(), directDelivery)
		if err == nil {
			h.retryableDelivery = true
			return input, method, nil
		}
		if !handoffTooLarge(err) {
			return "", "", err
		}
	}
	h.retryCompacted = true
	if dst.RequireAccountHome {
		return "", "", harness.ErrUnverifiedSession
	}
	if progress := h.service.deps.Progress; progress != nil {
		defer progress.BeginHandoffCompaction(run.ChatID, h.source.Provider, dst.Provider)()
	}
	if h.compacted == nil && !h.giverUnavailable {
		items, err := h.export(ctx, h.source, h.child.Compact)
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		h.giverUnavailable = compactionUnavailable(err)
		if err != nil && !h.giverUnavailable {
			return "", "", err
		}
		h.compacted = items
	}
	if h.giverUnavailable {
		if h.incoming == nil || h.incomingAfterSeq != run.History.AfterSeq {
			items, err := newIncomingHistory(ctx, unseen())
			if err != nil {
				return "", "", err
			}
			h.incoming, h.incomingAfterSeq = items, run.History.AfterSeq
		}
		input, method, err := h.incoming.fit(ctx, func(items json.RawMessage) (string, string, error) {
			return render(items, "native_context_reduced")
		})
		h.retryableDelivery = err == nil && h.incoming.hasHistory()
		return input, method, err
	}
	return render(h.compacted, "native_context_v2")
}

func (s *Service) newCompactor(ctx context.Context, dst harness.RunRequest, src chat.NativeSource) (Compactor, error) {
	if src.SessionID == "" {
		return nil, fmt.Errorf("%s has no retained native session at this handoff boundary", src.Provider)
	}
	sender := s.deps.Providers.Lookup(src.Provider)
	if sender == nil {
		return nil, fmt.Errorf("handoff giver %q is unavailable", src.Provider)
	}
	factory := configFor(sender).NewCompactor
	if factory == nil {
		return nil, fmt.Errorf("%s cannot export retained native context through its headless interface", src.Provider)
	}
	if s.deps.Accounts != nil {
		account, err := s.deps.Accounts.Resolve(ctx, src.Provider, src.AccountID)
		if err != nil {
			return nil, err
		}
		if account != src.AccountID {
			return nil, errors.New("the original handoff account is unavailable")
		}
	}
	return factory(harness.RunRequest{
		Provider: src.Provider, AccountID: src.AccountID, Model: src.Model, ProjectID: dst.ProjectID, Cwd: dst.Cwd, Instructions: dst.Instructions,
		ConversationID: dst.ConversationID, NativeConversationID: src.ConversationID, ResumeID: src.SessionID,
		NativeCheckpoint: src.Checkpoint, Fork: true,
		Preferences: harness.RunPreferences{SandboxPolicy: "readOnly", ApprovalPolicy: "never"},
	}), nil
}

func (h *Handoff) export(ctx context.Context, src chat.NativeSource, compact func(context.Context, func(harness.Event)) error) (json.RawMessage, error) {
	var observe func(harness.Event)
	if h.usage != nil {
		observe = h.usage(ctx, src)
	}
	return readExport(ctx, src, compact, observe)
}
