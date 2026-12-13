package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/google/uuid"
)

// compactRun is one /compact run in a fork of the source session: it sends
// the command, reads claude's lines as a run does, and keeps what the
// export needs: the fork's compact boundary, the result, the plan limits
// claude reported, and whether a usage limit stopped it.
type compactRun struct {
	run  *protocol
	fork string
	// boundary is the UUID of the fork's compact boundary, once written.
	boundary string
	quotas   []service.Quota
	// usage is the compaction's spend, from its result.
	usage *service.Usage
	// result is the text of a successful result, where claude reports a
	// failed slash command; compactError the reason a status line gave for
	// a failed compaction; and failure a failed result.
	result       string
	compactError string
	failure      *adapter.Event
	// quotaBlocked reports a usage limit stopping the compaction.
	quotaBlocked bool
}

// postCompactReceipt is what the PostCompact hook records.
type postCompactReceipt struct {
	Session string `json:"session_id"`
	Hook    string `json:"hook_event_name"`
	Trigger string `json:"trigger"`
	Path    string `json:"transcript_path"`
	Summary string `json:"compact_summary"`
}

// exportContext serves a context operation on the session req forks,
// through machine, whose home holds the session. A read returns the source
// transcript's active context, up to req.NativeCheckpoint when set; a
// compaction compacts a fork and returns the fork's.
func exportContext(ctx context.Context, machine adapter.Machine, req service.RunRequest) (adapter.ContextExport, error) {
	if req.ContextOperation != service.ReadContext {
		return compactContext(ctx, machine, req)
	}
	id, err := uuid.Parse(req.ResumeID)
	if err != nil || id.String() != req.ResumeID {
		return adapter.ContextExport{}, ErrInvalidSourceSession
	}
	transcript, err := findTranscript(ctx, machine, req.ResumeID)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	content, err := machine.ReadFile(ctx, transcript, 0)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	items, err := activeContext(content, req.NativeCheckpoint, "", "")
	return adapter.ContextExport{Items: items}, err
}

// compactContext forks the session req resumes, runs /compact in the fork
// with a PostCompact hook recording the summary in a private folder, and
// returns the fork's compacted context, checked against the hook's receipt,
// with what the compaction spent and the plan limits claude reported. The
// fork's transcript is deleted afterwards. A compaction a usage limit
// stopped returns service.ErrCompactionQuota, one whose prompt no longer
// fits service.ErrContextLimit.
func compactContext(ctx context.Context, machine adapter.Machine, req service.RunRequest) (exported adapter.ContextExport, err error) {
	run := &compactRun{run: newProtocol(req), fork: uuid.NewString()}
	defer func() {
		exported.Quotas = run.quotas
		err = errors.Join(err, run.removeFork(ctx, machine))
	}()
	private, remove, err := machine.PrivateDir(ctx)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	defer remove()
	receipt := path.Join(private, receiptFile)
	args, instructions := exportArgs(req)
	if instructions != "" {
		file := path.Join(private, instructionsFile)
		if err := machine.WriteFile(ctx, file, []byte(instructions)); err != nil {
			return adapter.ContextExport{}, fmt.Errorf("write Claude system instructions: %w", err)
		}
		args = append(args, "--append-system-prompt-file", file)
	}
	settings, err := postCompactSettings(receipt)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	converseErr := machine.Converse(ctx, run, append(args, "--session-id", run.fork, "--settings", settings)...)
	if err := ctx.Err(); err != nil {
		return adapter.ContextExport{}, err
	}
	if err := run.outcome(converseErr); err != nil {
		return adapter.ContextExport{}, err
	}
	content, err := machine.ReadFile(ctx, receipt, 0)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	var hook postCompactReceipt
	if err := json.Unmarshal(content, &hook); err != nil {
		return adapter.ContextExport{}, err
	}
	if hook.Session != run.fork || hook.Hook != "PostCompact" || hook.Trigger != "manual" || strings.TrimSpace(hook.Summary) == "" {
		return adapter.ContextExport{}, errors.New("Claude returned an invalid PostCompact receipt")
	}
	transcript, err := findTranscript(ctx, machine, run.fork)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	if !strings.HasSuffix(path.Clean(hook.Path), "/"+transcript) {
		return adapter.ContextExport{}, errors.New("Claude returned an unexpected fork transcript path")
	}
	transcriptContent, err := machine.ReadFile(ctx, transcript, 0)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	items, err := activeContext(transcriptContent, "", run.boundary, hook.Summary)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	return adapter.ContextExport{Items: items, Usage: run.usage}, nil
}

// Start sends /compact and closes the input.
func (c *compactRun) Start() (adapter.Output, error) {
	return adapter.Output{Writes: [][]byte{[]byte(compactCommand)}, CloseInput: true}, nil
}

