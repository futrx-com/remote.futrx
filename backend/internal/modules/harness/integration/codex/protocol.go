package codex

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// appServerRequestID is the JSON-RPC ID of a request Remote sends to the app
// server. Each request kind has a fixed ID (see constants.go), so a response is
// dispatched by its ID alone.
type appServerRequestID int

// protocol is one app-server process's conversation for a run, as an
// adapter.Protocol. It completes the handshake, opens, resumes, forks, or
// restores the run's thread, verifies a checkpoint fork, imports staged
// history, starts the turn, and turns the server's notifications into
// events: the turn's content, the subagent threads multiplexed onto the
// same stream as collaboration cards, and the turn's end. Server requests
// become interactions the user answers. It performs no I/O.
type protocol struct {
	req       service.RunRequest
	label     string
	parser    *appServerEventParser
	subagents *appServerSubagentTracker
	requests  *appServerRequestHandler
	// out collects what the current call produces.
	out      adapter.Output
	threadID string
	turnID   string
	// turnRequested is set once turn/start is sent.
	turnRequested bool
	// interruptWanted is set by an interrupt the turn cannot take yet;
	// interruptSent once turn/interrupt is sent.
	interruptWanted bool
	interruptSent   bool
	terminals       terminals
	// ended limits traffic to job observations and late notifications.

	ended bool
	// openCollaborations are collaboration items started and not yet
	// completed, by item ID.
	openCollaborations map[string]service.Event
	// rootStatus and collaborationStatus close, once the output ends, the
	// subagents and collaborations still open when the turn ended.
	rootStatus, collaborationStatus string
}

var _ adapter.Finisher = (*protocol)(nil)

// NewProtocol returns the app-server protocol of one process of run, whose
// CLI label names in messages. Its first turn is the run's message, with
// the skills it invokes mentioned ahead. A run importing history into a
// session it resumes forks that session, so the history lands in an
// isolated thread.
func NewProtocol(run adapter.Run, label string) adapter.Protocol {
	req := run.Request
	req.Prompt = PromptWithSkills(run.Message.Skills(), run.Message.Text())
	if req.HistoryPrefix != "" && req.ResumeID != "" {
		req.Fork = true
	}
	p := &protocol{req: req, label: label, openCollaborations: map[string]service.Event{}}
	p.parser = newAppServerEventParser(req, label)
	p.subagents = newAppServerSubagentTracker(p.parser)
	p.requests = newAppServerRequestHandler(req, p.interaction, p.write)
	return p
}

// LaunchArgs returns the arguments that start the app server for run,
// around providerConfig, the provider's own configuration arguments. It
// refuses a run the protocol cannot serve: a restored compacted session
// that resumes nothing or does more than resume, and a checkpoint without
// the fork it constrains.
func LaunchArgs(providerConfig []string, run adapter.Run) ([]string, error) {
	req := run.Request
	if req.RestoreCompactedSession && (req.ResumeID == "" || req.Fork || req.HistoryPrefix != "" || req.NativeCheckpoint != "") {
		return nil, errors.New("expected a compacted receiver session to resume")
	}
	if req.NativeCheckpoint != "" && (!req.Fork || req.ResumeID == "") {
		return nil, fmt.Errorf("%w: native checkpoint requires a source session and fork", service.ErrNativeCheckpointUnavailable)
	}
	args := AppServerArgs(providerConfig, req)
	if req.Overrides != nil {
		if req.ResumeID != "" || req.Fork || req.ExportsContext() {
			return nil, adapter.ErrInvalidInput
		}
		return append(args, "-c", "features.hooks=false", "-c", "mcp_servers={}"), nil
	}
	// Context maintenance has its own tool policy.
	if enabled, ok := run.Options.Bool(adapter.StandardWebSearch); ok && !req.ExportsContext() {
		setting := `web_search="disabled"`
		if enabled {
			setting = `web_search="cached"`
		}
		args = append(args, "-c", setting)
	}
	return args, nil
}

