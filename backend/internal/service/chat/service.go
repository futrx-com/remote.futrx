package chat

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	permission "github.com/futrx-com/remote.futrx.com/internal/rbac"
	"github.com/futrx-com/remote.futrx.com/internal/service/audit"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/service/harness/module"
)

type Service struct {
	accountAccess    AccountAccess
	selectionMu      sync.Mutex
	authorizer       Authorizer
	audit            audit.Recorder
	repo             Repository
	transcriptEvents TranscriptEventSource
	transcriptWindow TranscriptEventWindowSource
	transcriptReader TranscriptReader
	transcriptSearch TranscriptSearchSource
	branchForker     BranchForker
	branchRewinder   BranchRewinder
	copiedEvents     CopiedEventAppender
	projects         ProjectResolver
	tmux             TmuxResolver
	runs             RunController
	sessions         SessionPolicy
	providers        ProviderPolicy
}

// SessionPolicy supplies provider-native behavior from the agent module
// catalog without coupling chat orchestration to concrete adapters.
type SessionPolicy interface {
	SupportsNativeFork(provider string) bool
}

type ProviderPolicy interface {
	HasProvider(provider string) bool
	SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool
}

type defaultProviderPolicy interface {
	DefaultProvider(scope harnessmodule.ExecutionScope) harness.ProviderID
}

// Option configures an optional chat-service collaborator.
type Option func(*Service)

// WithCopiedEventAppender preserves copied history without raising the side
// effects reserved for newly produced events.
func WithCopiedEventAppender(appender CopiedEventAppender) Option {
	return func(service *Service) {
		service.copiedEvents = appender
	}
}

func WithSessionPolicy(policy SessionPolicy) Option {
	return func(service *Service) {
		service.sessions = policy
	}
}

func WithProviderPolicy(policy ProviderPolicy) Option {
	return func(service *Service) {
		service.providers = policy
	}
}

// WithAudit records chat creation and deletion. Deleting a chat destroys its
// event log, so it belongs in the trail even though chats hold no secrets.
func WithAudit(recorder audit.Recorder) Option {
	return func(s *Service) { s.audit = audit.RecorderOrNop(recorder) }
}

func New(
	repo Repository,
	projects ProjectResolver,
	tmux TmuxResolver,
	runs RunController,
	options ...Option,
) *Service {
	service := &Service{
		repo:       repo,
		authorizer: permission.SystemOnlyAuthorizer{},
		projects:   projects,
		tmux:       tmux,
		runs:       runs,
		audit:      audit.Nop{},
	}
	for _, option := range options {
		if option != nil {
			option(service)
		}
	}
	return service
}

func (s *Service) recordChat(ctx context.Context, action string, meta Meta, id ID, err error) {
	if s == nil || s.audit == nil {
		return
	}
	target := audit.Target{Type: audit.TargetChat, ID: string(id), Name: meta.Title}
	entryMeta := audit.Meta{}
	if meta.ProjectID != "" {
		entryMeta["projectId"] = string(meta.ProjectID)
	}
	s.audit.Record(ctx, audit.Result(action, target, entryMeta, err))
}

func (s *Service) List(ctx context.Context) ([]Meta, error) {
	metas, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range metas {
		metas[i] = s.withRunning(metas[i])
	}
	return metas, nil
}

func (s *Service) Get(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, ErrInvalidID
	}
	meta, err := s.repo.Get(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	return s.withRunning(meta), nil
}

func (s *Service) Create(ctx context.Context, in CreateInput) (Meta, error) {
	if err := s.requireCreate(ctx, in.ProjectID); err != nil {
		return Meta{}, err
	}
	meta, err := s.create(ctx, in)
	s.recordChat(ctx, audit.ActionChatCreate, meta, meta.ID, err)
	return meta, err
}

