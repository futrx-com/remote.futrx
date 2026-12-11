package kimi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// sessionIDPattern is the shape of a Kimi session ID, checked before one
// goes into a path or a URL.
var sessionIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// exportContext returns the native model context of session req.ResumeID
// on machine. Over `kimi acp` it forks the session; unless req only reads
// context, it sends /compact to the fork and waits for the fork's
// main-agent journal to record the compaction. It then reads the fork's
// model context; the fork is deleted on every path once created. Errors
// wrap service.ErrCompactionUnavailable when Kimi cannot fork or compact
// natively.
func exportContext(ctx context.Context, machine adapter.Machine, req service.RunRequest) (items json.RawMessage, err error) {
	client := newACPClient()
	// The conversation outlives a cancelled request long enough to delete
	// the fork.
	conversation, stop := context.WithCancel(context.WithoutCancel(ctx))
	go client.run(conversation, machine)
	defer func() {
		client.close(acpExitTimeout)
		stop()
		<-client.done
	}()
	var init struct {
		AgentCapabilities struct{ SessionCapabilities map[string]json.RawMessage }
	}
	if _, err := client.request(ctx, acpInitializeID, acpInitialize, map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}, &init); err != nil {
		return nil, err
	}
	if init.AgentCapabilities.SessionCapabilities["fork"] == nil {
		return nil, fmt.Errorf("%w: Kimi does not advertise native session forks", service.ErrCompactionUnavailable)
	}
	var child struct{ SessionID string }
	forkParams := map[string]any{"sessionId": req.ResumeID, "cwd": machine.WorkDir(), "mcpServers": []any{}}
	if _, err := client.request(ctx, acpForkID, acpFork, forkParams, &child); err != nil {
		if missingSource(err, req.ResumeID) {
			return nil, fmt.Errorf("%w: Kimi source session is missing", service.ErrCompactionUnavailable)
		}
		return nil, err
	}
	fork := child.SessionID
	if fork == req.ResumeID || !sessionIDPattern.MatchString(fork) {
		return nil, errors.New("Kimi did not create an isolated session")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), acpCleanupTimeout)
		defer cancel()
		_, deleteErr := client.request(cleanup, acpDeleteID, acpDelete, map[string]string{"sessionId": fork}, nil)
		err = errors.Join(err, deleteErr)
	}()
	journals, err := machine.Glob(ctx, path.Join("sessions", "*", fork, "agents", "main", "wire.jsonl"))
	if err != nil {
		return nil, err
	}
	if len(journals) == 0 {
		return nil, fmt.Errorf("%w: missing Kimi fork journal", service.ErrCompactionUnavailable)
	}
	if len(journals) != 1 {
		return nil, errors.New("cannot locate the fork's main-agent journal")
	}
	journal := journals[0]
	directory := path.Dir(path.Dir(path.Dir(journal)))
	if path.Base(directory) != fork {
		return nil, errors.New("unexpected Kimi fork journal path")
	}
	var applied json.RawMessage
	if req.ContextOperation != service.ReadContext {
		if applied, err = compact(ctx, machine, client, fork, journal); err != nil {
			return nil, err
		}
	}
	return modelContext(ctx, machine, directory, fork, applied)
}

// compact sends /compact to the fork and returns the time of the
// checkpoint it applied, once the fork's journal records the compaction's
// end.
func compact(ctx context.Context, machine adapter.Machine, client *acpClient, fork, journal string) (json.RawMessage, error) {
	before, err := machine.ReadFile(ctx, journal, 0)
	if err != nil {
		return nil, err
	}
	var prompt struct{ StopReason string }
	promptParams := map[string]any{"sessionId": fork, "prompt": []any{map[string]string{"type": "text", "text": compactCommand}}}
	receipt, err := client.request(ctx, acpPromptID, acpPrompt, promptParams, &prompt)
	if err != nil {
		return nil, err
	}
	if prompt.StopReason != acpEndTurn || !strings.HasPrefix(receipt, compactionStartedReceipt) {
		return nil, fmt.Errorf("%w: Kimi did not start manual compaction", service.ErrCompactionUnavailable)
	}
	return awaitCompaction(ctx, machine, client, journal, int64(len(before)))
}

// awaitCompaction reads the journal from offset on until it records the
// compaction's end, and returns the time of the checkpoint it applied. It
// reads again whenever Kimi says the compaction ended, and every
// compactionPollInterval otherwise. A cancelled compaction wraps
// service.ErrCompactionUnavailable; one completed without a checkpoint, or
// a conversation that ended first, is an error.
func awaitCompaction(ctx context.Context, machine adapter.Machine, client *acpClient, journal string, offset int64) (json.RawMessage, error) {
	var applied json.RawMessage
	var unread []byte
	wait, closed := compactionPollInterval, false
	for {
		chunk, err := machine.ReadFile(ctx, journal, offset)
		if err != nil {
			return nil, err
		}
		offset += int64(len(chunk))
		unread = append(unread, chunk...)
		for {
			end := bytes.IndexByte(unread, '\n')
			if end < 0 {
				break
			}
			line := unread[:end]
			unread = unread[end+1:]
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var record struct {
				Type string
				Time json.RawMessage
			}
			if err := json.Unmarshal(line, &record); err != nil {
				return nil, err
			}
			switch record.Type {
			case journalCancel:
				return nil, fmt.Errorf("%w: Kimi cancelled native compaction", service.ErrCompactionUnavailable)
			case journalApply:
				applied = append(json.RawMessage(nil), record.Time...)
			case journalComplete:
				if len(applied) == 0 || string(applied) == "null" {
					return nil, errors.New("Kimi completed without applying a new checkpoint")
				}
				return applied, nil
			}
		}
		if closed {
			return nil, fmt.Errorf("Kimi ACP closed during compaction: %v", client.err)
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-client.done:
			// Read once more: the compaction may have ended as kimi exited.
			closed = true
		case <-client.compaction:
			wait = compactionSettleInterval
		case <-timer.C:
		}
		timer.Stop()
	}
}
