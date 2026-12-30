// Package service is the run module's business logic: it runs agent turns.
// The Service starts one run per chat, delivers the conversation history to
// the chat's agent (handing it over natively, through Compaction, when the
// chat changes agent or account), and streams and stores what the agent
// does through the Hub. The Repairer uses it to repair a project whose setup
// failed.
//
// The module's constants and errors are in the run package one folder up.
// Code outside the module imports this package as runservice.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	usageservice "github.com/futrx-com/remote.futrx.com/internal/modules/usage/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// Service runs agent turns: one at a time per chat, admitted against the
// maintenance window, the caller's provider account, and the project's
// setup repair.
type Service struct {
	models       CLIModels
	accounts     CLIAccounts
	instructions instructions
	homeDir      string

	compactions         *Compaction
	conversationRuntime chatservice.ConversationRuntime
	accountAccess       AccountAccess
	store               chatservice.Repository
	projects            ProjectResolver
	hub                 *Hub
	harnesses           HarnessRegistry
	harnessPolicy       HarnessPolicy
	applicationTools    ApplicationToolIssuer
	protectedSecrets    ProtectedSecrets
	meter               meter
	startGate           StartGate
	interactions        interactionResponseRouter
	projectRuns         *projectAdmissions
	audit               runAudit
}

// ChatEvent is a chat event a run stores and streams.
type ChatEvent = chat.Event

// ChatMeta is the chat a run belongs to.
type ChatMeta = chat.Meta

// ProjectResolver decouples runner from project service internals. Lets tests
// stub project lookup/start without pulling in HTTP or persistence.
type ProjectResolver interface {
	Get(ctx context.Context, id project.ID) (project.Meta, error)
	Start(ctx context.Context, id project.ID) (project.Meta, error)
	ListSecrets(ctx context.Context, id project.ID) ([]project.Secret, error)
}

// HarnessRegistry finds the provider that runs a chat's agent.
type HarnessRegistry interface {
	Lookup(harnessservice.ProviderID) harnessservice.Provider
}

// HarnessPolicy describes what each agent module supports.
type HarnessPolicy interface {
	Descriptor(provider string) (harnessmodule.Descriptor, bool)
	SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool
}

// AccountAccess resolves the provider account a caller may run with. The
// caller is the actor on the context.
type AccountAccess interface {
	Resolve(context.Context, harnessservice.ProviderID, string) (string, error)
}

// UsageRecorder receives one entry per completed agent run. It is the only
// thing the run service knows about token accounting; pricing, storage and
// aggregation all live in the usage service.
type UsageRecorder interface {
	RecordRun(ctx context.Context, event usageservice.RunEvent)
}

// QuotaRecorder files the subscription windows the agent CLIs volunteer. A
// plan belongs to the provider account that ran, so each window arrives with
// the saved account ID its adapter stamped, or an empty ID for the provider's
// host login. It is optional: without one the readings are dropped and the
// dashboard has no plan card, which is the behaviour before this existed.
type QuotaRecorder interface {
	Record(ctx context.Context, provider harnessservice.ProviderID, accountID string, quota harnessservice.Quota)
}

// StartGate blocks new agent runs while an external host job owns the
// workspace lifecycle. Existing runs remain untouched and are skipped by the
// workspace upgrader.
type StartGate interface {
	Blocked() bool
}

// ApplicationToolIssuer grants a run access to the installed applications'
// agent tools.
type ApplicationToolIssuer interface {
	IssueApplicationTools(context.Context, ApplicationToolRequest) (ApplicationToolAccess, error)
}

// ProtectedSecrets lets a run use its project's protected secrets without
// reading them. It returns the variables to add to the agent's environment
// and the function that ends the access, both nil when there are none.
type ProtectedSecrets interface {
	GrantRun(ctx context.Context, id project.ID, email string) (map[string]string, func(), error)
}

// ApplicationToolRequest is the run an issuer grants application tools to.
type ApplicationToolRequest struct {
	Actor                 Actor
	ChatID                chat.ID
	ProjectID             project.ID
	ApplicationInstanceID string
	ApplicationRequestID  string
	Context               json.RawMessage
}

// ApplicationToolAccess is the environment that gives a run its application
// tools, and the function that revokes it when the run ends.
type ApplicationToolAccess struct {
	Env    map[string]string
	Revoke func()
}