func (s *Service) create(ctx context.Context, in CreateInput) (Meta, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "New chat"
	}

	mode := in.Mode
	if mode == "" {
		mode = "default"
	}
	provider, ok := s.providerForScope(in.Provider, in.ProjectID)
	if !ok {
		return Meta{}, ErrInvalidProvider
	}

	if err := s.requireAccount(ctx, provider, in.AccountID); err != nil {
		return Meta{}, err
	}
	cwd := strings.TrimSpace(in.Cwd)
	if cwd == "" && in.ProjectID != "" && s.projects != nil {
		projectCwd, err := s.projects.WorkspaceForProject(ctx, in.ProjectID)
		if err != nil {
			return Meta{}, err
		}
		cwd = projectCwd
	}

	if cwd == "" && in.TmuxSession != "" && s.tmux != nil {
		if !s.tmux.ValidName(in.TmuxSession) {
			return Meta{}, ErrInvalidTmuxSession
		}
		if tmuxCwd, err := s.tmux.Cwd(ctx, in.TmuxSession); err == nil {
			cwd = tmuxCwd
		}
	}

	meta, err := s.repo.Create(ctx, Meta{
		Title:           title,
		Provider:        provider,
		AccountID:       strings.TrimSpace(in.AccountID),
		TmuxSession:     in.TmuxSession,
		Cwd:             cwd,
		Model:           in.Model,
		Mode:            mode,
		ReasoningEffort: NormalizeReasoningEffort(in.ReasoningEffort),
		ServiceTier:     NormalizeServiceTier(in.ServiceTier),
		ApprovalPolicy:  NormalizeApprovalPolicy(in.ApprovalPolicy),
		SandboxPolicy:   NormalizeSandboxPolicy(in.SandboxPolicy),
		ProjectID:       in.ProjectID,
		SelectedSkills:  NormalizeSelectedSkills(in.SelectedSkills, provider),
	})
	if err != nil {
		return Meta{}, err
	}
	return s.withRunning(meta), nil
}

