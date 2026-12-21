package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

// The parent stays open until the fork is interrupted. A process per turn
// cannot pass: only the process receiving the interrupt completes the parent.
const concurrentServer = `#!/bin/sh
case "$*" in
  *" realpath -e -- "*) for path do :; done; echo "$path"; exit 0 ;;
  *" cat -- "*) echo '{}'; exit 0 ;;
  *" replace-login "*) cat >> "$SIM_DIR/updates"; echo >> "$SIM_DIR/updates"; exit 0 ;;
  *"codex app-server -c check_for_update_on_startup=false") ;;
  *) exit 0 ;;
esac
echo "$$" >> "$SIM_DIR/starts"
while IFS= read -r line; do
  id=$(printf '%s' "$line" | sed -n 's/^{"id":\([0-9]*\),.*/\1/p')
  case "$line" in
    *'"method":"initialize"'*) echo '{"id":'"$id"',"result":{}}' ;;
    *'"method":"thread/resume"'*) echo '{"id":'"$id"',"result":{"thread":{"id":"parent"},"model":"test"}}' ;;
    *'"method":"thread/fork"'*) echo '{"id":'"$id"',"result":{"thread":{"id":"child"},"model":"test"}}' ;;
    *'"method":"thread/turns/list"'*) echo '{"id":'"$id"',"result":{"data":[{"id":"checkpoint","status":"completed"}]}}' ;;
    *'"method":"turn/start"'*)
      case "$line" in *'"threadId":"child"'*) thread=child ;; *) thread=parent ;; esac
      echo '{"id":'"$id"',"result":{"turn":{"id":"turn-'"$thread"'","status":"inProgress","items":[]}}}'
      echo '{"method":"item/agentMessage/delta","params":{"threadId":"'"$thread"'","turnId":"turn-'"$thread"'","itemId":"msg","delta":"'"$thread"'"}}'
      if test -f "$SIM_DIR/crash"; then exit 12; fi
      if test -f "$SIM_DIR/finish"; then
        echo '{"method":"turn/completed","params":{"threadId":"'"$thread"'","turn":{"id":"turn-'"$thread"'","status":"completed","items":[]}}}'
      fi ;;
    *'"method":"turn/interrupt"'*)
      case "$line" in *'"turnId":"turn-child"'*) ;; *) exit 13 ;; esac
      echo '{"id":'"$id"',"result":{}}'
      echo '{"method":"turn/completed","params":{"threadId":"child","turn":{"id":"turn-child","status":"interrupted","items":[]}}}'
      echo '{"method":"turn/completed","params":{"threadId":"parent","turn":{"id":"turn-parent","status":"completed","items":[]}}}' ;;
  esac
done
`

func sharedCodex(t *testing.T) (codexRuntime, *codexFakeCodexCredentials, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CODEX_HOME", dir)
	t.Setenv("SIM_DIR", dir)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(dir, "lxc"), []byte(concurrentServer), 0700); err != nil {
		t.Fatal(err)
	}
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{
		{ID: "one", Label: "One", Credential: codexChatLogin("one")},
		{ID: "two", Label: "Two", Credential: codexChatLogin("two")},
	}}}
	project := service.Project{ID: "project", ContainerName: "project-box", Status: service.ProjectStatusRunning}
	creds := &codexFakeCodexCredentials{}
	rt := codexBuildRuntime(t, codexRuntimeOptions{store: store, projects: codexFakeCodexProjects{project: project}, containers: codexContainerDependencies(creds)})
	return rt, creds, dir
}

func projectResume() service.RunRequest {
	return service.RunRequest{ProjectID: "project", AccountID: "one", ConversationID: "original", ResumeID: "parent", Prompt: "hello", TrackInputAcceptance: true}
}

