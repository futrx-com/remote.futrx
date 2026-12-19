package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runner"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// codexServeHandoff makes TestCodexharnessHandoffAppServer the `codex` on
// PATH: it forks, or imports into, thread fork, whose rollout is at path,
// selecting provider, and compacts it into a checkpoint holding message.
func codexServeHandoff(t *testing.T, path, fork, provider, message string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{exe, "-test.run=^TestCodexharnessHandoffAppServer$", "--", codexharnessHandoffArg, path, fork, provider, message}
	for i, arg := range args {
		args[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	}
	codexInstallFakeCLI(t, "GORACE='atexit_sleep_ms=0' exec "+strings.Join(args, " "))
}

// codexForkRollout creates the rollout of thread fork in home's sessions,
// holding a stale checkpoint the export must not take, and returns its
// path.
func codexForkRollout(t *testing.T, home, fork string) string {
	t.Helper()
	dir := filepath.Join(home, "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rollout-test-"+fork+".jsonl")
	if err := os.WriteFile(path, []byte(`{"type":"compacted","payload":{"message":"stale inherited checkpoint"}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// codexMachine returns a host Machine for `codex` with the CLI home home.
func codexMachine(t *testing.T, home string) adapter.Machine {
	t.Helper()
	return runner.NewMachine(harnessruntime.Target{Dir: t.TempDir(), Env: os.Environ()}, "codex", home, t.TempDir())
}

// TestCodexAdapterCompactsForAHandoff checks a compaction export through a
// Machine: the giver's fork selects the local compaction provider, the
// receiver's import keeps its own and takes the history as user input, and
// either returns only the checkpoint its compaction appended, naming the
// export thread; a checkpoint without replacement history is refused.
func TestCodexAdapterCompactsForAHandoff(t *testing.T) {
	const fork = "00000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		name, message, provider string
		receiver                bool
	}{
		{"giver", "current native state", "openai_local_compact", false},
		{"receiver", "incoming receiver history", "", true},
		{"opaque checkpoint", "", "openai_local_compact", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			codexServeHandoff(t, codexForkRollout(t, home, fork), fork, tc.provider, tc.message)
			req := service.RunRequest{Provider: service.ProviderCodex, ResumeID: "source", NativeCheckpoint: "source-turn", Fork: true, ContextOperation: service.CompactContext}
			if tc.receiver {
				req.ContextOperation, req.HistoryPrefix = service.CompactIncomingContext, "staged history"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			exported, err := codex.Adapter{}.ExportContext(ctx, req, adapter.Login{Machine: codexMachine(t, home)})
			if tc.message == "" {
				if err == nil || exported.Items != nil {
					t.Fatalf("accepted an opaque checkpoint: %s, %v", exported.Items, err)
				}
				return
			}
			var entries []map[string]any
			if err != nil || json.Unmarshal(exported.Items, &entries) != nil || len(entries) != 3 || entries[2]["role"] != "user" ||
				!strings.Contains(string(exported.Items), tc.message) || strings.Contains(string(exported.Items), "stale") || exported.SessionID != fork {
				t.Fatalf("ExportContext() = %s (session %q), %v", exported.Items, exported.SessionID, err)
			}
		})
	}
}

// TestCodexAdapterReadsAForkForAHandoff checks a read export through a
// Machine: the fork's history includes its parent's up to the fork's
// boundary, and nothing after it.
func TestCodexAdapterReadsAForkForAHandoff(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "sessions", "2026", "12", "02")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	parent := "18180a0a-d025-4d4d-b5d0-a4b6b9bc7124"
	fork := "51d4fb2f-cc9d-4c2b-aae5-73182d0b8a21"
	filename := func(id string) string { return filepath.Join(dir, "rollout-sample-"+id+".jsonl") }
	prefix := `{"type":"session_meta","payload":{"id":"` + parent + `"}}
{"type":"response_item","payload":{"type":"message","role":"user","text":"retained"}}
{"type":"event_msg","payload":{"type":"task_complete","turn_id":"kept-turn"}}
`
	if err := os.WriteFile(filename(parent), []byte(prefix+`{"type":"response_item","payload":{"type":"message","text":"discarded"}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	header, err := json.Marshal(map[string]any{"type": "session_meta", "payload": map[string]any{"id": fork, "history_base": map[string]any{"thread_id": parent, "end_byte_offset": len(prefix)}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename(fork), append(header, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	thread, err := json.Marshal(map[string]any{"id": 2, "result": map[string]any{"thread": map[string]string{"id": fork, "path": filename(fork)}, "model": "gpt-test"}})
	if err != nil {
		t.Fatal(err)
	}
	server := codexharnessNewAppServer(t).reply("thread/fork", string(thread)).reply("thread/archive", `{"id":3,"result":{}}`)
	codexServe(t, server)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	exported, err := codex.Adapter{}.ExportContext(ctx, service.RunRequest{Provider: service.ProviderCodex, ContextOperation: service.ReadContext, ResumeID: parent, Fork: true},
		adapter.Login{Machine: codexMachine(t, home)})
	if err != nil || !strings.Contains(string(exported.Items), "retained") || strings.Contains(string(exported.Items), "discarded") {
		t.Fatalf("ExportContext() = %s, %v", exported.Items, err)
	}
	if !slices.ContainsFunc(server.requests(t), func(m codexharnessWireMessage) bool { return m.Method == "thread/archive" }) {
		t.Fatal("the export fork was not archived")
	}
}

// TestCodexAdapterExportFailures checks how a failed export is typed: a
// source thread that is gone, and a compaction a plan limit or the
// context window stopped, with the plan limits the server reported.
func TestCodexAdapterExportFailures(t *testing.T) {
	const fork = "00000000-0000-4000-8000-000000000002"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req := service.RunRequest{Provider: service.ProviderCodex, ResumeID: "source", Fork: true, ContextOperation: service.CompactContext}

	server := codexharnessNewAppServer(t).reply("thread/fork", `{"id":2,"error":{"code":-32600,"message":"thread not found"}}`)
	codexServe(t, server)
	home := t.TempDir()
	if _, err := (codex.Adapter{}).ExportContext(ctx, req, adapter.Login{Machine: codexMachine(t, home)}); !errors.Is(err, service.ErrCompactionUnavailable) {
		t.Fatalf("ExportContext(missing source) = %v, want ErrCompactionUnavailable", err)
	}

	for _, tc := range []struct {
		info string
		want error
	}{
		{`"usageLimitExceeded"`, service.ErrCompactionQuota},
		{`"gatewaySpendLimitExceeded"`, service.ErrCompactionQuota},
		{`"contextWindowExceeded"`, service.ErrContextLimit},
	} {
		path := codexForkRollout(t, home, fork)
		thread, err := json.Marshal(map[string]any{"id": 2, "result": map[string]any{
			"thread": map[string]string{"id": fork, "path": path, "modelProvider": "openai_local_compact"}, "model": "gpt-test",
		}})
		if err != nil {
			t.Fatal(err)
		}
		server := codexharnessNewAppServer(t).reply("thread/fork", string(thread)).reply("thread/compact/start",
			`{"id":3,"result":{}}`,
			`{"method":"account/rateLimits/updated","params":{"rateLimits":{"primary":{"usedPercent":100,"windowDurationMins":300,"resetsAt":1900000000}}}}`,
			`{"method":"turn/completed","params":{"threadId":"`+fork+`","turn":{"id":"c-1","status":"failed","error":{"message":"stopped","codexErrorInfo":`+tc.info+`}}}}`,
		).reply("thread/archive", `{"id":4,"result":{}}`)
		codexServe(t, server)
		exported, err := codex.Adapter{}.ExportContext(ctx, req, adapter.Login{Machine: codexMachine(t, home)})
		if !errors.Is(err, tc.want) || len(exported.Quotas) != 1 || *exported.Quotas[0].UsedPercent != 100 {
			t.Fatalf("ExportContext(%s) = %+v, %v; want %v", tc.info, exported, err, tc.want)
		}
		if !slices.ContainsFunc(server.requests(t), func(m codexharnessWireMessage) bool { return m.Method == "thread/archive" }) {
			t.Fatalf("the failed export fork (%s) was not archived", tc.info)
		}
	}
}

// TestCodexAdapterHandsOffThroughTheBridge checks an export through the
// bridged provider: the native context names the export thread, and the
// completion carries what the compaction spent; then a run restoring that
// archived thread unarchives it and resumes it with the prompt.
func TestCodexAdapterHandsOffThroughTheBridge(t *testing.T) {
	const fork = "00000000-0000-4000-8000-000000000003"
	b := codexNewBridge(t)
	path := codexForkRollout(t, filepath.Join(b.home, ".codex"), fork)
	codexServeHandoff(t, path, fork, "", "incoming receiver history")
	events, err := b.run(t, service.RunRequest{ResumeID: "source", NativeCheckpoint: "source-turn", Fork: true,
		ContextOperation: service.CompactIncomingContext, HistoryPrefix: "staged history"}, nil)
	if err != nil {
		t.Fatalf("Run(compact incoming) = %v", err)
	}
	context := runnerFirstEvent(events, service.EventNativeContext)
	if context == nil || context.SessionID != fork || !strings.Contains(string(context.Data), "incoming receiver history") ||
		events[len(events)-1].Type != service.EventRunCompleted {
		t.Fatalf("events = %+v", events)
	}

	unarchived, err := json.Marshal(map[string]any{"id": 9, "result": map[string]any{"thread": map[string]string{"id": fork}}})
	if err != nil {
		t.Fatal(err)
	}
	server := codexharnessNewAppServer(t).reply("thread/unarchive", string(unarchived)).thread(fork, "gpt-test")
	codexServe(t, server)
	if _, err := b.run(t, service.RunRequest{Prompt: "go on", ResumeID: fork, RestoreCompactedSession: true}, nil); err != nil {
		t.Fatalf("Run(restore) = %v", err)
	}
	var methods []string
	for _, message := range server.requests(t) {
		methods = append(methods, message.Method)
	}
	if !slices.Equal(methods, []string{"initialize", "initialized", "thread/unarchive", "thread/resume", "turn/start"}) {
		t.Fatalf("requests = %q", methods)
	}

	other, err := json.Marshal(map[string]any{"id": 9, "result": map[string]any{"thread": map[string]string{"id": "someone-else"}}})
	if err != nil {
		t.Fatal(err)
	}
	server = codexharnessNewAppServer(t).reply("thread/unarchive", string(other)).thread(fork, "gpt-test")
	codexServe(t, server)
	if _, err := b.run(t, service.RunRequest{Prompt: "go on", ResumeID: fork, RestoreCompactedSession: true}, nil); err == nil {
		t.Fatal("a run resumed a thread the server did not restore")
	}
}

// TestCodexAdapterArchivesAFailedExport checks that an export fork is
// archived even when the export fails after the fork opened.
func TestCodexAdapterArchivesAFailedExport(t *testing.T) {
	const fork = "00000000-0000-4000-8000-000000000004"
	thread, err := json.Marshal(map[string]any{"id": 2, "result": map[string]any{"thread": map[string]string{"id": fork, "path": "/elsewhere/not-a-rollout.jsonl"}, "model": "gpt-test"}})
	if err != nil {
		t.Fatal(err)
	}
	server := codexharnessNewAppServer(t).reply("thread/fork", string(thread)).reply("thread/archive", `{"id":3,"result":{}}`)
	codexServe(t, server)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := (codex.Adapter{}).ExportContext(ctx, service.RunRequest{Provider: service.ProviderCodex, ContextOperation: service.ReadContext, ResumeID: "source", Fork: true},
		adapter.Login{Machine: codexMachine(t, t.TempDir())}); err == nil {
		t.Fatal("an export with a malformed rollout succeeded")
	}
	var archived struct{ ThreadID string }
	if err := json.Unmarshal(server.params(t, "thread/archive"), &archived); err != nil || archived.ThreadID != fork {
		t.Fatalf("thread/archive = %s", server.params(t, "thread/archive"))
	}
}
