package tests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// A native context export forks the source session over `kimi acp`. Only a
// fork refused because the source session is missing makes compaction
// unavailable; any other refusal is an ordinary failure. Kimi 2.7.3 answers
// an unknown session as it answered `session/delete` of one in a real run,
// and an unsigned-in kimi as it answered `session/fork` there; the
// "Session not found" shape is an older Kimi's.
func TestKimiACPForkDistinguishesMissingGiverFromOtherErrors(t *testing.T) {
	bin := kimiFakeBin(t)
	forkRequest := filepath.Join(bin, "fork-request")
	for _, tc := range []struct {
		response string
		missing  bool
	}{
		{`{"code":-32602,"message":"Invalid params: Unknown sessionId: giver","data":{"sessionId":"giver"}}`, true},
		{`{"code":-32602,"data":{"session_id":"Session not found"}}`, true},
		{`{"code":-32602,"message":"Invalid params: Unknown sessionId: other","data":{"sessionId":"other"}}`, false},
		{`{"code":-32602,"data":{"model":"Model not found"}}`, false},
		{`{"code":-32000,"message":"Authentication required"}`, false},
	} {
		// The fake ACP server advertises session forks, then records the
		// fork request (id 2) and answers it with the error under test.
		kimiWriteScript(t, bin, "kimi", `[ "$1" = acp ] || exit 9
read -r request
echo '{"jsonrpc":"2.0","id":1,"result":{"agentCapabilities":{"sessionCapabilities":{"fork":{}}}}}'
read -r request
printf '%s\n' "$request" > `+kimiShellQuote(t, forkRequest)+`
echo '{"jsonrpc":"2.0","id":2,"error":`+tc.response+`}'
cat > /dev/null
`)
		provider := kimiNewProvider(t, module.BuildDependencies{AccountAuthorizer: &kimiRunAccountAuthorizer{allowChecks: 2}})
		err := provider.Run(context.Background(), service.RunRequest{
			ContextOperation: service.ReadContext,
			Fork:             true,
			ResumeID:         "giver",
			Cwd:              t.TempDir(),
		}, nil)
		if err == nil || errors.Is(err, service.ErrCompactionUnavailable) != tc.missing {
			t.Fatalf("fork response %s: %v", tc.response, err)
		}
		var request struct {
			ID     int
			Method string
			Params struct{ SessionID string }
		}
		if raw, err := os.ReadFile(forkRequest); err != nil || json.Unmarshal(raw, &request) != nil ||
			request.ID != 2 || request.Method != "session/fork" || request.Params.SessionID != "giver" {
			t.Fatalf("fork request = %+v (%v)", request, err)
		}
		if err := os.Remove(forkRequest); err != nil {
			t.Fatal(err)
		}
	}
}

// kimiBlobDigest names the fork's one image blob.
const kimiBlobDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// kimiExportFake is a fake kimi for a whole context export: `kimi acp`
// forks the session into fork-1, writing its journal, answers /compact,
// appends the compaction to the journal and says it completed, and deletes
// the fork; `kimi vis` names the address of a test server standing in for
// its view, keeps the token it was given, and records the home it was given
// and what it could see there. It logs every ACP request.
type kimiExportFake struct {
	home, log, token string
	origin           string
	// visHome holds the KIMI_CODE_HOME `kimi vis` got, and visSeen the
	// sessions it could list there, one bucket/session per line, then
	// whether the fork's journal was readable.
	visHome, visSeen string
	// visStarts counts the times `kimi vis` started. With
	// KIMI_FAKE_VIS_FAILS set to n, the first n starts name a dead address
	// and exit with an error.
	visStarts string
}