// Option configures a Service.
type Option func(*Service)

// New returns a Service that runs the chats in store on the providers in
// harnesses, streaming through hub. A nil hub gets a new one over store.
func New(
	store chatservice.Repository,
	projects ProjectResolver,
	hub *Hub,
	harnesses HarnessRegistry,
	options ...Option,
) *Service {
	if hub == nil {
		hub = NewHub(store)
	}
	service := &Service{
		store:        store,
		projectRuns:  &projectAdmissions{},
		projects:     projects,
		hub:          hub,
		harnesses:    harnesses,
		interactions: newInteractionResponseRouter(),
		audit:        runAudit{recorder: audit.Nop{}, chats: store},
	}
	service.conversationRuntime, _ = store.(chatservice.ConversationRuntime)
	for _, option := range options {
		if option != nil {
			option(service)
		}
	}
	if service.compactions == nil {
		service.compactions = NewCompaction(CompactionDependencies{Providers: harnesses, Accounts: service.accountAccess, Progress: hub, Projects: projects})
	}
	return service
}

// WithSharedAdmissions shares project exclusivity across independent databases.
// A setup repair must also wait for installed app and Futrx app turns.
func WithSharedAdmissions(other *Service) Option {
	return func(s *Service) { s.projectRuns = other.projectRuns }
}

// WithStartGate refuses new runs while gate is blocked.
func WithStartGate(gate StartGate) Option {
	return func(service *Service) {
		service.startGate = gate
	}
}

// WithApplicationToolIssuer grants application tools to runs of agents that
// support them.
func WithApplicationToolIssuer(issuer ApplicationToolIssuer) Option {
	return func(service *Service) {
		service.applicationTools = issuer
	}
}

// WithUsageRecorder installs the recipient of completed runs' usage.
func WithUsageRecorder(recorder UsageRecorder) Option {
	return func(service *Service) {
		service.meter.usage = recorder
	}
}

// WithQuotaRecorder installs the recipient of provider quota observations.
func WithQuotaRecorder(recorder QuotaRecorder) Option {
	return func(service *Service) {
		service.meter.quota = recorder
	}
}

// WithHarnessPolicy checks each run against what its agent module supports:
// execution scope, sessions, skills, and application tools.
func WithHarnessPolicy(policy HarnessPolicy) Option {
	return func(service *Service) {
		service.harnessPolicy = policy
	}
}

// WithCompaction hands conversations between agents and accounts through c.
// Without it, New builds one that cannot measure the receiver's window.
func WithCompaction(c *Compaction) Option {
	return func(service *Service) { service.compactions = c }
}

// WithConversationRuntime tracks native sessions through runtime. A store
// that implements it is used without this option.
func WithConversationRuntime(runtime chatservice.ConversationRuntime) Option {
	return func(service *Service) { service.conversationRuntime = runtime }
}

// WithAccountAccess checks the caller's provider account before a run is
// admitted and again before each attempt.
func WithAccountAccess(access AccountAccess) Option {
	return func(service *Service) { service.accountAccess = access }
}

// WithAudit records the start and cancellation of every agent run.
func WithAudit(recorder audit.Recorder) Option {
	return func(service *Service) {
		service.audit.recorder = audit.RecorderOrNop(recorder)
	}
}

// WithProjectInstructions gives project runs the platform rules and the
// workspace's AGENTS.md, which readWorkspace reads from a workspace path.
func WithProjectInstructions(platform string, readWorkspace func(string) (string, error)) Option {
	return func(service *Service) {
		service.instructions = instructions{platform: platform, readWorkspace: readWorkspace}
	}
}

// WithHomeDir sets the folder a host chat without its own folder runs in.
// Without it, or when it is empty, such a chat runs in /root.
func WithHomeDir(dir string) Option {
	return func(service *Service) { service.homeDir = dir }
}

// SetApplicationToolIssuer installs issuer once the applications service
// that implements it exists.
func (s *Service) SetApplicationToolIssuer(issuer ApplicationToolIssuer) { s.applicationTools = issuer }

// SetProtectedSecrets installs the vault service once it exists.
func (s *Service) SetProtectedSecrets(protected ProtectedSecrets) { s.protectedSecrets = protected }