// Start sends the initialize request; the handshake goes on when the
// server answers.
func (p *protocol) Start() (adapter.Output, error) {
	p.request("initialize", appServerInitializeRequestID, initializeParams())
	return p.flush(), nil
}

// Decode reads one line from the server: a request for the user, a
// notification, or the answer to one of Remote's requests. After the turn
// ended, only late notifications and terminal list replies are read.
func (p *protocol) Decode(line []byte) (adapter.Output, error) {
	var envelope appServerEnvelope
	if err := json.Unmarshal(line, &envelope); err != nil {
		return adapter.Output{}, fmt.Errorf("decode %s app-server line: %w", p.label, err)
	}
	switch {
	case p.ended:
		if id, ok := rpcResponseID(envelope.ID); ok && id == appServerTerminalsRequestID && envelope.Method == "" {
			p.terminals.reconcile(p, envelope)
		}
		if envelope.Method != "" && len(envelope.ID) == 0 {
			p.lateNotification(envelope)
		}
	case envelope.Method != "" && len(envelope.ID) > 0:
		p.serverRequest(envelope)
	case envelope.Method != "":
		if envelope.Method == "serverRequest/resolved" {
			if event := p.requests.Resolve(envelope.Params); event != nil {
				p.interaction(*event)
			}
		}
		p.notification(envelope)
	default:
		p.response(envelope)
	}
	return p.flush(), nil
}

// Send answers a server request with the user's reply, or interrupts the
// turn: at once when the turn is known, otherwise as soon as it is. Before
// the turn is asked for there is nothing to end cleanly, so the interrupt
// is refused and the platform stops the process. Steering is not
// supported.
func (p *protocol) Send(input adapter.Input) (adapter.Output, error) {
	switch input.Kind {
	case adapter.InputAnswer:
		if err := p.requests.Respond(input.Answer); err != nil {
			return adapter.Output{}, err
		}
	case adapter.InputInterrupt:
		if !p.turnRequested {
			return adapter.Output{}, fmt.Errorf("%w: no turn to interrupt yet", adapter.ErrInputUnsupported)
		}
		p.interruptWanted = true
		p.interrupt()
	default:
		return adapter.Output{}, adapter.ErrInputUnsupported
	}
	return p.flush(), nil
}

// serverRequest keeps a request for the user pending until the user
// answers it.
func (p *protocol) serverRequest(envelope appServerEnvelope) {
	ids := nativeIDs(envelope.Params)
	if p.threadID == "" {
		p.threadID = ids.ThreadID
	}
	if p.turnID == "" {
		p.turnID = ids.TurnID
	}
	if err := p.requests.Handle(envelope); err != nil {
		p.fail(err, err.Error())
		return
	}
	p.interrupt()
}

// notification reports a notification's events. One from another thread
// belongs to a subagent and updates its collaboration card; the parent's
// turn ending finishes the run.
func (p *protocol) notification(envelope appServerEnvelope) {
	ids := nativeIDs(envelope.Params)
	if p.threadID == "" {
		p.threadID = ids.ThreadID
	}
	if p.threadID != "" && ids.ThreadID != "" && ids.ThreadID != p.threadID {
		// The server multiplexes subagent threads on the same stream. Their
		// messages, usage, and turn completions are not the parent's.
		p.childNotification(envelope, ids.ThreadID)
		return
	}
	if p.turnID == "" {
		p.turnID = ids.TurnID
	}
	p.interrupt()
	if p.terminals.observe(envelope, p) {
		return
	}
	for _, event := range p.parser.ParseNotification(envelope.Method, envelope.Params) {
		if isTerminalEvent(event.Type) {
			p.turnEnded(event)
			return
		}
		p.trackCollaboration(event)
		p.content(event)
	}
}