// kimiInstallExportFake puts kimiExportFake's kimi first on PATH, with the
// test's home as the server's, and serves the model view of fork-1: a
// compaction summary applied at summaryTime and a message with an image
// blob in each of Kimi's two reference shapes.
func kimiInstallExportFake(t *testing.T, cancelCompaction bool, summaryTime string) *kimiExportFake {
	t.Helper()
	fake := &kimiExportFake{home: t.TempDir()}
	bin := kimiFakeBin(t)
	fake.log, fake.token = filepath.Join(bin, "acp.log"), filepath.Join(bin, "token")
	fake.visHome, fake.visSeen = filepath.Join(bin, "vis-home"), filepath.Join(bin, "vis-seen")
	fake.visStarts = filepath.Join(bin, "vis-starts")
	t.Setenv("KIMI_FAKE_VIS_FAILS", "")
	t.Setenv("HOME", fake.home)
	t.Setenv("KIMI_CODE_HOME", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, _ := os.ReadFile(fake.token)
		if len(token) == 0 || r.Header.Get("Authorization") != "Bearer "+string(token) {
			http.Error(w, `{"error":"unauthorized","code":"UNAUTHORIZED"}`, http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/sessions/fork-1/context" || r.URL.Query().Get("agent") != "main" || r.URL.Query().Get("history") != "model" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"sessionId":"fork-1","agentId":"main","messages":[`+
			`{"source":"compaction_summary","time":`+summaryTime+`,"message":{"role":"user","content":[{"type":"text","text":"summary"}]}},`+
			`{"source":"append_message","time":1700000000200,"message":{"role":"user","content":[`+
			`{"type":"image_url","imageUrl":{"url":"`+fake.origin+`/api/sessions/fork-1/blobs/`+kimiBlobDigest+`?mime=image/png"}},`+
			`{"type":"image_url","imageUrl":{"url":"blobref:image/png;`+kimiBlobDigest+`"}},`+
			`{"type":"image_url","imageUrl":{"url":"https://example.com/elsewhere.png"}}]}}]}`)
	}))
	t.Cleanup(server.Close)
	fake.origin = server.URL
	completion := `'{"type":"full_compaction.begin","source":"manual"}' '{"type":"context.apply_compaction","time":1700000000123}' '{"type":"full_compaction.complete"}'`
	notice := "Compaction completed.\\n- Messages compacted: 4"
	if cancelCompaction {
		completion = `'{"type":"full_compaction.begin","source":"manual"}' '{"type":"full_compaction.cancel"}'`
		notice = "Compaction cancelled."
	}
	kimiWriteScript(t, bin, "kimi", `case "$1" in
acp)
  dir="$KIMI_CODE_HOME/sessions/bucket/fork-1/agents/main"
  while IFS= read -r request; do
    printf '%s\n' "$request" >> `+kimiShellQuote(t, fake.log)+`
    case "$request" in
    *'"method":"initialize"'*)
      printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"agentCapabilities":{"sessionCapabilities":{"fork":{},"delete":{}}}}}' ;;
    *'"method":"session/fork"'*)
      mkdir -p "$dir/blobs"
      printf '%s\n' '{"type":"context.apply_compaction","time":1}' '{"type":"full_compaction.complete"}' > "$dir/wire.jsonl"
      printf 'png' > "$dir/blobs/`+kimiBlobDigest+`"
      printf '%s\n' '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"fork-1","update":{"sessionUpdate":"available_commands_update"}}}'
      printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"fork-1"}}' ;;
    *'"method":"session/prompt"'*)
      printf '%s\n' '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"fork-1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Context compaction started — it runs in the background and the compacted context applies once it finishes."}}}}'
      printf '%s\n' '{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}'
      sleep 0.2
      printf '%s\n' `+completion+` >> "$dir/wire.jsonl"
      printf '%s\n' '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"fork-1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"`+notice+`"}}}}' ;;
    *'"method":"session/delete"'*)
      printf '%s\n' '{"jsonrpc":"2.0","id":4,"result":{}}' ;;
    esac
  done ;;
vis)
  starts=$(cat `+kimiShellQuote(t, fake.visStarts)+` 2>/dev/null || echo 0)
  starts=$((starts + 1))
  echo "$starts" > `+kimiShellQuote(t, fake.visStarts)+`
  if [ "$starts" -le "${KIMI_FAKE_VIS_FAILS:-0}" ]; then
    echo "kimi vis is running at http://127.0.0.1:1/"
    echo "vis crashed: inotify watch limit reached" >&2
    exit 3
  fi
  printf '%s' "$VIS_AUTH_TOKEN" > `+kimiShellQuote(t, fake.token)+`
  printf '%s' "$KIMI_CODE_HOME" > `+kimiShellQuote(t, fake.visHome)+`
  { (cd "$KIMI_CODE_HOME/sessions" && ls -d */*); [ -r "$KIMI_CODE_HOME/sessions/fork/fork-1/agents/main/wire.jsonl" ] && echo journal; } > `+kimiShellQuote(t, fake.visSeen)+`
  echo "kimi vis is running at `+server.URL+`/"
  echo "Press Ctrl-C to stop."
  trap 'exit 0' TERM
  while :; do sleep 0.05; done ;;
*) exit 9 ;;
esac
`)
	return fake
}

