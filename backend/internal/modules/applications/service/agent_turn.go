package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// AgentTurnRepository keeps the turn receipts of each installed copy.
type AgentTurnRepository interface {
	Get(context.Context, string, string) (applications.AgentTurnRecord, bool, error)
	Put(context.Context, string, applications.AgentTurnRecord) error
	Delete(context.Context, string, string) error
	Remove(context.Context, string) error
}

// AgentChats reads the chat an application turn runs in.
type AgentChats interface {
	Get(context.Context, chat.ID) (chat.Meta, error)
	EventPage(context.Context, chat.ID, chat.EventPageQuery) (chat.EventPage, error)
}

// AgentConversations is bound to the installed-app database.
type AgentConversations interface {
	AgentChats
	Create(context.Context, runservice.Actor, string, chat.Meta, api.AgentSelection) (chat.Meta, error)
	CatalogForScope(context.Context, chat.ProjectID, runservice.Actor) ([]api.AgentHarness, error)
	RemoveInstance(context.Context, string) error
}

// AgentProjects reports whether a user is a member of a project.
type AgentProjects interface {
	HasAccess(context.Context, project.ID, string) (bool, error)
}

// AgentIdentities answers who is registered and who administers the server.
type AgentIdentities interface {
	IsRegistered(context.Context, string) (bool, error)
	IsAdmin(context.Context, string) (bool, error)
}

// AgentPrompts starts agent runs.
type AgentPrompts interface {
	Start(runservice.StartInput, func(chat.Event)) (runservice.RunHandle, error)
}

// AgentDependencies are the services the agent runtime starts and reads
// turns through.
type AgentDependencies struct {
	Chats          AgentChats
	Private        AgentConversations
	Projects       AgentProjects
	Identities     AgentIdentities
	Prompts        AgentPrompts
	ProjectPrompts AgentPrompts
	Turns          AgentTurnRepository
}

// AgentTurnsFactory is implemented by the service and bound by the process host
// at composition time. The process adapter never decides execution authority.
type AgentTurnsFactory interface{ AgentTurnsForInstance(string) api.AgentTurns }

// AgentRuntimeHost is a backend host that binds agent turns into the
// backends it starts.
type AgentRuntimeHost interface{ SetAgentTurns(AgentTurnsFactory) }

// agentRequestKey names one turn request of one installed copy.
type agentRequestKey struct{ instanceID, requestID string }

// agentRuntime runs the agent turns application backends start: it
// authorizes each turn against its chat and owner, starts it, and records its
// receipt when it ends. Turns end with ctx.
type agentRuntime struct {
	AgentDependencies
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	active    map[agentRequestKey]applications.AgentTurnRecord
	wait      sync.WaitGroup
	inventory *inventory
}

// agentTurns serves the agent turn calls of installed backends. Without a
// runtime every call reports the runtime unavailable.
type agentTurns struct {
	inventory *inventory
	runtime   *agentRuntime
}

// instanceAgentTurns is the agent turn capability bound into one installed
// backend.
type instanceAgentTurns struct {
	turns      *agentTurns
	instanceID string
}

// liveTurn joins an admitted run to the original streaming caller.
type liveTurn struct {
	ctx      context.Context
	handle   runservice.RunHandle
	finished chan api.AgentTurn
}

// newAgentRuntime returns a runtime whose turns end with ctx.
func newAgentRuntime(ctx context.Context, deps AgentDependencies, inv *inventory) *agentRuntime {
	ctx, cancel := context.WithCancel(ctx)
	return &agentRuntime{AgentDependencies: deps, ctx: ctx, cancel: cancel, active: map[agentRequestKey]applications.AgentTurnRecord{}, inventory: inv}
}

// installation returns a running copy and its catalog entry if the backend may start agent turns.
func (t *agentTurns) installation(ctx context.Context, id string) (applications.Instance, Application, error) {
	i, a, err := t.inventory.load(ctx, id)
	if err != nil || i.Status != applications.StatusRunning || a.Backend == nil || !a.Backend.AgentTurns {
		return applications.Instance{}, Application{}, api.ErrAgentAccess
	}
	return i, a, nil
}

