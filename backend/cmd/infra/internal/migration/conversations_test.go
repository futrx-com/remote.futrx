package migration

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// fakeHost simulates the application binaries, systemctl, and the migrate
// toolchain that infra/tests/chat-migration-test.sh scripted in bash.
type fakeHost struct {
	t           *testing.T
	bin, data   string
	source      string
	calls       []string
	failImport  bool
	failOffline bool
	screenReady bool
	offlineRuns int
}

const screenHTML = "<html>migrating</html>\n"

func TestConversationMigration(t *testing.T) {
	ctx := context.Background()
	f := newFakeHost(t)
	c := f.conversations()
	current, previous, v1, withScreen := f.binary("current"), f.binary("previous"), f.binary("v1"), f.binary("with-screen")

	// Legacy deployments without a database retain their pre-migration behavior.
	if err := c.Migrate(ctx, previous, f.data, "test.service", f.source, "dev"); err != nil {
		t.Fatalf("legacy candidate: %v", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("legacy candidate unexpectedly ran %v", f.calls)
	}
	if err := c.Migrate(ctx, current, f.data, "test.service", f.source, "dev"); err != nil {
		t.Fatalf("migration: %v", err)
	}
	if got := strings.Join(f.calls, "\n"); got != "stop test.service\nmigration" {
		t.Fatalf("migration ran before backend stop: %q", got)
	}

	if err := c.CheckCompatibility(ctx, previous, f.data); err == nil {
		t.Fatal("old candidate accepted over SQLite")
	}
	expectRollbackError(t, c, current, previous, f.data, "cutover is complete")
	if err := c.RollbackSafe(ctx, current, current, f.data); err != nil {
		t.Fatalf("same-format rollback refused: %v", err)
	}
	expectRollbackError(t, c, current, v1, f.data, "incompatible")
	f.write("schema", "1")
	if err := c.RollbackSafe(ctx, current, v1, f.data); err != nil {
		t.Fatalf("schema-v1 rollback refused at schema 1: %v", err)
	}
	f.write("schema", "2")
	f.write("status", "importing")
	if err := c.RollbackSafe(ctx, current, previous, f.data); err != nil {
		t.Fatalf("rollback refused while importing: %v", err)
	}
	if err := os.Remove(filepath.Join(f.data, "status")); err != nil {
		t.Fatal(err)
	}
	expectRollbackError(t, c, current, previous, f.data, "Storage status is uncertain")

	f.failImport = true
	if err := c.Migrate(ctx, current, f.data, "test.service", f.source, "dev"); err == nil {
		t.Fatal("migration failure swallowed")
	}

	// A screen-capable binary enters maintenance before the importer starts.
	f.screenReady = true
	if err := c.Migrate(ctx, withScreen, f.data, "test.service", f.source, "dev"); err == nil {
		t.Fatal("screen hid an import failure")
	}
	f.expectProgress("failed", "missing failure screen")
	f.failImport, f.failOffline = false, true
	if err := c.Migrate(ctx, withScreen, f.data, "test.service", f.source, "dev"); err == nil {
		t.Fatal("failed offline release migration was accepted")
	}
	f.expectProgress("failed", "offline failure lost its screen")
	f.failOffline = false
	if err := c.Migrate(ctx, withScreen, f.data, "test.service", f.source, "dev"); err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.data, screenDir)); !os.IsNotExist(err) {
		t.Fatal("retry left application frozen")
	}
	page, err := os.ReadFile(filepath.Join(c.UpgradePageDir, upgradePage))
	if err != nil || string(page) != screenHTML {
		t.Fatalf("missing restart fallback: %q, %v", page, err)
	}
	if err := c.ClearUpgradePage(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.UpgradePageDir, upgradePage)); !os.IsNotExist(err) {
		t.Fatal("healthy backend left the restart fallback active")
	}
	if err := c.ClearUpgradePage(); err != nil {
		t.Fatalf("clearing an absent page: %v", err)
	}

	f.write("schema", "3")
	if err := c.CheckCompatibility(ctx, current, f.data); err == nil || !strings.Contains(err.Error(), "Unsupported conversation schema 3") {
		t.Fatalf("future schema accepted by older candidate: %v", err)
	}
}

func TestConversationMigrationTimesOutWithoutTheScreen(t *testing.T) {
	f := newFakeHost(t)
	f.write("status", "legacy")
	c := f.conversations()
	c.Deadline = time.Second
	err := c.Migrate(context.Background(), f.binary("with-screen"), f.data, "test.service", f.source, "dev")
	if err == nil || err.Error() != "Service did not acknowledge maintenance mode within 1 seconds" {
		t.Fatalf("err = %v", err)
	}
	f.expectProgress("failed", "timeout lost its screen")
}

