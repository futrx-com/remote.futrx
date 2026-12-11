package codexharness

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// appServerRequestID is the JSON-RPC ID of a request Remote sends to the app
// server. Each request kind has a fixed ID (see constants.go), so a response is
// dispatched by its ID alone.
type appServerRequestID int

// appServerRun is the state machine of one Remote turn on one app-server
// process: it opens or forks the thread, starts the turn or context operation,
// relays server requests and browser answers, translates notifications into
// events, and decides how the turn ended. Only the goroutine running execute
// touches it.
type appServerRun struct {
	ctx           context.Context
	req           service.RunRequest
	providerLabel string
	process       *appServerProcess

	emit               func(service.Event)
	eventParser        *appServerEventParser
	subagents          *appServerSubagentTracker
	requestHandler     *appServerRequestHandler
	rollout            *exportRollout
	threadID           string
	turnID             string
	cancelRequested    bool
	interruptSent      bool
	terminal           bool
	interrupted        bool
	runFailed          bool
	protocolErr        error
	terminalEvent      *service.Event
	openCollaborations map[string]service.Event
}

// Run owns one Codex app-server process for one Remote turn. Provider adapters
// supply their normalized identity and label while retaining responsibility
// for their CLI configuration, environment, and project preparation.
func Run(
	ctx context.Context,
	cmd *exec.Cmd,
	req service.RunRequest,
	providerLabel string,
	emit func(service.Event),
) error {
	if emit == nil {
		emit = func(service.Event) {}
	}
	return newAppServerRun(ctx, cmd, req, providerLabel, emit).execute()
}

// newAppServerRun prepares a run for cmd without starting it. A request that
// imports history into an existing session becomes a fork, so the history
// lands in an isolated thread.
func newAppServerRun(
	ctx context.Context,
	cmd *exec.Cmd,
	req service.RunRequest,
	providerLabel string,
	emit func(service.Event),
) *appServerRun {
	if req.HistoryPrefix != "" && req.ResumeID != "" {
		req.Fork = true
	}
	return &appServerRun{
		ctx:                ctx,
		req:                req,
		providerLabel:      providerLabel,
		emit:               emit,
		process:            newAppServerProcess(cmd, req.Provider, providerLabel, req.ConversationID),
		openCollaborations: make(map[string]service.Event),
	}
}

// execute runs the whole turn and blocks until the app server has exited. It
// rejects inconsistent compaction, restore, and checkpoint requests up front,
// then starts the process, sends initialize, consumes output, and returns the
// outcome from finish.
func (run *appServerRun) execute() error {
	if run.req.RestoreCompactedSession && (run.req.ResumeID == "" || run.req.Fork || run.req.ExportsContext() || run.req.HistoryPrefix != "" || run.req.NativeCheckpoint != "") {
		return fmt.Errorf("expected a compacted receiver session to resume")
	}
	if run.req.ContextOperation == service.CompactIncomingContext && run.req.HistoryPrefix == "" {
		return fmt.Errorf("receiver compaction requires staged history")
	}
	importCompact := (run.req.ContextOperation == service.CompactContext || run.req.ContextOperation == service.CompactIncomingContext) && run.req.HistoryPrefix != "" && run.req.ResumeID == ""
	if run.req.ExportsContext() && (run.rollout == nil || !importCompact && (!run.req.Fork || run.req.ResumeID == "") || run.req.Prompt != "") {
		return fmt.Errorf("native compaction requires a retained source session and an isolated fork")
	}
	if run.req.NativeCheckpoint != "" && (!run.req.Fork || run.req.ResumeID == "") {
		return fmt.Errorf("%w: native checkpoint requires a source session and fork", service.ErrNativeCheckpointUnavailable)
	}
	if err := run.start(); err != nil {
		return err
	}
	if err := run.initialize(); err != nil {
		run.abortInitialization()
		return err
	}
	run.consumeOutput()
	return run.finish()
}

