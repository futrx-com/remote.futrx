package migration

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/systemd"
)

// Conversations moves conversation storage to the release's format outside
// the startup health deadline, with chat writes paused.
type Conversations struct {
	// Runner runs systemctl and the application binary.
	Runner host.Runner
	// Console reports progress.
	Console host.Console
	// Host applies host migrations while the migration screen is up.
	Host Host
	// UpgradePageDir holds the public restart page Caddy serves while the
	// backend has no listener. It stays outside the data directory so Caddy
	// needs no access to private application data.
	UpgradePageDir string
	// Poll is how often to look for the screen's ready marker.
	Poll time.Duration
	// Deadline bounds how long the service may take to show the screen.
	Deadline time.Duration
	// Sleep waits between polls.
	Sleep func(time.Duration)
}

const (
	// DefaultUpgradePageDir is where Caddy looks for the restart page.
	DefaultUpgradePageDir = "/run/remote-futrx-upgrade"
	// storageVersionV2 is the storage version of a SQLite schema-v2 binary.
	storageVersionV2 = "conversations-sqlite-v2"
	// storageVersionV1 is the storage version of a SQLite schema-v1 binary.
	storageVersionV1 = "conversations-sqlite-v1"
	// sqliteStoragePrefix starts every SQLite storage version.
	sqliteStoragePrefix = "conversations-sqlite-"
	// databaseFile is the conversation database inside the data directory.
	databaseFile = "conversations.sqlite"
	// screenDir is the migration-screen state directory inside the data
	// directory; while it exists chat stays paused.
	screenDir = "conversation-migration"
	// lockFile serializes migrations inside the data directory.
	lockFile = ".conversation-migration.lock"
	// upgradePage is the restart page's file name.
	upgradePage = "updating.html"
	// screenSource is the restart page inside a checkout.
	screenSource = "backend/cmd/remote/migration_screen.html"
)

// ErrMigrationRunning means another conversation migration holds the lock.
var ErrMigrationRunning = errors.New("Another migration is running")

// NewConversations returns a Conversations that polls every 200ms for up to
// 30 seconds and serves the restart page from DefaultUpgradePageDir.
func NewConversations(r host.Runner, console host.Console) Conversations {
	return Conversations{
		Runner:         r,
		Console:        console,
		Host:           Host{Runner: r},
		UpgradePageDir: DefaultUpgradePageDir,
		Poll:           200 * time.Millisecond,
		Deadline:       30 * time.Second,
		Sleep:          time.Sleep,
	}
}

// CheckCompatibility refuses a candidate binary that cannot read an existing
// conversation database or its schema.
func (c Conversations) CheckCompatibility(ctx context.Context, binary, dataDir string) error {
	if !fileExists(filepath.Join(dataDir, databaseFile)) {
		return nil
	}
	if c.storageVersion(ctx, binary) != storageVersionV2 {
		return errors.New("Refusing an application without SQLite schema-v2 compatibility over an existing conversation database.")
	}
	schema, err := c.query(ctx, binary, dataDir, "storage-schema")
	if err != nil {
		return fmt.Errorf("read conversation schema: %w", err)
	}
	switch schema {
	case "0", "1", "2":
		return nil
	}
	return fmt.Errorf("Unsupported conversation schema %s; deployment is blocked.", schema)
}

// Migrate imports conversations into the binary's storage. A binary without
// the migration screen is migrated with the service stopped. A screen-capable
// binary is restarted into maintenance mode first, so the public page shows
// progress; after the import, host migrations run offline while the screen
// still owns the HTTP port. A failure while the screen exists marks its
// progress "failed" so the failure stays visible across restarts; a retry
// clears it.
func (c Conversations) Migrate(ctx context.Context, binary, dataDir, service, sourceDir, version string) (err error) {
	if err := c.CheckCompatibility(ctx, binary, dataDir); err != nil {
		return err
	}
	if c.storageVersion(ctx, binary) != storageVersionV2 {
		return nil
	}
	if screen, _ := c.query(ctx, binary, dataDir, "migration-screen-version"); screen != "1" {
		if err := systemd.NewUnit(c.Runner, service).Stop(ctx); err != nil {
			return err
		}
		return c.Runner.Run(ctx, host.Cmd(binary, "migrate-chats").WithEnv("DATA_DIR="+dataDir))
	}

	screen := filepath.Join(dataDir, screenDir)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dataDir, lockFile), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return ErrMigrationRunning
	}
	if err := makePrivateDir(screen); err != nil {
		return err
	}
	if err := removeFiles(screen, "ready", "progress"); err != nil {
		return err
	}
	defer func() {
		if err != nil && fileExists(screen) {
			_ = os.WriteFile(filepath.Join(screen, "progress"), []byte("failed"), 0o644)
		}
	}()

	if err := c.publishUpgradePage(sourceDir); err != nil {
		return err
	}
	c.Console.Printf("==> Starting the migration progress screen (chat writes paused)\n")
	if err := systemd.NewUnit(c.Runner, service).Restart(ctx); err != nil {
		return err
	}
	if !c.awaitReady(ctx, filepath.Join(screen, "ready")) {
		return fmt.Errorf("Service did not acknowledge maintenance mode within %d seconds", int(c.Deadline/time.Second))
	}
	migrate := host.Cmd(binary, "migrate-chats").WithEnv("FUTRX_MIGRATION_SCREEN=1", "DATA_DIR="+dataDir)
	if err := c.Runner.Run(ctx, migrate); err != nil {
		return err
	}
	// Release scripts run after the chat import, while the screen still owns
	// the HTTP port and the importer has released the conversation lock.
	if err := removeFiles(screen, "progress"); err != nil {
		return err
	}
	if err := c.Host.Run(ctx, sourceDir, dataDir, version, true); err != nil {
		return err
	}
	if err := removeFiles(screen, "ready", "progress", "progress.tmp"); err != nil {
		return err
	}
	return os.Remove(screen)
}

