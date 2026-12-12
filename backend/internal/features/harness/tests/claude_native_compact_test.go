package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// TestClaudeHandoffCLI is not a test on its own: the fake claude that
// claudeInstallHandoffCLI installs runs the test binary with
// -test.run='^TestClaudeHandoffCLI$', and this function then plays Claude
// Code running /compact in a forked session. CLAUDE_HANDOFF_PRESERVE picks the
// transcript it writes.
func TestClaudeHandoffCLI(t *testing.T) {
	i := slices.Index(os.Args, "--")
	if i < 0 || os.Getenv("CLAUDE_HANDOFF_TEST_EXE") == "" {
		return
	}
	args := os.Args[i+1:]
	input, err := io.ReadAll(os.Stdin)
	if err != nil || string(input) != "/compact\n" {
		t.Fatal("missing native compact command")
	}
	fork := args[slices.Index(args, "--session-id")+1]
	path := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "scope", fork+".jsonl")
	summary := "new compact summary"
	var rows []string
	if os.Getenv("CLAUDE_HANDOFF_PRESERVE") == "summary" {
		// The summary record holds CLAUDE_HANDOFF_SAVED_SUMMARY the way Claude
		// Code saves it, and the PostCompact receipt reports
		// CLAUDE_HANDOFF_RECEIPT.
		summary = os.Getenv("CLAUDE_HANDOFF_RECEIPT")
		content, err := json.Marshal("Earlier conversation:\n\n" + os.Getenv("CLAUDE_HANDOFF_SAVED_SUMMARY") + "\n\nContinue the conversation.")
		if err != nil {
			t.Fatal(err)
		}
		rows = []string{
			`{"type":"system","subtype":"compact_boundary","uuid":"boundary","parentUuid":null,"compactMetadata":{"trigger":"manual"}}`,
			`{"type":"user","uuid":"summary","parentUuid":"boundary","isCompactSummary":true,"message":{"content":` + string(content) + `}}`,
		}
	} else {
		rows = []string{
			`{"type":"user","uuid":"old","parentUuid":null}`,
			`{"type":"user","uuid":"a","parentUuid":"old"}`,
			`{"type":"assistant","uuid":"b","parentUuid":"a"}`,
		}
		preserved := `"preservedMessages":{"anchorUuid":"summary","uuids":["a","b"]}`
		if os.Getenv("CLAUDE_HANDOFF_PRESERVE") == "segment" {
			preserved = `"preservedSegment":{"anchorUuid":"summary","headUuid":"a","tailUuid":"b"}`
		}
		tailParent := "summary"
		switch os.Getenv("CLAUDE_HANDOFF_PRESERVE") {
		case "retained-tail":
			// Claude Code can append attachments to the last preserved message.
			tailParent = "b"
		case "unrelated-tail":
			tailParent = "old"
		}
		rows = append(rows, `{"type":"system","uuid":"boundary","parentUuid":null,"subtype":"compact_boundary","compactMetadata":{"trigger":"manual",`+preserved+`}}`,
			`{"type":"user","uuid":"summary","parentUuid":"boundary","isCompactSummary":true,"message":{"content":"new compact summary"}}`,
			`{"type":"attachment","uuid":"tail","parentUuid":"`+tailParent+`","attachment":{"text":"`+strings.Repeat("x", 170000)+`"}}`)
	}
	if err = os.WriteFile(path, []byte(strings.Join(rows, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Hooks struct {
			PostCompact []struct{ Hooks []struct{ Command string } }
		}
	}
	if err = json.Unmarshal([]byte(args[slices.Index(args, "--settings")+1]), &settings); err != nil {
		t.Fatal(err)
	}
	hook := exec.Command("sh", "-c", settings.Hooks.PostCompact[0].Hooks[0].Command)
	receipt, err := json.Marshal(map[string]string{"session_id": fork, "hook_event_name": "PostCompact", "trigger": "manual", "transcript_path": path, "compact_summary": summary})
	if err != nil {
		t.Fatal(err)
	}
	hook.Stdin = bytes.NewReader(receipt)
	if err = hook.Run(); err != nil {
		t.Fatal(err)
	}
	if err = json.NewEncoder(os.Stdout).Encode(map[string]string{"type": "system", "subtype": "compact_boundary", "uuid": "boundary", "session_id": fork}); err != nil {
		t.Fatal(err)
	}
	os.Exit(0)
}

func TestClaudeNativeCompactionExportsOnlyActiveForkChain(t *testing.T) {
	for _, mode := range []string{"list", "segment", "retained-tail", "unrelated-tail"} {
		t.Run(mode, func(t *testing.T) {
			dir := claudeInstallHandoffCLI(t, mode)
			var items []struct {
				UUID       string
				Attachment struct{ Text string }
			}
			err := claudeRunContext(t, service.CompactContext, "source", "", func(e service.Event) {
				if e.Type == service.EventNativeContext {
					if err := json.Unmarshal(e.Data, &items); err != nil {
						t.Fatal(err)
					}
				}
			})
			if mode == "unrelated-tail" {
				if err == nil || !strings.Contains(err.Error(), "does not reach the manual compact boundary") || len(items) != 0 {
					t.Fatalf("expected an unrelated leaf to be rejected, got %d items and %v", len(items), err)
				}
			} else if err != nil {
				t.Fatal(err)
			} else if len(items) != 4 || items[0].UUID != "summary" || items[1].UUID != "a" || items[2].UUID != "b" || items[3].UUID != "tail" || len(items[3].Attachment.Text) != 170000 {
				t.Fatal("incomplete or misordered native context")
			}
			files, err := filepath.Glob(filepath.Join(dir, "projects", "*", "*.jsonl"))
			if err != nil || len(files) != 0 {
				t.Fatalf("fork cleanup: %v, %v", files, err)
			}
		})
	}
}

func TestClaudeCompactCommandReportsReasonWithoutBoundary(t *testing.T) {
	// Claude Code can report a failed slash command in a successful result frame.
	claudeInstallFakeClaude(t, `
fork=
previous=
for arg in "$@"; do
  if [ "$previous" = "--session-id" ]; then fork=$arg; fi
  previous=$arg
done
printf '{"type":"result","subtype":"success","is_error":false,"session_id":"%s","result":"%s"}\n' "$fork" "$CLAUDE_TEST_RESULT"
`)
	for _, tc := range []struct {
		detail string
		quota  bool
	}{
		{"Error during compaction: API Error: 400 test rejection", false},
		{"Error during compaction: API Error: Request rejected (429) · You've hit your 5-hour limit · resets 12am (UTC)", true},
	} {
		detail := tc.detail
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "projects"), 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CLAUDE_CONFIG_DIR", dir)
		t.Setenv("CLAUDE_TEST_RESULT", detail)
		err := claudeRunContext(t, service.CompactContext, "source", "", func(e service.Event) {
			if e.Type == service.EventNativeContext || e.Type == service.EventRunCompleted {
				t.Fatal("failed compact was exported")
			}
		})
		if err == nil || !strings.Contains(err.Error(), detail) || errors.Is(err, service.ErrCompactionQuota) != tc.quota {
			t.Fatalf("expected Claude's compact error, got %v", err)
		}
	}
}

