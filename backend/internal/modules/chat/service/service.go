// Package service is the chat module's business logic: chats and their
// settings, creating, forking, rewinding, and deleting them, reading their
// events and transcripts, and searching them. Service manages chats; the
// AccessService is a caller's view of them, filtered by project membership.
//
// The module's constants and errors are in the chat package one folder up.
// Code outside the module imports this package as chatservice.
package service

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// Service manages chats in its Repository: it creates, updates, forks,
// rewinds, and deletes them, checks who may create them and with which
// provider account, audits creation and deletion, and reads and searches
// their history.
type Service struct {
	accountAccess    AccountAccess
	selectionMu      sync.Mutex
	authorizer       Authorizer
	audit            coreaudit.Recorder
	repo             Repository
	transcriptEvents TranscriptEventSource
	transcriptWindow TranscriptEventWindowSource
	transcriptReader TranscriptReader
	transcriptSearch TranscriptSearchSource
	branchForker     BranchForker
	branchRewinder   BranchRewinder
	copiedEvents     CopiedEventAppender
	projects         ProjectResolver
	runs             RunController
	sessions         SessionPolicy
	providers        ProviderPolicy
	homeDir          string
	prices           InferencePricer
}

// SessionPolicy supplies provider-native behavior from the agent module
// catalog without coupling chat orchestration to concrete adapters.
type SessionPolicy interface {
	SupportsNativeFork(provider string) bool
}

// ProviderPolicy says which agents are installed and where they may run.
type ProviderPolicy interface {
	HasProvider(provider string) bool
	SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool
}

// defaultProviderPolicy names the agent a chat without one gets in a scope.
type defaultProviderPolicy interface {
	DefaultProvider(scope harnessmodule.ExecutionScope) harnessservice.ProviderID
}

// ProjectResolver answers where a project's workspace lives. It reports
// chat.ErrProjectNotFound when the project is gone, which callers distinguish from a
// workspace that could not be read.
type ProjectResolver interface {
	WorkspaceForProject(ctx context.Context, id chat.ProjectID) (string, error)
}

// RunController says whether a chat has an active run and cancels it. The
// run module's hub implements it.
type RunController interface {
	IsRunning(id chat.ID) bool
	Cancel(ctx context.Context, id chat.ID) error
}

// TranscriptSearchSource searches one chat's transcript.
type TranscriptSearchSource interface {
	// SearchTranscriptPage returns matches newest first; a positive before
	// continues after a previous page's oldest StartSeq.
	SearchTranscriptPage(ctx context.Context, id chat.ID, query string, limit int, before int64) ([]chat.SearchHit, error)
	// SearchTranscriptUntil returns matches newest first recorded at or
	// before maxT, in Unix milliseconds, when maxT is positive.
	SearchTranscriptUntil(ctx context.Context, id chat.ID, query string, limit int, maxT int64) ([]chat.SearchHit, error)
}

// BranchForker creates an independent branch referencing a retained prefix.
// A cutoff of -1 captures the current tip atomically; zero creates an empty branch.
type BranchForker interface {
	ForkChat(context.Context, chat.ID, chat.Meta, int64) (chat.Meta, error)
}

// BranchRewinder moves the active branch without loading its retained events.
type BranchRewinder interface {
	RewindBranch(context.Context, chat.ID, int64) error
}

// IdleChatMutator serializes branch changes against starting a run.
type IdleChatMutator interface {
	MutateIdle(chat.ID, func() error) error
}

// Authorizer decides a permission check for the actor on the context.
type Authorizer interface {
	Require(context.Context, coreaccess.Check) error
}

// AccountAccess is implemented by the existing-policy adapter. No account ACL
// or credential material is stored in the chat service.
type AccountAccess interface {
	Resolve(context.Context, harnessservice.ProviderID, string) (string, error)
}