// requests returns the methods of the ACP requests the fake received, and
// the cwd of its fork.
func (f *kimiExportFake) requests(t *testing.T) ([]string, string) {
	t.Helper()
	raw, err := os.ReadFile(f.log)
	if err != nil {
		t.Fatal(err)
	}
	var methods []string
	var cwd string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var request struct {
			Method string
			Params struct{ Cwd string }
		}
		if err := json.Unmarshal([]byte(line), &request); err != nil {
			t.Fatalf("request %q: %v", line, err)
		}
		methods = append(methods, request.Method)
		if request.Method == "session/fork" {
			cwd = request.Params.Cwd
		}
	}
	return methods, cwd
}

// kimiExport runs a context operation on the host from cwd and returns the
// exported items.
func kimiExport(t *testing.T, operation service.ContextOperation, cwd string) (json.RawMessage, error) {
	t.Helper()
	provider := kimiNewProvider(t, module.BuildDependencies{AccountAuthorizer: &kimiRunAccountAuthorizer{allowChecks: 2}})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var items json.RawMessage
	err := provider.Run(ctx, service.RunRequest{
		ConversationID: "chat", ContextOperation: operation, Fork: true, ResumeID: "giver", Cwd: cwd,
	}, func(event service.Event) {
		if event.Type == service.EventNativeContext {
			items = event.Data
		}
	})
	return items, err
}

// A compacting export forks the session from the folder it ran in, as Kimi
// records it, compacts the fork, waits for its journal to record the new
// checkpoint, reads the model view with a one-time token, inlines the
// session's own blobs, and deletes the fork. `kimi vis` runs in a private
// home holding only a link to the fork, so its token reaches no other
// session, and that home is gone afterwards while the sessions stay.
func TestKimiExportCompactsAForkAndReadsItsModelView(t *testing.T) {
	fake := kimiInstallExportFake(t, false, "1700000000123")
	other := filepath.Join(fake.home, ".kimi-code", "sessions", "bucket", "other-1")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	items, err := kimiExport(t, service.CompactContext, link)
	if err != nil {
		t.Fatalf("export = %v", err)
	}
	var messages []struct {
		Role    string
		Content []struct {
			Type     string
			Text     string
			ImageURL struct{ URL string } `json:"imageUrl"`
		}
	}
	if err := json.Unmarshal(items, &messages); err != nil || len(messages) != 2 {
		t.Fatalf("items = %s, %v", items, err)
	}
	if messages[0].Content[0].Text != "summary" {
		t.Errorf("summary = %+v", messages[0])
	}
	png := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("png"))
	if images := messages[1].Content; images[0].ImageURL.URL != png || images[1].ImageURL.URL != png || images[2].ImageURL.URL != "https://example.com/elsewhere.png" {
		t.Errorf("images = %+v", images)
	}
	methods, cwd := fake.requests(t)
	if !slices.Equal(methods, []string{"initialize", "session/fork", "session/prompt", "session/delete"}) {
		t.Errorf("ACP requests = %q", methods)
	}
	if resolved, _ := filepath.EvalSymlinks(real); cwd != resolved {
		t.Errorf("fork cwd = %q, want %q", cwd, resolved)
	}
	visHome, err := os.ReadFile(fake.visHome)
	if err != nil || len(visHome) == 0 || strings.HasPrefix(string(visHome), fake.home) {
		t.Fatalf("kimi vis ran with KIMI_CODE_HOME %q (%v), want a private home outside %q", visHome, err, fake.home)
	}
	if seen, _ := os.ReadFile(fake.visSeen); string(seen) != "fork/fork-1\njournal\n" {
		t.Errorf("kimi vis could see %q, want only the fork, readable", seen)
	}
	if _, err := os.Lstat(string(visHome)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the private home is still there: %v", err)
	}
	for _, kept := range []string{other, filepath.Join(fake.home, ".kimi-code", "sessions", "bucket", "fork-1", "agents", "main", "wire.jsonl")} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("removing the private home touched %s: %v", kept, err)
		}
	}
}

