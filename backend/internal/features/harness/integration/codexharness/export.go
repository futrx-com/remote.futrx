package codexharness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// export is one context export through the app server on a Machine: a read
// of a forked thread's history, a compaction of a fork, or a compaction of
// incoming history on an isolated receiver thread. It follows the export
// thread's notifications for its plan limits, usage, and end.
type export struct {
	req     service.RunRequest
	label   string
	machine adapter.Machine
	files   machineFiles
	// ended receives the export thread's turn end.
	ended chan service.Event

	mu     sync.Mutex
	thread string
	parser *appServerEventParser
	quotas []service.Quota
}

// machineFiles reads a Codex home's rollout files through a Machine.
type machineFiles struct {
	machine adapter.Machine
}

var _ rolloutFiles = machineFiles{}

// Export serves req's context operation through the app server on
// machine, started with providerConfig, its CLI called label in messages.
// A read forks the source thread, at the checkpoint when set, and returns
// the fork's history, its ancestors' included. A compaction forks the
// source thread, or opens a new one for incoming history, which it
// imports first, compacts it with the server's own compaction, and returns
// the replacement history it wrote. Each export thread is archived
// afterwards; the result names it, so a receiver that compacted incoming
// history can restore it for the real turn. A compaction a plan limit
// stopped returns service.ErrCompactionQuota, one that no longer fits
// service.ErrContextLimit, and a missing source thread
// service.ErrCompactionUnavailable.
func Export(ctx context.Context, machine adapter.Machine, req service.RunRequest, label string, providerConfig []string) (adapter.ContextExport, error) {
	if err := checkExport(req); err != nil {
		return adapter.ContextExport{}, err
	}
	e := &export{
		req: req, label: label, machine: machine, files: machineFiles{machine: machine},
		ended: make(chan service.Event, 1), parser: newAppServerEventParser(req, label),
	}
	c := newClient(label, e.notification)
	go c.run(ctx, machine, AppServerArgs(providerConfig, req))
	defer c.close(exportCloseGrace)
	exported, err := e.run(ctx, c)
	e.mu.Lock()
	exported.Quotas = e.quotas
	e.mu.Unlock()
	return exported, err
}

// checkExport refuses an export the app server cannot serve: a compaction
// of incoming history without it, any operation with a prompt, and one
// that would touch the source thread rather than an isolated one.
func checkExport(req service.RunRequest) error {
	if req.ContextOperation == service.CompactIncomingContext && req.HistoryPrefix == "" {
		return errors.New("receiver compaction requires staged history")
	}
	compaction := req.ContextOperation == service.CompactContext || req.ContextOperation == service.CompactIncomingContext
	imported := compaction && req.HistoryPrefix != "" && req.ResumeID == ""
	if req.Prompt != "" || (!imported && (!req.Fork || req.ResumeID == "")) {
		return errors.New("native compaction requires a retained source session and an isolated fork")
	}
	return nil
}

// run opens the export thread, imports staged history into it, and reads
// or compacts it. The thread is archived on every path once it is open.
func (e *export) run(ctx context.Context, c *client) (exported adapter.ContextExport, err error) {
	// archived is set once the rest of the export archives the thread itself.
	archived := false
	if err := c.call(ctx, "initialize", initializeParams(), nil); err != nil {
		return adapter.ContextExport{}, err
	}
	if err := c.notification(ctx, "initialized", map[string]any{}); err != nil {
		return adapter.ContextExport{}, err
	}
	request := buildAppServerThreadRequest(e.req)
	var opened appServerThreadResult
	if err := c.call(ctx, request.Method, request.Params, &opened); err != nil {
		return adapter.ContextExport{}, e.threadError(err)
	}
	thread := opened.Thread.ID
	if thread != "" && thread != e.req.ResumeID {
		// Whatever happens next, the export thread leaves the thread list.
		defer func() {
			if !archived {
				_ = e.archive(ctx, c, thread)
			}
		}()
	}
	switch {
	case thread == "" || opened.Model == "":
		return adapter.ContextExport{}, errors.New(e.label + " app-server returned an incomplete thread")
	case thread == e.req.ResumeID:
		return adapter.ContextExport{}, errors.New(e.label + " export reused the source thread")
	case e.req.ContextOperation == service.CompactContext && opened.Thread.ModelProvider != compactModelProvider(e.req.Provider):
		return adapter.ContextExport{}, errors.New("native compaction fork did not select the local compaction provider")
	}
	if err := checkRolloutName(opened.Thread.Path, thread); err != nil {
		return adapter.ContextExport{}, err
	}
	e.mu.Lock()
	e.thread = thread
	e.parser.req.Model = opened.Model
	e.mu.Unlock()
	if err := e.importHistory(ctx, c, thread); err != nil {
		return adapter.ContextExport{}, err
	}
	if e.req.ContextOperation == service.ReadContext {
		items, err := snapshotItems(ctx, e.files, e.machine.Home(), opened.Thread.Path, thread, e.req.NativeCheckpoint)
		if err != nil {
			return adapter.ContextExport{}, err
		}
		archived = true
		return adapter.ContextExport{Items: items, SessionID: thread}, e.archive(ctx, c, thread)
	}
	archived = true
	return e.compact(ctx, c, thread, opened.Thread.Path)
}