// Repository stores chats and their events: the chat store implements it.
type Repository interface {
	StreamEventAppender
	List(ctx context.Context) ([]chat.Meta, error)
	Create(ctx context.Context, meta chat.Meta) (chat.Meta, error)
	Get(ctx context.Context, id chat.ID) (chat.Meta, error)
	Update(ctx context.Context, id chat.ID, fn func(*chat.Meta)) (chat.Meta, error)
	Delete(ctx context.Context, id chat.ID) error

	ReadEvents(ctx context.Context, id chat.ID) ([]chat.Event, error)
	ReadEventsPage(ctx context.Context, id chat.ID, query chat.EventPageQuery) (chat.EventPage, error)
	ReadEventsAfter(ctx context.Context, id chat.ID, afterSeq int64) ([]chat.Event, error)
	AppendEvent(ctx context.Context, id chat.ID, ev chat.Event) (chat.Event, error)
	TruncateEventsBefore(ctx context.Context, id chat.ID, beforeT int64) ([]chat.Event, error)
}

// StreamEventAppender appends streamed deltas. AppendStreamEvents commits a
// batch of text or reasoning deltas atomically and fills their sequence
// numbers in place. Callers publish only on success.
type StreamEventAppender interface {
	AppendStreamEvents(context.Context, chat.ID, []chat.Event) error
}

// TranscriptEventSource exposes storage-order events without making the
// repository responsible for transcript projection policy.
type TranscriptEventSource interface {
	ScanEvents(ctx context.Context, id chat.ID, visit func(chat.Event)) error
}

// TranscriptEventWindowSource can select the small, contiguous event window
// needed to project one transcript page. Implementations may use a derived
// index; the append-only event stream remains authoritative.
type TranscriptEventWindowSource interface {
	ReadTranscriptEventWindow(
		ctx context.Context,
		id chat.ID,
		beforeSeq int64,
		turnLimit int,
	) (chat.TranscriptEventWindow, error)
}

// TranscriptReader reads bounded display pages and large content fields from
// saved events. Implementations may use indexed event grouping to select items.
type TranscriptReader interface {
	ReadTranscriptPage(ctx context.Context, id chat.ID, query chat.TranscriptPageQuery) (chat.TranscriptPage, error)
	ReadTranscriptContent(
		ctx context.Context,
		id chat.ID,
		contentID string,
		afterBytes int64,
		limitBytes int,
	) (chat.TranscriptContentPage, error)
}