// childNotification forwards the existing collaboration snapshot. Only an
// explicit active child turn can keep the server open after the parent ends.
func (p *protocol) childNotification(envelope appServerEnvelope, id string) {
	for _, event := range p.subagents.ParseNotification(p.threadID, envelope.Method, envelope.Params) {
		p.content(event)
		if !p.ended || event.Type != service.EventCollaboration {
			continue
		}
		state := p.subagents.states[id]
		if state.activeTurn && state.status == "inProgress" {
			if !state.held && envelope.Method == "turn/started" {
				state.held = true
				p.emit(adapter.Event{Kind: adapter.EventJobStarted, JobID: event.ItemID})
			}
		} else if state.held {
			state.held = false
			p.emit(adapter.Event{Kind: adapter.EventJobFinished, JobID: event.ItemID})
		}
	}
}

// lateNotification reports a notification that arrived after the turn
// ended, except content that would show the agent working again, which
// belongs to the ended turn and would open a new one.
func (p *protocol) lateNotification(envelope appServerEnvelope) {
	ids := nativeIDs(envelope.Params)
	if p.threadID != "" && ids.ThreadID != "" && ids.ThreadID != p.threadID {
		p.childNotification(envelope, ids.ThreadID)
		return
	}
	if p.terminals.observe(envelope, p) {
		return
	}
	for _, event := range p.parser.ParseNotification(envelope.Method, envelope.Params) {
		if isTerminalEvent(event.Type) || opensTurn(event.Type) {
			continue
		}
		p.trackCollaboration(event)
		p.content(event)
	}
}

// turnEnded settles the parent turn. Register open jobs first so the runner
// keeps stdin open until the last background result arrives.
func (p *protocol) turnEnded(event service.Event) {
	p.rootStatus, p.collaborationStatus = "completed", "turnEnded"
	switch event.Type {
	case service.EventRunInterrupted:
		p.rootStatus, p.collaborationStatus = "interrupted", "interrupted"
	case service.EventRunFailed:
		p.rootStatus, p.collaborationStatus = "failed", "failed"
	}
	p.requests.ResolveAll("turn_ended")
	usage := parsedUsage(event.Usage)
	switch event.Type {
	case service.EventRunCompleted:
		for _, c := range p.terminals.pending {
			p.emit(c.job.Event("running"))
			c.dirty = false
		}
		p.terminals.poll(p)
		for id, state := range p.subagents.states {
			if state.status == "inProgress" && state.activeTurn {
				state.held = true
				p.emit(adapter.Event{Kind: adapter.EventJobStarted, JobID: subagentEventID(id)})
			}
		}
		p.emit(adapter.Event{
			Kind: adapter.EventTurnCompleted, TurnID: p.turnID, Usage: usage,
			ContextTokens: event.ContextTokens, Checkpoint: event.NativeCheckpoint,
		})
	case service.EventRunInterrupted:
		p.emit(adapter.Event{Kind: adapter.EventTurnCompleted, TurnID: p.turnID, Usage: usage, Interrupted: true})
	default:
		message := event.Message
		if message == "" {
			// The error notification said it already; the run reports it once.
			message = p.parser.lastTerminalError
		}
		p.emit(adapter.Event{Kind: adapter.EventFailed, Err: turnFailure(event), Message: message, Usage: usage})
	}
	if event.Type == service.EventRunCompleted {
		p.ended = true
		if len(p.terminals.pending) > 0 || p.subagents.busy() {
			return
		}
	}
	p.end()
}

// PollJobs refreshes background terminals while the app-server remains open.
func (p *protocol) PollJobs() adapter.Output {
	if p.ended {
		p.terminals.poll(p)
	}
	return p.flush()
}

// Finish closes the subagents and collaborations still open once the
// server's output ended: as the turn ended, or as failed when it never did.
func (p *protocol) Finish() adapter.Output {
	rootStatus, collaborationStatus := p.rootStatus, p.collaborationStatus
	if rootStatus == "" {
		rootStatus, collaborationStatus = "failed", "failed"
	}
	for _, update := range p.subagents.Finalize(rootStatus) {
		p.content(update)
	}
	p.finalizeOpenCollaborations(collaborationStatus)
	return p.flush()
}