func TestClaudeRetainedSummaryMatchesPostCompactReceipt(t *testing.T) {
	receipt := "<analysis>old notes</analysis>\n\n<summary>\nFirst scene.\n\n\nSecond scene.\n</summary>"
	for _, tc := range []struct {
		name, saved string
		wantOK      bool
	}{
		{"native formatting", "Summary:\nFirst scene.\n\nSecond scene.", true},
		{"verbatim", receipt, true},
		{"partial summary", "Summary:\nFirst scene.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claudeInstallHandoffCLI(t, "summary")
			t.Setenv("CLAUDE_HANDOFF_SAVED_SUMMARY", tc.saved)
			t.Setenv("CLAUDE_HANDOFF_RECEIPT", receipt)
			err := claudeRunContext(t, service.CompactContext, "source", "", nil)
			if (err == nil) != tc.wantOK {
				t.Fatalf("expected match=%t, got %v", tc.wantOK, err)
			}
		})
	}
}

func TestClaudeReadClaudeContextAtCheckpointWithoutStartingCLI(t *testing.T) {
	root := t.TempDir()
	id := "2866fff8-9db0-40aa-8dff-609e23c381ce"
	dir := filepath.Join(root, "projects", "workspace")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	content := `{"type":"user","uuid":"input","parentUuid":null,"message":{"content":"kept input"}}
{"type":"assistant","uuid":"checkpoint","parentUuid":"input","message":{"content":"kept response"}}
{"type":"user","uuid":"next","parentUuid":"checkpoint","message":{"content":"accepted follow-up"}}
{"type":"attachment","uuid":"attachment","parentUuid":"next","attachment":{"type":"test"}}
{"type":"assistant","uuid":"quota","parentUuid":"attachment","isApiErrorMessage":true,"error":"rate_limit","message":{"content":"quota notification"}}
{"type":"user","uuid":"later","parentUuid":"quota","message":{"content":"discarded prompt"}}
`
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", root)
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("CLAUDE_TEST_STARTED", started)
	claudeInstallFakeClaude(t, `: > "$CLAUDE_TEST_STARTED"; exit 1`+"\n")
	for _, checkpoint := range []string{"checkpoint", "quota"} {
		var out []byte
		err := claudeRunContext(t, service.ReadContext, id, checkpoint, func(e service.Event) {
			if e.Type == service.EventNativeContext {
				out = e.Data
			}
		})
		var rows []struct{ UUID string }
		if err != nil || json.Unmarshal(out, &rows) != nil {
			t.Fatalf("native read at %s: %v: %s", checkpoint, err, out)
		}
		want := []string{"input", "checkpoint"}
		if checkpoint == "quota" {
			want = append(want, "next", "attachment")
		}
		var got []string
		for _, row := range rows {
			got = append(got, row.UUID)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("native read at %s: got %v, want %v", checkpoint, got, want)
		}
	}
	if _, err := os.Stat(started); err == nil {
		t.Fatal("reading the native context started the CLI")
	}
}

