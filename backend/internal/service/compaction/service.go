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
	directDelivery    bool
}

const directDelivery = "native_context_direct"

// Prepare reads before compacting. The only reasons to compact are a measured
// overflow on the actual outgoing prompt or a safe native rejection on delivery.
func (h *Handoff) Prepare(ctx context.Context, run chat.PreparedRun, dst *harness.RunRequest, adapter harness.HistoryInputAdapter) (string, string, error) {
	h.directDelivery = false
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
	}
	capacity := h.service.capacity(ctx, *dst, h.receiver)
	historyFor := func(items json.RawMessage) conversation.History {
		history := run.History
		history.Records = []conversation.Record{{Kind: "handoff_context", Provider: string(h.source.Provider), Seq: history.ThroughSeq, Data: items}}
		return history
	}
	if h.direct == nil {
		items, err := readExport(ctx, h.source, h.child.Read, nil)
		if err != nil {
			return "", "", err
		}
		h.direct = items
	}
	unseen := unseenNativeContext(h.direct, run.History, dst.Provider, run.FirstUnseenPrompt)
	// A transport ceiling applies to turn/start, not to Codex's native history.
	render := func(items json.RawMessage) (string, string, error) {
		history := historyFor(items)
		input, _, err := adapter.HistoryInput(history, dst.Prompt)
		if errors.Is(err, harness.ErrPromptTransportLimit) && h.receiver.ImportHistory != nil {
			if _, _, err := adapter.HistoryInput(conversation.History{}, dst.Prompt); err != nil {
				return "", "", err
			}
			prefix, _, err := harness.PromptWithHistory(history, "")
			return dst.Prompt, prefix, err
		}
		return input, "", err
	}
	if !h.retryCompacted {
		input, prefix, err := render(unseen)
		if err != nil && !errors.Is(err, harness.ErrPromptTransportLimit) {
			return "", "", err
		}
		if err == nil && !capacity.exceeds(run.ContextTokens, prefix+input) {
			dst.HistoryPrefix = prefix
			h.directDelivery = true
			return input, directDelivery, nil
		}
	}
	if dst.RequireAccountHome {
		return "", "", harness.ErrUnverifiedSession
	}
	if h.compacted == nil {
		items, err := h.compact(ctx, run.ChatID, dst.Provider)
		if errors.Is(err, harness.ErrCompactionQuota) && h.receiver.ImportHistory != nil && ctx.Err() == nil {
			items, err = h.compactIncoming(ctx, run, *dst, unseen, capacity, historyFor)
		}
		if err != nil {
			return "", "", err
		}
		h.compacted = items
	}
	input, prefix, err := render(h.compacted)
	if err == nil && capacity.exceeds(run.ContextTokens, prefix+input) {
		return "", "", errors.New("native compacted handoff still exceeds the recipient's available context")
	}
	dst.HistoryPrefix = prefix
	return input, "native_context_v2", err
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
		Provider: src.Provider, AccountID: src.AccountID, Model: src.Model, ProjectID: dst.ProjectID, Cwd: dst.Cwd,
		ConversationID: dst.ConversationID, NativeConversationID: src.ConversationID, ResumeID: src.SessionID,
		NativeCheckpoint: src.Checkpoint, Fork: true,
		Preferences: harness.RunPreferences{SandboxPolicy: "readOnly", ApprovalPolicy: "never"},
	}), nil
}

func (h *Handoff) compact(ctx context.Context, id chat.ID, receiver chat.Provider) (json.RawMessage, error) {
	if progress := h.service.deps.Progress; progress != nil {
		finish := progress.BeginHandoffCompaction(id, h.source.Provider, receiver)
		defer finish()
	}
	var observe func(harness.Event)
	if h.usage != nil {
		observe = h.usage(ctx, h.source)
	}
	return readExport(ctx, h.source, h.child.Compact, observe)
}