// Fork preserves the current metadata and visible history. Branch-capable
// stores share a retained prefix; next-run preparation selects a safe native
// checkpoint when available. Legacy repositories retain the copied-history path.
func (s *Service) Fork(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, ErrInvalidID
	}
	src, err := s.repo.Get(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	if err := s.requireCreate(ctx, src.ProjectID); err != nil {
		return Meta{}, err
	}
	if err := s.requireAccount(ctx, src.Provider, src.AccountID); err != nil {
		return Meta{}, err
	}
	if !s.validProviderScope(src.Provider, src.ProjectID) {
		return Meta{}, ErrInvalidProvider
	}
	title := strings.TrimSpace(src.Title)
	if title == "" {
		title = "Untitled"
	}

	// Only pend a fork if there is a session to fork from; otherwise the copy
	// just starts fresh on first prompt. TmuxSession is intentionally not
	// copied — a fork must not hijack the parent's terminal.
	sessions := src.SessionSnapshot()
	nativeFork := s.sessions != nil && s.sessions.SupportsNativeFork(string(src.Provider))
	forkPending := nativeFork && src.SessionID(src.Provider) != ""
	if !nativeFork {
		delete(sessions, src.Provider)
	}
	forkMeta := Meta{
		Title:           title + " (fork)",
		Provider:        src.Provider,
		AccountID:       src.AccountID,
		Sessions:        sessions,
		Cwd:             src.Cwd,
		Model:           src.Model,
		Mode:            src.Mode,
		ReasoningEffort: src.ReasoningEffort,
		ServiceTier:     src.ServiceTier,
		ApprovalPolicy:  NormalizeApprovalPolicy(src.ApprovalPolicy),
		SandboxPolicy:   NormalizeSandboxPolicy(src.SandboxPolicy),
		ProjectID:       src.ProjectID,
		SelectedSkills:  src.SelectedSkills,
		ForkPending:     forkPending,
	}
	forkMeta.NormalizeSessions()
	if s.branchForker != nil {
		// A new branch starts a new native session. Its first run receives the
		// retained conversation through the harness's history adapter.
		forkMeta.ClearSessionIDs()
		forkMeta.ForkPending = false
		forked, err := s.branchForker.ForkChat(ctx, id, forkMeta, -1)
		return s.withRunning(forked), err
	}
	events, err := s.repo.ReadEvents(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	forked, err := s.repo.Create(ctx, forkMeta)
	if err != nil {
		return Meta{}, err
	}

	// Copy the visible history so the fork opens on the same conversation.
	// Zero seq so the store assigns fresh, monotonic sequence numbers.
	for _, ev := range events {
		ev.Seq = 0
		if _, err := s.appendCopiedEvent(ctx, forked.ID, ev); err != nil {
			return Meta{}, err
		}
	}

	return s.withRunning(forked), nil
}

func (s *Service) appendCopiedEvent(ctx context.Context, id ID, event Event) (Event, error) {
	if s.copiedEvents != nil {
		return s.copiedEvents.AppendCopiedEvent(ctx, id, event)
	}
	return s.repo.AppendEvent(ctx, id, event)
}

func (s *Service) Update(ctx context.Context, id ID, in UpdateInput) (Meta, error) {
	// Serialize selections so the authorization preflight and update see the
	// same provider/account pair. Run-side credential checks remain independent.
	s.selectionMu.Lock()
	defer s.selectionMu.Unlock()
	if !ValidID(id) {
		return Meta{}, ErrInvalidID
	}

	var nextProvider Provider
	if in.Provider != nil {
		current, err := s.repo.Get(ctx, id)
		if err != nil {
			return Meta{}, err
		}
		var valid bool
		nextProvider, valid = s.providerForScope(*in.Provider, current.ProjectID)
		if !valid {
			return Meta{}, ErrInvalidProvider
		}
	}

	if in.Provider != nil || in.AccountID != nil {
		current, err := s.repo.Get(ctx, id)
		if err != nil {
			return Meta{}, err
		}
		selectedProvider, selectedID := current.Provider, current.AccountID
		if in.Provider != nil && nextProvider != current.Provider {
			selectedProvider = nextProvider
			selectedID = ""
		}
		if in.AccountID != nil {
			selectedID = strings.TrimSpace(*in.AccountID)
		}
		if err := s.requireAccount(ctx, selectedProvider, selectedID); err != nil {
			return Meta{}, err
		}
	}

	meta, err := s.repo.Update(ctx, id, func(m *Meta) {
		if in.Title != nil {
			m.Title = strings.TrimSpace(*in.Title)
		}
		if in.Cwd != nil {
			m.Cwd = *in.Cwd
		}
		if in.Provider != nil {
			if nextProvider != m.Provider {
				m.SelectedSkills = nil
				m.AccountID = ""
			}
			m.Provider = nextProvider
		}
		if in.AccountID != nil {
			nextAccountID := strings.TrimSpace(*in.AccountID)
			if nextAccountID != m.AccountID {
				// Provider sessions can be account-bound. Keep the visible chat
				// history, but start a fresh provider session after any account
				// selection change, including pinning an account after using the
				// provider default implicitly.
				m.SetSessionID(m.Provider, "")
				m.ForkPending = false
			}
			m.AccountID = nextAccountID
		}
		if in.Model != nil {
			m.Model = *in.Model
		}
		if in.Mode != nil {
			m.Mode = *in.Mode
		}
		if in.ReasoningEffort != nil {
			m.ReasoningEffort = NormalizeReasoningEffort(*in.ReasoningEffort)
		}
		if in.ServiceTier != nil {
			m.ServiceTier = NormalizeServiceTier(*in.ServiceTier)
		}
		if in.ApprovalPolicy != nil {
			m.ApprovalPolicy = NormalizeApprovalPolicy(*in.ApprovalPolicy)
		}
		if in.SandboxPolicy != nil {
			m.SandboxPolicy = NormalizeSandboxPolicy(*in.SandboxPolicy)
		}
		if in.SelectedSkills != nil {
			m.SelectedSkills = NormalizeSelectedSkills(*in.SelectedSkills, m.Provider)
		}
	})
	if err != nil {
		return Meta{}, err
	}
	return s.withRunning(meta), nil
}

func (s *Service) validProviderScope(provider Provider, projectID ProjectID) bool {
	if s.providers == nil {
		return true
	}
	if !s.providers.HasProvider(string(provider)) {
		return false
	}
	scope := harnessmodule.ScopeHost
	if projectID != "" {
		scope = harnessmodule.ScopeProject
	}
	return s.providers.SupportsScope(string(provider), scope)
}

func (s *Service) providerForScope(input Provider, projectID ProjectID) (Provider, bool) {
	scope := harnessmodule.ScopeHost
	if projectID != "" {
		scope = harnessmodule.ScopeProject
	}
	normalized := harness.NormalizeProviderID(string(input))
	if normalized == "" {
		normalized = ProviderCodex
		if defaults, ok := s.providers.(defaultProviderPolicy); ok {
			normalized = defaults.DefaultProvider(scope)
		}
	}
	if !harness.ValidProviderID(normalized) || !s.validProviderScope(normalized, projectID) {
		return "", false
	}
	return normalized, true
}

func (s *Service) MarkRead(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, ErrInvalidID
	}
	meta, err := s.repo.Update(ctx, id, func(m *Meta) {
		m.LastReadAt = m.LastMessageAt
	})
	if err != nil {
		return Meta{}, err
	}
	return s.withRunning(meta), nil
}

