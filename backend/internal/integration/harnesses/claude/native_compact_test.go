package claude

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

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
)

func TestClaudeHandoffCLI(t *testing.T) {
	i := slices.Index(os.Args, "--")
	if i < 0 || os.Getenv("HANDOFF_TEST_EXE") == "" {
		return
	}
	args := os.Args[i+1:]
	input, err := io.ReadAll(os.Stdin)
	if err != nil || string(input) != "/compact\n" {
		t.Fatal("missing native compact command")
	}
	fork := args[slices.Index(args, "--session-id")+1]
	path := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "scope", fork+".jsonl")
	rows := []string{
		`{"type":"user","uuid":"old","parentUuid":null}`,
		`{"type":"user","uuid":"a","parentUuid":"old"}`,
		`{"type":"assistant","uuid":"b","parentUuid":"a"}`,
	}
	preserved := `"preservedMessages":{"anchorUuid":"summary","uuids":["a","b"]}`
	if os.Getenv("TEST_PRESERVE") == "segment" {
		preserved = `"preservedSegment":{"anchorUuid":"summary","headUuid":"a","tailUuid":"b"}`
	}
	tailParent := "summary"
	switch os.Getenv("TEST_PRESERVE") {
	case "retained-tail":
		// Claude Code can append attachments to the last preserved message.
		tailParent = "b"
	case "unrelated-tail":
		tailParent = "old"
	}
	rows = append(rows, `{"type":"system","uuid":"boundary","parentUuid":null,"subtype":"compact_boundary","compactMetadata":{"trigger":"manual",`+preserved+`}}`,
		`{"type":"user","uuid":"summary","parentUuid":"boundary","isCompactSummary":true,"message":{"content":"new compact summary"}}`,
		`{"type":"attachment","uuid":"tail","parentUuid":"`+tailParent+`","attachment":{"text":"`+strings.Repeat("x", 170000)+`"}}`)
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
	receipt, err := json.Marshal(map[string]string{"session_id": fork, "hook_event_name": "PostCompact", "trigger": "manual", "transcript_path": path, "compact_summary": "new compact summary"})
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

func TestNativeCompactionExportsOnlyActiveForkChain(t *testing.T) {
	for _, mode := range []string{"list", "segment", "retained-tail", "unrelated-tail"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "projects", "scope"), 0700); err != nil {
				t.Fatal(err)
			}
			cli := filepath.Join(dir, "claude")
			if err := os.WriteFile(cli, []byte("#!/bin/sh\nexec \"$HANDOFF_TEST_EXE\" -test.run='^TestClaudeHandoffCLI$' -- \"$@\"\n"), 0700); err != nil {
				t.Fatal(err)
			}
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			target := harnessruntime.Target{Env: append(os.Environ(), "CLAUDE_CONFIG_DIR="+dir, "HANDOFF_TEST_EXE="+exe, "TEST_PRESERVE="+mode)}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			var items []struct {
				UUID       string
				Attachment struct{ Text string }
			}
			req := harness.RunRequest{Provider: harness.ProviderClaude, ContextOperation: harness.CompactContext, Fork: true, ResumeID: "source"}
			err = exportClaudeContext(ctx, target, cli, req, nil, func(e harness.Event) {
				if e.Type == harness.EventNativeContext {
					if err := json.Unmarshal(e.Data, &items); err != nil {
						t.Fatal(err)
					}
				}
			}, harnessruntime.ProcessOptions{})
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

func TestCompactCommandReportsReasonWithoutBoundary(t *testing.T) {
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
		// Claude Code can report a failed slash command in a successful result frame.
		script := `printf '{"type":"result","subtype":"success","is_error":false,"session_id":"%s","result":"%s"}\n' "$1" "$TEST_RESULT"`
		target := harnessruntime.Target{Env: append(os.Environ(), "CLAUDE_CONFIG_DIR="+dir, "TEST_RESULT="+detail)}
		req := harness.RunRequest{Provider: harness.ProviderClaude, ContextOperation: harness.CompactContext, Fork: true, ResumeID: "source"}
		err := exportClaudeContext(context.Background(), target, "sh", req, []string{"-c", script}, func(e harness.Event) {
			if e.Type == harness.EventNativeContext || e.Type == harness.EventRunCompleted {
				t.Fatal("failed compact was exported")
			}
		}, harnessruntime.ProcessOptions{})
		if err == nil || !strings.Contains(err.Error(), detail) || errors.Is(err, harness.ErrCompactionQuota) != tc.quota {
			t.Fatalf("expected Claude's compact error, got %v", err)
		}
	}
}

func TestClaudeRetainedSummaryMatchesPostCompactReceipt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fork.jsonl")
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
			content, err := json.Marshal("Earlier conversation:\n\n" + tc.saved + "\n\nContinue the conversation.")
			if err != nil {
				t.Fatal(err)
			}
			records := `{"type":"system","subtype":"compact_boundary","uuid":"marker","parentUuid":null,"compactMetadata":{"trigger":"manual"}}` + "\n" +
				`{"type":"user","uuid":"summary","parentUuid":"marker","isCompactSummary":true,"message":{"content":` + string(content) + `}}`
			if err := os.WriteFile(path, []byte(records), 0600); err != nil {
				t.Fatal(err)
			}
			_, err = activeClaudeContext(context.Background(), harnessruntime.Target{}, path, "", "marker", receipt)
			if (err == nil) != tc.wantOK {
				t.Fatalf("expected match=%t, got %v", tc.wantOK, err)
			}
		})
	}
}

func TestReadClaudeContextAtCheckpointWithoutStartingCLI(t *testing.T) {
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
	for _, checkpoint := range []string{"checkpoint", "quota"} {
		var out []byte
		req := harness.RunRequest{ContextOperation: harness.ReadContext, Fork: true, ResumeID: id, NativeCheckpoint: checkpoint}
		err := exportClaudeContext(context.Background(), harnessruntime.Target{Env: append(os.Environ(), "CLAUDE_CONFIG_DIR="+root)}, "nonexistent-claude", req, nil, func(e harness.Event) {
			if e.Type == harness.EventNativeContext {
				out = e.Data
			}
		}, harnessruntime.ProcessOptions{})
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
}

func TestMissingAndAmbiguousGiverTranscript(t *testing.T) {
	root := t.TempDir()
	id := "2866fff8-9db0-40aa-8dff-609e23c381ce"
	if _, err := transcript(context.Background(), harnessruntime.Target{}, root, id); !errors.Is(err, harness.ErrCompactionUnavailable) {
		t.Fatalf("missing transcript: %v", err)
	}
	for _, folder := range []string{"one", "two"} {
		if err := os.Mkdir(filepath.Join(root, folder), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, folder, id+".jsonl"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := transcript(context.Background(), harnessruntime.Target{}, root, id); err == nil || errors.Is(err, harness.ErrCompactionUnavailable) {
		t.Fatalf("ambiguous transcript: %v", err)
	}
}
