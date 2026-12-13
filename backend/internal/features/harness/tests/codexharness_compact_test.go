package tests

import (
	"encoding/json"
	"io"
	"os"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// codexharnessHandoffArg follows "--" on the command line of a test binary
// re-run as the app server of TestCodexharnessHandoffAppServer.
const codexharnessHandoffArg = "codexharness-handoff-app-server"

// TestCodexharnessHandoffAppServer is not a test of its own: it is the app
// server TestCodexAdapterCompactsForAHandoff re-runs the test binary as, and
// it only acts when the binary is re-run with codexharnessHandoffArg.
func TestCodexharnessHandoffAppServer(t *testing.T) {
	i := slices.Index(os.Args, "--")
	if i < 0 || i+1 >= len(os.Args) || os.Args[i+1] != codexharnessHandoffArg {
		return
	}
	args := os.Args[i+2:]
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
			if item.Role != "user" || len(item.Content) != 1 || item.Content[0].Type != "input_text" || item.Content[0].Text != service.StagedHistoryPreamble+"staged history" {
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

func TestCodexharnessResumeOnlyTheWinningTrial(t *testing.T) {
	for _, restored := range []string{"winner", "different"} {
		t.Run(restored, func(t *testing.T) {
			req := service.RunRequest{Provider: service.ProviderCodex, RestoreCompactedSession: true, ResumeID: "winner", Prompt: "resume"}
			unarchived, err := json.Marshal(map[string]any{"id": 9, "result": map[string]any{"thread": map[string]string{"id": restored}}})
			if err != nil {
				t.Fatal(err)
			}
			server := codexharnessNewAppServer(t).thread("winner", "model").reply("thread/unarchive", string(unarchived))
			_, err = server.run(t, req, "Codex", nil)
			want := []string{"initialize", "initialized", "thread/unarchive"}
			if restored == "winner" {
				want = append(want, "thread/resume", "turn/start")
			}
			if (err != nil) != (restored != "winner") {
				t.Fatalf("restore %q: %v", restored, err)
			}
			var methods []string
			for _, message := range server.requests(t) {
				var params struct {
					ThreadID string
					Input    []struct{ Text string }
				}
				if len(message.Params) > 0 {
					if err := json.Unmarshal(message.Params, &params); err != nil {
						t.Fatal(err)
					}
				}
				methods = append(methods, message.Method)
				if message.Method != "initialize" && message.Method != "initialized" && params.ThreadID != "winner" {
					t.Fatalf("%s targeted %q", message.Method, params.ThreadID)
				}
				if message.Method == "turn/start" && (len(params.Input) != 1 || params.Input[0].Text != req.Prompt) {
					t.Fatal("did not deliver the original prompt once")
				}
			}
			if !slices.Equal(methods, want) {
				t.Fatalf("requests %v want %v", methods, want)
			}
		})
	}
}