func TestClaudeReadContextLeavesOutSessionAttachments(t *testing.T) {
	root := t.TempDir()
	id := "5c7d3a0e-3f4b-4f43-9a52-5b0e0f1d2c3a"
	dir := filepath.Join(root, "projects", "workspace")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	content := `{"type":"user","uuid":"input","parentUuid":null,"message":{"content":"look at notes.md"}}
{"type":"attachment","uuid":"environment","parentUuid":"input","attachment":{"type":"environment","snapshot":{"workingDirectory":"/workspace"}}}
{"type":"attachment","uuid":"model","parentUuid":"environment","attachment":{"type":"model","identity":{"modelId":"deepseek-flash"}}}
{"type":"attachment","uuid":"tools","parentUuid":"model","attachment":{"type":"deferred_tools_delta","addedNames":["CronCreate"]}}
{"type":"attachment","uuid":"agents","parentUuid":"tools","attachment":{"type":"agent_listing_delta","addedTypes":["Explore"]}}
{"type":"attachment","uuid":"skills","parentUuid":"agents","attachment":{"type":"skill_listing","content":"- a skill"}}
{"type":"attachment","uuid":"mcp","parentUuid":"skills","attachment":{"type":"mcp_instructions_delta","addedNames":["docs"]}}
{"type":"attachment","uuid":"git","parentUuid":"mcp","attachment":{"type":"session_context","context":{"gitStatus":"clean"}}}
{"type":"attachment","uuid":"date","parentUuid":"git","attachment":{"type":"date","date":"2026-12-12"}}
{"type":"attachment","uuid":"remote","parentUuid":"date","attachment":{"type":"remote_session_change","url":null}}
{"type":"attachment","uuid":"file","parentUuid":"remote","attachment":{"type":"file","filename":"notes.md","content":"kept"}}
{"type":"assistant","uuid":"reply","parentUuid":"file","message":{"content":"read it"}}
`
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", root)
	claudeInstallFakeClaude(t, "exit 1\n")
	var out []byte
	err := claudeRunContext(t, service.ReadContext, id, "", func(e service.Event) {
		if e.Type == service.EventNativeContext {
			out = e.Data
		}
	})
	var rows []struct{ UUID string }
	if err != nil || json.Unmarshal(out, &rows) != nil {
		t.Fatalf("native read: %v: %s", err, out)
	}
	var got []string
	for _, row := range rows {
		got = append(got, row.UUID)
	}
	if want := []string{"input", "file", "reply"}; !slices.Equal(got, want) {
		t.Fatalf("native read = %v, want %v", got, want)
	}
}

func TestClaudeMissingAndAmbiguousGiverTranscript(t *testing.T) {
	root := t.TempDir()
	projects := filepath.Join(root, "projects")
	if err := os.Mkdir(projects, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", root)
	claudeInstallFakeClaude(t, "exit 1\n")
	id := "2866fff8-9db0-40aa-8dff-609e23c381ce"
	if err := claudeRunContext(t, service.ReadContext, id, "", nil); !errors.Is(err, service.ErrCompactionUnavailable) {
		t.Fatalf("missing transcript: %v", err)
	}
	for _, folder := range []string{"one", "two"} {
		if err := os.Mkdir(filepath.Join(projects, folder), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(projects, folder, id+".jsonl"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := claudeRunContext(t, service.ReadContext, id, "", nil); err == nil || errors.Is(err, service.ErrCompactionUnavailable) {
		t.Fatalf("ambiguous transcript: %v", err)
	}
}

// claudeInstallHandoffCLI makes `claude` run TestClaudeHandoffCLI writing the
// transcript preserve names, in a fresh CLAUDE_CONFIG_DIR with a
// projects/scope folder, which it returns.
func claudeInstallHandoffCLI(t *testing.T, preserve string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "projects", "scope"), 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	claudeInstallFakeClaude(t, `exec "$CLAUDE_HANDOFF_TEST_EXE" -test.run='^TestClaudeHandoffCLI$' -- "$@"`+"\n")
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv("CLAUDE_HANDOFF_TEST_EXE", exe)
	t.Setenv("CLAUDE_HANDOFF_PRESERVE", preserve)
	return dir
}

// claudeRunContext runs the native context operation on retained session
// resumeID, up to checkpoint when set, as a host run of the Claude provider,
// and returns the run's error.
func claudeRunContext(t *testing.T, operation service.ContextOperation, resumeID, checkpoint string, emit func(service.Event)) error {
	t.Helper()
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return provider.Run(ctx, service.RunRequest{
		Provider:         service.ProviderClaude,
		ContextOperation: operation,
		Fork:             true,
		ResumeID:         resumeID,
		NativeCheckpoint: checkpoint,
		Cwd:              t.TempDir(),
	}, emit)
}
