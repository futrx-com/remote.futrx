package compaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/project"
	serviceproject "github.com/futrx-com/remote.futrx.com/internal/service/project"
)

// Providers looks up a registered harness provider by ID. It is used to find
// the giver's compactor factory.
type Providers interface {
	Lookup(service.ProviderID) service.Provider
}

// ModelWindows reports a model's context window in tokens, given the project
// ID, container, provider and model. It returns 0 when the window is unknown.
type ModelWindows interface {
	ContextWindow(context.Context, string, string, service.ProviderID, string) (int, error)
}

// Projects looks up project metadata, used to find a project run's container
// when asking ModelWindows for the receiver's window.
type Projects interface {
	Get(context.Context, project.ID) (project.Meta, error)
}

// Accounts resolves the account a provider would actually use for a requested
// account ID. A handoff fails if the giver's account no longer resolves to itself.
type Accounts interface {
	Resolve(context.Context, service.ProviderID, string) (string, error)
}

// Progress announces to clients that a chat's handoff is compacting history
// from one provider to another. The returned function ends the announcement.
type Progress interface {
	BeginHandoffCompaction(chat.ID, chat.Provider, chat.Provider) func()
}

// Dependencies are the collaborators New uses. Providers is required. Without
// Windows (or Projects, for project runs) the receiver's window is unknown and
// the local capacity check is skipped. Nil Accounts skips the giver account
// check, and nil Progress skips progress announcements.
type Dependencies struct {
	Providers Providers
	Windows   ModelWindows
	Projects  Projects
	Accounts  Accounts
	Progress  Progress
}

// Service creates the Handoff operations that move chat history between
// harnesses. It holds only shared dependencies, so one Service serves every chat.
type Service struct{ deps Dependencies }

// Usage starts an accounting stream only for a native compaction that performs inference.
type Usage func(context.Context, chat.NativeSource) func(service.Event)

// Handoff is the state of one user send that may carry history to another
// harness: the giver's native snapshots, the candidates already tried, and
// whether the last prepared input may be retried after a native overflow. It
// is not safe for concurrent use.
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
	triedGiver        bool
	tailAfterSeq      int64
	tail              []conversation.Record
}

// New returns a Service that uses deps for every handoff it creates.
func New(deps Dependencies) *Service { return &Service{deps: deps} }

// NewHandoff creates an independent operation for one user send. Retries reuse
// its source snapshot; concurrent chats never share a child or a capacity decision.
func (s *Service) NewHandoff(usage Usage) *Handoff { return &Handoff{service: s, usage: usage} }

// Prepare reads before compacting. The only reasons to compact are a measured
// overflow on the actual outgoing prompt or a safe native rejection on delivery.
func (h *Handoff) Prepare(ctx context.Context, run chat.PreparedRun, dst *service.RunRequest, adapter service.HistoryInputAdapter) (string, string, error) {
	h.retryableDelivery = false
	h.receiver = configFor(adapter)
	recovering := run.Source == nil
	if recovering && (len(run.History.Records) == 0 || dst.RequireAccountHome) {
		return adapter.HistoryInput(run.History, dst.Prompt)
	}
	giver := dst.Provider
	var incoming json.RawMessage
	giverAccount := dst.AccountID
	if src := run.Source; src != nil {
		giver, giverAccount = src.Provider, src.AccountID
		var err error
		incoming, err = h.giverHistory(ctx, run, *dst)
		if err != nil {
			return "", "", err
		}
	}
	capacity := h.service.capacity(ctx, *dst, h.receiver)
	historyFor := func(items json.RawMessage) conversation.History {
		history := run.History
		history.Records = nil
		if len(items) > 0 {
			history.Records = []conversation.Record{{Kind: "handoff_context", Provider: string(giver), AccountID: giverAccount, Seq: history.ThroughSeq, Data: items}}
		}
		return history
	}
	render := func(history conversation.History, method string) (string, string, error) {
		dst.HistoryPrefix = ""
		input, _, err := adapter.HistoryInput(history, dst.Prompt)
		var staged string
		if len(history.Records) > 0 && h.receiver.NativeHistoryImport && errors.Is(err, service.ErrPromptTransportLimit) {
			dst.HistoryPrefix, _, err = service.PromptWithHistory(history, "")
			input, method = dst.Prompt, service.StagedContextDelivery
			staged = service.StagedHistoryPreamble + dst.HistoryPrefix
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
		history, method := run.History, service.PromptContextDelivery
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
		return "", "", service.ErrUnverifiedSession
	}
	if progress := h.service.deps.Progress; progress != nil {
		defer progress.BeginHandoffCompaction(run.ChatID, giver, dst.Provider)()
	}
	if !recovering && h.child != nil && !h.triedGiver {
		h.triedGiver = true
		snapshot, err := h.export(ctx, h.source, h.child.Compact)
		if err != nil && !compactionUnavailable(err) {
			return "", "", err
		}
		if err == nil {
			h.compacted = snapshot.Data
			incoming, err = appendRetained(h.compacted, h.tail)
			if err != nil {
				return "", "", err
			}
			input, method, err := render(historyFor(incoming), "native_context_v2")
			if !handoffTooLarge(err) {
				h.retryableDelivery = err == nil
				return input, method, err
			}
		}
	}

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
			return "", "", errNoHistoryFits
		}
		dst.ResumeID, dst.NativeCheckpoint, dst.HistoryPrefix = winner, "", ""
		dst.RestoreCompactedSession, dst.Fork = true, false
		return dst.Prompt, service.StagedContextDelivery, nil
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
	if err == nil && !h.incoming.hasHistory() {
		return "", "", errNoHistoryFits
	}
	h.retryableDelivery = err == nil
	return input, method, err
}