// response advances the conversation on the answer to one of Remote's
// requests, or fails the run on an error answer.
func (p *protocol) response(envelope appServerEnvelope) {
	id, ok := rpcResponseID(envelope.ID)
	if !ok {
		return
	}
	if envelope.Error != nil {
		err := p.responseError(id, envelope.Error.Message)
		p.fail(err, err.Error())
		return
	}
	result := envelope.Result
	switch id {
	case appServerInitializeRequestID:
		if p.req.Overrides != nil {
			// Older versions silently ignore unknown JSON fields. Never launch an
			// isolated turn without the verified app-server protocol.
			var init struct{ UserAgent string }
			version := provisioning.MustCLIVersion(CodexHarnessVersionPin)
			if json.Unmarshal(result, &init) != nil || !strings.Contains(init.UserAgent, "/"+version+" ") {
				p.fail(nil, "tool isolation requires the pinned Codex CLI")
				return
			}
		}
		p.notify("initialized", map[string]any{})
		if p.req.RestoreCompactedSession {
			p.request("thread/unarchive", appServerUnarchiveRequestID, map[string]string{"threadId": p.req.ResumeID})
			return
		}
		p.requestThread()
	case appServerUnarchiveRequestID:
		var restored struct{ Thread appServerThread }
		if err := json.Unmarshal(result, &restored); err != nil || restored.Thread.ID != p.req.ResumeID {
			p.fail(nil, "app-server did not restore the selected compacted session")
			return
		}
		p.requestThread()
	case appServerThreadRequestID:
		p.threadOpened(result)
	case appServerCheckpointRequestID:
		p.checkpointVerified(result)
	case appServerInjectRequestID:
		p.startTurn()
	case appServerTurnRequestID:
		p.turnStarted(result)
	case appServerInterruptRequestID:
		// Not the end: turn/completed reports the interrupted turn.
	}
}

// threadOpened checks the thread the server opened and goes on to verify a
// checkpoint fork, import history, or start the turn.
func (p *protocol) threadOpened(raw json.RawMessage) {
	var result appServerThreadResult
	if err := json.Unmarshal(raw, &result); err != nil {
		p.fail(nil, fmt.Sprintf("decode %s thread response: %v", p.label, err))
		return
	}
	if p.req.Overrides != nil && !result.Thread.Ephemeral {
		p.fail(nil, "Codex refused an isolated thread")
		return
	}
	if result.Thread.ID == "" || result.Model == "" {
		p.fail(nil, p.label+" app-server returned an incomplete thread")
		return
	}
	if p.req.ResumeID != "" && !p.req.Fork && result.Thread.ID != p.req.ResumeID {
		p.fail(service.ErrSessionNotFound, "")
		return
	}
	p.threadID = result.Thread.ID
	if p.req.HistoryPrefix != "" && p.req.NativeCheckpoint == "" && p.threadID == p.req.ResumeID {
		p.fail(nil, "history import requires an isolated receiver thread")
		return
	}
	// The server resolves aliases such as "auto" to the concrete model; the
	// usage the turn reports names that model.
	p.parser.req.Model = result.Model
	if p.req.NativeCheckpoint != "" {
		p.verifyCheckpoint()
		return
	}
	p.importHistory()
}

// verifyCheckpoint asks for the fork's latest turn. An older CLI can ignore
// the lastTurnId it does not know, so a successful fork alone does not
// prove the later turns were left out.
func (p *protocol) verifyCheckpoint() {
	if p.threadID == p.req.ResumeID {
		p.fail(service.ErrNativeCheckpointUnavailable, p.label+" fork reused the source thread")
		return
	}
	p.request("thread/turns/list", appServerCheckpointRequestID, map[string]any{
		"threadId": p.threadID, "limit": 1, "sortDirection": "desc", "itemsView": "notLoaded",
	})
}