// start spawns the app server and creates the event parser, subagent tracker,
// and request handler that writes to it.
func (run *appServerRun) start() error {
	if err := run.process.start(); err != nil {
		return err
	}
	run.eventParser = newAppServerEventParser(run.req, run.providerLabel)
	run.subagents = newAppServerSubagentTracker(run.eventParser)
	run.requestHandler = newAppServerRequestHandler(run.req, run.emit, run.process.write)
	return nil
}

// initialize sends the JSON-RPC initialize request that identifies Remote as
// the client and enables the experimental API. The handshake continues when
// its response arrives (see handleResponse).
func (run *appServerRun) initialize() error {
	return run.process.write(map[string]any{
		"method": "initialize",
		"id":     appServerInitializeRequestID,
		"params": map[string]any{
			"clientInfo": map[string]string{
				"name":    "remote-futrx",
				"title":   "Remote",
				"version": "1",
			},
			"capabilities": map[string]bool{"experimentalApi": true},
		},
	})
}

// abortInitialization kills and reaps the app server after the initialize
// request could not be written.
func (run *appServerRun) abortInitialization() {
	run.process.abort()
}

// consumeOutput is the run's event loop. It reads envelopes from a stdout
// scanner goroutine and multiplexes them with browser answers, context
// cancellation (which sends turn/interrupt, or fails a context export), the
// interrupt timeout, and, once the turn has ended, a drain timeout after which
// the process is killed. It returns when stdout closes, a protocol error is
// stored in protocolErr, or a timeout fires.
func (run *appServerRun) consumeOutput() {
	scanned := make(chan appServerScanResult, 1)
	stopScan := make(chan struct{})
	defer close(stopScan)
	go run.process.scan(scanned, stopScan)

	ctxDone := run.ctx.Done()
	responses := run.req.InteractionResponses
	var interruptTimer *time.Timer
	var interruptTimeout <-chan time.Time
	var terminalTimer *time.Timer
	var terminalTimeout <-chan time.Time
	// startCancelTimer bounds how long a run cancelled before its turn exists
	// waits for the turn, so it can be interrupted, before the run stops.
	var startCancelTimer *time.Timer
	var startCancelTimeout <-chan time.Time
	defer func() {
		if interruptTimer != nil {
			interruptTimer.Stop()
		}
		if terminalTimer != nil {
			terminalTimer.Stop()
		}
		if startCancelTimer != nil {
			startCancelTimer.Stop()
		}
	}()
	startTerminalDrain := func() {
		if !run.terminal || terminalTimer != nil {
			return
		}
		ctxDone = nil
		responses = nil
		interruptTimeout = nil
		terminalTimer = time.NewTimer(CodexHarnessTerminalDrainTimeout)
		terminalTimeout = terminalTimer.C
	}

	for {
		select {
		case result, ok := <-scanned:
			if !ok {
				run.finalizeTerminal()
				return
			}
			if result.err != nil {
				if run.terminal {
					run.finalizeTerminal()
					return
				}
				run.protocolErr = result.err
				return
			}
			if run.terminal {
				run.handlePostTerminalEnvelope(result.envelope)
			} else if !run.handleEnvelope(result.envelope) {
				return
			}
			if run.interruptSent && interruptTimer == nil {
				interruptTimer = time.NewTimer(CodexHarnessInterruptTimeout)
				interruptTimeout = interruptTimer.C
			}
			startTerminalDrain()

		case response, ok := <-responses:
			if !ok {
				responses = nil
				continue
			}
			if err := run.requestHandler.Respond(response); err != nil {
				run.protocolErr = err
				return
			}

		case <-ctxDone:
			if run.req.ExportsContext() {
				run.protocolErr = run.ctx.Err()
				return
			}
			ctxDone = nil
			run.cancelRequested = true
			if err := run.maybeInterrupt(); err != nil {
				run.protocolErr = err
				return
			}
			if run.interruptSent && interruptTimer == nil {
				interruptTimer = time.NewTimer(CodexHarnessInterruptTimeout)
				interruptTimeout = interruptTimer.C
			}
			if !run.interruptSent {
				// No turn exists yet to interrupt. Wait briefly for one, and
				// stop the run if the app-server does not start it.
				startCancelTimer = time.NewTimer(CodexHarnessStartCancelTimeout)
				startCancelTimeout = startCancelTimer.C
			}

		case <-startCancelTimeout:
			startCancelTimeout = nil
			if !run.interruptSent {
				run.protocolErr = run.ctx.Err()
				return
			}

		case <-interruptTimeout:
			run.protocolErr = errAppServerInterruptTimeout
			return

		case <-terminalTimeout:
			run.finalizeTerminal()
			run.process.kill()
			return
		}
	}
}