func TestConversationMigrationRefusesAConcurrentRun(t *testing.T) {
	f := newFakeHost(t)
	lock, err := os.OpenFile(filepath.Join(f.data, lockFile), os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	err = f.conversations().Migrate(context.Background(), f.binary("with-screen"), f.data, "test.service", f.source, "dev")
	if !errors.Is(err, ErrMigrationRunning) {
		t.Fatalf("err = %v, want ErrMigrationRunning", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("a locked migration ran %v", f.calls)
	}
}

func newFakeHost(t *testing.T) *fakeHost {
	t.Helper()
	root := t.TempDir()
	f := &fakeHost{t: t, bin: filepath.Join(root, "bin"), data: filepath.Join(root, "data"), source: filepath.Join(root, "source")}
	for _, dir := range []string{f.bin, f.data, filepath.Join(f.source, filepath.Dir(screenSource))} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.source, screenSource), []byte(screenHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fakeHost) conversations() Conversations {
	runner := hosttest.New(f.t)
	var built string
	runner.On("go build -o ").Do(func(c host.Command) (string, error) {
		built = c.Args[2]
		return "", nil
	})
	runner.On(os.TempDir()).Do(func(c host.Command) (string, error) {
		if c.Name != built || strings.Join(c.Args, " ") != "--host --offline" || c.Dir != filepath.Join(f.source, "backend") {
			f.t.Fatalf("unexpected host migration: %s in %s", c, c.Dir)
		}
		if !fileExists(filepath.Join(f.data, screenDir, "ready")) {
			f.t.Fatal("host migrations ran without the screen")
		}
		f.offlineRuns++
		if f.failOffline {
			return "", &host.ExitError{Command: c.String(), Code: 1}
		}
		return "", nil
	})
	// Later rules win, so the fake binaries (also under the temp dir) are
	// matched before the built migrate command.
	runner.On(f.bin + "/").Do(f.application)
	runner.On("systemctl ").Do(f.systemctl)
	c := NewConversations(runner, host.Console{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
	c.UpgradePageDir = filepath.Join(filepath.Dir(f.data), "public")
	c.Sleep = func(time.Duration) {}
	return c
}

func (f *fakeHost) binary(name string) string {
	return filepath.Join(f.bin, name)
}

// application simulates the fake binaries: "current" (schema-v2 without a
// screen), "with-screen", "v1" (schema-v1), and "previous" (JSONL only).
func (f *fakeHost) application(c host.Command) (string, error) {
	name, sub := filepath.Base(c.Name), c.Args[0]
	fail := &host.ExitError{Command: c.String(), Code: 1}
	if name == "previous" {
		return "", fail
	}
	if name == "v1" {
		if sub == "storage-version" {
			return storageVersionV1 + "\n", nil
		}
		return "", nil
	}
	switch sub {
	case "storage-version":
		return storageVersionV2 + "\n", nil
	case "storage-schema":
		if schema, err := os.ReadFile(filepath.Join(f.data, "schema")); err == nil {
			return string(schema), nil
		}
		return "2\n", nil
	case "storage-status":
		status, err := os.ReadFile(filepath.Join(f.data, "status"))
		if err != nil {
			return "", fail
		}
		return string(status), nil
	case "migration-screen-version":
		if name == "with-screen" {
			return "1\n", nil
		}
		return "", fail
	case "migrate-chats":
		if f.failImport {
			return "", fail
		}
		want := "stop test.service"
		if name == "with-screen" {
			want = "restart test.service"
			if !containsEnv(c.Env, "FUTRX_MIGRATION_SCREEN=1") {
				f.t.Fatal("screen import ran without FUTRX_MIGRATION_SCREEN")
			}
		}
		if len(f.calls) == 0 || f.calls[len(f.calls)-1] != want {
			return "", &host.ExitError{Command: c.String(), Code: 9}
		}
		f.calls = append(f.calls, "migration")
		f.write(databaseFile, "")
		f.write("status", "complete")
		return "", nil
	}
	return "", fail
}

func (f *fakeHost) systemctl(c host.Command) (string, error) {
	f.calls = append(f.calls, strings.Join(c.Args, " "))
	if c.Args[0] == "restart" {
		screen := filepath.Join(f.data, screenDir)
		if !fileExists(screen) {
			f.t.Fatal("screen missing at restart")
		}
		if f.screenReady {
			f.write(filepath.Join(screenDir, "ready"), "")
		}
	}
	return "", nil
}

func (f *fakeHost) write(name, content string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.data, name), []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fakeHost) expectProgress(want, message string) {
	f.t.Helper()
	progress, err := os.ReadFile(filepath.Join(f.data, screenDir, "progress"))
	if err != nil || string(progress) != want {
		f.t.Fatalf("%s: progress = %q, %v", message, progress, err)
	}
}

func expectRollbackError(t *testing.T, c Conversations, candidate, previous, data, want string) {
	t.Helper()
	err := c.RollbackSafe(context.Background(), candidate, previous, data)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("rollback error = %v, want it to mention %q", err, want)
	}
}