// checkpointVerified checks that the fork's latest turn is the requested
// checkpoint, completed, then goes on.
func (p *protocol) checkpointVerified(raw json.RawMessage) {
	var result struct {
		Data []appServerTurnResult `json:"data"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		p.fail(service.ErrNativeCheckpointUnavailable, fmt.Sprintf("decode %s fork checkpoint: %v", p.label, err))
		return
	}
	if len(result.Data) != 1 || result.Data[0].ID != p.req.NativeCheckpoint || result.Data[0].Status != "completed" {
		p.fail(service.ErrNativeCheckpointUnavailable, p.label+" fork did not retain the requested completed turn boundary")
		return
	}
	p.importHistory()
}

// importHistory injects the staged history into the thread as user input,
// and the turn starts once the server took it; without staged history it
// starts at once.
func (p *protocol) importHistory() {
	if p.req.HistoryPrefix == "" {
		p.startTurn()
		return
	}
	blocks := historyTextBlocks("input_text", service.StagedHistoryPreamble+p.req.HistoryPrefix)
	item := map[string]any{"type": "message", "role": "user", "content": blocks}
	p.request("thread/inject_items", appServerInjectRequestID, map[string]any{"threadId": p.threadID, "items": []any{item}})
}

// startTurn reports a new or restored session, now that it is verified and
// holds the imported history, and sends the user's turn.
func (p *protocol) startTurn() {
	if p.threadID != p.req.ResumeID || p.req.RestoreCompactedSession {
		p.emit(adapter.Event{Kind: adapter.EventSessionIdentified, SessionID: p.threadID, Model: p.parser.req.Model})
	}
	p.turnRequested = true
	p.request("turn/start", appServerTurnRequestID, buildAppServerTurnParams(p.req, p.threadID, p.parser.req.Model))
}

// turnStarted records the turn the server started, reports that it took
// the input when the run tracks that, and sends a pending interrupt.
func (p *protocol) turnStarted(raw json.RawMessage) {
	var result struct {
		Turn appServerTurnResult `json:"turn"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		p.fail(nil, fmt.Sprintf("decode %s turn response: %v", p.label, err))
		return
	}
	if result.Turn.ID == "" {
		p.fail(nil, p.label+" app-server returned a turn without an id")
		return
	}
	p.turnID = result.Turn.ID
	if p.req.TrackInputAcceptance {
		p.content(service.Event{
			T: time.Now().UnixMilli(), Type: service.EventInputAccepted, Provider: p.req.Provider,
			SessionID: p.threadID, Status: "codex_turn_start_acknowledged",
			Native: &service.NativeEnvelope{
				SchemaVersion: service.NativeEnvelopeSchemaVersion, Method: "turn/start",
				ThreadID: p.threadID, TurnID: p.turnID, Payload: cloneRaw(raw),
			},
		})
	}
	p.interrupt()
}

// requestThread sends thread/start, thread/resume, or thread/fork.
func (p *protocol) requestThread() {
	if o := p.req.Overrides; o != nil {
		tools := make([]map[string]any, 0, len(o.Tools))
		for _, t := range o.Tools {
			tools = append(tools, map[string]any{"type": "function", "name": t.Name, "description": t.Description, "inputSchema": t.Parameters})
		}
		// Isolation requires an empty environment list and explicit instructions.
		// Cwd, inherited settings and permission profiles are forbidden.
		params := map[string]any{"ephemeral": true, "isolatedDynamicTools": true, "dynamicTools": tools, "environments": []string{}, "baseInstructions": o.SystemPrompt, "developerInstructions": ""}
		if model := sanitizeModel(p.req.Model); model != "" {
			params["model"] = model
		}
		p.request("thread/start", appServerThreadRequestID, params)
		return
	}
	request := buildAppServerThreadRequest(p.req)
	p.request(request.Method, appServerThreadRequestID, request.Params)
}

// interrupt sends turn/interrupt once one is wanted and the turn is known.
func (p *protocol) interrupt() {
	if !p.interruptWanted || p.interruptSent || p.ended || p.threadID == "" || p.turnID == "" {
		return
	}
	p.request("turn/interrupt", appServerInterruptRequestID, map[string]string{"threadId": p.threadID, "turnId": p.turnID})
	p.interruptSent = true
}