// handlePostTerminalEnvelope processes an envelope that arrives after the turn
// ended: notifications are still handled, while requests and responses are
// ignored.
func (run *appServerRun) handlePostTerminalEnvelope(envelope appServerEnvelope) {
	// A provider may flush item lifecycle notifications immediately after the
	// authoritative turn/completed notification. Only drain notifications here:
	// the turn has ended, so no new requests or responses should be acted on.
	if envelope.Method != "" && len(envelope.ID) == 0 {
		run.handleNotification(envelope)
	}
}

// handleEnvelope routes an envelope received before the turn ended: server
// requests go to the request handler, notifications to handleNotification
// (serverRequest/resolved also resolves the pending request), and responses to
// handleResponse or responseError. It returns false once a protocol error
// stops the run.
func (run *appServerRun) handleEnvelope(envelope appServerEnvelope) bool {
	if envelope.Method != "" && len(envelope.ID) > 0 {
		ids := nativeIDs(envelope.Params)
		if run.threadID == "" {
			run.threadID = ids.ThreadID
		}
		if run.turnID == "" {
			run.turnID = ids.TurnID
		}
		run.protocolErr = run.requestHandler.Handle(envelope)
		if run.protocolErr == nil && run.cancelRequested {
			run.protocolErr = run.maybeInterrupt()
		}
		return run.protocolErr == nil
	}
	if envelope.Method != "" {
		if envelope.Method == "serverRequest/resolved" {
			if event := run.requestHandler.Resolve(envelope.Params); event != nil {
				run.emit(*event)
			}
		}
		run.handleNotification(envelope)
		return run.protocolErr == nil
	}

	responseID, ok := rpcResponseID(envelope.ID)
	if !ok {
		return true
	}
	if envelope.Error != nil {
		run.protocolErr = run.responseError(responseID, envelope.Error.Message)
		return false
	}
	run.handleResponse(responseID, envelope.Result)
	return run.protocolErr == nil
}