// A reading export takes the fork's model view as it is, without
// compacting it.
func TestKimiExportReadsWithoutCompacting(t *testing.T) {
	fake := kimiInstallExportFake(t, false, "1")
	items, err := kimiExport(t, service.ReadContext, t.TempDir())
	if err != nil || !strings.Contains(string(items), "summary") {
		t.Fatalf("export = %s, %v", items, err)
	}
	if methods, _ := fake.requests(t); !slices.Equal(methods, []string{"initialize", "session/fork", "session/delete"}) {
		t.Fatalf("ACP requests = %q", methods)
	}
}

// A cancelled compaction makes native compaction unavailable, and a model
// view without the new checkpoint fails; the fork is deleted either way.
func TestKimiExportFailures(t *testing.T) {
	fake := kimiInstallExportFake(t, true, "1700000000123")
	if _, err := kimiExport(t, service.CompactContext, t.TempDir()); !errors.Is(err, service.ErrCompactionUnavailable) {
		t.Fatalf("cancelled compaction = %v", err)
	}
	if methods, _ := fake.requests(t); methods[len(methods)-1] != "session/delete" {
		t.Fatalf("ACP requests = %q", methods)
	}
	kimiInstallExportFake(t, false, "1")
	if _, err := kimiExport(t, service.CompactContext, t.TempDir()); err == nil || !strings.Contains(err.Error(), "fresh checkpoint") {
		t.Fatalf("stale model view = %v", err)
	}
}

// An export whose `kimi vis` dies right after naming its address starts the
// view again and reads the model view from the second one.
func TestKimiExportRestartsAViewThatDied(t *testing.T) {
	fake := kimiInstallExportFake(t, false, "1700000000123")
	t.Setenv("KIMI_FAKE_VIS_FAILS", "1")
	items, err := kimiExport(t, service.CompactContext, t.TempDir())
	if err != nil || !strings.Contains(string(items), "summary") {
		t.Fatalf("export = %s, %v", items, err)
	}
	if starts, _ := os.ReadFile(fake.visStarts); strings.TrimSpace(string(starts)) != "2" {
		t.Fatalf("kimi vis started %q times, want 2", starts)
	}
	if methods, _ := fake.requests(t); !slices.Contains(methods, "session/delete") {
		t.Fatalf("the fork was not deleted: %q", methods)
	}
}

// An export whose view dies every time says why, in Kimi's own words, and
// still deletes the fork.
func TestKimiExportSaysWhyTheViewDied(t *testing.T) {
	fake := kimiInstallExportFake(t, false, "1700000000123")
	t.Setenv("KIMI_FAKE_VIS_FAILS", "9")
	_, err := kimiExport(t, service.CompactContext, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "the view exited") || !strings.Contains(err.Error(), "inotify watch limit reached") {
		t.Fatalf("export = %v, want the view's own reason", err)
	}
	if starts, _ := os.ReadFile(fake.visStarts); strings.TrimSpace(string(starts)) != "2" {
		t.Fatalf("kimi vis started %q times, want 2", starts)
	}
	if methods, _ := fake.requests(t); !slices.Contains(methods, "session/delete") {
		t.Fatalf("the fork was not deleted: %q", methods)
	}
}