// responseError types an error answer: a missing resumed thread is
// service.ErrSessionNotFound, a failed checkpoint fork
// service.ErrNativeCheckpointUnavailable, and anything else names the
// request that failed.
func (p *protocol) responseError(id appServerRequestID, message string) error {
	message = strings.TrimSpace(message)
	if p.req.NativeCheckpoint != "" && (id == appServerThreadRequestID || id == appServerCheckpointRequestID) {
		return fmt.Errorf("%w: %s app-server checkpoint request: %s", service.ErrNativeCheckpointUnavailable, p.label, message)
	}
	if id == appServerThreadRequestID && !p.req.RestoreCompactedSession && p.req.ResumeID != "" && isMissingThread(message) {
		return fmt.Errorf("%w: %s", service.ErrSessionNotFound, message)
	}
	return fmt.Errorf("%s app-server request %d: %s", p.label, id, message)
}

// fail ends the run with err and message; what is still open closes when
// the output ends.
func (p *protocol) fail(err error, message string) {
	if p.ended {
		return
	}
	p.rootStatus, p.collaborationStatus = "failed", "failed"
	p.requests.ResolveAll("turn_ended")
	if err != nil && message == err.Error() {
		message = ""
	}
	p.emit(adapter.Event{Kind: adapter.EventFailed, Err: err, Message: message})
	p.end()
}

// end closes the input, so the server exits once it has flushed what it
// still has.
func (p *protocol) end() {
	p.ended = true
	p.out.CloseInput = true
}

// trackCollaboration remembers each collaboration item started and not yet
// completed, so the turn's end can close the ones the server never does.
func (p *protocol) trackCollaboration(event service.Event) {
	if event.Type != service.EventCollaboration || event.ItemID == "" {
		return
	}
	if event.Native != nil && event.Native.Method == "item/completed" {
		delete(p.openCollaborations, event.ItemID)
		return
	}
	p.openCollaborations[event.ItemID] = event
}

// finalizeOpenCollaborations reports, in item order, a final copy of every
// collaboration item the server never completed, with status and a
// "missingItemCompletion" marker.
func (p *protocol) finalizeOpenCollaborations(status string) {
	ids := make([]string, 0, len(p.openCollaborations))
	for id := range p.openCollaborations {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		event := p.openCollaborations[id]
		event.T = time.Now().UnixMilli()
		event.Status = status
		event.Data = collaborationResolutionData(event.Data, status)
		event.Raw, event.Native = nil, nil
		p.content(event)
		delete(p.openCollaborations, id)
	}
}

// interaction reports a request handler event: a request waiting for the
// user, or its resolution.
func (p *protocol) interaction(event service.Event) {
	interaction := &adapter.Interaction{ID: event.InteractionID, Method: event.ToolName}
	if event.Type == service.EventInteractionRequest {
		interaction.Payload, interaction.Kind = event.Input, adapter.InteractionKind(event.Status)
		if p.req.Overrides != nil && event.ToolName == "item/tool/call" {
			var call struct {
				Tool      string
				Arguments json.RawMessage
				Namespace *string
			}
			if json.Unmarshal(event.Input, &call) == nil && call.Namespace == nil {
				interaction.Method = "app/tool"
				interaction.Payload, _ = json.Marshal(map[string]any{"name": call.Tool, "arguments": call.Arguments})
			}
		}
		p.emit(adapter.Event{Kind: adapter.EventInteractionRequested, Interaction: interaction})
		return
	}
	interaction.Status, interaction.Answers = event.Status, event.Data
	p.emit(adapter.Event{Kind: adapter.EventInteractionResolved, Interaction: interaction})
}

// content reports a chat event.
func (p *protocol) content(event service.Event) {
	p.emit(adapter.Event{Kind: adapter.EventContent, Content: &event})
}

// emit adds event to the current output.
func (p *protocol) emit(event adapter.Event) {
	p.out.Events = append(p.out.Events, event)
}