// handleNotification records the thread and turn IDs, sends a pending
// interrupt, and emits the notification's events. Notifications from other
// (subagent) threads go to the subagent tracker instead, and terminal events
// are held back through beginTerminal rather than emitted.
func (run *appServerRun) handleNotification(envelope appServerEnvelope) {
	ids := nativeIDs(envelope.Params)
	if run.threadID == "" {
		run.threadID = ids.ThreadID
	}
	if run.threadID != "" && ids.ThreadID != "" && ids.ThreadID != run.threadID {
		// App Server multiplexes descendant subagent threads on the same stdout
		// stream. Keep their activity inspectable without allowing their messages,
		// usage, or turn completion to become the parent run's events.
		for _, event := range run.subagents.ParseNotification(run.threadID, envelope.Method, envelope.Params) {
			run.emit(event)
		}
		return
	}
	if run.turnID == "" && (ids.ThreadID == "" || ids.ThreadID == run.threadID) {
		run.turnID = ids.TurnID
	}
	if run.cancelRequested {
		if err := run.maybeInterrupt(); err != nil {
			run.protocolErr = err
			return
		}
	}

	for _, event := range run.eventParser.ParseNotification(envelope.Method, envelope.Params) {
		if isTerminalEvent(event.Type) {
			run.beginTerminal(event)
			continue
		}
		run.trackCollaboration(event)
		run.emit(event)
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

// beginTerminal handles the turn's terminal event. A completed context export
// (or any end of a receiver compaction) does not end yet: it first reads the
// exported context and archives the fork. Otherwise the turn ends now.
// Terminal events after the first are ignored.
func (run *appServerRun) beginTerminal(event service.Event) {
	if run.terminal {
		return
	}
	if run.req.ExportsContext() && (event.Type == service.EventRunCompleted || run.req.ContextOperation == service.CompactIncomingContext) {
		if run.rollout.completion == nil {
			run.protocolErr = run.archiveExportedFork(event)
		}
		return
	}
	run.endTurn(event)
}

// endTurn marks the run terminal and records how it ended, keeping the event
// for finalizeTerminal to emit. It resolves pending requests as "turn_ended"
// and closes stdin so the app server can exit.
func (run *appServerRun) endTurn(event service.Event) {
	run.terminal = true
	run.runFailed = event.Type == service.EventRunFailed
	run.interrupted = event.Type == service.EventRunInterrupted
	run.terminalEvent = &event
	run.requestHandler.ResolveAll("turn_ended")
	run.process.closeInput()
}

// trackCollaboration remembers each collaboration item that has started but
// not completed, so finalizeOpenCollaborations can close it if the app server
// never does.
func (run *appServerRun) trackCollaboration(event service.Event) {
	if event.Type != service.EventCollaboration || event.ItemID == "" {
		return
	}
	if event.Native != nil && event.Native.Method == "item/completed" {
		delete(run.openCollaborations, event.ItemID)
		return
	}
	run.openCollaborations[event.ItemID] = event
}

// finalizeTerminal emits the held terminal event once, after settling
// unfinished subagents and open collaborations with a status that matches how
// the turn ended. It does nothing when no terminal event is pending.
func (run *appServerRun) finalizeTerminal() {
	if run.terminalEvent == nil {
		return
	}
	rootStatus := "completed"
	collaborationStatus := "turnEnded"
	if run.interrupted {
		rootStatus = "interrupted"
		collaborationStatus = "interrupted"
	} else if run.runFailed {
		rootStatus = "failed"
		collaborationStatus = "failed"
	}
	for _, event := range run.subagents.Finalize(rootStatus) {
		run.emit(event)
	}
	run.finalizeOpenCollaborations(collaborationStatus)
	run.emit(*run.terminalEvent)
	run.terminalEvent = nil
}

// finalizeOpenCollaborations emits, in item ID order, a final copy of every
// collaboration item that never completed, with status and a
// "missingItemCompletion" marker, and forgets them.
func (run *appServerRun) finalizeOpenCollaborations(status string) {
	if len(run.openCollaborations) == 0 {
		return
	}
	ids := make([]string, 0, len(run.openCollaborations))
	for id := range run.openCollaborations {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		event := run.openCollaborations[id]
		event.T = time.Now().UnixMilli()
		event.Status = status
		event.Data = collaborationResolutionData(event.Data, status)
		event.Raw = nil
		event.Native = nil
		run.emit(event)
		delete(run.openCollaborations, id)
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

// maybeInterrupt sends turn/interrupt once cancellation has been requested and
// both the thread and turn IDs are known. It does nothing before that or after
// the interrupt was sent.
func (run *appServerRun) maybeInterrupt() error {
	if !run.cancelRequested || run.interruptSent || run.threadID == "" || run.turnID == "" {
		return nil
	}
	if err := run.process.write(map[string]any{
		"method": "turn/interrupt",
		"id":     appServerInterruptRequestID,
		"params": map[string]string{
			"threadId": run.threadID,
			"turnId":   run.turnID,
		},
	}); err != nil {
		return err
	}
	run.interruptSent = true
	return nil
}

// responseError converts a JSON-RPC error response into the run's error:
// ErrCompactionUnavailable when a context read or compaction fork's source
// thread is gone, ErrNativeCheckpointUnavailable for a failed checkpoint fork,
// ErrSessionNotFound when a resumed thread is missing, and a generic request
// error otherwise.
func (run *appServerRun) responseError(responseID appServerRequestID, message string) error {
	message = strings.TrimSpace(message)
	if (run.req.ContextOperation == service.ReadContext || run.req.ContextOperation == service.CompactContext) && responseID == appServerThreadRequestID {
		if message != "thread not found" && !strings.HasPrefix(message, "no rollout found for thread") {
			return fmt.Errorf("%s handoff fork: %s", run.providerLabel, message)
		}
		return fmt.Errorf("%w: %s", service.ErrCompactionUnavailable, message)
	}
	if run.req.NativeCheckpoint != "" && (responseID == appServerThreadRequestID || responseID == appServerCheckpointRequestID) {
		return fmt.Errorf("%w: %s app-server checkpoint request: %s", service.ErrNativeCheckpointUnavailable, run.providerLabel, message)
	}
	if responseID == appServerThreadRequestID && !run.req.RestoreCompactedSession && run.req.ResumeID != "" && isMissingThread(message) {
		return fmt.Errorf("%w: %s", service.ErrSessionNotFound, message)
	}
	return fmt.Errorf("%s app-server request %d: %s", run.providerLabel, responseID, message)
}

// requestThread sends the thread/start, thread/resume, or thread/fork request
// built from the run's request.
func (run *appServerRun) requestThread() error {
	request := buildAppServerThreadRequest(run.req)
	return run.process.write(map[string]any{"method": request.Method, "id": appServerThreadRequestID, "params": request.Params})
}

// handleResponse advances the protocol on a successful response, keyed by
// request ID: initialize leads to thread/unarchive or the thread request, the
// validated thread response to checkpoint verification or the turn, the
// checkpoint and inject responses to the turn, turn/start records the turn ID,
// and the archive acknowledgement ends a context export. Failures are stored
// in protocolErr.
func (run *appServerRun) handleResponse(responseID appServerRequestID, resultJSON json.RawMessage) {
	switch responseID {
	case appServerInitializeRequestID:
		if err := run.process.write(map[string]any{"method": "initialized", "params": map[string]any{}}); err != nil {
			run.protocolErr = err
			return
		}
		if run.req.RestoreCompactedSession {
			run.protocolErr = run.process.write(map[string]any{"method": "thread/unarchive", "id": appServerUnarchiveRequestID, "params": map[string]string{"threadId": run.req.ResumeID}})
			return
		}
		run.protocolErr = run.requestThread()
	case appServerUnarchiveRequestID:
		var restored struct{ Thread appServerThread }
		if err := json.Unmarshal(resultJSON, &restored); err != nil || restored.Thread.ID != run.req.ResumeID {
			run.protocolErr = fmt.Errorf("app-server did not restore the selected compacted session")
			return
		}
		run.protocolErr = run.requestThread()

	case appServerThreadRequestID:
		var result appServerThreadResult
		if err := json.Unmarshal(resultJSON, &result); err != nil {
			run.protocolErr = fmt.Errorf("decode %s thread response: %w", run.providerLabel, err)
			return
		}
		if result.Thread.ID == "" || result.Model == "" {
			run.protocolErr = fmt.Errorf("%s app-server returned an incomplete thread", run.providerLabel)
			return
		}
		if run.req.ResumeID != "" && !run.req.Fork && result.Thread.ID != run.req.ResumeID {
			run.protocolErr = service.ErrSessionNotFound
			return
		}
		run.threadID = result.Thread.ID
		if run.req.HistoryPrefix != "" && run.req.NativeCheckpoint == "" && run.threadID == run.req.ResumeID {
			run.protocolErr = fmt.Errorf("history import requires an isolated receiver thread")
			return
		}
		if run.req.ExportsContext() {
			if run.threadID == run.req.ResumeID || (run.req.ContextOperation == service.CompactContext && result.Thread.ModelProvider != compactModelProvider(run.req.Provider)) {
				run.protocolErr = fmt.Errorf("native compaction fork did not select the local compaction provider")
				return
			}
			run.rollout.path = result.Thread.Path
		}
		// The server resolves aliases such as "auto" to the concrete model.
		// Carry that model into the completion usage persisted for rebuilds.
		run.eventParser.req.Model = result.Model
		if run.req.NativeCheckpoint != "" {
			run.protocolErr = run.verifyForkCheckpoint()
			return
		}
		run.protocolErr = run.startThreadTurn()

	case appServerArchiveRequestID:
		if run.rollout != nil && run.rollout.completion != nil {
			if run.rollout.exportErr != nil {
				run.protocolErr = run.rollout.exportErr
				return
			}
			run.endTurn(*run.rollout.completion)
		}
	case appServerCheckpointRequestID:
		run.protocolErr = run.handleForkCheckpoint(resultJSON)
	case appServerInjectRequestID:
		run.protocolErr = run.startAfterImport()

	case appServerTurnRequestID:
		var result struct {
			Turn appServerTurnResult `json:"turn"`
		}
		if err := json.Unmarshal(resultJSON, &result); err != nil {
			run.protocolErr = fmt.Errorf("decode %s turn response: %w", run.providerLabel, err)
			return
		}
		if result.Turn.ID == "" {
			run.protocolErr = fmt.Errorf("%s app-server returned a turn without an id", run.providerLabel)
			return
		}
		run.turnID = result.Turn.ID
		if run.req.TrackInputAcceptance {
			run.emit(service.Event{
				Type: service.EventInputAccepted, Provider: run.req.Provider,
				SessionID: run.threadID, Status: "codex_turn_start_acknowledged",
				Native: &service.NativeEnvelope{SchemaVersion: service.NativeEnvelopeSchemaVersion, Method: "turn/start", ThreadID: run.threadID, TurnID: run.turnID, Payload: resultJSON},
			})
		}
		if run.cancelRequested {
			run.protocolErr = run.maybeInterrupt()
		}

	case appServerInterruptRequestID:
		// The acknowledgement is not terminal. Keep consuming notifications until
		// turn/completed reports the authoritative interrupted status.
	}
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

// finish settles the remaining events, stops the app server if the turn did
// not end cleanly, waits for it to exit, and returns the run's error with the
// captured stderr: the protocol error, ErrRunFailed for a failed turn, nil for
// a completed or interrupted turn, or an exit error when the turn never ended.
func (run *appServerRun) finish() error {
	if run.terminal {
		run.finalizeTerminal()
	} else {
		for _, event := range run.subagents.Finalize("failed") {
			run.emit(event)
		}
		run.finalizeOpenCollaborations("failed")
	}
	if run.protocolErr != nil || !run.terminal {
		run.process.closeInput()
		run.process.kill()
	}
	waitErr, stderrText := run.process.wait()

	if run.protocolErr != nil {
		return &harnessruntime.ProcessError{Err: run.protocolErr, Stderr: stderrText}
	}
	if run.runFailed {
		return &harnessruntime.ProcessError{Err: service.ErrRunFailed, Stderr: stderrText}
	}
	if run.interrupted {
		return nil
	}
	if !run.terminal {
		if waitErr == nil {
			waitErr = fmt.Errorf("%s app-server closed before the turn completed", run.providerLabel)
		}
		return &harnessruntime.ProcessError{Err: waitErr, Stderr: stderrText}
	}
	return nil
}

// verifyForkCheckpoint checks the native fork before accepting it as the new
// session. Older CLIs can ignore an unknown lastTurnId field, so a successful
// thread/fork response alone does not prove the discarded turns were omitted.
func (run *appServerRun) verifyForkCheckpoint() error {
	if run.threadID == run.req.ResumeID {
		return fmt.Errorf("%w: %s fork reused the source thread", service.ErrNativeCheckpointUnavailable, run.providerLabel)
	}
	return run.process.write(map[string]any{
		"method": "thread/turns/list",
		"id":     appServerCheckpointRequestID,
		"params": map[string]any{
			"threadId":      run.threadID,
			"limit":         1,
			"sortDirection": "desc",
			"itemsView":     "notLoaded",
		},
	})
}

// handleForkCheckpoint checks the thread/turns/list response requested by
// verifyForkCheckpoint: the fork's latest turn must be the requested native
// checkpoint, completed. It then starts the turn; otherwise it fails with
// ErrNativeCheckpointUnavailable.
func (run *appServerRun) handleForkCheckpoint(raw json.RawMessage) error {
	var result struct {
		Data []appServerTurnResult `json:"data"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("%w: decode %s fork checkpoint: %v", service.ErrNativeCheckpointUnavailable, run.providerLabel, err)
	}
	if len(result.Data) != 1 || result.Data[0].ID != run.req.NativeCheckpoint || result.Data[0].Status != "completed" {
		return fmt.Errorf("%w: %s fork did not retain the requested completed turn boundary", service.ErrNativeCheckpointUnavailable, run.providerLabel)
	}
	return run.startThreadTurn()
}

// startThreadTurn injects the staged history prefix into the thread with
// thread/inject_items (as quoted assistant output for local compaction and as
// user input otherwise), and the turn starts once that is acknowledged.
// Without a history prefix it starts at once.
func (run *appServerRun) startThreadTurn() error {
	if err := run.ctx.Err(); err != nil {
		return err
	}
	if run.req.HistoryPrefix != "" {
		role, contentType := "user", "input_text"
		if run.req.ContextOperation == service.CompactContext {
			// Local compaction retains prior user prompts verbatim. The isolated
			// compactor gets quoted historical material as assistant context so
			// its replacement history does not carry the entire prefix forward.
			role, contentType = "assistant", "output_text"
		}
		blocks := historyTextBlocks(contentType, service.StagedHistoryPreamble+run.req.HistoryPrefix)
		item := map[string]any{"type": "message", "role": role, "content": blocks}
		return run.process.write(map[string]any{"method": "thread/inject_items", "id": appServerInjectRequestID,
			"params": map[string]any{"threadId": run.threadID, "items": []any{item}}})
	}
	return run.startAfterImport()
}

// startAfterImport performs the run's operation once the thread is ready: a
// context read archives the fork straight away, a compaction marks the rollout
// and sends thread/compact/start, and an ordinary turn announces a new session
// when needed and sends turn/start.
func (run *appServerRun) startAfterImport() error {
	if err := run.ctx.Err(); err != nil {
		return err
	}
	if run.req.ContextOperation == service.ReadContext {
		return run.archiveExportedFork(service.Event{Type: service.EventRunCompleted, Provider: run.req.Provider})
	}
	if run.req.ContextOperation == service.CompactContext || run.req.ContextOperation == service.CompactIncomingContext {
		if err := run.rollout.mark(run.ctx, run.threadID); err != nil {
			return err
		}
		return run.process.write(map[string]any{"method": "thread/compact/start", "id": appServerCompactRequestID, "params": map[string]string{"threadId": run.threadID}})
	}
	model := run.eventParser.req.Model
	if run.threadID != run.req.ResumeID || run.req.RestoreCompactedSession {
		run.emit(service.Event{
			T:              time.Now().UnixMilli(),
			Type:           service.EventSessionUpdated,
			Provider:       run.req.Provider,
			ConversationID: run.req.ConversationID,
			SessionID:      run.threadID,
			Model:          model,
		})
	}
	return run.process.write(map[string]any{
		"method": "turn/start",
		"id":     appServerTurnRequestID,
		"params": buildAppServerTurnParams(run.req, run.threadID, model),
	})
}

// archiveExportedFork reads the exported context from the fork's rollout when
// event completed the operation and emits it as native context, then sends
// thread/archive for the fork. event is kept as the terminal event, and the
// turn ends when the archive is acknowledged.
func (run *appServerRun) archiveExportedFork(event service.Event) error {
	operation := "read"
	if run.req.ContextOperation == service.ReadContext {
		operation = "snapshot"
	}
	if event.Type == service.EventRunCompleted {
		items, err := run.rollout.read(run.ctx, run.threadID, operation)
		run.rollout.exportErr = err
		if err == nil {
			run.emit(service.Event{Type: service.EventNativeContext, Data: []byte(items), Provider: run.req.Provider, SessionID: run.threadID})
		}
	}
	// Keep stdin open until the server acknowledges the archive. Closing it
	// after the compacted turn can abandon cleanup before the fork is moved.
	run.rollout.completion = &event
	return run.process.write(map[string]any{"method": "thread/archive", "id": appServerArchiveRequestID, "params": map[string]string{"threadId": run.threadID}})
}