// Start admits a run of the chat's agent on input's prompt and runs it in
// the background. A refused run reports its reason to emitTransient and
// returns it; an admitted run's result arrives on the handle.
func (s *Service) Start(input StartInput, emitTransient func(ChatEvent)) (RunHandle, error) {
	if emitTransient == nil {
		emitTransient = func(ChatEvent) {}
	}
	if s.startGate != nil && s.startGate.Blocked() {
		emitTransient(ChatEvent{
			T: time.Now().UnixMilli(), Type: "error", Message: run.ErrMaintenance.Error(),
		})
		return RunHandle{}, run.ErrMaintenance
	}
	parentCtx := input.ParentContext
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	if err := selectCLI(s, parentCtx, &input); err != nil {
		return RunHandle{}, err
	}
	if s.accountAccess != nil {
		parentCtx = accountActorContext(parentCtx, input)
		meta, err := s.store.Get(parentCtx, input.ChatID)
		input.applyCLI(&meta)
		if err == nil {
			_, err = s.accountAccess.Resolve(parentCtx, harnessservice.ProviderID(meta.Provider), meta.AccountID)
		}
		if err != nil {
			emitTransient(ChatEvent{T: time.Now().UnixMilli(), Type: "error", Message: err.Error()})
			return RunHandle{}, err
		}
	}
	// Account authorization has no side effects, so it runs before admission
	// reserves the project.
	release, err := s.admitProject(parentCtx, input)
	if err != nil {
		emitTransient(ChatEvent{T: time.Now().UnixMilli(), Type: "error", Message: err.Error()})
		return RunHandle{}, err
	}
	ctx, cancel := context.WithCancel(parentCtx)
	runID, ok := s.hub.StartRun(input.ChatID, cancel)
	if !ok {
		release()
		cancel()
		s.audit.recordRun(parentCtx, audit.ActionAgentRunStart, input, run.ErrPromptAlreadyRunning)
		emitTransient(ChatEvent{
			T: time.Now().UnixMilli(), Type: "error",
			Message: "a previous prompt is still running — cancel first",
		})
		return RunHandle{}, run.ErrPromptAlreadyRunning
	}
	responses := s.interactions.open(input.ChatID, runID)

	done := make(chan RunResult, 1)
	ledgerRunID := newLedgerRunID()
	var events chan api.AgentStreamEvent
	if input.Stream {
		events = make(chan api.AgentStreamEvent, 64)
		events <- api.AgentStreamEvent{Type: "start", ChatID: string(input.ChatID), TurnID: ledgerRunID}
	}
	go func() {
		defer cancel()
		defer release()
		defer close(done)
		if events != nil {
			defer close(events)
		}
		defer s.hub.FinishRun(input.ChatID, runID)
		defer s.interactions.remove(input.ChatID, runID)
		var output strings.Builder
		var streamErr error
		err := s.runPromptAs(
			ctx,
			input,
			ledgerRunID,
			responses,
			func(ev ChatEvent) {
				// Preserve the application origin without interpreting its workflow.
				ev.ApplicationID = input.ApplicationID
				ev.ApplicationRequestID = input.ApplicationRequestID
				s.hub.Emit(input.ChatID, ev)
				if events != nil && streamErr == nil {
					if streamErr = publishStream(ctx, events, input.Overrides, ev); streamErr != nil {
						cancel()
					}
				}
				if ev.Type == "assistant_text" {
					output.WriteString(ev.Text)
				}
			},
			emitTransient,
		)
		if streamErr != nil {
			err = streamErr
		}
		if err == nil && input.Stream {
			err = ctx.Err()
		}
		done <- RunResult{Output: output.String(), Err: err}
	}()
	return RunHandle{ID: runID, TurnID: ledgerRunID, Done: done, events: events, answers: responses}, nil
}

// CancelPrompt requests cancellation of the chat's active run, records the
// request, and reports whether a run was active.
func (s *Service) CancelPrompt(ctx context.Context, id chat.ID) bool {
	canceled := s.hub.CancelRun(id)
	s.audit.recordRunCancellation(ctx, id, canceled)
	return canceled
}

// RespondInteraction hands the browser's answer to the agent's question to
// the chat's active run.
func (s *Service) RespondInteraction(id chat.ID, response harnessservice.InteractionResponse) error {
	return s.interactions.respond(id, response)
}