// A completed checkpoint covers only a prefix when the giver accepted or
// produced more data before an interruption. Read the remainder on demand.
func (h *Handoff) giverHistory(ctx context.Context, run chat.PreparedRun, dst service.RunRequest) (json.RawMessage, error) {
	src := *run.Source
	if h.service.deps.Accounts != nil {
		account, err := h.service.deps.Accounts.Resolve(ctx, src.Provider, src.AccountID)
		if err != nil {
			return nil, err
		}
		if account != src.AccountID {
			return nil, errors.New("the original handoff account is unavailable")
		}
	}
	if h.source != src {
		h.source = src
		h.child = h.service.newCompactor(dst, src)
		h.direct, h.compacted, h.incoming, h.tail = nil, nil, nil, nil
		h.retryCompacted, h.triedGiver = false, false
	}
	if h.child != nil && h.direct == nil {
		snapshot, err := readExport(ctx, src, h.child.Read, nil)
		if err != nil && !compactionUnavailable(err) {
			return nil, err
		}
		if err != nil {
			h.child = nil
		}
		h.direct = snapshot.Data
	}

	prefix := h.compacted
	after := max(src.NativeThroughSeq, run.History.AfterSeq)
	if h.direct == nil {
		if dst.RequireAccountHome {
			return nil, service.ErrUnverifiedSession
		}
		after = run.History.AfterSeq
	} else if prefix == nil {
		prefix = unseenNativeContext(h.direct, run.History, dst.Provider, dst.AccountID, run.FirstUnseenPrompt)
	}
	if after >= src.EvidenceSeq {
		h.tail = nil
		if prefix == nil {
			return nil, errors.New("no verified conversation history is available for this handoff")
		}
		return prefix, nil
	}
	if dst.RequireAccountHome {
		return nil, service.ErrUnverifiedSession
	}
	if h.tail == nil || h.tailAfterSeq != after {
		if run.ReadRetained == nil {
			return nil, errors.New("retained conversation history is unavailable")
		}
		tail, err := run.ReadRetained(ctx, after)
		if err != nil {
			return nil, err
		}
		if len(tail) == 0 {
			return nil, errors.New("cannot reconstruct the retained giver turn after its last native checkpoint")
		}
		h.tail, h.tailAfterSeq = tail, after
	}
	return appendRetained(prefix, h.tail)
}

// Append only the verified rows beyond the native boundary. Keep native
// entries and portable records in order through every reduction attempt.
func appendRetained(native json.RawMessage, tail []conversation.Record) (json.RawMessage, error) {
	if len(tail) == 0 {
		return native, nil
	}
	var rows []json.RawMessage
	if native != nil {
		if err := json.Unmarshal(native, &rows); err != nil {
			return nil, err
		}
	}
	for _, record := range tail {
		raw, err := json.Marshal(record)
		if err != nil {
			return nil, err
		}
		rows = append(rows, raw)
	}
	return json.Marshal(rows)
}

