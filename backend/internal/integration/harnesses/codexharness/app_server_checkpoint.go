package codexharness

import (
	"encoding/json"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// verifyForkCheckpoint checks the native fork before accepting it as the new
// session. Older CLIs can ignore an unknown lastTurnId field, so a successful
// thread/fork response alone does not prove the discarded turns were omitted.
func (run *appServerRun) verifyForkCheckpoint() error {
	if run.threadID == run.req.ResumeID {
		return fmt.Errorf("%w: %s fork reused the source thread", harness.ErrNativeCheckpointUnavailable, run.providerLabel)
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

func (run *appServerRun) handleForkCheckpoint(raw json.RawMessage) error {
	var result struct {
		Data []appServerTurnResult `json:"data"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("%w: decode %s fork checkpoint: %v", harness.ErrNativeCheckpointUnavailable, run.providerLabel, err)
	}
	if len(result.Data) != 1 || result.Data[0].ID != run.req.NativeCheckpoint || result.Data[0].Status != "completed" {
		return fmt.Errorf("%w: %s fork did not retain the requested completed turn boundary", harness.ErrNativeCheckpointUnavailable, run.providerLabel)
	}
	return run.startThreadTurn()
}

func (run *appServerRun) startThreadTurn() error {
	if run.pendingHistory != "" {
		if err := run.ctx.Err(); err != nil {
			return err
		}
		// Wait for each acknowledgement before the next write, compact, or user
		// turn. The original receiver is never mutated by a partial import.
		n := min(len(run.pendingHistory), maxTurnInputChars)
		for n < len(run.pendingHistory) && !utf8.RuneStart(run.pendingHistory[n]) {
			n--
		}
		role, contentType := "user", "input_text"
		if run.req.ContextOperation == harness.CompactContext {
			// Local compaction retains prior user prompts verbatim. The isolated
			// compactor gets quoted historical material as assistant context so
			// its replacement history does not carry the entire prefix forward.
			role, contentType = "assistant", "output_text"
		}
		block := map[string]string{"type": contentType, "text": run.pendingHistory[:n]}
		run.pendingHistory = run.pendingHistory[n:]
		item := map[string]any{"type": "message", "role": role, "content": []any{block}}
		return run.process.write(map[string]any{"method": "thread/inject_items", "id": appServerInjectRequestID,
			"params": map[string]any{"threadId": run.threadID, "items": []any{item}}})
	}
	if run.req.ContextOperation == harness.ReadContext {
		return run.archiveExportedFork(harness.Event{Type: harness.EventRunCompleted, Provider: run.req.Provider})
	}
	if run.req.ContextOperation == harness.CompactContext {
		if err := run.rollout.mark(run.ctx, run.threadID); err != nil {
			return err
		}
		return run.process.write(map[string]any{"method": "thread/compact/start", "id": appServerCompactRequestID, "params": map[string]string{"threadId": run.threadID}})
	}
	model := run.eventParser.req.Model
	if run.threadID != run.req.ResumeID {
		run.emit(harness.Event{
			T:              time.Now().UnixMilli(),
			Type:           harness.EventSessionUpdated,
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