// CopiedEventAppender persists historical events without treating them as new
// user-visible activity. Fork uses this port while ordinary producers append
// through Repository.
type CopiedEventAppender interface {
	AppendCopiedEvent(ctx context.Context, id chat.ID, event chat.Event) (chat.Event, error)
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

// WithSessionPolicy says which agents fork their native sessions.
func WithSessionPolicy(policy SessionPolicy) Option {
	return func(service *Service) {
		service.sessions = policy
	}
}

// WithProviderPolicy limits chats to the installed agents and the scopes they
// run in, and names the default agent.
func WithProviderPolicy(policy ProviderPolicy) Option {
	return func(service *Service) {
		service.providers = policy
	}
}

// WithAudit records chat creation and deletion. Deleting a chat destroys its
// event log, so it belongs in the trail even though chats hold no secrets.
func WithAudit(recorder coreaudit.Recorder) Option {
	return func(s *Service) { s.audit = coreaudit.RecorderOrNop(recorder) }
}

// WithHomeDir sets the host's home folder, where a chat with no working
// directory gets its uploads.
func WithHomeDir(home string) Option {
	return func(s *Service) { s.homeDir = home }
}

// WithTranscriptEventSource supplies the ordered event stream used to build
// transcript pages.
func WithTranscriptEventSource(source TranscriptEventSource) Option {
	return func(service *Service) {
		service.transcriptEvents = source
	}
}

// WithTranscriptEventWindowSource supplies the optimized event-window reader
// explicitly, independently of the canonical event scanner.
func WithTranscriptEventWindowSource(source TranscriptEventWindowSource) Option {
	return func(service *Service) {
		service.transcriptWindow = source
	}
}

// WithInferencePricer provides the ledger's current model pricing for a profile.
func WithInferencePricer(prices InferencePricer) Option {
	return func(s *Service) { s.prices = prices }
}

// WithTranscriptReader supplies the indexed page and content reader. When no
// reader is configured, pages are assembled from the event window or scanner.
func WithTranscriptReader(source TranscriptReader) Option {
	return func(service *Service) {
		service.transcriptReader = source
	}
}

// WithTranscriptSearchSource supplies the transcript search; without one,
// searches report ErrTranscriptUnavailable.
func WithTranscriptSearchSource(source TranscriptSearchSource) Option {
	return func(s *Service) { s.transcriptSearch = source }
}

// WithBranchForker forks a chat as a new branch sharing the retained
// history, instead of copying its events.
func WithBranchForker(forker BranchForker) Option {
	return func(s *Service) { s.branchForker = forker }
}

// WithBranchRewinder rewinds a chat by moving its active branch rather than
// truncating its events.
func WithBranchRewinder(rewinder BranchRewinder) Option {
	return func(s *Service) { s.branchRewinder = rewinder }
}

// WithAuthorizer decides who may create and fork chats. Without one, only
// the system may.
func WithAuthorizer(authorizer Authorizer) Option {
	return func(s *Service) {
		if authorizer != nil {
			s.authorizer = authorizer
		}
	}
}

// WithAccountAccess checks that the caller may use the provider account a
// chat selects.
func WithAccountAccess(access AccountAccess) Option {
	return func(s *Service) { s.accountAccess = access }
}

// New returns a Service over repo that finds project workspaces through
// projects and active runs through runs. Without WithAuthorizer only the
// system may create chats.
func New(
	repo Repository,
	projects ProjectResolver,
	runs RunController,
	options ...Option,
) *Service {
	service := &Service{
		repo:       repo,
		authorizer: coreaccess.SystemOnlyAuthorizer{},
		projects:   projects,
		runs:       runs,
		audit:      coreaudit.Nop{},
	}
	for _, option := range options {
		if option != nil {
			option(service)
		}
	}
	return service
}

// List returns every chat, marking the running ones.
func (s *Service) List(ctx context.Context) ([]chat.Meta, error) {
	metas, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range metas {
		metas[i] = s.withRunning(metas[i])
	}
	return metas, nil
}

// Get returns the chat, marked running when it has an active run.
func (s *Service) Get(ctx context.Context, id chat.ID) (chat.Meta, error) {
	if !chat.ValidID(id) {
		return chat.Meta{}, chat.ErrInvalidID
	}
	meta, err := s.repo.Get(ctx, id)
	if err != nil {
		return chat.Meta{}, err
	}
	return s.withRunning(meta), nil
}

// Create creates a chat when the caller may create one in its project (or
// outside any), and audits it.
func (s *Service) Create(ctx context.Context, in CreateInput) (chat.Meta, error) {
	if err := s.requireCreate(ctx, in.ProjectID); err != nil {
		return chat.Meta{}, err
	}
	meta, err := s.create(ctx, in)
	s.recordChat(ctx, coreaudit.ActionChatCreate, meta, meta.ID, err)
	return meta, err
}

// Fork preserves the current metadata and visible history. Branch-capable
// stores share a retained prefix; next-run preparation selects a safe native
// checkpoint when available. Legacy repositories retain the copied-history path.
func (s *Service) Fork(ctx context.Context, id chat.ID) (chat.Meta, error) {
	if !chat.ValidID(id) {
		return chat.Meta{}, chat.ErrInvalidID
	}
	src, err := s.repo.Get(ctx, id)
	if err != nil {
		return chat.Meta{}, err
	}
	if err := s.requireCreate(ctx, src.ProjectID); err != nil {
		return chat.Meta{}, err
	}
	if err := s.requireAccount(ctx, src.Provider, src.AccountID); err != nil {
		return chat.Meta{}, err
	}
	if !s.validProviderScope(src.Provider, src.ProjectID) {
		return chat.Meta{}, chat.ErrInvalidProvider
	}
	title := strings.TrimSpace(src.Title)
	if title == "" {
		title = "Untitled"
	}

	// Only pend a fork if there is a session to fork from; otherwise the copy
	// just starts fresh on first prompt.
	sessions := src.SessionSnapshot()
	nativeFork := s.sessions != nil && s.sessions.SupportsNativeFork(string(src.Provider))
	forkPending := nativeFork && src.SessionID(src.Provider) != ""
	if !nativeFork {
		delete(sessions, src.Provider)
	}
	forkMeta := chat.Meta{
		Title:           title + " (fork)",
		Provider:        src.Provider,
		AccountID:       src.AccountID,
		Sessions:        sessions,
		Cwd:             src.Cwd,
		Model:           src.Model,
		Mode:            src.Mode,
		ReasoningEffort: src.ReasoningEffort,
		ServiceTier:     src.ServiceTier,
		ApprovalPolicy:  chat.NormalizeApprovalPolicy(src.ApprovalPolicy),
		SandboxPolicy:   chat.NormalizeSandboxPolicy(src.SandboxPolicy),
		ProjectID:       src.ProjectID,
		SelectedSkills:  src.SelectedSkills,
		LoadedSkills:    src.LoadedSkills,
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
		return chat.Meta{}, err
	}
	forked, err := s.repo.Create(ctx, forkMeta)
	if err != nil {
		return chat.Meta{}, err
	}

	// Copy the visible history so the fork opens on the same conversation.
	// Zero seq so the store assigns fresh, monotonic sequence numbers.
	for _, ev := range events {
		ev.Seq = 0
		if _, err := s.appendCopiedEvent(ctx, forked.ID, ev); err != nil {
			return chat.Meta{}, err
		}
	}

	return s.withRunning(forked), nil
}

// Update changes the chat's settings. Changing agent drops the selected
// skills and account; changing account starts a new native session.
func (s *Service) Update(ctx context.Context, id chat.ID, in UpdateInput) (chat.Meta, error) {
	// Serialize selections so the authorization preflight and update see the
	// same provider/account pair. Run-side credential checks remain independent.
	s.selectionMu.Lock()
	defer s.selectionMu.Unlock()
	if !chat.ValidID(id) {
		return chat.Meta{}, chat.ErrInvalidID
	}

	var nextProvider chat.Provider
	if in.Provider != nil {
		current, err := s.repo.Get(ctx, id)
		if err != nil {
			return chat.Meta{}, err
		}
		var valid bool
		nextProvider, valid = s.providerForScope(*in.Provider, current.ProjectID)
		if !valid {
			return chat.Meta{}, chat.ErrInvalidProvider
		}
	}

	if in.Provider != nil || in.AccountID != nil {
		current, err := s.repo.Get(ctx, id)
		if err != nil {
			return chat.Meta{}, err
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
			return chat.Meta{}, err
		}
	}

	meta, err := s.repo.Update(ctx, id, func(m *chat.Meta) {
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
			m.ReasoningEffort = chat.NormalizeReasoningEffort(*in.ReasoningEffort)
		}
		if in.ServiceTier != nil {
			m.ServiceTier = chat.NormalizeServiceTier(*in.ServiceTier)
		}
		if in.ApprovalPolicy != nil {
			m.ApprovalPolicy = chat.NormalizeApprovalPolicy(*in.ApprovalPolicy)
		}
		if in.SandboxPolicy != nil {
			m.SandboxPolicy = chat.NormalizeSandboxPolicy(*in.SandboxPolicy)
		}
		if in.SelectedSkills != nil {
			m.SelectedSkills = chat.NormalizeSelectedSkills(*in.SelectedSkills, m.Provider)
		}
	})
	if err != nil {
		return chat.Meta{}, err
	}
	return s.withRunning(meta), nil
}