func TestConcurrentProjectForkAndCancel(t *testing.T) {
	codexInstallFakeCodex(t, codexFakeCodexLogin)
	token := kimiAccountsToken(map[string]any{"exp": time.Now().Add(2 * time.Hour).Unix()})
	t.Setenv("FAKE_CODEX_TOKEN", token)
	t.Setenv("FAKE_CODEX_ACCOUNT", "one")
	t.Setenv("FAKE_CODEX_HOME_RECORD", filepath.Join(t.TempDir(), "record"))
	rt, creds, dir := sharedCodex(t)
	provider := rt.provider
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	start := func(runCtx context.Context, req service.RunRequest, want string) <-chan error {
		t.Helper()
		seen := make(chan string, 2)
		done := make(chan error, 1)
		go func() {
			var reply string
			err := provider.Run(runCtx, req, func(e service.Event) {
				if e.Type == service.EventAssistantTextDelta {
					reply += e.Text
					seen <- e.Text
				}
				if e.Native != nil && e.Native.ThreadID != "" && e.Native.ThreadID != want {
					t.Errorf("%s received %s", want, e.Native.ThreadID)
				}
			})
			if reply != want {
				t.Errorf("expected %q, received %q", want, reply)
			}
			done <- err
		}()
		select {
		case value := <-seen:
			if value != want {
				t.Fatalf("wrong chat: %s", value)
			}
		case err := <-done:
			t.Fatalf("%s exited before streaming: %v", want, err)
		case <-ctx.Done():
			t.Fatalf("%s could not start alongside another session", want)
		}
		return done
	}
	req := projectResume()
	parent := start(ctx, req, "parent")
	alias := req
	alias.ConversationID = "another-chat"
	wait, stop := context.WithTimeout(ctx, 60*time.Millisecond)
	defer stop()
	if err := provider.Run(wait, alias, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("duplicate writer: %v", err)
	}
	forkCtx, interrupt := context.WithCancel(ctx)
	defer interrupt()
	req.ConversationID = "fork"
	req.NativeConversationID = "original"
	req.NativeCheckpoint = "checkpoint"
	req.Fork = true
	child := start(forkCtx, req, "child")

	// Both watchers see the reconnect. Only one should transfer the new
	// access token to the shared home, even when the other wakes later.
	if _, err := rt.binding.StartAccountLogin(ctx, "", "one"); err != nil {
		t.Fatal(err)
	}
	if state := codexWaitForCodexLogin(t, rt.binding); !state.Completed || state.Error != "" {
		t.Fatalf("reconnect: %s", state.Error)
	}
	updates := filepath.Join(dir, "updates")
	for len(codexReadLines(t, updates)) == 0 {
		select {
		case <-ctx.Done():
			t.Fatal("live login was never published")
		case <-time.After(10 * time.Millisecond):
		}
	}
	interrupt()
	for _, done := range []<-chan error{child, parent} {
		select {
		case err := <-done:
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("interrupt stalled a sibling")
		}
	}
	if writes := codexReadLines(t, updates); len(writes) != 1 || !strings.Contains(writes[0], token) || !strings.Contains(writes[0], `"refresh_token":""`) {
		t.Fatal("expected just one access-only login update")
	}
	if got := codexReadLines(t, filepath.Join(dir, "starts")); len(got) != 1 || creds.ensureCalls != 1 {
		t.Fatalf("processes %v, login pushes %d, want one each", got, creds.ensureCalls)
	}
}

