package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// Run with REMOTE_TEST_CODEX pointing to the pinned Linux CLI. Only the
// Responses endpoint and LXC command are stubbed. No user login is read.
func TestProjectCodexCLI(t *testing.T) {
	binary := os.Getenv("REMOTE_TEST_CODEX")
	if binary == "" {
		t.Skip("set REMOTE_TEST_CODEX to run a local app-server")
	}
	t.Run("shared", func(t *testing.T) { runProjectCodexCLI(t, false) })
	t.Run("turn grants", func(t *testing.T) { runProjectCodexCLI(t, true) })
}

// runProjectCodexCLI forces all three turns to overlap before releasing
// any reply. With run-specific permissions each turn needs its own process.
func runProjectCodexCLI(t *testing.T, grants bool) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	reached := make(chan struct{}, 3)
	unblock := make(chan struct{})
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/responses") {
			http.NotFound(w, r)
			return
		}
		data, _ := io.ReadAll(r.Body)
		which := "first"
		if strings.Contains(string(data), "second-prompt") {
			which = "second"
		} else if strings.Contains(string(data), "third-prompt") {
			which = "third"
		} else if !strings.Contains(string(data), "first-prompt") {
			which = "seed"
		}
		calls.Add(1)
		if which != "seed" {
			select {
			case reached <- struct{}{}:
			case <-ctx.Done():
				return
			}
			select {
			case <-unblock:
			case <-ctx.Done():
				return
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		events := []any{
			map[string]any{"type": "response.created", "response": map[string]any{"id": "r" + which, "status": "in_progress"}},
			map[string]any{"type": "response.output_item.added", "output_index": 0, "item": map[string]any{"type": "message", "id": "m" + which, "role": "assistant", "content": []any{}}},
			map[string]any{"type": "response.output_text.delta", "output_index": 0, "content_index": 0, "item_id": "m" + which, "delta": which},
			map[string]any{"type": "response.output_item.done", "output_index": 0, "item": map[string]any{"type": "message", "id": "m" + which, "role": "assistant", "content": []any{map[string]any{"type": "output_text", "text": which}}}},
			map[string]any{"type": "response.completed", "response": map[string]any{"id": "r" + which, "status": "completed", "output": []any{}}},
		}
		for _, event := range events {
			b, _ := json.Marshal(event)
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
	}))
	defer api.Close()
	defer cancel()
	rt, creds, dir := sharedCodex(t)
	t.Setenv("MOCK_ENDPOINT", api.URL+"/v1")
	script := `#!/bin/sh
case "$*" in *"codex app-server -c check_for_update_on_startup=false") ;; *) exit 0 ;; esac
echo "$$" >> "$SIM_DIR/starts"
cd "$SIM_DIR"
exec env -i HOME="$SIM_DIR" CODEX_HOME="$SIM_DIR/test-home" PATH="$PATH" "$REMOTE_TEST_CODEX" app-server \
 -c check_for_update_on_startup=false -c 'model_provider="testlocal"' -c 'model_providers.testlocal.name="Test provider"' \
 -c "model_providers.testlocal.base_url=\"$MOCK_ENDPOINT\"" -c 'model_providers.testlocal.wire_api="responses"' \
 -c 'model_providers.testlocal.supports_websockets=false' -c 'analytics.enabled=false' \
 -c 'features.apps=false' -c 'features.plugins=false' -c 'features.remote_control=false' 2>> "$SIM_DIR/stderr"
`
	if err := os.Mkdir(filepath.Join(dir, "test-home"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lxc"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	type result struct {
		id, thread, text, checkpoint string
		err                          error
	}
	done := make(chan result, 3)
	var seed result
	start := func(name string) {
		go func() {
			res := result{id: name}
			req := service.RunRequest{ProjectID: "project", AccountID: "one", ConversationID: name, Prompt: name + "-prompt", Model: "gpt-5.4", Cwd: dir}
			if grants {
				req.RuntimeEnv = map[string]string{"TEST_TURN_GRANT": "test"}
			}
			switch name {
			case "first":
				req.ResumeID = seed.thread
				req.ConversationID = "seed"
				res.thread = seed.thread
			case "second":
				req.NativeConversationID = "seed"
				req.Fork, req.ResumeID, req.NativeCheckpoint = true, seed.thread, seed.checkpoint
			}
			res.err = rt.provider.Run(ctx, req, func(e service.Event) {
				switch e.Type {
				case service.EventRunCompleted:
					res.checkpoint = e.NativeCheckpoint
				case service.EventSessionUpdated:
					res.thread = e.SessionID
				case service.EventAssistantTextDelta:
					res.text += e.Text
				case service.EventError, service.EventRunFailed:
					t.Logf("error from %s: %s", name, e.Message)
				}
			})
			done <- res
		}()
	}
	start("seed")
	seed = <-done
	if seed.err != nil || seed.thread == "" || seed.checkpoint == "" {
		t.Fatalf("no checkpoint: %+v", seed)
	}
	for _, name := range []string{"first", "second", "third"} {
		start(name)
		select {
		case <-reached:
		case res := <-done:
			b, _ := os.ReadFile(filepath.Join(dir, "stderr"))
			t.Fatalf("early exit: %+v %.1300s", res, b)
		case <-ctx.Done():
			b, _ := os.ReadFile(filepath.Join(dir, "stderr"))
			t.Fatalf("no concurrent requests: %.1300s", b)
		}
	}
	close(unblock)
	threads := map[string]bool{}
	for range 3 {
		select {
		case res := <-done:
			if res.err != nil || res.text != res.id || res.thread == "" || threads[res.thread] {
				t.Fatalf("misrouted %+v", res)
			}
			threads[res.thread] = true
		case <-ctx.Done():
			t.Fatal("stalled")
		}
	}
	want := 2
	if grants {
		want = 4
	}
	if got := len(codexReadLines(t, filepath.Join(dir, "starts"))); got != want || creds.ensureCalls != 2 || calls.Load() != 4 {
		t.Fatalf("got %d starts (want %d), %d credential pushes (want 2), %d responses (want 4)", got, want, creds.ensureCalls, calls.Load())
	}
}