// authorizedChat checks membership and the installation and owner of private
// chats. A project installation can discover and start without a template.
// A global installation needs an authorized chat or a selected project.
func (r *agentRuntime) authorizedChat(ctx context.Context, i applications.Instance, id, email string) (chat.Meta, runservice.Actor, error) {
	var meta chat.Meta
	var err error
	if r.Chats == nil || r.Identities == nil || email == "" {
		return chat.Meta{}, runservice.Actor{}, api.ErrAgentAccess
	}
	switch {
	case id == "":
		if i.Scope != applications.ScopeProject || i.ProjectID == "" || i.ID == "" {
			return chat.Meta{}, runservice.Actor{}, api.ErrAgentAccess
		}
		meta.ProjectID = chat.ProjectID(i.ProjectID)
	default:
		// IDs are opaque. Resolve in the installation store first and never
		// fall back on an ownership mismatch or a storage error.
		err = chat.ErrNotFound
		if r.Private != nil && chat.ValidID(chat.ID(id)) {
			meta, err = r.Private.Get(ctx, chat.ID(id))
		}
		if errors.Is(err, chat.ErrNotFound) {
			meta, err = r.Chats.Get(ctx, chat.ID(id))
			if err != nil || meta.PrivateOwner != "" {
				return chat.Meta{}, runservice.Actor{}, fmt.Errorf("%w: chat unavailable", api.ErrAgentAccess)
			}
		} else if err != nil || meta.PrivateOwner != email || i.ID == "" || meta.ApplicationInstanceID != i.ID {
			return chat.Meta{}, runservice.Actor{}, api.ErrAgentAccess
		}
	}
	if meta.SetupRepair || (i.Scope == applications.ScopeProject && string(meta.ProjectID) != i.ProjectID) {
		return chat.Meta{}, runservice.Actor{}, api.ErrAgentAccess
	}
	registered, err := r.Identities.IsRegistered(ctx, email)
	if err != nil {
		return chat.Meta{}, runservice.Actor{}, err
	}
	if !registered {
		return chat.Meta{}, runservice.Actor{}, api.ErrAgentAccess
	}
	admin, err := r.Identities.IsAdmin(ctx, email)
	if err != nil {
		return chat.Meta{}, runservice.Actor{}, err
	}
	if !admin && meta.ProjectID != "" {
		if r.Projects == nil {
			return chat.Meta{}, runservice.Actor{}, api.ErrAgentAccess
		}
		allowed, err := r.Projects.HasAccess(ctx, project.ID(meta.ProjectID), email)
		if err != nil {
			return chat.Meta{}, runservice.Actor{}, err
		}
		if !allowed {
			return chat.Meta{}, runservice.Actor{}, api.ErrAgentAccess
		}
	}
	return meta, runservice.Actor{Email: email, IsAdmin: admin}, nil
}

// authorize rechecks the grant against the currently installed app and actor.
func (r *agentRuntime) authorize(ctx context.Context, i applications.Instance, id, email string) (runservice.Actor, error) {
	if id == "" {
		return runservice.Actor{}, api.ErrAgentAccess
	}
	_, a, err := r.authorizedChat(ctx, i, id, email)
	return a, err
}