func (s *Service) MarkUnread(ctx context.Context, id ID) (Meta, error) {
	if !ValidID(id) {
		return Meta{}, ErrInvalidID
	}
	meta, err := s.repo.Update(ctx, id, func(m *Meta) {
		if m.LastMessageAt > 0 {
			m.LastReadAt = m.LastMessageAt - 1
		} else {
			m.LastReadAt = 0
		}
	})
	if err != nil {
		return Meta{}, err
	}
	return s.withRunning(meta), nil
}

func (s *Service) withRunning(meta Meta) Meta {
	if s.runs != nil {
		meta.Running = s.runs.IsRunning(meta.ID)
	}
	return meta
}

func (s *Service) Delete(ctx context.Context, id ID) error {
	return s.DeleteThen(ctx, id, nil)
}

// DeleteThen runs a success hook before a previously staged run can start.
func (s *Service) DeleteThen(ctx context.Context, id ID, after func()) error {
	existing, _ := s.repo.Get(ctx, id)
	mutate := func() error {
		err := s.delete(ctx, id)
		if err == nil && after != nil {
			after()
		}
		return err
	}
	var err error
	if gate, ok := s.runs.(interface{ MutateLifecycle(ID, func() error) error }); ok {
		err = gate.MutateLifecycle(id, mutate)
	} else {
		err = mutate()
	}
	s.recordChat(ctx, audit.ActionChatDelete, existing, id, err)
	return err
}

func (s *Service) delete(ctx context.Context, id ID) error {
	if !ValidID(id) {
		return ErrInvalidID
	}

	if s.runs != nil && s.runs.IsRunning(id) {
		if err := s.runs.Cancel(ctx, id); err != nil {
			return err
		}
	}

	return s.repo.Delete(ctx, id)
}

func (s *Service) Events(ctx context.Context, id ID) ([]Event, error) {
	if !ValidID(id) {
		return nil, ErrInvalidID
	}
	return s.repo.ReadEvents(ctx, id)
}

func (s *Service) EventPage(ctx context.Context, id ID, query EventPageQuery) (EventPage, error) {
	if !ValidID(id) {
		return EventPage{}, ErrInvalidID
	}
	return s.repo.ReadEventsPage(ctx, id, query)
}

func (s *Service) Rewind(ctx context.Context, id ID, beforeT int64) ([]Event, error) {
	return s.RewindThen(ctx, id, beforeT, nil)
}

// RewindThen runs a success hook under the branch's lifecycle gate.
func (s *Service) RewindThen(ctx context.Context, id ID, beforeT int64, after func()) ([]Event, error) {
	if !ValidID(id) {
		return nil, ErrInvalidID
	}
	if beforeT <= 0 {
		return nil, ErrInvalidRewindTimestamp
	}
	var events []Event
	mutate := func() error {
		if s.runs != nil && s.runs.IsRunning(id) {
			return ErrChatRunning
		}
		var err error
		if s.branchRewinder != nil {
			err = s.branchRewinder.RewindBranch(ctx, id, beforeT)
		} else {
			events, err = s.repo.TruncateEventsBefore(ctx, id, beforeT)
		}
		if err == nil && after != nil {
			after()
		}
		return err
	}
	if gate, ok := s.runs.(IdleChatMutator); ok {
		err := gate.MutateIdle(id, mutate)
		return events, err
	}
	err := mutate()
	return events, err
}

func (s *Service) UploadTarget(ctx context.Context, id ID) (string, error) {
	if !ValidID(id) {
		return "", ErrInvalidID
	}
	meta, err := s.repo.Get(ctx, id)
	if err != nil {
		return "", err
	}

	// Anchor uploads at the project's stable workspace root, not the chat's
	// (possibly tmux-driven) live cwd: a fixed root keeps the stored path
	// constant so the frontend can predict it exactly, and the .uploads/
	// subdir isolates attachments from the source tree.
	root := meta.Cwd
	if meta.ProjectID != "" && s.projects != nil {
		ws, err := s.projects.WorkspaceForProject(ctx, meta.ProjectID)
		// A deleted project is not a failure to look one up: the chat and its
		// transcript outlive the project, and it can still take an attachment
		// into the directory it was working in. Every other error means the
		// workspace exists but could not be resolved, and uploading into the
		// chat's own cwd instead would put the file somewhere the caller is not
		// expecting it.
		switch {
		case errors.Is(err, ErrProjectNotFound):
		case err != nil:
			return "", err
		case ws != "":
			root = ws
		}
	}

	if root == "" {
		root = os.Getenv("HOME")
		if root == "" {
			root = "/root"
		}
	}
	return filepath.Join(root, ".uploads"), nil
}