// MarkRead marks the chat read up to its last message.
func (s *Service) MarkRead(ctx context.Context, id chat.ID) (chat.Meta, error) {
	if !chat.ValidID(id) {
		return chat.Meta{}, chat.ErrInvalidID
	}
	meta, err := s.repo.Update(ctx, id, func(m *chat.Meta) {
		m.LastReadAt = m.LastMessageAt
	})
	if err != nil {
		return chat.Meta{}, err
	}
	return s.withRunning(meta), nil
}

// MarkUnread marks the chat's last message unread.
func (s *Service) MarkUnread(ctx context.Context, id chat.ID) (chat.Meta, error) {
	if !chat.ValidID(id) {
		return chat.Meta{}, chat.ErrInvalidID
	}
	meta, err := s.repo.Update(ctx, id, func(m *chat.Meta) {
		if m.LastMessageAt > 0 {
			m.LastReadAt = m.LastMessageAt - 1
		} else {
			m.LastReadAt = 0
		}
	})
	if err != nil {
		return chat.Meta{}, err
	}
	return s.withRunning(meta), nil
}

// Delete deletes the chat and its history, cancelling an active run first,
// and audits it.
func (s *Service) Delete(ctx context.Context, id chat.ID) error {
	existing, _ := s.repo.Get(ctx, id)
	err := s.delete(ctx, id)
	s.recordChat(ctx, coreaudit.ActionChatDelete, existing, id, err)
	return err
}