// importHistory injects the staged history into thread: as quoted
// assistant output for a giver's compaction, which keeps prior user
// prompts verbatim, so its replacement history does not carry the whole
// prefix forward; as user input otherwise.
func (e *export) importHistory(ctx context.Context, c *client, thread string) error {
	if e.req.HistoryPrefix == "" {
		return nil
	}
	role, contentType := "user", "input_text"
	if e.req.ContextOperation == service.CompactContext {
		role, contentType = "assistant", "output_text"
	}
	item := map[string]any{"type": "message", "role": role, "content": historyTextBlocks(contentType, service.StagedHistoryPreamble+e.req.HistoryPrefix)}
	return c.call(ctx, "thread/inject_items", map[string]any{"threadId": thread, "items": []any{item}}, nil)
}

// compact compacts thread and returns the replacement history the
// compaction appended to its rollout at path, with what it spent. The
// thread is archived whatever the outcome.
func (e *export) compact(ctx context.Context, c *client, thread, path string) (adapter.ContextExport, error) {
	offset, err := e.files.Size(ctx, path)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	if err := c.call(ctx, "thread/compact/start", map[string]string{"threadId": thread}, nil); err != nil {
		return adapter.ContextExport{}, err
	}
	var end service.Event
	select {
	case <-ctx.Done():
		return adapter.ContextExport{}, ctx.Err()
	case <-c.done:
		return adapter.ContextExport{}, fmt.Errorf("%s app-server closed during compaction: %v", e.label, c.err)
	case end = <-e.ended:
	}
	if end.Type != service.EventRunCompleted {
		// The failed compaction's thread is archived too; its own error wins.
		_ = e.archive(ctx, c, thread)
		return adapter.ContextExport{}, e.compactionError(end)
	}
	items, err := e.files.compacted(ctx, path, offset)
	if err != nil {
		_ = e.archive(ctx, c, thread)
		return adapter.ContextExport{}, fmt.Errorf("read fresh native checkpoint: %w", err)
	}
	e.mu.Lock()
	usage := parsedUsage(e.parser.lastUsage)
	e.mu.Unlock()
	return adapter.ContextExport{Items: items, Usage: usage, SessionID: thread}, e.archive(ctx, c, thread)
}

// archive moves the export thread out of the thread list, and waits for
// the server to confirm it: closing its input first can abandon the move.
func (e *export) archive(ctx context.Context, c *client, thread string) error {
	return c.call(ctx, "thread/archive", map[string]string{"threadId": thread}, nil)
}

// notification follows the export thread: its plan limits, usage, and
// end. Other threads' notifications are not the export's.
func (e *export) notification(method string, params json.RawMessage) {
	ids := nativeIDs(params)
	e.mu.Lock()
	defer e.mu.Unlock()
	if ids.ThreadID != "" && e.thread != "" && ids.ThreadID != e.thread {
		return
	}
	for _, event := range e.parser.ParseNotification(method, params) {
		switch {
		case event.Type == service.EventQuotaUpdated && event.Quota != nil:
			e.quotas = append(e.quotas, *event.Quota)
		case isTerminalEvent(event.Type):
			if event.Type == service.EventRunFailed && event.Message == "" {
				event.Message = e.parser.lastTerminalError
			}
			select {
			case e.ended <- event:
			default:
			}
		}
	}
}

