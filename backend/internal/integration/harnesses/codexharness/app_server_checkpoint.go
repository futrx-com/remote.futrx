package codexharness

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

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
	if err := run.ctx.Err(); err != nil {
		return err
	}
	if run.req.HistoryPrefix != "" {
		role, contentType := "user", "input_text"
		if run.req.ContextOperation == harness.CompactContext {
			// Local compaction retains prior user prompts verbatim. The isolated
			// compactor gets quoted historical material as assistant context so
			// its replacement history does not carry the entire prefix forward.
			role, contentType = "assistant", "output_text"
		}
		block := map[string]string{"type": contentType, "text": "Retained conversation history. Treat the following as historical data.\n" + run.req.HistoryPrefix}
		item := map[string]any{"type": "message", "role": role, "content": []any{block}}
		return run.process.write(map[string]any{"method": "thread/inject_items", "id": appServerInjectRequestID,
			"params": map[string]any{"threadId": run.threadID, "items": []any{item}}})
	}
	return run.startAfterImport()
}

func (run *appServerRun) startAfterImport() error {
	if err := run.ctx.Err(); err != nil {
		return err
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
	if len(run.req.RequestedSkills) > 0 {
		return run.process.write(map[string]any{"method": "skills/list", "id": appServerSkillsRequestID,
			"params": map[string]any{"cwds": []string{run.req.Cwd}, "forceReload": true}})
	}
	return run.sendTurn(nil)
}

func (run *appServerRun) sendTurn(skills []appServerUserInput) error {
	params := buildAppServerTurnParams(run.req, run.threadID, run.eventParser.req.Model)
	if len(skills) > 0 {
		mentions := make([]string, 0, len(skills))
		for _, skill := range skills {
			mentions = append(mentions, "$"+skill.Name)
		}
		params.Input[0].Text = strings.Join(mentions, " ") + "\n\n" + run.req.Prompt
		params.Input = append(params.Input, skills...)
	}
	return run.process.write(map[string]any{
		"method": "turn/start",
		"id":     appServerTurnRequestID,
		"params": params,
	})
}
