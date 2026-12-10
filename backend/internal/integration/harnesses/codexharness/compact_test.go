package codexharness

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestNativeCompactExportsOnlyFreshForkCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name, message string
		provider      harness.ProviderID
		receiver      bool
	}{
		{"Codex", "current native state", harness.ProviderCodex, false},
		{"MiniMax", "current native state", harness.ProviderMiniMax, false},
		{"opaque checkpoint", "", harness.ProviderCodex, false},
		{"receiver keeps its native provider", "incoming receiver history", harness.ProviderCodex, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			home := t.TempDir()
			fork := "00000000-0000-4000-8000-000000000001"
			dir := filepath.Join(home, "sessions")
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "rollout-test-"+fork+".jsonl")
			if err := os.WriteFile(path, []byte("{\"type\":\"compacted\",\"payload\":{\"message\":\"stale inherited checkpoint\"}}\n"), 0600); err != nil {
				t.Fatal(err)
			}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			provider := compactModelProvider(tc.provider)
			if tc.receiver {
				provider = ""
			}
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestHandoffAppServer$", "--", path, fork, provider, tc.message)
			req := harness.RunRequest{Provider: tc.provider, ResumeID: "source", NativeCheckpoint: "source-turn", Fork: true, ContextOperation: harness.CompactContext}
			if tc.receiver {
				req.ContextOperation = harness.CompactIncomingContext
				req.HistoryPrefix = "staged history"
			}
			var items json.RawMessage
			err = ExportContext(ctx, cmd, req, string(tc.provider), func(e harness.Event) {
				if e.Type == harness.EventNativeContext {
					items = e.Data
					if tc.receiver && e.SessionID != fork {
						t.Fatal("receipt identified wrong session")
					}
				}
			}, "", home)
			if tc.message == "" {
				if err == nil || items != nil {
					t.Fatalf("accepted an opaque checkpoint: %q, %v", items, err)
				}
				return
			}
			var entries []map[string]any
			if err != nil || json.Unmarshal(items, &entries) != nil || len(entries) != 3 || entries[0]["type"] != "additional_tools" || entries[1]["role"] != "developer" || entries[2]["role"] != "user" || !strings.Contains(string(items), tc.message) || strings.Contains(string(items), "receipt only") {
				t.Fatalf("context=%q err=%v", items, err)
			}
		})
	}
}

func TestReadPaginatedForkStopsAtImmutableParentBoundary(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "sessions", "2026", "12", "02")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	parent := "18180a0a-d025-4d4d-b5d0-a4b6b9bc7124"
	fork := "51d4fb2f-cc9d-4c2b-aae5-73182d0b8a21"
	filename := func(id string) string { return filepath.Join(dir, "rollout-sample-"+id+".jsonl") }
	prefix := `{"type":"session_meta","payload":{"id":"` + parent + `"}}
{"type":"response_item","payload":{"type":"message","role":"user","text":"retained"}}
{"type":"event_msg","payload":{"type":"task_complete","turn_id":"kept-turn"}}
`
	future := `{"type":"response_item","payload":{"type":"message","text":"discarded"}}
`
	if err := os.WriteFile(filename(parent), []byte(prefix+future), 0600); err != nil {
		t.Fatal(err)
	}
	header := map[string]any{"type": "session_meta", "payload": map[string]any{"id": fork, "history_base": map[string]any{"thread_id": parent, "end_byte_offset": len(prefix)}}}
	data, err := json.Marshal(header)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filename(fork), append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	reader := exportRollout{home: home, path: filename(fork)}
	result, err := reader.read(context.Background(), fork, "snapshot")
	if err != nil || !strings.Contains(string(result), "retained") || strings.Contains(string(result), "discarded") {
		t.Fatalf("read fork: %s, %v", result, err)
	}
}