// newCompactor returns a Compactor for the giver's native session in src, run
// as a read-only fork with no approvals in dst's project, directory and
// instructions. It returns nil when src has no session or the giver's provider
// has no compactor factory.
func (s *Service) newCompactor(dst service.RunRequest, src chat.NativeSource) Compactor {
	if src.SessionID == "" {
		return nil
	}
	factory := configFor(s.deps.Providers.Lookup(src.Provider)).NewCompactor
	if factory == nil {
		return nil
	}
	return factory(service.RunRequest{
		Provider: src.Provider, AccountID: src.AccountID, Model: src.Model, ProjectID: dst.ProjectID, Cwd: dst.Cwd, Instructions: dst.Instructions,
		ConversationID: dst.ConversationID, NativeConversationID: src.ConversationID, ResumeID: src.SessionID,
		NativeCheckpoint: src.Checkpoint, Fork: true,
		Preferences: service.RunPreferences{SandboxPolicy: "readOnly", ApprovalPolicy: "never"},
	})
}

// export runs compact through readExport and returns the native-context
// receipt. When the handoff has a Usage hook, the run's events are reported to
// it for src so the inference is accounted.
func (h *Handoff) export(ctx context.Context, src chat.NativeSource, compact func(context.Context, func(service.Event)) error) (service.Event, error) {
	var observe func(service.Event)
	if h.usage != nil {
		observe = h.usage(ctx, src)
	}
	return readExport(ctx, src, compact, observe)
}

// compactOnReceiver has the receiver compact the incoming history in an
// isolated forked session and returns that session's ID. It probes the full
// history first, then shorter suffixes and finally an excerpt of the newest
// message, keeping the largest that compacts. It returns "" and no error when
// nothing fits. Each probe is a receiver run whose usage is accounted.
func (h *Handoff) compactOnReceiver(ctx context.Context, dst service.RunRequest, original json.RawMessage, historyFor func(json.RawMessage) conversation.History) (string, error) {
	history, err := newIncomingHistory(ctx, original)
	if err != nil {
		return "", err
	}
	src := chat.NativeSource{Provider: dst.Provider, AccountID: dst.AccountID, Model: dst.Model}
	compact := func(items json.RawMessage) (string, error) {
		req := dst
		prefix, _, err := service.PromptWithHistory(historyFor(items), "")
		if err != nil {
			return "", err
		}
		req.ContextOperation, req.HistoryPrefix, req.Prompt = service.CompactIncomingContext, prefix, ""
		req.Fork = req.ResumeID != ""
		req.InteractionResponses = nil
		receipt, err := h.export(ctx, src, func(ctx context.Context, emit func(service.Event)) error {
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

// capacity returns the token budget for req's receiver: cfg's tokenizer for the
// model and the model's context window. Missing dependencies or failed lookups
// leave the window at 0, which makes the budget unmeasured rather than failing.
func (s *Service) capacity(ctx context.Context, req service.RunRequest, cfg Config) receiverCapacity {
	var capacity receiverCapacity
	if cfg.Tokenizer != nil {
		capacity.codec = cfg.Tokenizer(req.Model)
	}
	if s.deps.Windows == nil {
		return capacity
	}
	var container string
	if req.ProjectID != "" {
		if s.deps.Projects == nil {
			return capacity
		}
		p, err := s.deps.Projects.Get(ctx, serviceproject.ID(req.ProjectID))
		if err != nil {
			return capacity
		}
		container = p.ContainerName
	}
	window, err := s.deps.Windows.ContextWindow(ctx, req.ProjectID, container, req.Provider, req.Model)
	if err == nil && window > 0 {
		capacity.window = int64(window)
	}
	return capacity
}

// NewDelivery returns a Delivery to observe the receiver run that uses the
// input Prepare just returned. Native overflows are only recovered when Prepare
// marked that input as retryable.
func (h *Handoff) NewDelivery() Delivery {
	return Delivery{retryable: h.retryableDelivery, isContextLimit: h.receiver.IsContextLimit}
}

// A native rejection advances the candidate only before any receiver work.
func (h *Handoff) RetryAfterOverflow(err error) bool {
	if !h.retryableDelivery || !errors.Is(err, service.ErrContextLimit) {
		return false
	}
	h.retryableDelivery = false
	if h.incoming != nil {
		h.incoming.reject()
	}
	h.retryCompacted = true
	return true
}
