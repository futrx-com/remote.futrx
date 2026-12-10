package kimi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

var kimiSessionID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// exportKimiContext returns the native model context of session req.ResumeID
// for a context operation. Over `kimi acp` it forks the session; unless req
// only reads context, it sends /compact to the fork and follows the fork's
// main-agent journal until compaction completes. It then reads the fork's
// model context; the fork is deleted on every path once created. It blocks
// until done, and errors wrap service.ErrCompactionUnavailable when Kimi
// cannot fork or compact natively.
func exportKimiContext(ctx context.Context, t harnessruntime.Target, binary string, req service.RunRequest) (items []byte, err error) {
	if !req.Fork || req.ResumeID == "" || req.Prompt != "" {
		return nil, errors.New("Kimi native context requires a current, completed source session")
	}
	if req.NativeCheckpoint != "" {
		return nil, fmt.Errorf("%w: Kimi cannot fork at a historical checkpoint", service.ErrCompactionUnavailable)
	}
	// Leave the connection usable for a bounded session/delete on cancellation.
	serverCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	server, err := startACP(serverCtx, t.Command(serverCtx, binary, "acp"))
	if err != nil {
		stop()
		return nil, err
	}
	defer func() { server.input.Close(); stop(); <-server.done }()
	var init struct {
		AgentCapabilities struct{ SessionCapabilities map[string]json.RawMessage }
	}
	if _, err = server.request(ctx, 1, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}, &init); err != nil {
		return nil, err
	}
	if init.AgentCapabilities.SessionCapabilities["fork"] == nil {
		return nil, fmt.Errorf("%w: Kimi does not advertise native session forks", service.ErrCompactionUnavailable)
	}
	cwd, err := t.Command(ctx, "pwd", "-P").Output()
	if err != nil {
		return nil, err
	}
	var child struct{ SessionID string }
	if _, err = server.request(ctx, 2, "session/fork", map[string]any{"sessionId": req.ResumeID, "cwd": strings.TrimSuffix(string(cwd), "\n"), "mcpServers": []any{}}, &child); err != nil {
		return nil, err
	}
	fork := child.SessionID
	if fork == req.ResumeID || !kimiSessionID.MatchString(fork) {
		return nil, errors.New("Kimi did not create an isolated session")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_, e := server.request(cleanup, 4, "session/delete", map[string]string{"sessionId": fork}, nil)
		err = errors.Join(err, e)
	}()
	home, err := t.Command(ctx, "printenv", "KIMI_CODE_HOME").Output()
	if err != nil {
		return nil, err
	}
	sessions := filepath.Join(strings.TrimSuffix(string(home), "\n"), "sessions")
	paths, err := t.Matches(ctx, sessions, "*/"+fork+"/agents/main/wire.jsonl")
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("%w: missing Kimi fork journal", service.ErrCompactionUnavailable)
	}
	if len(paths) != 1 {
		return nil, errors.New("cannot locate the fork's main-agent journal")
	}
	journal, err := t.SessionFile(ctx, sessions, paths[0])
	if err != nil {
		return nil, err
	}
	directory := filepath.Dir(filepath.Dir(filepath.Dir(journal)))
	if filepath.Base(directory) != fork {
		return nil, errors.New("unexpected Kimi fork journal path")
	}
	var applied json.RawMessage
	if req.ContextOperation != service.ReadContext {
		offset, err := t.Size(ctx, journal)
		if err != nil {
			return nil, err
		}
		var prompt struct{ StopReason string }
		receipt, err := server.request(ctx, 3, "session/prompt", map[string]any{"sessionId": fork, "prompt": []any{map[string]string{"type": "text", "text": "/compact"}}}, &prompt)
		if err != nil {
			return nil, err
		}
		if prompt.StopReason != "end_turn" || !strings.HasPrefix(receipt, "Context compaction started") {
			return nil, fmt.Errorf("%w: Kimi did not start manual compaction", service.ErrCompactionUnavailable)
		}
		follow, cancel := context.WithCancel(ctx)
		defer cancel()
		go func() {
			select {
			case <-server.done:
				cancel()
			case <-follow.Done():
			}
		}()
		err = t.Follow(follow, journal, offset, func(line []byte) (bool, error) {
			var event struct {
				Type string
				Time json.RawMessage
			}
			if err := json.Unmarshal(line, &event); err != nil {
				return false, err
			}
			switch event.Type {
			case "full_compaction.cancel":
				return false, fmt.Errorf("%w: Kimi cancelled native compaction", service.ErrCompactionUnavailable)
			case "context.apply_compaction":
				applied = event.Time
			case "full_compaction.complete":
				if len(applied) == 0 || string(applied) == "null" {
					return false, errors.New("Kimi completed without applying a new checkpoint")
				}
				return true, nil
			}
			return false, nil
		})
		if err != nil {
			return nil, err
		}
	}
	return kimiModelContext(ctx, t, binary, directory, fork, applied)
}
