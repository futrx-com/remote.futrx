package codexharness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// exportRollout tracks the rollout file of a context-export fork: where the
// Codex home lives (host or container), the fork's rollout path, the offset
// marked before compaction, the checkpoint turn to verify, the terminal event
// held until the fork is archived, and any export error.
type exportRollout struct {
	container, home, path string
	offset                int64
	cursor                string
	completion            *service.Event
	exportErr             error
}

// compactModelProvider returns the model provider a compaction fork uses:
// MiniMax keeps its own, and every other provider uses the local OpenAI
// provider that AppServerArgs configures for compaction.
func compactModelProvider(id service.ProviderID) string {
	if id == service.ProviderMiniMax {
		return string(id)
	}
	return localOpenAIProvider
}

// ExportContext drives the same authenticated app-server as an ordinary fork, then
// extracts only the checkpoint appended by its native compact operation.
func ExportContext(ctx context.Context, cmd *exec.Cmd, req service.RunRequest, label string, emit func(service.Event), container, home string) error {
	run := newAppServerRun(ctx, cmd, req, label, emit)
	run.rollout = &exportRollout{container: container, home: home, cursor: req.NativeCheckpoint}
	return run.execute()
}

// mark records the fork rollout's current size, so read only looks at the
// compaction checkpoint appended after it.
func (r *exportRollout) mark(ctx context.Context, thread string) error {
	target, path, err := r.file(ctx, thread)
	if err != nil {
		return err
	}
	r.offset, err = target.Size(ctx, path)
	return err
}

// file resolves the fork's rollout file inside the Codex home's sessions
// directory, on the host or in the container, and checks that it is named for
// thread, a canonical UUID. It returns the target to read it with and the
// resolved path.
func (r *exportRollout) file(ctx context.Context, thread string) (harnessruntime.Target, string, error) {
	target := harnessruntime.Target{}
	if r.container != "" {
		target.Container = &harnessruntime.ContainerCommandSpec{ContainerName: r.container}
	}
	path, err := target.SessionFile(ctx, filepath.Join(r.home, "sessions"), r.path)
	if err != nil {
		return target, "", err
	}
	if err := checkRolloutName(path, thread); err != nil {
		return target, "", err
	}
	return target, path, nil
}

// read returns the exported context as a JSON array of rollout items. A
// "snapshot" rebuilds the fork's full history, including its ancestors, with
// the base instructions first, and fails unless the history is readable and
// reaches the checkpoint turn. Otherwise it follows the rollout from the
// marked offset, for up to five seconds, until the first compaction checkpoint
// and returns its replacement history.
func (r *exportRollout) read(ctx context.Context, thread, operation string) (string, error) {
	target, path, err := r.file(ctx, thread)
	if err != nil {
		return "", err
	}
	if operation == "snapshot" {
		items, err := snapshotItems(ctx, target, r.home, path, thread, r.cursor)
		return string(items), err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var items []json.RawMessage
	err = target.Follow(ctx, path, r.offset, func(line []byte) (bool, error) {
		var row rolloutRow
		if err := json.Unmarshal(line, &row); err != nil {
			return false, err
		}
		if row.Type != "compacted" {
			return false, nil
		}
		items, err = replacement(row.Payload)
		if err == nil && len(items) == 0 {
			err = errors.New("native compaction checkpoint has no replacement history")
		}
		return true, err
	})
	if err != nil {
		return "", fmt.Errorf("read fresh native checkpoint: %w", err)
	}
	out, err := json.Marshal(items)
	return string(out), err
}