// RollbackSafe reports whether restoring the previous binary keeps every
// conversation readable. A nil error means rollback is safe; otherwise the
// error says why the service must stay stopped for recovery.
func (c Conversations) RollbackSafe(ctx context.Context, candidate, previous, dataDir string) error {
	if !fileExists(filepath.Join(dataDir, databaseFile)) {
		return nil
	}
	schema, err := c.query(ctx, candidate, dataDir, "storage-schema")
	if err != nil {
		return errors.New("Conversation schema is uncertain; automatic rollback is blocked.")
	}
	previousVersion := c.storageVersion(ctx, previous)
	switch previousVersion + ":" + schema {
	case storageVersionV2 + ":0", storageVersionV2 + ":1", storageVersionV2 + ":2",
		storageVersionV1 + ":0", storageVersionV1 + ":1":
		return nil
	}
	if strings.HasPrefix(previousVersion, sqliteStoragePrefix) {
		return fmt.Errorf("Conversation schema %s is incompatible with %s; automatic rollback is blocked. Recover with a compatible release and the current database.", schema, previousVersion)
	}
	switch schema {
	case "0", "1", "2":
	default:
		return fmt.Errorf("Unsupported conversation schema %s; automatic rollback is blocked.", schema)
	}
	status, err := c.query(ctx, candidate, dataDir, "storage-status")
	if err != nil {
		return errors.New("Storage status is uncertain; automatic rollback is blocked.")
	}
	switch status {
	case "legacy", "importing":
		return nil
	}
	return errors.New("SQLite cutover is complete; restoring a JSONL-only binary would hide newer conversations. Service remains stopped; recover with a SQLite-compatible release.")
}

// ClearUpgradePage removes the restart page once the backend answers again.
func (c Conversations) ClearUpgradePage() error {
	err := os.Remove(filepath.Join(c.UpgradePageDir, upgradePage))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// publishUpgradePage installs the checkout's migration screen as the public
// restart page Caddy serves while the backend restarts.
func (c Conversations) publishUpgradePage(sourceDir string) error {
	page, err := os.ReadFile(filepath.Join(sourceDir, screenSource))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.UpgradePageDir, 0o755); err != nil {
		return err
	}
	if err := os.Chmod(c.UpgradePageDir, 0o755); err != nil {
		return err
	}
	return host.WriteFile(filepath.Join(c.UpgradePageDir, upgradePage), page, 0o644)
}

// awaitReady polls for the screen's ready marker until the deadline.
func (c Conversations) awaitReady(ctx context.Context, ready string) bool {
	attempts := int(c.Deadline / c.Poll)
	for attempt := 0; attempt < attempts; attempt++ {
		if fileExists(ready) || ctx.Err() != nil {
			break
		}
		c.Sleep(c.Poll)
	}
	return fileExists(ready)
}

// storageVersion returns the binary's storage version, or "" when it has
// none.
func (c Conversations) storageVersion(ctx context.Context, binary string) string {
	version, _ := c.Runner.Output(ctx, host.Cmd(binary, "storage-version"))
	return strings.TrimRight(version, "\n")
}

// query runs one of the binary's storage subcommands against dataDir.
func (c Conversations) query(ctx context.Context, binary, dataDir, subcommand string) (string, error) {
	out, err := c.Runner.Output(ctx, host.Cmd(binary, subcommand).WithEnv("DATA_DIR="+dataDir))
	return strings.TrimRight(out, "\n"), err
}

// makePrivateDir creates dir with mode 0700, like `mkdir -p -m 0700`: an
// existing directory keeps its mode.
func makePrivateDir(dir string) error {
	err := os.Mkdir(dir, 0o700)
	switch {
	case err == nil:
		return os.Chmod(dir, 0o700)
	case errors.Is(err, fs.ErrExist):
		if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
			return nil
		}
	}
	return err
}

// removeFiles deletes names inside dir, ignoring ones that do not exist.
func removeFiles(dir string, names ...string) error {
	for _, name := range names {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// fileExists reports whether path exists, following symlinks like `[ -e ]`.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
