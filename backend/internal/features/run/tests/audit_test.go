package tests

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

type runAuditRecorder struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (r *runAuditRecorder) Record(_ context.Context, e audit.Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, e)
}

func (r *runAuditRecorder) snapshot() []audit.Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.entries)
}

func TestAuditRunPreservesOwnerAndCorrelationWithoutPromptText(t *testing.T) {
	for _, fail := range []bool{false, true} {
		recorder := &runAuditRecorder{}
		svc, _, meta := newUsagePromptService(t, &usageProvider{fail: fail}, &recordingLedger{}, service.WithAudit(recorder))
		handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "private prompt should not be audited", Actor: service.Actor{Email: "owner@example.com"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for range handle.Done {
		}
		entries := recorder.snapshot()
		actions := make([]string, 0, len(entries))
		for _, entry := range entries {
			actions = append(actions, entry.Action)
		}
		if want := []string{"agent.run.start", "prompt.submit", "agent.account.use", "agent.run.complete"}; !reflect.DeepEqual(actions, want) {
			t.Fatalf("audit actions = %v, want %v", actions, want)
		}
		var runID any
		for _, e := range entries {
			if e.Actor.Email != "owner@example.com" {
				t.Fatal(e)
			}
			if runID == nil {
				runID = e.Meta["runId"]
			}
			if e.Meta["runId"] != runID || runID == "" {
				t.Fatal(e)
			}
			data, _ := json.Marshal(e)
			if strings.Contains(string(data), "private prompt") {
				t.Fatal(string(data))
			}
		}
		last := entries[len(entries)-1]
		if last.Action != "agent.run.complete" || last.OK == fail {
			t.Fatal(last)
		}
		wantError := ""
		if fail {
			wantError = "agent run failed"
		}
		if last.Error != wantError {
			t.Fatalf("completion error = %q, want %q", last.Error, wantError)
		}
	}
}
