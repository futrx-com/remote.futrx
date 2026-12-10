package codexharness

import (
	"context"
	"os/exec"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

const localOpenAIProvider = "openai_local_compact"

func compactModelProvider(id harness.ProviderID) string {
	if id == harness.ProviderMiniMax {
		return string(id)
	}
	return localOpenAIProvider
}

// ExportContext drives the same authenticated app-server as an ordinary fork, then
// extracts only the checkpoint appended by its native compact operation.
func ExportContext(ctx context.Context, cmd *exec.Cmd, req harness.RunRequest, label string, emit func(harness.Event), container, home string) error {
	run := newAppServerRun(ctx, cmd, req, label, emit)
	run.rollout = &exportRollout{container: container, home: home, cursor: req.NativeCheckpoint}
	return run.execute()
}

type exportRollout struct {
	container, home, path string
	offset                int64
	cursor                string
	completion            *harness.Event
	exportErr             error
}

func (r *exportRollout) mark(ctx context.Context, thread string) error {
	target, path, err := r.file(ctx, thread)
	if err != nil {
		return err
	}
	r.offset, err = target.Size(ctx, path)
	return err
}

func (run *appServerRun) archiveExportedFork(event harness.Event) error {
	operation := "read"
	if run.req.ContextOperation == harness.ReadContext {
		operation = "snapshot"
	}
	if event.Type == harness.EventRunCompleted {
		items, err := run.rollout.read(run.ctx, run.threadID, operation)
		run.rollout.exportErr = err
		if err == nil {
			run.emit(harness.Event{Type: harness.EventNativeContext, Data: []byte(items), Provider: run.req.Provider, SessionID: run.threadID})
		}
	}
	// Keep stdin open until the server acknowledges the archive. Closing it
	// after the compacted turn can abandon cleanup before the fork is moved.
	run.rollout.completion = &event
	return run.process.write(map[string]any{"method": "thread/archive", "id": appServerArchiveRequestID, "params": map[string]string{"threadId": run.threadID}})
}