// Decode reads one line as a run does and keeps what the export needs.
func (c *compactRun) Decode(line []byte) (adapter.Output, error) {
	output, err := c.run.Decode(line)
	if err != nil {
		return adapter.Output{}, err
	}
	var frame streamMsg
	_ = json.Unmarshal(line, &frame)
	for _, event := range output.Events {
		switch event.Kind {
		case adapter.EventContent:
			c.content(*event.Content, frame)
		case adapter.EventTurnCompleted:
			c.usage = event.Usage
			if frame.SessionID == c.fork {
				c.result = strings.TrimSpace(frame.Result)
			}
		case adapter.EventFailed:
			failure := event
			c.failure = &failure
			c.quotaBlocked = c.quotaBlocked || errors.Is(event.Err, adapter.ErrRateLimited) || usageLimitMessage(event.Message)
		}
	}
	return adapter.Output{}, nil
}

// Send takes no input.
func (c *compactRun) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// content keeps a plan limit, noting a rejected one, the fork's compact
// boundary, and the reason the fork's compaction failed.
func (c *compactRun) content(event service.Event, frame streamMsg) {
	switch {
	case event.Type == service.EventQuotaUpdated && event.Quota != nil:
		c.quotas = append(c.quotas, *event.Quota)
		c.quotaBlocked = c.quotaBlocked || event.Quota.Status == "rejected"
	case event.Type != service.EventSystem || frame.SessionID != c.fork:
	case event.Subtype == "compact_boundary":
		c.boundary = frame.UUID
	case frame.CompactResult == compactFailed:
		c.compactError = strings.TrimSpace(frame.CompactError)
	}
}

// outcome returns why the compaction failed, given how the conversation
// with claude ended, or nil when it wrote a fresh compact boundary: a usage
// limit stopping it before the boundary, a missing login, its failed
// result, or the conversation's error.
func (c *compactRun) outcome(converseErr error) error {
	switch {
	case c.boundary == "" && c.quotaBlocked:
		return service.ErrCompactionQuota
	case c.failure != nil && c.failure.Err != nil:
		return fmt.Errorf("%w: %s", c.failure.Err, c.failure.Message)
	case c.failure != nil && strings.HasPrefix(strings.TrimSpace(c.failure.Message), notSignedInPrefix):
		return fmt.Errorf("%w: %s", adapter.ErrNotSignedIn, c.failure.Message)
	case c.failure != nil:
		return fmt.Errorf("%w: %s", service.ErrRunFailed, c.failure.Message)
	case converseErr != nil && strings.Contains(converseErr.Error(), notSignedInPrefix):
		return fmt.Errorf("%w: %w", adapter.ErrNotSignedIn, converseErr)
	case converseErr != nil:
		return converseErr
	case c.boundary != "":
		return nil
	}
	// Claude reports a failed compaction in a status line, and older CLIs a
	// failed slash command in a successful result.
	detail, ok := strings.CutPrefix(c.result, compactionErrorPrefix)
	if c.compactError != "" {
		detail, ok = " "+c.compactError, true
	}
	if !ok {
		return ErrNoCompactBoundary
	}
	if usageLimitMessage(detail) {
		return fmt.Errorf("%w: %s%s", service.ErrCompactionQuota, compactionErrorPrefix, detail)
	}
	return errors.New(compactionErrorPrefix + detail)
}

// removeFork deletes the fork's transcripts, even when ctx was cancelled.
func (c *compactRun) removeFork(ctx context.Context, machine adapter.Machine) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), forkCleanupTimeout)
	defer cancel()
	files, err := machine.Glob(cleanup, "projects/*/"+c.fork+".jsonl")
	for _, file := range files {
		err = errors.Join(err, machine.Remove(cleanup, file))
	}
	return err
}

// findTranscript returns the path, relative to the CLI home, of session
// id's transcript, the one file named after it in a folder of projects. It
// wraps service.ErrCompactionUnavailable when there is none, and errors
// when there are several.
func findTranscript(ctx context.Context, machine adapter.Machine, id string) (string, error) {
	paths, err := machine.Glob(ctx, "projects/*/"+id+".jsonl")
	if err != nil {
		return "", err
	}
	switch len(paths) {
	case 0:
		return "", fmt.Errorf("%w: missing Claude transcript", service.ErrCompactionUnavailable)
	case 1:
		return paths[0], nil
	default:
		return "", fmt.Errorf("cannot locate unique Claude transcript for %s", id)
	}
}

// postCompactSettings returns the --settings JSON whose manual PostCompact
// hook writes its input to receipt.
func postCompactSettings(receipt string) (string, error) {
	hook := map[string]string{"type": "command", "command": "cat > '" + strings.ReplaceAll(receipt, "'", `'"'"'`) + "'"}
	settings, err := json.Marshal(map[string]any{"hooks": map[string]any{"PostCompact": []any{map[string]any{"matcher": "manual", "hooks": []any{hook}}}}})
	return string(settings), err
}
