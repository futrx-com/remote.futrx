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
		h.retryCompacted = false
	}
	capacity := h.service.capacity(ctx, *dst, h.receiver)
	if h.direct == nil {
		items, err := readExport(ctx, h.source, h.child.Read, nil)
		if err != nil {
			return "", "", err
		}
		h.direct = items
	}
	unseen := unseenNativeContext(h.direct, run.History, dst.Provider, run.FirstUnseenPrompt)
	// Only history can bypass the turn/start character limit.
	if h.receiver.NativeHistoryImport {
		if _, _, err := adapter.HistoryInput(conversation.History{}, dst.Prompt); err != nil {
			return "", "", err
		}
	}
	render := func(items json.RawMessage, method string) (string, string, error) {
		history := run.History
		history.Records = []conversation.Record{{Kind: "handoff_context", Provider: string(h.source.Provider), Seq: history.ThroughSeq, Data: items}}
		dst.HistoryPrefix = ""
		input, _, err := adapter.HistoryInput(history, dst.Prompt)
		if h.receiver.NativeHistoryImport && errors.Is(err, harness.ErrPromptTransportLimit) {
			dst.HistoryPrefix, _, err = harness.PromptWithHistory(history, "")
			return dst.Prompt, harness.StagedContextDelivery, err
		}
		return input, method, err
	}
	if !h.retryCompacted {
		input, method, err := render(unseen, directDelivery)
		if err == nil && !capacity.exceeds(run.ContextTokens, dst.HistoryPrefix+input) {
			h.directDelivery = true
			return input, method, nil
		}
		if err != nil && !errors.Is(err, harness.ErrPromptTransportLimit) {
			return "", "", err
		}
	}
	if dst.RequireAccountHome {
		return "", "", harness.ErrUnverifiedSession
	}
	if progress := h.service.deps.Progress; progress != nil {
		defer progress.BeginHandoffCompaction(run.ChatID, h.source.Provider, dst.Provider)()
	}
	if h.compacted == nil {
		items, err := h.export(ctx, h.source, h.child.Compact)
		if errors.Is(err, harness.ErrCompactionQuota) && h.receiver.NativeHistoryImport && ctx.Err() == nil {
			err = h.compactIncoming(ctx, run, dst, unseen, capacity)
			return dst.Prompt, harness.StagedContextDelivery, err
		}
		if err != nil {
			return "", "", err
		}
		h.compacted = items
	}
	input, method, err := render(h.compacted, "native_context_v2")
	if err == nil && capacity.exceeds(run.ContextTokens, dst.HistoryPrefix+input) {
		return "", "", errors.New("native compacted handoff still exceeds the recipient's available context")
	}
	return input, method, err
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