func TestProjectServerFailureAndRestart(t *testing.T) {
	rt, creds, dir := sharedCodex(t)
	provider := rt.provider
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	flag := filepath.Join(dir, "crash")
	if err := os.WriteFile(flag, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := provider.Run(ctx, projectResume(), nil); err == nil {
		t.Fatal("unexpected process loss passed silently")
	}
	if err := os.Remove(flag); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "finish"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	first := creds.ensured.ContainerDir
	if err := provider.Run(ctx, projectResume(), nil); err != nil {
		t.Fatal(err)
	}
	if got := codexReadLines(t, filepath.Join(dir, "starts")); len(got) != 2 || first != creds.ensured.ContainerDir {
		t.Fatal("expected one explicit retry using the same home")
	}
}

func TestProjectHomeCompatibility(t *testing.T) {
	rt, creds, dir := sharedCodex(t)
	provider := rt.provider
	if err := os.WriteFile(filepath.Join(dir, "finish"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	req := projectResume()
	scope := harnessruntime.AccountHomeScope("one", "project", "original")
	old := filepath.Join(dir, "run-accounts", scope, ".codex")
	if err := os.MkdirAll(old, 0700); err != nil {
		t.Fatal(err)
	}
	// The offline cleanup leaves the session directory but removes auth.json.
	// Both a resume and a fork must rediscover it and seed fresh access.
	original := codexRunAccountHome(t, provider, creds, req)
	if original.HostDir != old {
		t.Fatalf("lost original session home %q", original.HostDir)
	}
	if err := os.Remove(filepath.Join(old, "auth.json")); err != nil {
		t.Fatal(err)
	}
	req.NativeConversationID = "original"
	req.ConversationID = "child"
	req.Fork = true
	fork := codexRunAccountHome(t, provider, creds, req)
	if fork.HostDir != old {
		t.Fatal("fork missed source session")
	}
	req = projectResume()
	req.ConversationID = "new"
	one := codexRunAccountHome(t, provider, creds, req)
	req.ProjectID = "other"
	two := codexRunAccountHome(t, provider, creds, req)
	if one.HostDir == old || one.HostDir == two.HostDir || one.ContainerDir == two.ContainerDir {
		t.Fatal("project home collision")
	}
}

// Exercise interleaved client IDs, out-of-order replies, approval isolation,
// late notifications, and cancellation while initialization is pending.
func TestProjectCodexRouter(t *testing.T) {
	r := codex.Adapter{}.NewRouter()
	var to []uint64
	var out []string
	deliver := func(id uint64, line []byte) { to = append(to, id); out = append(out, string(line)) }
	route := func(from uint64, line string, want ...uint64) {
		t.Helper()
		to = nil
		out = nil
		if err := r.Route(from, []byte(line), deliver); err != nil {
			t.Fatal(err)
		}
		if len(to) != len(want) {
			t.Fatalf("%s: destinations %v want %v", line, to, want)
		}
		for i, dst := range want {
			if to[i] != dst || !json.Valid([]byte(out[i])) {
				t.Fatalf("misrouted %v: %v", to, out)
			}
		}
	}
	route(1, `{"id":1,"method":"initialize"}`, 0)
	route(2, `{"id":1,"method":"initialize"}`)
	r.Forget(1)
	route(0, `{"id":1,"result":{}}`, 2)
	route(2, `{"method":"initialized"}`, 0)
	route(3, `{"id":1,"method":"initialize"}`, 3)
	route(3, `{"method":"initialized"}`)
	route(2, `{"id":2,"method":"thread/start"}`, 0)
	route(3, `{"id":2,"method":"thread/fork"}`, 0)
	route(0, `{"id":3,"result":{"thread":{"id":"b"}}}`, 3)
	if !strings.Contains(out[0], `"id":2`) {
		t.Fatalf("did not restore RPC ID: %v", out)
	}
	route(0, `{"id":2,"result":{"thread":{"id":"a"}}}`, 2)
	route(0, `{"method":"thread/started","params":{"thread":{"id":"sub","parentThreadId":"b","agentRole":"explorer"}}}`, 3)
	route(0, `{"method":"turn/completed","params":{"threadId":"sub"}}`, 3)
	route(0, `{"id":"q","method":"item/tool/requestUserInput","params":{"threadId":"a"}}`, 2)
	if err := r.Route(3, []byte(`{"id":"q","result":{}}`), deliver); err == nil {
		t.Fatal("cross-chat answer accepted")
	}
	route(2, `{"id":"q","result":{}}`, 0)
	route(0, `{"id":77,"method":"item/commandExecution/requestApproval","params":{"threadId":"a"}}`, 2)
	cleanup := r.Forget(2)
	if len(cleanup) != 2 || !strings.Contains(string(cleanup[0]), `"id":77`) || !strings.Contains(string(cleanup[1]), `"method":"thread/unsubscribe"`) || !strings.Contains(string(cleanup[1]), `"threadId":"a"`) {
		t.Fatal("missing approval cancellation or thread cleanup")
	}
	route(0, `{"method":"turn/completed","params":{"threadId":"a"}}`)
	route(0, `{"method":"turn/completed","params":{"threadId":"b"}}`, 3)
}
