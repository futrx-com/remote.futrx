package codexharness

import (
	"context"
	_ "embed"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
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

//go:embed rollout_checkpoint.py
var checkpointReader string

type exportRollout struct {
	container, home, path string
	offset                int64
	cursor                string
	completion            *harness.Event
	exportErr             error
}

func (r *exportRollout) read(ctx context.Context, thread, operation string) (string, error) {
	args := []string{"-I", "-c", checkpointReader, r.home, r.path, thread, operation, strconv.FormatInt(r.offset, 10)}
	if operation == "snapshot" && r.cursor != "" {
		args = append(args, r.cursor)
	}
	cmd := exec.CommandContext(ctx, "python3", args...)
	if r.container != "" {
		cmd = harnessruntime.BuildContainerCommand(ctx, harnessruntime.ContainerCommandSpec{ContainerName: r.container, Binary: "python3", Arguments: args})
	}
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("cannot %s the native compaction checkpoint in the fork: %w", operation, err)
	}
	return string(output), nil
}

func (r *exportRollout) mark(ctx context.Context, thread string) error {
	size, err := r.read(ctx, thread, "locate")
	if err != nil {
		return err
	}
	r.offset, err = strconv.ParseInt(strings.TrimSpace(size), 10, 64)
	return err
}

func (run *appServerRun) archiveExportedFork(event harness.Event) error {
	operation := "read"
	if run.req.ContextOperation == harness.ReadContext {
		operation = "snapshot"
	}
	items, err := run.rollout.read(run.ctx, run.threadID, operation)
	run.rollout.exportErr = err
	if err == nil {
		run.emit(harness.Event{Type: harness.EventNativeContext, Data: []byte(items), Provider: run.req.Provider})
	}
	// Keep stdin open until the server acknowledges the archive. Closing it
	// after the compacted turn can abandon cleanup before the fork is moved.
	run.rollout.completion = &event
	return run.process.write(map[string]any{"method": "thread/archive", "id": appServerArchiveRequestID, "params": map[string]string{"threadId": run.threadID}})
}