// request writes a JSON-RPC request.
func (p *protocol) request(method string, id appServerRequestID, params any) {
	_ = p.write(map[string]any{"method": method, "id": id, "params": params})
}

// notify writes a JSON-RPC notification.
func (p *protocol) notify(method string, params any) {
	_ = p.write(map[string]any{"method": method, "params": params})
}

// write adds message, as one JSON line, to the current output.
func (p *protocol) write(message any) error {
	line, err := json.Marshal(message)
	if err != nil {
		return err
	}
	p.out.Writes = append(p.out.Writes, append(line, '\n'))
	return nil
}

// flush returns the current output and starts a new one.
func (p *protocol) flush() adapter.Output {
	out := p.out
	p.out = adapter.Output{}
	return out
}

// parsedUsage returns raw, a usage payload, as a Usage, or nil.
func parsedUsage(raw json.RawMessage) *service.Usage {
	usage, ok := service.ParseUsage(raw)
	if !ok {
		return nil
	}
	return &usage
}

// turnFailure types a failed turn from its error's codexErrorInfo and
// limit subtype: the context window is service.ErrContextLimit, the plan's
// limits adapter.ErrRateLimited, and a rejected login, said outright or as
// HTTP 401, adapter.ErrNotSignedIn. It returns nil for any other failure.
func turnFailure(event service.Event) error {
	switch event.Subtype {
	case "context_limit":
		return service.ErrContextLimit
	case "quota_limit":
		return adapter.ErrRateLimited
	}
	var params appServerTurnCompletedParams
	if json.Unmarshal(event.Raw, &params) != nil || params.Turn.Error == nil {
		return nil
	}
	info := params.Turn.Error.CodexErrorInfo
	if string(info) == `"unauthorized"` {
		return adapter.ErrNotSignedIn
	}
	var failure map[string]struct {
		HTTPStatusCode *int `json:"httpStatusCode"`
	}
	if json.Unmarshal(info, &failure) == nil {
		for _, detail := range failure {
			if detail.HTTPStatusCode != nil && *detail.HTTPStatusCode == 401 {
				return adapter.ErrNotSignedIn
			}
		}
	}
	return nil
}

// opensTurn reports whether an event shows the agent working, which the
// platform takes as a turn in progress.
func opensTurn(eventType service.EventType) bool {
	switch eventType {
	case service.EventInputAccepted, service.EventAssistantTextDelta, service.EventReasoningDelta,
		service.EventToolStarted, service.EventToolCompleted:
		return true
	default:
		return false
	}
}

// isTerminalEvent reports whether eventType ends the run: completed, failed, or
// interrupted.
func isTerminalEvent(eventType service.EventType) bool {
	switch eventType {
	case service.EventRunCompleted, service.EventRunFailed, service.EventRunInterrupted:
		return true
	default:
		return false
	}
}

// collaborationResolutionData returns raw with "status" set to status and
// "remoteResolution" set to "missingItemCompletion", marking a collaboration
// item that Remote closed because the app server never completed it.
func collaborationResolutionData(raw json.RawMessage, status string) json.RawMessage {
	data := make(map[string]any)
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &data)
	}
	data["status"] = status
	data["remoteResolution"] = "missingItemCompletion"
	encoded, err := json.Marshal(data)
	if err != nil {
		return cloneRaw(raw)
	}
	return encoded
}

// rpcResponseID decodes a response's ID as one of Remote's request IDs. It
// reports false when the ID is missing or not an integer.
func rpcResponseID(raw json.RawMessage) (appServerRequestID, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var id appServerRequestID
	if err := json.Unmarshal(raw, &id); err != nil {
		return 0, false
	}
	return id, true
}

// isMissingThread reports whether an error message says the thread or its
// rollout was not found.
func isMissingThread(message string) bool {
	lower := strings.ToLower(message)
	return strings.Contains(lower, "not found") || strings.Contains(lower, "no rollout")
}