// Events returns every event of the chat's active branch.
func (s *Service) Events(ctx context.Context, id chat.ID) ([]chat.Event, error) {
	if !chat.ValidID(id) {
		return nil, chat.ErrInvalidID
	}
	return s.repo.ReadEvents(ctx, id)
}

// EventPage returns a page of the chat's events.
func (s *Service) EventPage(ctx context.Context, id chat.ID, query chat.EventPageQuery) (chat.EventPage, error) {
	if !chat.ValidID(id) {
		return chat.EventPage{}, chat.ErrInvalidID
	}
	return s.repo.ReadEventsPage(ctx, id, query)
}

// TurnProfile describes the requested turn, or the latest one for an empty
// ID. Only an unfinished turn at the tip can be running.
func (s *Service) TurnProfile(ctx context.Context, id chat.ID, turnID string) (*api.AgentTurnProfile, error) {
	if !chat.ValidID(id) {
		return nil, chat.ErrInvalidID
	}
	reader, ok := s.transcriptReader.(turnMetricsSource)
	if !ok {
		return nil, chat.ErrTranscriptUnavailable
	}
	p := &api.AgentTurnProfile{ChatID: string(id)}
	timeline := newTimeline(p)
	last, err := reader.ScanTurnMetrics(ctx, id, turnID, timeline.observe)
	if err != nil {
		return nil, err
	}
	if p.Status == "" {
		p.Status = "interrupted"
		if last == p.EndSeq && s.runs != nil && s.runs.IsRunning(id) {
			p.Status = "running"
		}
	}
	timeline.finish()
	if s.prices != nil && len(p.Inferences) > 0 {
		s.prices.PriceInferences(ctx, p.Inferences)
	}
	return p, nil
}

// Rewind drops the chat's events from beforeT on, refusing while a run is
// active.
func (s *Service) Rewind(ctx context.Context, id chat.ID, beforeT int64) ([]chat.Event, error) {
	if !chat.ValidID(id) {
		return nil, chat.ErrInvalidID
	}
	if beforeT <= 0 {
		return nil, chat.ErrInvalidRewindTimestamp
	}
	var events []chat.Event
	mutate := func() error {
		if s.runs != nil && s.runs.IsRunning(id) {
			return chat.ErrChatRunning
		}
		if s.branchRewinder != nil {
			return s.branchRewinder.RewindBranch(ctx, id, beforeT)
		}
		var err error
		events, err = s.repo.TruncateEventsBefore(ctx, id, beforeT)
		return err
	}
	if gate, ok := s.runs.(IdleChatMutator); ok {
		err := gate.MutateIdle(id, mutate)
		return events, err
	}
	err := mutate()
	return events, err
}

// UploadTarget returns the folder the chat's uploads go to: .uploads in the
// project's workspace, or in the chat's working directory outside a project
// (or when the project is gone), or in the home folder.
func (s *Service) UploadTarget(ctx context.Context, id chat.ID) (string, error) {
	if !chat.ValidID(id) {
		return "", chat.ErrInvalidID
	}
	meta, err := s.repo.Get(ctx, id)
	if err != nil {
		return "", err
	}

	// Anchor uploads at the project's stable workspace root, not the chat's
	// live cwd: a fixed root keeps the stored path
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
		case errors.Is(err, chat.ErrProjectNotFound):
		case err != nil:
			return "", err
		case ws != "":
			root = ws
		}
	}

	if root == "" {
		root = s.homeDir
		if root == "" {
			root = "/root"
		}
	}
	return filepath.Join(root, ".uploads"), nil
}

// SearchTranscript searches the chat's transcript, newest first; a positive
// before continues after an earlier page.
func (s *Service) SearchTranscript(ctx context.Context, id chat.ID, query string, limit int, before int64) ([]chat.SearchHit, error) {
	if !chat.ValidID(id) {
		return nil, chat.ErrInvalidID
	}
	query, limit, err := normalizeSearchRequest(query, limit)
	if err != nil {
		return nil, err
	}
	if query == "" {
		return []chat.SearchHit{}, nil
	}
	if s.transcriptSearch == nil {
		return nil, chat.ErrTranscriptUnavailable
	}
	return s.transcriptSearch.SearchTranscriptPage(ctx, id, query, limit, max(0, before))
}