// ProjectBusy reports whether a run is active in the project.
func (s *Service) ProjectBusy(id project.ID) bool {
	return s.projectRuns.busy(chat.ProjectID(id))
}

// admitProject reserves the chat's project for the run and returns the
// function that releases it.
func (s *Service) admitProject(ctx context.Context, input StartInput) (func(), error) {
	meta, err := s.store.Get(ctx, input.ChatID)
	if err != nil {
		return nil, err
	}
	return s.projectRuns.admit(meta)
}

// runPromptAs runs one admitted prompt: it builds the provider request,
// emits the user message, and runs the provider, retrying once more for
// each missing native session or native overflow it can recover from.
func (s *Service) runPromptAs(
	ctx context.Context,
	input StartInput,
	ledgerRunID string,
	interactionResponses <-chan harnessservice.InteractionResponse,
	emit func(ChatEvent),
	emitTransient func(ChatEvent),
) (resultErr error) {
	emit = withTurnID(ledgerRunID, emit)
	emitUnattributed := emit
	emit = func(event ChatEvent) {
		// The actor comes from the authenticated transport or captured application
		// owner, never from provider output or the client's prompt payload.
		event.UserEmail = input.Actor.Email
		emitUnattributed(event)
	}
	// A stop the user asked for is not an error. Stopped before the prompt
	// reached the chat, the run gives the prompt back instead, so the client
	// can restore it to the composer.
	promptStored := false
	reportTransient := emitTransient
	emitTransient = func(event ChatEvent) {
		if event.Type == "error" && ctx.Err() != nil {
			return
		}
		reportTransient(event)
	}
	defer func() {
		if resultErr != nil && ctx.Err() != nil && !promptStored {
			reportTransient(ChatEvent{T: time.Now().UnixMilli(), Type: "system", Subtype: run.PromptCanceledSubtype, Text: input.Prompt})
		}
	}()
	id := input.ChatID
	prompt := input.Prompt
	meta, err := s.store.Get(ctx, id)
	if err != nil {
		emitTransient(ChatEvent{T: time.Now().UnixMilli(), Type: "error", Message: err.Error()})
		return err
	}
	if input.cliScope != nil && (meta.SetupRepair || scopeFor(meta) != *input.cliScope) {
		return run.ErrCLIGrant
	}
	input.applyCLI(&meta)

	if s.accountAccess != nil {
		ctx = accountActorContext(ctx, input)
		selected, err := s.accountAccess.Resolve(ctx, harnessservice.ProviderID(meta.Provider), meta.AccountID)
		if err != nil {
			emitTransient(ChatEvent{T: time.Now().UnixMilli(), Type: "error", Message: err.Error()})
			return err
		}
		meta.AccountID = selected
		ctx = audit.WithProject(ctx, string(meta.ProjectID))
	}

	ctx = audit.WithProject(audit.EnsureCaller(ctx, audit.Caller{Actor: audit.Actor{Email: input.Actor.Email, IsAdmin: input.Actor.IsAdmin}}), string(meta.ProjectID))
	if s.audit.recorder != nil {
		entry := s.audit.recordStartedRun(ctx, input, meta, ledgerRunID)
		defer func() { s.audit.recordCompletedRun(ctx, entry, resultErr) }()
	}

	// Auto-title from first user prompt if still default.
	if meta.Title == "" || meta.Title == "New chat" {
		_, _ = s.store.Update(ctx, id, func(m *ChatMeta) {
			m.Title = chatservice.TitleFromPrompt(prompt)
		})
	}

	// Project metadata stores the host-side bind-mount source, but provider
	// processes run inside the project container where that workspace is always
	// mounted at /workspace. Never pass the host path into an in-container CLI:
	// Codex-harness tools and MCP servers use this request cwd when they spawn.
	cwd := meta.Cwd
	var rules harnessservice.ProjectInstructions
	if meta.ProjectID != "" {
		cwd = harnessservice.ProjectWorkspacePath
		if input.Overrides == nil {
			rules, err = s.instructions.forProject(ctx, s.projects, project.ID(meta.ProjectID))
		}
		if err != nil {
			emitTransient(ChatEvent{T: time.Now().UnixMilli(), Type: "error", Message: err.Error()})
			return err
		}
	}
	if cwd == "" {
		cwd = s.homeDir
		if cwd == "" {
			cwd = "/root"
		}
	}

	providerID := providerIDFromChatProvider(meta.Provider)
	descriptor := harnessmodule.Descriptor{}
	if s.harnessPolicy != nil {
		descriptor, _ = s.harnessPolicy.Descriptor(string(providerID))
		scope := harnessmodule.ScopeHost
		if meta.ProjectID != "" {
			scope = harnessmodule.ScopeProject
		}
		if !s.harnessPolicy.SupportsScope(string(providerID), scope) {
			emitTransient(ChatEvent{T: time.Now().UnixMilli(), Type: "error", Message: run.ErrUnsupportedHarnessScope.Error()})
			return run.ErrUnsupportedHarnessScope
		}
	}
	runtimeEnv := map[string]string(nil)
	if input.Overrides == nil && !input.fromWorkspace && descriptor.Features.ApplicationTools && s.applicationTools != nil {
		access, err := s.applicationTools.IssueApplicationTools(ctx, ApplicationToolRequest{
			Actor: input.Actor, ChatID: id, ProjectID: project.ID(meta.ProjectID),
			ApplicationInstanceID: input.ApplicationInstanceID, ApplicationRequestID: input.ApplicationRequestID,
			Context: input.ApplicationContext,
		})
		if err != nil {
			return err
		}
		if access.Revoke != nil {
			defer access.Revoke()
		}
		runtimeEnv = access.Env
	}
	// A program in the project that starts a turn itself gets no more than it
	// has: the protected secrets of terminals and services, which are in the
	// container's environment. A turn without the normal tools has no use for any.
	secretEnv := map[string]string(nil)
	if input.Overrides == nil && !input.fromWorkspace && meta.ProjectID != "" && s.protectedSecrets != nil {
		variables, revoke, err := s.protectedSecrets.GrantRun(ctx, project.ID(meta.ProjectID), input.Actor.Email)
		if err != nil {
			err = fmt.Errorf("prepare protected secrets: %w", err)
			emitTransient(ChatEvent{T: time.Now().UnixMilli(), Type: "error", Message: err.Error()})
			return err
		}
		if revoke != nil {
			defer revoke()
		}
		secretEnv = variables
	}
	resumeID := sessionIDForProvider(meta, providerID)
	if s.harnessPolicy != nil && !descriptor.Features.Sessions.Resume {
		resumeID = ""
	}
	forkSession := meta.ForkPending
	if s.harnessPolicy != nil && !descriptor.Features.Sessions.Fork {
		forkSession = false
	}
	effectivePrompt := prompt
	if input.Overrides != nil {
		descriptor.Features.Skills = harnessmodule.SkillsNone
		resumeID, forkSession = "", false
		meta.Mode = ""
	}
	// The skills picked for this message become the chat's loaded skills,
	// cleared from the composer; a run that fails gives them back.
	picked, loaded := s.takeSelectedSkills(ctx, id, &meta, providerID, descriptor.Features.Skills)
	defer func() {
		if resultErr != nil && (ctx.Err() == nil || !promptStored) {
			s.restoreSelectedSkills(context.WithoutCancel(ctx), id, picked, loaded)
		}
	}()

	provider := s.harnesses.Lookup(providerID)
	if provider == nil {
		err := errors.New(string(providerID) + " provider not configured")
		emit(ChatEvent{T: time.Now().UnixMilli(), Type: "error", Message: err.Error()})
		return err
	}

	var priorEvents []ChatEvent
	var prepared chat.PreparedRun
	instructionsKey := boundInstructionsKey(descriptor, rules)
	if s.conversationRuntime != nil {
		prepared, err = s.conversationRuntime.PrepareRun(ctx, chat.RunPreparation{
			ChatID: id, RunID: ledgerRunID, Provider: providerID, BoundInstructionsKey: instructionsKey,
			AccountID: meta.AccountID, ForceFresh: input.Overrides != nil || s.harnessPolicy != nil && !descriptor.Features.Sessions.Resume,
			AllowNativeFork: input.Overrides == nil && (s.harnessPolicy == nil || descriptor.Features.Sessions.Fork),
		})
		if err != nil {
			emitTransient(ChatEvent{T: time.Now().UnixMilli(), Type: "error", Message: err.Error()})
			return err
		}
		resumeID = prepared.ResumeID
		// A branch inherits only a verified retained native boundary; adapters
		// fork that exact prefix and receive any later retained history separately.
		forkSession = prepared.NativeCheckpoint != ""
	} else {
		// Without a durable instruction binding, replay Kimi history with current rules.
		if instructionsKey != "" {
			resumeID = ""
		}
		// Compatibility for non-SQLite repositories used by embedding callers.
		priorEvents, err = s.store.ReadEvents(ctx, id)
		if err != nil {
			return err
		}
		if resumeID == "" {
			effectivePrompt = promptWithVisibleHistory(priorEvents, effectivePrompt)
		}
	}

	// The harness invokes the skills its CLI's way, ahead of any history a
	// handoff puts in the prompt: those picked now, and on a new native
	// session also those loaded before, which the CLI no longer holds.
	skills := skillsToInvoke(descriptor.Features.Skills, providerID, picked, loaded, resumeID != "" && !forkSession)

	// The handoff range was captured before this append, so the current user
	// request is delivered exactly once and never inserted into history twice.
	emit(ChatEvent{T: time.Now().UnixMilli(), Type: "user", Text: prompt, Provider: providerID, Model: meta.Model, AccountID: meta.AccountID})
	promptStored = true

	ledger := ledgerRun{
		runID:                ledgerRunID,
		chatID:               id,
		projectID:            string(meta.ProjectID),
		userEmail:            input.Actor.Email,
		model:                meta.Model,
		applicationID:        input.ApplicationID,
		applicationRequestID: input.ApplicationRequestID,
	}

	attempt := providerAttempt{
		service:  s,
		handoff:  s.compactions.NewHandoff(s.meter.handoffUsage(ledger)),
		provider: provider,
		input:    input,
		meta:     meta,
		ledger:   ledger,
		request: harnessservice.RunRequest{
			Overrides:            input.Overrides,
			Provider:             providerID,
			AccountID:            meta.AccountID,
			ConversationID:       string(id),
			Prompt:               effectivePrompt,
			Cwd:                  cwd,
			Model:                meta.Model,
			Mode:                 harnessservice.RunMode(meta.Mode),
			ResumeID:             resumeID,
			ProjectID:            string(meta.ProjectID),
			Instructions:         rules,
			Skills:               skills,
			Fork:                 forkSession,
			NativeCheckpoint:     prepared.NativeCheckpoint,
			NativeConversationID: prepared.NativeConversationID,
			Preferences: harnessservice.RunPreferences{
				ReasoningEffort: harnessservice.ReasoningEffort(meta.ReasoningEffort),
				ServiceTier:     harnessservice.ServiceTier(meta.ServiceTier),
				ApprovalPolicy:  chat.NormalizeApprovalPolicy(meta.ApprovalPolicy),
				SandboxPolicy:   chat.NormalizeSandboxPolicy(meta.SandboxPolicy),
			},
			RuntimeEnv:           runtimeEnv,
			SecretEnv:            secretEnv,
			InteractionResponses: interactionResponses,
		},
	}

	err = attempt.execute(ctx, prepared, emit)
	var useFreshReceiver bool
	for input.Overrides == nil {
		missing := errors.Is(err, harnessservice.ErrSessionNotFound) || errors.Is(err, harnessservice.ErrNativeCheckpointUnavailable)
		if missing && prepared.ImportedTurn != nil {
			err = harness.ErrUnverifiedSession
			break
		}
		missing = missing && attempt.request.ResumeID != ""
		overflow := attempt.handoff.RetryAfterOverflow(err)
		handoffFromOwner := errors.Is(err, run.ErrHandoffFromImportOwner)
		if !overflow && !missing && !handoffFromOwner {
			break
		}
		_, _ = s.store.Update(ctx, id, func(m *ChatMeta) {
			clearSessionIDForProvider(m, providerID)
			m.ForkPending = false
		})
		if missing {
			emit(ChatEvent{T: time.Now().UnixMilli(), Type: "system", Subtype: "session_recovered"})
		}
		freshPrompt := prompt
		if s.conversationRuntime != nil {
			// Once the imported session is known to belong to the giver, an
			// overflow retry must not restore that session for the receiver.
			useFreshReceiver = useFreshReceiver || handoffFromOwner
			restoreCheckpoint := overflow && !useFreshReceiver
			through := prepared.History.ThroughSeq
			prepared, err = s.conversationRuntime.PrepareRun(ctx, chat.RunPreparation{
				ChatID: id, RunID: newLedgerRunID(), Provider: providerID, BoundInstructionsKey: instructionsKey,
				AccountID: meta.AccountID, ForceFresh: !restoreCheckpoint, RestoreCheckpoint: restoreCheckpoint, AllowNativeFork: restoreCheckpoint && descriptor.Features.Sessions.Fork, ThroughSeq: &through,
			})
			if err != nil {
				return err
			}
		} else {
			freshPrompt = promptWithVisibleHistory(priorEvents, freshPrompt)
		}
		attempt.request.Prompt, attempt.request.ResumeID = freshPrompt, prepared.ResumeID
		attempt.request.Skills = skillsToInvoke(descriptor.Features.Skills, providerID, picked, loaded, prepared.ResumeID != "" && prepared.NativeCheckpoint == "")
		attempt.request.Fork = prepared.NativeCheckpoint != ""
		attempt.request.NativeCheckpoint = prepared.NativeCheckpoint
		attempt.request.NativeConversationID = ""
		if prepared.ResumeID != "" {
			attempt.request.NativeConversationID = prepared.NativeConversationID
		}
		err = attempt.execute(ctx, prepared, emit)
	}
	// Once the run is stopped, whatever its provider reports is the stop's
	// doing: a cancellation, or a command the stop killed.
	stopped := ctx.Err() != nil
	if err != nil && !errors.Is(err, harnessservice.ErrRunFailed) && !stopped {
		message := string(providerID) + " exit: " + err.Error()
		if !attempt.started {
			// Remote refused the message before the CLI started, so nothing
			// exited: a handoff that does not fit, an unusable account.
			message = "could not start " + string(providerID) + ": " + err.Error()
		}
		emit(ChatEvent{T: time.Now().UnixMilli(), Type: "error", Message: message})
	}
	return err
}

