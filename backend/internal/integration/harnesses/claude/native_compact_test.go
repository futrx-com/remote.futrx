package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// Exercise the actual hook, fork transcript reader, and chunked event parser.
func TestNativeCompactionExportsOnlyActiveForkChain(t *testing.T) {
	const fakeCLI = `#!/usr/bin/env python3
import json,os,shlex,sys
from pathlib import Path
args=sys.argv[1:]
assert sys.stdin.read()=="/compact\n"
fork=args[args.index("--session-id")+1]
path=Path(os.environ["CLAUDE_CONFIG_DIR"])/"projects"/"scope"/(fork+".jsonl")
path.parent.mkdir(parents=True,exist_ok=True)
def row(kind,uid,parent,**data):return dict(type=kind,uuid=uid,parentUuid=parent,sessionId=fork,**data)
mode=os.environ["TEST_PRESERVE"]
preserve={"anchorUuid":"summary","uuids":["a","b"]} if mode=="list" else {"anchorUuid":"summary","headUuid":"a","tailUuid":"b"}
meta={"trigger":"manual",("preservedMessages" if mode=="list" else "preservedSegment"):preserve}
rows=[row("user","old",None,message={"role":"user","content":"obsolete"}),row("user","a","old",message={"role":"user","content":"kept A"}),row("assistant","b","a",message={"role":"assistant","content":"kept B"}),row("system","boundary",None,subtype="compact_boundary",compactMetadata=meta),row("user","summary","boundary",isCompactSummary=True,message={"role":"user","content":"new compact summary"}),row("attachment","tail","summary",attachment={"type":"environment","text":"x"*170000})]
path.write_text("".join(json.dumps(r)+"\n" for r in rows))
settings=json.loads(args[args.index("--settings")+1])
receipt=Path(shlex.split(settings["hooks"]["PostCompact"][0]["hooks"][0]["command"])[-1])
receipt.write_text(json.dumps(dict(session_id=fork,hook_event_name="PostCompact",trigger="manual",transcript_path=str(path),compact_summary="new compact summary")))
print(json.dumps(dict(type="system",subtype="compact_boundary",uuid="boundary",session_id=fork)))
`
	for _, mode := range []string{"list", "segment"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			cli := filepath.Join(dir, "claude")
			if err := os.WriteFile(cli, []byte(fakeCLI), 0700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "python3", "-I", "-c", nativeCompactCommand, cli, "source")
			cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+dir, "TEST_PRESERVE="+mode)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("export: %v: %.1000s", err, out)
			}
			parser := NewParser(harness.RunRequest{ContextOperation: harness.CompactContext})
			var items []struct {
				UUID       string
				Attachment struct{ Text string }
			}
			for _, line := range bytes.Split(bytes.TrimSpace(out), []byte{'\n'}) {
				events, err := parser.ParseLine(line)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range events {
					if e.Type == harness.EventNativeContext {
						if err := json.Unmarshal(e.Data, &items); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			if len(items) != 4 || items[0].UUID != "summary" || items[1].UUID != "a" || items[2].UUID != "b" || items[3].UUID != "tail" || len(items[3].Attachment.Text) != 170000 {
				t.Fatal("incomplete or misordered native context")
			}
			files, err := filepath.Glob(filepath.Join(dir, "projects", "*", "*.jsonl"))
			if err != nil || len(files) != 0 {
				t.Fatalf("fork cleanup: %v, %v", files, err)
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
	content := `{"type":"user","uuid":"input","parentUuid":null,"message":{"role":"user","content":"kept input"}}
{"type":"assistant","uuid":"checkpoint","parentUuid":"input","message":{"role":"assistant","content":"kept response"}}
{"type":"user","uuid":"later","parentUuid":"checkpoint","message":{"role":"user","content":"discarded prompt"}}
`
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", "-I", "-c", nativeCompactCommand, "nonexistent-claude", id, "--export-at", "checkpoint")
	cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+root)
	out, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("kept response")) || !bytes.Contains(out, []byte("kept input")) || bytes.Contains(out, []byte("discarded prompt")) {
		t.Fatalf("native read: %v: %s", err, out)
	}
}
