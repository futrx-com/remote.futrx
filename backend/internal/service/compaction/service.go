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
	recovering := run.Source == nil
	if recovering && (len(run.History.Records) == 0 || dst.RequireAccountHome) {
		return adapter.HistoryInput(run.History, dst.Prompt)
	}
	giver := dst.Provider
	var incoming json.RawMessage
	if !recovering {
		exported, err := h.readGiver(ctx, *dst, *run.Source)
		if err != nil {
			return "", "", err
		}
		giver = run.Source.Provider
		incoming = unseenNativeContext(exported, run.History, dst.Provider, run.FirstUnseenPrompt)
	}
	capacity := h.service.capacity(ctx, *dst, h.receiver)
	historyFor := func(items json.RawMessage) conversation.History {
		history := run.History
		history.Records = nil
		if len(items) > 0 {
			history.Records = []conversation.Record{{Kind: "handoff_context", Provider: string(giver), Seq: history.ThroughSeq, Data: items}}
		}
		return history
	}
	render := func(history conversation.History, method string) (string, string, error) {
		dst.HistoryPrefix = ""
		input, _, err := adapter.HistoryInput(history, dst.Prompt)
		var staged string
		if len(history.Records) > 0 && h.receiver.NativeHistoryImport && errors.Is(err, harness.ErrPromptTransportLimit) {
			dst.HistoryPrefix, _, err = harness.PromptWithHistory(history, "")
			input, method = dst.Prompt, harness.StagedContextDelivery
			staged = harness.StagedHistoryPreamble + dst.HistoryPrefix
		}
		if err != nil {
			return "", "", err
		}
		occupied := run.ContextTokens
		if len(history.Records) == 0 && h.receiver.ProbeIncoming != nil {
			// The receiver can compact its prior history. Only reject the current
			// request up front if it exceeds the model window on its own.
			occupied = 0
		}
		var instructions string
		if occupied == 0 {
			instructions = dst.Instructions.Text()
		}
		err = capacity.check(occupied, instructions, staged, input)
		if errors.Is(err, errUnmeasured) {
			// The receiver decides whether an unmeasured candidate fits.
			err = nil
		}
		return input, method, err
	}
	// The current request must fit on its own, including turn/start limits.
	// Only retained history can be staged, reduced or trimmed.
	if _, _, err := render(historyFor(nil), directDelivery); err != nil {
		if !handoffTooLarge(err) {
			return "", "", err
		}
		return "", "", fmt.Errorf("current request does not fit the receiver: %w", err)
	}
	if !h.retryCompacted {
		history, method := run.History, harness.PromptContextDelivery
		if !recovering {
			history, method = historyFor(incoming), directDelivery
		}
		input, method, err := render(history, method)
		if err == nil {
			h.retryableDelivery = !dst.RequireAccountHome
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
		defer progress.BeginHandoffCompaction(run.ChatID, giver, dst.Provider)()
	}
	if !recovering && h.compacted == nil && !h.giverUnavailable {
		snapshot, err := h.export(ctx, h.source, h.child.Compact)
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		h.giverUnavailable = compactionUnavailable(err)
		if err != nil && !h.giverUnavailable {
			return "", "", err
		}
		h.compacted = snapshot.Data
	}
	if recovering || h.giverUnavailable {
		// Recovery uses the retained branch range. It starts after a verified
		// checkpoint when one exists, or at the beginning of the branch otherwise.
		needRows := h.incoming == nil || h.incomingAfterSeq != run.History.AfterSeq
		if recovering && (needRows || h.receiver.ProbeIncoming != nil) {
			var err error
			incoming, err = json.Marshal(run.History.Records)
			if err != nil {
				return "", "", err
			}
		}
		if h.receiver.ProbeIncoming != nil {
			winner, err := h.compactOnReceiver(ctx, *dst, incoming, historyFor)
			if err != nil {
				return "", "", err
			}
			if winner == "" {
				return render(historyFor(nil), "native_context_reduced")
			}
			dst.ResumeID, dst.NativeCheckpoint, dst.HistoryPrefix = winner, "", ""
			dst.RestoreCompactedSession, dst.Fork = true, false
			return dst.Prompt, harness.StagedContextDelivery, nil
		}
		if needRows {
			items, err := newIncomingHistory(ctx, incoming)
			if err != nil {
				return "", "", err
			}
			h.incoming, h.incomingAfterSeq = items, run.History.AfterSeq
		}
		input, method, err := h.incoming.fit(ctx, func(items json.RawMessage) (string, string, error) {
			return render(historyFor(items), "native_context_reduced")
		})
		h.retryableDelivery = err == nil && h.incoming.hasHistory()
		return input, method, err
	}
	return render(historyFor(h.compacted), "native_context_v2")
}

func (h *Handoff) readGiver(ctx context.Context, dst harness.RunRequest, src chat.NativeSource) (json.RawMessage, error) {
	if h.child == nil || h.source != src {
		child, err := h.service.newCompactor(ctx, dst, src)
		if err != nil {
			return nil, err
		}
		h.child, h.source, h.direct, h.compacted = child, src, nil, nil
		h.retryCompacted, h.giverUnavailable, h.incoming = false, false, nil
	}
	if h.direct == nil {
		snapshot, err := readExport(ctx, h.source, h.child.Read, nil)
		if err != nil {
			return nil, err
		}
		h.direct = snapshot.Data
	}
	return h.direct, nil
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

func (h *Handoff) export(ctx context.Context, src chat.NativeSource, compact func(context.Context, func(harness.Event)) error) (harness.Event, error) {
	var observe func(harness.Event)
	if h.usage != nil {
		observe = h.usage(ctx, src)
	}
	return readExport(ctx, src, compact, observe)
}

func (h *Handoff) compactOnReceiver(ctx context.Context, dst harness.RunRequest, original json.RawMessage, historyFor func(json.RawMessage) conversation.History) (string, error) {
	history, err := newIncomingHistory(ctx, original)
	if err != nil {
		return "", err
	}
	src := chat.NativeSource{Provider: dst.Provider, AccountID: dst.AccountID, Model: dst.Model}
	compact := func(items json.RawMessage) (string, error) {
		req := dst
		prefix, _, err := harness.PromptWithHistory(historyFor(items), "")
		if err != nil {
			return "", err
		}
		req.ContextOperation, req.HistoryPrefix, req.Prompt = harness.CompactIncomingContext, prefix, ""
		req.Fork = req.ResumeID != ""
		req.InteractionResponses = nil
		receipt, err := h.export(ctx, src, func(ctx context.Context, emit func(harness.Event)) error {
			return h.receiver.ProbeIncoming(ctx, req, emit)
		})
		if err != nil {
			return "", err
		}
		if receipt.SessionID == "" || receipt.SessionID == req.ResumeID {
			return "", errors.New("receiver did not export an isolated compacted session")
		}
		return receipt.SessionID, nil
	}
	return history.compactLargest(ctx, original, compact)
}