// SearchChats finds messages across the given chats, newest first. Callers
// pass only chats the requester may read. A chat without a searchable
// transcript is skipped rather than failing the whole search.
func (s *Service) SearchChats(ctx context.Context, ids []chat.ID, query string, limit int, cursor ChatSearchCursor) ([]ChatSearchHit, error) {
	query, limit, err := normalizeSearchRequest(query, limit)
	if err != nil {
		return nil, err
	}
	if query == "" || len(ids) == 0 {
		return []ChatSearchHit{}, nil
	}
	if s.transcriptSearch == nil {
		return nil, chat.ErrTranscriptUnavailable
	}
	out := []ChatSearchHit{}
	for _, id := range ids {
		if !chat.ValidID(id) {
			continue
		}
		// Hits at the cursor's millisecond may still follow it, so read up to
		// and including that time and let the cursor settle ties.
		hits, err := s.transcriptSearch.SearchTranscriptUntil(ctx, id, query, limit, cursor.T)
		if errors.Is(err, chat.ErrTranscriptUnavailable) || errors.Is(err, chat.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, hit := range hits {
			match := ChatSearchHit{ChatID: id, SearchHit: hit}
			if cursor.T == 0 || match.position().compare(cursor) > 0 {
				out = append(out, match)
			}
		}
	}
	slices.SortFunc(out, func(a, b ChatSearchHit) int {
		return a.position().compare(b.position())
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// TranscriptPage reads saved events as a bounded page grouped into prompt
// turns. The underlying event sequences also remain the live replay cursors.
func (s *Service) TranscriptPage(
	ctx context.Context,
	id chat.ID,
	query chat.TranscriptPageQuery,
) (chat.TranscriptPage, error) {
	if !chat.ValidID(id) {
		return chat.TranscriptPage{}, chat.ErrInvalidID
	}
	if s.transcriptReader != nil {
		page, err := s.transcriptReader.ReadTranscriptPage(ctx, id, query)
		if err == nil || !errors.Is(err, chat.ErrTranscriptUnavailable) {
			return page, err
		}
	}

	assembler := newTranscriptPageAssembler(query)
	if s.transcriptWindow != nil {
		window, err := s.transcriptWindow.ReadTranscriptEventWindow(
			ctx,
			id,
			assembler.beforeSeq,
			assembler.limit,
		)
		if err != nil {
			return chat.TranscriptPage{}, err
		}
		assembler.lastSeq = window.LastSeq
		for _, event := range window.Events {
			assembler.visit(event)
		}
		return assembler.page(), nil
	}
	err := s.transcriptEvents.ScanEvents(ctx, id, assembler.visit)
	if err != nil {
		return chat.TranscriptPage{}, err
	}
	return assembler.page(), nil
}

// TranscriptContent retrieves an oversized event field without exposing a
// filesystem path or requiring the client to download its containing event.
func (s *Service) TranscriptContent(
	ctx context.Context,
	id chat.ID,
	contentID string,
	afterBytes int64,
	limitBytes int,
) (chat.TranscriptContentPage, error) {
	if !chat.ValidID(id) {
		return chat.TranscriptContentPage{}, chat.ErrInvalidID
	}
	if s.transcriptReader == nil {
		return chat.TranscriptContentPage{}, chat.ErrTranscriptUnavailable
	}
	return s.transcriptReader.ReadTranscriptContent(
		ctx, id, contentID, afterBytes, limitBytes,
	)
}

// recordChat audits a chat action on the chat, naming its project.
func (s *Service) recordChat(ctx context.Context, action string, meta chat.Meta, id chat.ID, err error) {
	if s == nil || s.audit == nil {
		return
	}
	target := coreaudit.Target{Type: coreaudit.TargetChat, ID: string(id), Name: meta.Title}
	entryMeta := coreaudit.Meta{}
	if meta.ProjectID != "" {
		entryMeta["projectId"] = string(meta.ProjectID)
	}
	s.audit.Record(ctx, coreaudit.Result(action, target, entryMeta, err))
}

// create stores a new chat with normalized settings, its agent chosen for
// its scope, and a project chat's working directory in the project's
// workspace.
func (s *Service) create(ctx context.Context, in CreateInput) (chat.Meta, error) {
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
		return chat.Meta{}, chat.ErrInvalidProvider
	}

	if err := s.requireAccount(ctx, provider, in.AccountID); err != nil {
		return chat.Meta{}, err
	}
	cwd := strings.TrimSpace(in.Cwd)
	if cwd == "" && in.ProjectID != "" && s.projects != nil {
		projectCwd, err := s.projects.WorkspaceForProject(ctx, in.ProjectID)
		if err != nil {
			return chat.Meta{}, err
		}
		cwd = projectCwd
	}

	meta, err := s.repo.Create(ctx, chat.Meta{
		Title:           title,
		Provider:        provider,
		AccountID:       strings.TrimSpace(in.AccountID),
		Cwd:             cwd,
		Model:           in.Model,
		Mode:            mode,
		ReasoningEffort: chat.NormalizeReasoningEffort(in.ReasoningEffort),
		ServiceTier:     chat.NormalizeServiceTier(in.ServiceTier),
		ApprovalPolicy:  chat.NormalizeApprovalPolicy(in.ApprovalPolicy),
		SandboxPolicy:   chat.NormalizeSandboxPolicy(in.SandboxPolicy),
		ProjectID:       in.ProjectID,
		SelectedSkills:  chat.NormalizeSelectedSkills(in.SelectedSkills, provider),
	})
	if err != nil {
		return chat.Meta{}, err
	}
	return s.withRunning(meta), nil
}

// appendCopiedEvent stores a copied history event without raising the side
// effects of a new one when the store can.
func (s *Service) appendCopiedEvent(ctx context.Context, id chat.ID, event chat.Event) (chat.Event, error) {
	if s.copiedEvents != nil {
		return s.copiedEvents.AppendCopiedEvent(ctx, id, event)
	}
	return s.repo.AppendEvent(ctx, id, event)
}

// validProviderScope reports whether provider is installed and runs in the
// chat's scope; without a policy every provider does.
func (s *Service) validProviderScope(provider chat.Provider, projectID chat.ProjectID) bool {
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

// providerForScope normalizes input, choosing the scope's default agent when
// it is empty, and reports whether it may run there.
func (s *Service) providerForScope(input chat.Provider, projectID chat.ProjectID) (chat.Provider, bool) {
	scope := harnessmodule.ScopeHost
	if projectID != "" {
		scope = harnessmodule.ScopeProject
	}
	normalized := harnessservice.NormalizeProviderID(string(input))
	if normalized == "" {
		normalized = chat.ProviderCodex
		if defaults, ok := s.providers.(defaultProviderPolicy); ok {
			normalized = defaults.DefaultProvider(scope)
		}
	}
	if !harnessservice.ValidProviderID(normalized) || !s.validProviderScope(normalized, projectID) {
		return "", false
	}
	return normalized, true
}

// withRunning marks meta running when the chat has an active run.
func (s *Service) withRunning(meta chat.Meta) chat.Meta {
	if s.runs != nil {
		meta.Running = s.runs.IsRunning(meta.ID)
	}
	return meta
}

// delete cancels the chat's active run and deletes the chat.
func (s *Service) delete(ctx context.Context, id chat.ID) error {
	if !chat.ValidID(id) {
		return chat.ErrInvalidID
	}

	if s.runs != nil && s.runs.IsRunning(id) {
		if err := s.runs.Cancel(ctx, id); err != nil {
			return err
		}
	}

	return s.repo.Delete(ctx, id)
}

// requireAccount checks that the caller may use the provider account id.
func (s *Service) requireAccount(ctx context.Context, provider chat.Provider, id string) error {
	if s.accountAccess == nil {
		return nil
	}
	_, err := s.accountAccess.Resolve(ctx, harnessservice.ProviderID(provider), id)
	if errors.Is(err, coreaccess.ErrDenied) {
		return &chat.AccountUnavailableError{Provider: provider, Err: err}
	}
	return err
}

// requireCreate checks that the caller may create a chat in the project, or
// outside any project when projectID is empty.
func (s *Service) requireCreate(ctx context.Context, projectID chat.ProjectID) error {
	check := coreaccess.Check{Permission: chat.PermissionHostCreate, Scope: coreaccess.PlatformScope()}
	if projectID != "" {
		check = coreaccess.Check{Permission: chat.PermissionProjectCreate, Scope: coreaccess.ProjectScope(string(projectID))}
	}
	return s.authorizer.Require(ctx, check)
}
