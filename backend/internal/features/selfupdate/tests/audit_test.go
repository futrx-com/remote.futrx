package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate/storage"
)

func TestApplyAuditsResolvedTagAlongsideLifecycle(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "started", true: "failed"}[fail], func(t *testing.T) {
			host := &fakeHost{tags: []string{"0.30.1"}, pid: 123, alive: true}
			if fail {
				host.startErr = errors.New("start failed")
			}
			recorder := &updateAuditRecorder{}
			lifecycle := &recordingUpdateLifecyclePublisher{}
			svc := service.New("0.30.0", t.TempDir(), storage.New(t.TempDir()), host, lifecycle, service.WithAudit(recorder))
			_, err := svc.Apply(context.Background(), admin, "")
			if (err != nil) != fail {
				t.Fatalf("Apply error = %v", err)
			}
			if len(lifecycle.events) == 0 || lifecycle.events[0].state != "started" {
				t.Fatalf("update lifecycle lost: %+v", lifecycle.events)
			}
			if len(recorder.entries) != 1 {
				t.Fatalf("audit count = %d", len(recorder.entries))
			}
			entry := recorder.entries[0]
			if entry.OK == fail || entry.Meta["tag"] != "0.30.1" || entry.Actor.Email != "admin@example.com" {
				t.Fatalf("update audit = %+v", entry)
			}
		})
	}
}