func TestHandoffAppServer(t *testing.T) {
	i := slices.Index(os.Args, "--")
	if i < 0 {
		return
	}
	args := os.Args[i+1:]
	if len(args) != 4 {
		t.Fatal("invalid test server arguments")
	}
	path, fork, provider, message := args[0], args[1], args[2], args[3]
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var f struct {
			Method string
			ID     int
			Params struct {
				Items []struct {
					Role    string
					Content []struct{ Type, Text string }
				}
				ModelProvider, LastTurnID, ThreadID string
				DeferGoalContinuation               bool
			}
		}
		if err := in.Decode(&f); err == io.EOF {
			os.Exit(0)
		} else if err != nil {
			t.Fatal(err)
		}
		var result any = map[string]any{}
		switch f.Method {
		case "initialized":
			continue
		case "initialize":
		case "thread/fork":
			if f.Params.ModelProvider != provider || f.Params.LastTurnID != "source-turn" || !f.Params.DeferGoalContinuation {
				t.Fatal("invalid native fork")
			}
			result = map[string]any{"model": "source-model", "thread": map[string]string{"id": fork, "path": path, "modelProvider": provider}}
		case "thread/turns/list":
			result = map[string]any{"data": []map[string]string{{"id": "source-turn", "status": "completed"}}}
		case "thread/inject_items":
			if provider != "" || len(f.Params.Items) != 1 {
				t.Fatal("unexpected history import")
			}
			item := f.Params.Items[0]
			if item.Role != "user" || len(item.Content) != 1 || item.Content[0].Type != "input_text" || item.Content[0].Text != harness.StagedHistoryPreamble+"staged history" {
				t.Fatal("wrong recipient content")
			}
		case "thread/compact/start":
			if f.Params.ThreadID != fork {
				t.Fatal("wrong compact session")
			}
			payload := map[string]any{"message": "receipt only"}
			if message != "" {
				payload["replacement_history"] = []map[string]any{{"type": "additional_tools", "tools": []any{map[string]string{"name": "read"}}}, {"type": "message", "role": "developer", "content": "source instructions"}, {"type": "message", "role": "user", "content": message}}
			}
			file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			err = json.NewEncoder(file).Encode(map[string]any{"type": "compacted", "payload": payload})
			file.Close()
			if err != nil {
				t.Fatal(err)
			}
			if err = out.Encode(map[string]any{"id": f.ID, "result": result}); err != nil {
				t.Fatal(err)
			}
			if err = out.Encode(map[string]any{"method": "turn/completed", "params": map[string]any{"threadId": fork, "turn": map[string]string{"id": "compact-turn", "status": "completed"}}}); err != nil {
				t.Fatal(err)
			}
			continue
		case "thread/archive":
			if f.Params.ThreadID != fork {
				t.Fatal("wrong archive session")
			}
		default:
			t.Fatalf("unexpected request %s", f.Method)
		}
		if err := out.Encode(map[string]any{"id": f.ID, "result": result}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResumeOnlyTheWinningTrial(t *testing.T) {
	for _, restored := range []string{"winner", "different"} {
		t.Run(restored, func(t *testing.T) {
			var wire strings.Builder
			req := harness.RunRequest{RestoreCompactedSession: true, ResumeID: "winner", Prompt: "resume"}
			run := newAppServerRun(context.Background(), nil, req, "Codex", func(harness.Event) {})
			run.process.encoder = json.NewEncoder(&wire)
			run.eventParser = newAppServerEventParser(req, "Codex")
			run.handleResponse(appServerInitializeRequestID, nil)
			run.handleResponse(appServerUnarchiveRequestID, mustJSON(map[string]any{"thread": map[string]string{"id": restored}}))
			want := []string{"initialized", "thread/unarchive"}
			if restored == "winner" {
				run.handleResponse(appServerThreadRequestID, json.RawMessage(`{"thread":{"id":"winner"},"model":"model"}`))
				want = append(want, "thread/resume", "turn/start")
			}
			if (run.protocolErr != nil) != (restored != "winner") {
				t.Fatalf("restore %q: %v", restored, run.protocolErr)
			}
			var methods []string
			in := json.NewDecoder(strings.NewReader(wire.String()))
			for in.More() {
				var msg struct {
					Method string
					Params struct {
						ThreadID string
						Input    []appServerUserInput
					}
				}
				if err := in.Decode(&msg); err != nil {
					t.Fatal(err)
				}
				methods = append(methods, msg.Method)
				if msg.Method != "initialized" && msg.Params.ThreadID != "winner" {
					t.Fatalf("%s targeted %q", msg.Method, msg.Params.ThreadID)
				}
				if msg.Method == "turn/start" && (len(msg.Params.Input) != 1 || msg.Params.Input[0].Text != req.Prompt) {
					t.Fatal("did not deliver the original prompt once")
				}
			}
			if !slices.Equal(methods, want) {
				t.Fatalf("requests %v want %v", methods, want)
			}
		})
	}
}
