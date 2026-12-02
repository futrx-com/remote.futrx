package selfupdate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type migratedChats struct{ chat.Repository }

func (migratedChats) MigrationComplete(context.Context) (bool, error) { return true, nil }

func TestInAppUpdateChecksChatSpaceBeforeLaunch(t *testing.T) {
	ctx := context.Background()
	data := t.TempDir()
	host := &fakeHost{tags: []string{"0.35.1", "0.36.0"}, pid: 42}
	svc := newTestService("0.35.0", "/opt/remote", data, host)
	if check := svc.Check(ctx).LastCheck; !check.UpdateAvailable || check.BlockedReason != "" {
		t.Fatalf("initial check: %+v", check)
	}

	// Each sparse log fits the estimate on its own. Together they exceed the volume.
	var fs syscall.Statfs_t
	if err := syscall.Statfs(data, &fs); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"one", "two"} {
		dir := filepath.Join(data, "chats", id)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		log := filepath.Join(dir, "events.jsonl")
		if err := os.WriteFile(log, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(log, int64(fs.Bavail)*int64(fs.Bsize)/4+1); err != nil {
			t.Fatal(err)
		}
	}
	for _, target := range []string{"", "0.35.1", "0.36.0"} {
		if _, err := svc.Apply(ctx, "admin", target); !errors.Is(err, ErrMigrationSpace) {
			t.Fatalf("apply %q after space changed: %v", target, err)
		}
	}
	if check := svc.Check(ctx).LastCheck; check.BlockedReason == "" || !check.UpdateAvailable || len(host.started) != 0 {
		t.Fatalf("blocked check: %+v, launched %v", check, host.started)
	}

	migrated := New("0.35.0", "/opt/remote", data, host, noopUpdateLifecyclePublisher{}, WithChatStore(migratedChats{}))
	if reason := migrated.Check(ctx).LastCheck.BlockedReason; reason != "" {
		t.Fatal(reason)
	}
	if err := os.Truncate(filepath.Join(data, "chats", "one", "events.jsonl"), 0); err != nil {
		t.Fatal(err)
	}
	if reason := svc.Check(ctx).LastCheck.BlockedReason; reason != "" {
		t.Fatal(reason)
	}
	if _, err := svc.Apply(ctx, "admin", "0.36.0"); err != nil || len(host.started) != 1 {
		t.Fatalf("retry after freeing space: %v, launched %v", err, host.started)
	}
}

func TestMigrationSpaceThreshold(t *testing.T) {
	if err := migrationSpaceError(10, 30); err != nil {
		t.Fatal(err)
	}
	if err := migrationSpaceError(10, 29); !errors.Is(err, ErrMigrationSpace) {
		t.Fatalf("one byte short: %v", err)
	}
}