// start starts the turn in, or returns its receipt when it already ran.
func (t *agentTurns) start(id string, in api.AgentTurnRequest, live *liveTurn) (api.AgentTurn, error) {
	unlock, ok := t.inventory.locks.tryRLock(id)
	if !ok {
		return api.AgentTurn{}, api.ErrAgentBusy
	}
	defer unlock()
	r := t.runtime
	if r == nil || r.Turns == nil || r.Prompts == nil || r.Private == nil {
		return api.AgentTurn{}, api.ErrAgentUnavailable
	}
	if err := r.ctx.Err(); err != nil {
		return api.AgentTurn{}, err
	}
	if len(in.ChatID) > 256 || strings.TrimSpace(in.RequestID) == "" || len(in.RequestID) > 256 || strings.TrimSpace(in.Prompt) == "" || len(in.Prompt) > 32<<10 || len(in.Context) > 64<<10 || (len(in.Context) > 0 && !json.Valid(in.Context)) {
		return api.AgentTurn{}, errors.New("requestId and prompt required, or invalid input size or context")
	}
	in.OwnerEmail = strings.ToLower(strings.TrimSpace(in.OwnerEmail))
	in.Context = bytes.Clone(in.Context)
	if in.Overrides != nil {
		data, err := json.Marshal(in.Overrides)
		if err != nil || len(data) > 256<<10 {
			return api.AgentTurn{}, run.ErrCLIOverrides
		}
		in.Overrides = new(api.AgentOverrides)
		if err := json.Unmarshal(data, in.Overrides); err != nil {
			return api.AgentTurn{}, err
		}
	}
	ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()
	i, app, err := t.installation(ctx, id)
	if err != nil {
		return api.AgentTurn{}, err
	}
	// Global installations may explicitly select a project on creation.
	// The usual membership and create checks still apply to that project.
	if in.ProjectID != "" {
		if in.ChatID != "" || !project.ValidID(project.ID(in.ProjectID)) || (i.Scope == applications.ScopeProject && i.ProjectID != in.ProjectID) {
			return api.AgentTurn{}, api.ErrAgentAccess
		}
		i.Scope, i.ProjectID = applications.ScopeProject, in.ProjectID
	}
	source, actor, err := r.authorizedChat(ctx, i, in.ChatID, in.OwnerEmail)
	if err != nil {
		return api.AgentTurn{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.ctx.Err(); err != nil {
		return api.AgentTurn{}, err
	}
	key := agentRequestKey{id, in.RequestID}
	record, active := r.active[key]
	if !active {
		var exists bool
		record, exists, err = r.Turns.Get(ctx, id, in.RequestID)
		if err != nil {
			return api.AgentTurn{}, err
		}
		if !exists {
			record = applications.AgentTurnRecord{Request: in}
		}
	}
	if !sameAgentRequest(record.Request, in) {
		return api.AgentTurn{}, api.ErrAgentRequestChanged
	}
	// Restart recovery reuses a saved private conversation, including when
	// the original request used a project chat as its template.
	if record.Turn.ChatID != "" && record.Turn.ChatID != in.ChatID {
		source, actor, err = r.authorizedChat(ctx, i, record.Turn.ChatID, in.OwnerEmail)
		if err != nil || source.PrivateOwner == "" {
			return api.AgentTurn{}, api.ErrAgentAccess
		}
	}
	if active || record.Turn.Status == "succeeded" || record.Turn.Status == "failed" {
		return record.Turn, nil
	}
	if len(r.active) >= 2 {
		return api.AgentTurn{}, api.ErrAgentBusy
	}
	conversation := source
	prompts := r.Prompts
	// Scheduled Tasks delivers its background turns to the chat that created
	// the schedule. The catalog admits its Marketplace package under this ID.
	scheduledChat := app.ID == applications.ScheduledTasksID && app.Source == applications.SourceUploaded && !app.Private &&
		i.Scope == applications.ScopeProject && source.ID != "" && source.PrivateOwner == "" && live == nil && in.Overrides == nil
	if scheduledChat {
		prompts = r.ProjectPrompts
		if prompts == nil {
			return api.AgentTurn{}, api.ErrAgentUnavailable
		}
	} else if source.PrivateOwner == "" {
		conversation, err = r.Private.Create(ctx, actor, id, source, in.AgentSelection)
		if err != nil {
			return api.AgentTurn{}, err
		}
	}
	record.Turn = api.AgentTurn{RequestID: in.RequestID, ChatID: string(conversation.ID), Status: "running"}
	if err := r.Turns.Put(ctx, id, record); err != nil {
		return api.AgentTurn{}, err
	}
	parent := r.ctx
	if live != nil {
		parent = live.ctx
	}
	handle, err := prompts.Start(runservice.StartInput{
		Overrides: in.Overrides, Stream: live != nil,
		Selection: in.AgentSelection,
		ChatID:    conversation.ID, Prompt: in.Prompt, Actor: actor, ParentContext: parent,
		ApplicationInstanceID: id, ApplicationID: i.ApplicationID, ApplicationRequestID: in.RequestID, ApplicationContext: in.Context,
	}, nil)
	if err != nil {
		if removeErr := r.Turns.Delete(ctx, id, in.RequestID); removeErr != nil {
			return api.AgentTurn{}, removeErr
		}
		if errors.Is(err, run.ErrPromptAlreadyRunning) || errors.Is(err, run.ErrMaintenance) {
			return api.AgentTurn{}, api.ErrAgentBusy
		}
		return api.AgentTurn{}, err
	}
	record.Turn.TurnID = handle.TurnID
	r.active[key] = record
	r.wait.Add(1)
	if live != nil {
		live.handle = handle
	}
	go r.await(id, key, record, handle, live)
	// The pending receipt already fences restart recovery; retain admission if
	// recording the provider's transcript identity fails after the turn started.
	if err := r.Turns.Put(ctx, id, record); err != nil {
		return api.AgentTurn{}, err
	}
	return record.Turn, nil
}

// sameAgentRequest reports whether two requests are the same request.
func sameAgentRequest(a, b api.AgentTurnRequest) bool {
	left, _ := json.Marshal(a.Overrides)
	right, _ := json.Marshal(b.Overrides)
	return bytes.Equal(left, right) && a.ProjectID == b.ProjectID && a.AgentSelection == b.AgentSelection && a.RequestID == b.RequestID && a.ChatID == b.ChatID && a.OwnerEmail == b.OwnerEmail && a.Prompt == b.Prompt && bytes.Equal(a.Context, b.Context)
}

// await records how a started turn ended, retrying until the receipt is
// written, the copy is uninstalled, or the runtime stops.
func (r *agentRuntime) await(id string, key agentRequestKey, record applications.AgentTurnRecord, handle runservice.RunHandle, live *liveTurn) {
	defer r.wait.Done()
	if live != nil {
		defer close(live.finished)
	}
	defer func() { r.mu.Lock(); delete(r.active, key); r.mu.Unlock() }()
	select {
	case <-r.ctx.Done():
		return
	case result, ok := <-handle.Done:
		if !ok {
			result.Err = errors.New("agent run ended without a result")
		}
		record.Turn.Status = "succeeded"
		record.Turn.Output = result.Output
		if result.Err != nil {
			record.Turn.Status = "failed"
			record.Turn.Error = result.Err.Error()
		}
		for {
			r.mu.Lock()
			_, _, existsErr := r.inventory.load(r.ctx, id)
			if errors.Is(existsErr, applications.ErrNotFound) {
				r.mu.Unlock()
				return
			}
			err := r.Turns.Put(r.ctx, id, record)
			if err == nil {
				r.active[key] = record
			}
			r.mu.Unlock()
			if err == nil {
				if live != nil {
					live.finished <- record.Turn
				}
				return
			}
			select {
			case <-r.ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
	}
}

// read returns a turn's receipt and a page of its transcript.
func (t *agentTurns) read(id string, query api.AgentTurnQuery) (api.AgentTurn, error) {
	unlock, ok := t.inventory.locks.tryRLock(id)
	if !ok {
		return api.AgentTurn{}, api.ErrAgentBusy
	}
	defer unlock()
	r := t.runtime
	if r == nil || r.Turns == nil {
		return api.AgentTurn{}, api.ErrAgentUnavailable
	}
	ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()
	i, _, err := t.installation(ctx, id)
	if err != nil {
		return api.AgentTurn{}, err
	}
	r.mu.Lock()
	record, active := r.active[agentRequestKey{id, query.RequestID}]
	if !active {
		var found bool
		record, found, err = r.Turns.Get(ctx, id, query.RequestID)
		if err == nil && !found {
			err = api.ErrAgentTurnNotFound
		}
	}
	r.mu.Unlock()
	if err != nil {
		return api.AgentTurn{}, err
	}
	meta, _, err := r.authorizedChat(ctx, i, record.Turn.ChatID, record.Request.OwnerEmail)
	if err != nil {
		return api.AgentTurn{}, err
	}
	turn := record.Turn
	if !active && turn.Status == "running" {
		turn.Status = "interrupted"
	}
	if turn.TurnID == "" {
		return turn, nil
	}
	// A receipt can only read events from its own recorded turn ID.
	reader := r.Chats
	if meta.PrivateOwner != "" {
		reader = r.Private
	}
	limit := query.Limit
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	before := query.BeforeSeq
	for {
		page, err := reader.EventPage(ctx, chat.ID(turn.ChatID), chat.EventPageQuery{Limit: 200, BeforeSeq: before})
		if err != nil {
			return api.AgentTurn{}, err
		}
		for n := len(page.Events) - 1; n >= 0; n-- {
			event := page.Events[n]
			if event.TurnID != turn.TurnID {
				continue
			}
			if len(turn.Events) == limit {
				turn.HasMore = true
				break
			}
			data, err := json.Marshal(event)
			if err != nil {
				return api.AgentTurn{}, err
			}
			turn.Events = append(turn.Events, data)
			turn.NextBefore = event.Seq
		}
		if turn.HasMore || !page.HasMore || page.NextBefore == 0 {
			break
		}
		before = page.NextBefore
	}
	// Transcript pages use chronological order, like the browser history API.
	for l, h := 0, len(turn.Events)-1; l < h; l, h = l+1, h-1 {
		turn.Events[l], turn.Events[h] = turn.Events[h], turn.Events[l]
	}
	return turn, nil
}

// forget deletes a finished turn's receipt.
func (t *agentTurns) forget(id, requestID string) error {
	unlock, ok := t.inventory.locks.tryRLock(id)
	if !ok {
		return api.ErrAgentBusy
	}
	defer unlock()
	r := t.runtime
	if r == nil || r.Turns == nil {
		return api.ErrAgentUnavailable
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, _, err := t.installation(r.ctx, id); err != nil {
		return err
	}
	if _, active := r.active[agentRequestKey{id, requestID}]; active {
		return api.ErrAgentBusy
	}
	return r.Turns.Delete(r.ctx, id, requestID)
}

// close stops every turn and waits for their receipts to settle.
func (r *agentRuntime) close() {
	r.mu.Lock()
	r.cancel()
	r.mu.Unlock()
	r.wait.Wait()
}

// Start starts an agent turn for the backend.
func (a *instanceAgentTurns) Start(in api.AgentTurnRequest) (api.AgentTurn, error) {
	return a.turns.start(a.instanceID, in, nil)
}

// Read returns one of the backend's turns.
func (a *instanceAgentTurns) Read(in api.AgentTurnQuery) (api.AgentTurn, error) {
	return a.turns.read(a.instanceID, in)
}

// Forget deletes one of the backend's finished turns.
func (a *instanceAgentTurns) Forget(id string) error {
	return a.turns.forget(a.instanceID, id)
}

// Catalog applies the same installation, project and user checks as Start.
func (a *instanceAgentTurns) Catalog(id, email string) ([]api.AgentHarness, error) {
	t := a.turns
	r := t.runtime
	if r == nil {
		return nil, api.ErrAgentUnavailable
	}
	unlock, ok := t.inventory.locks.tryRLock(a.instanceID)
	if !ok {
		return nil, api.ErrAgentBusy
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()
	i, _, err := t.installation(ctx, a.instanceID)
	if err != nil {
		return nil, err
	}
	if r.Private == nil {
		return nil, api.ErrAgentUnavailable
	}
	meta, actor, err := r.authorizedChat(ctx, i, id, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return nil, err
	}
	return r.Private.CatalogForScope(ctx, meta.ProjectID, actor)
}

// Stream delivers events after admission releases the installation locks.
// Closing the client or the host cancels the provider and all pending calls.
func (a *instanceAgentTurns) Stream(ctx context.Context, in api.AgentTurnRequest, handler api.AgentStreamHandler) (api.AgentTurn, error) {
	r := a.turns.runtime
	if r == nil || handler == nil {
		return api.AgentTurn{}, api.ErrAgentUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, run.CLICompletionTimeout)
	defer cancel()
	stop := context.AfterFunc(r.ctx, cancel)
	defer stop()
	if err := ctx.Err(); err != nil {
		return api.AgentTurn{}, err
	}
	live := &liveTurn{ctx: ctx, finished: make(chan api.AgentTurn, 1)}
	turn, err := a.turns.start(a.instanceID, in, live)
	if err != nil || live.handle.Done == nil {
		return turn, err
	}
	if err = live.handle.Pump(ctx, handler); err != nil {
		return turn, err
	}
	select {
	case <-ctx.Done():
		return turn, ctx.Err()
	case result, ok := <-live.finished:
		if !ok {
			return turn, api.ErrAgentUnavailable
		}
		return result, nil
	}
}
