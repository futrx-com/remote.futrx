package codexharness

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

func TestNativeCompactExportsOnlyFreshForkCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name, message string
		provider      harness.ProviderID
	}{
		{"Codex", "current native state", harness.ProviderCodex},
		{"MiniMax", "current native state", harness.ProviderMiniMax},
		{"opaque checkpoint", "", harness.ProviderCodex},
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
			script := `
import json,sys
path,fork,provider,message=sys.argv[1:]
def send(obj): print(json.dumps(obj),flush=True)
for line in sys.stdin:
 frame=json.loads(line)
 method=frame['method']
 if method=='initialized':continue
 params=frame['params']
 if method=='initialize':result={}
 elif method=='thread/fork':
  assert params['modelProvider']==provider and params['lastTurnId']=='source-turn' and params['deferGoalContinuation']
  result={'thread':{'id':fork,'path':path,'modelProvider':provider},'model':'source-model'}
 elif method=='thread/turns/list':result={'data':[{'id':'source-turn','status':'completed'}]}
 elif method=='thread/compact/start':
  assert params=={'threadId':fork}
  payload={'message':'receipt only'}
  if message:payload['replacement_history']=[{'type':'additional_tools','tools':[{'name':'read'}]}, {'type':'message','role':'developer','content':[{'type':'input_text','text':'source instructions'}]}, {'type':'message','role':'user','content':[{'type':'input_text','text':message}]}]
  with open(path,'a') as out:print(json.dumps({'type':'compacted','payload':payload}),file=out)
  send({'id':frame['id'],'result':{}})
  send({'method':'turn/completed','params':{'threadId':fork,'turn':{'id':'compact-turn','status':'completed'}}})
  continue
 elif method=='thread/archive':
  assert params['threadId']==fork
  result={}
 else:raise RuntimeError('unexpected request: '+method)
 send({'id':frame['id'],'result':result})
`
			cmd := exec.CommandContext(ctx, "python3", "-I", "-c", script, path, fork, compactModelProvider(tc.provider), tc.message)
			req := harness.RunRequest{Provider: tc.provider, ResumeID: "source", NativeCheckpoint: "source-turn", Fork: true, ContextOperation: harness.CompactContext}
			var items json.RawMessage
			err := ExportContext(ctx, cmd, req, string(tc.provider), func(e harness.Event) {
				if e.Type == harness.EventNativeContext {
					items = e.Data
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
	cmd := exec.Command("python3", "-I", "-c", checkpointReader, home, filename(fork), fork, "snapshot", "0")
	result, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(result), "retained") || strings.Contains(string(result), "discarded") {
		t.Fatalf("read fork: %s, %v", result, err)
	}
}