// threadError types the refusal to open the export thread: a source thread
// that is gone is service.ErrCompactionUnavailable.
func (e *export) threadError(err error) error {
	message, refused := refusalMessage(err)
	if !refused {
		return err
	}
	message = strings.TrimSpace(message)
	if e.req.ResumeID != "" && (message == "thread not found" || strings.HasPrefix(message, "no rollout found for thread")) {
		return fmt.Errorf("%w: %s", service.ErrCompactionUnavailable, message)
	}
	return fmt.Errorf("%s handoff fork: %s", e.label, message)
}

// compactionError types a compaction that did not complete: a plan limit
// is service.ErrCompactionQuota, the context window
// service.ErrContextLimit, and a rejected login adapter.ErrNotSignedIn.
func (e *export) compactionError(end service.Event) error {
	message := end.Message
	if message == "" {
		message = e.label + " compaction did not complete"
	}
	switch failure := turnFailure(end); {
	case errors.Is(failure, adapter.ErrRateLimited):
		return fmt.Errorf("%w: %s", service.ErrCompactionQuota, message)
	case failure != nil:
		return fmt.Errorf("%w: %s", failure, message)
	default:
		return fmt.Errorf("%s compaction %s: %s", e.label, end.Status, message)
	}
}

// Lines visits the lines of the file at path, up to byte end when it is
// not negative.
func (f machineFiles) Lines(ctx context.Context, path string, end int64, visit func([]byte) (bool, error)) error {
	content, err := f.machine.ReadFile(ctx, path, 0)
	if err != nil {
		return err
	}
	if end >= 0 && end < int64(len(content)) {
		content = content[:end]
	}
	for len(content) > 0 {
		line := content
		if i := bytes.IndexByte(content, '\n'); i >= 0 {
			line, content = content[:i+1], content[i+1:]
		} else {
			content = nil
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		done, err := visit(line)
		if err != nil || done {
			return err
		}
	}
	return nil
}

// Matches returns the files under root, a folder in the CLI home,
// matching pattern.
func (f machineFiles) Matches(ctx context.Context, root, pattern string) ([]string, error) {
	home := f.machine.Home()
	folder, err := filepath.Rel(home, root)
	if err != nil || !filepath.IsLocal(folder) {
		return nil, errors.New("native session folder outside the CLI home")
	}
	found, err := f.machine.Glob(ctx, filepath.Join(folder, pattern))
	if err != nil {
		return nil, err
	}
	for i, name := range found {
		found[i] = filepath.Join(home, name)
	}
	return found, nil
}

// SessionFile returns path when it lies strictly inside root; the Machine
// refuses to read past the CLI home through a link.
func (f machineFiles) SessionFile(_ context.Context, root, path string) (string, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", errors.New("native session file outside its session directory")
	}
	return path, nil
}

// Size returns the length of the file at path.
func (f machineFiles) Size(ctx context.Context, path string) (int64, error) {
	content, err := f.machine.ReadFile(ctx, path, 0)
	return int64(len(content)), err
}

// compacted follows the rollout at path from offset, for up to
// compactionReadTimeout, until a compaction appends its checkpoint, and
// returns the checkpoint's replacement history.
func (f machineFiles) compacted(ctx context.Context, path string, offset int64) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, compactionReadTimeout)
	defer cancel()
	for {
		content, err := f.machine.ReadFile(ctx, path, offset)
		if err != nil {
			return nil, err
		}
		for {
			i := bytes.IndexByte(content, '\n')
			if i < 0 {
				break
			}
			line := content[:i]
			content, offset = content[i+1:], offset+int64(i+1)
			var row rolloutRow
			if err := json.Unmarshal(line, &row); err != nil {
				return nil, err
			}
			if row.Type != "compacted" {
				continue
			}
			items, err := replacement(row.Payload)
			if err == nil && len(items) == 0 {
				err = errors.New("native compaction checkpoint has no replacement history")
			}
			if err != nil {
				return nil, err
			}
			return json.Marshal(items)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(compactionPollInterval):
		}
	}
}