// takeSelectedSkills moves the chat's skills selected for provider into its
// loaded skills, as this message invokes them, and clears the selection. It
// returns the skills picked and those the chat had loaded for provider
// before. A module without skills takes none.
func (s *Service) takeSelectedSkills(ctx context.Context, id chat.ID, meta *ChatMeta, provider harnessservice.ProviderID, strategy harnessmodule.SkillStrategy) (picked, loaded []chat.SkillRef) {
	if strategy == harnessmodule.SkillsNone {
		return nil, nil
	}
	picked, loaded = skillsOf(provider, meta.SelectedSkills), skillsOf(provider, meta.LoadedSkills)
	if len(picked) == 0 {
		return picked, loaded
	}
	updated, err := s.store.Update(ctx, id, func(m *ChatMeta) {
		m.SelectedSkills = nil
		m.LoadedSkills = chat.NormalizeSelectedSkills(append(slices.Clone(m.LoadedSkills), picked...), chat.Provider(provider))
	})
	if err == nil {
		meta.SelectedSkills, meta.LoadedSkills = updated.SelectedSkills, updated.LoadedSkills
	}
	return picked, loaded
}

// restoreSelectedSkills gives a failed message's picked skills back to the
// composer and forgets them as loaded, unless the chat had loaded them
// before.
func (s *Service) restoreSelectedSkills(ctx context.Context, id chat.ID, picked, loaded []chat.SkillRef) {
	if len(picked) == 0 {
		return
	}
	before := map[string]bool{}
	for _, skill := range loaded {
		before[skillKey(skill)] = true
	}
	_, _ = s.store.Update(ctx, id, func(m *ChatMeta) {
		if len(m.SelectedSkills) == 0 {
			m.SelectedSkills = picked
		}
		m.LoadedSkills = slices.DeleteFunc(m.LoadedSkills, func(skill chat.SkillRef) bool {
			key := skillKey(skill)
			return !before[key] && slices.ContainsFunc(picked, func(p chat.SkillRef) bool { return skillKey(p) == key })
		})
	})
}
